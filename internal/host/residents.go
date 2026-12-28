package host

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

// ---- state ----

type RunBrief struct {
	ID        string     `json:"id"`
	Kind      string     `json:"kind"`
	Name      string     `json:"name"`
	Step      string     `json:"step"`
	StartedAt *time.Time `json:"started_at"`
}

type Next struct {
	AutomationID string    `json:"automation_id"`
	Name         string    `json:"name"`
	At           time.Time `json:"at"`
}

type ModelView struct {
	Executor       string `json:"executor"`
	ExecutorTitle  string `json:"executor_title"`
	Model          string `json:"model"`
	Effort         string `json:"effort"`
	ConnectionID   string `json:"connection_id"`
	ConnectionName string `json:"connection_name"`
}

type ResidentView struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Role       string          `json:"role"`
	Purpose    string          `json:"purpose"`
	Appearance pack.Appearance `json:"appearance"`
	Model      ModelView       `json:"model"`
	Run        *RunBrief       `json:"run"`
	Unread     int             `json:"unread"`
	Pending    int             `json:"pending"`
	Resting    bool            `json:"resting"`
	RestUntil  *time.Time      `json:"rest_until"`
	Next       *Next           `json:"next"`
	Watching   string          `json:"watching"` // the name of a folder it waits for files in
	Limit      string          `json:"limit"`    // a sentence, when the subscription it works with is nearly or quite used up
}

type Mailbox struct {
	Unread  int `json:"unread"`
	Waiting int `json:"waiting"`
}

type State struct {
	ServerTime   time.Time       `json:"server_time"`
	Version      string          `json:"version"`
	Language     string          `json:"language"` // in use, see settings.go
	MaxResidents int             `json:"max_residents"`
	Mailbox      Mailbox         `json:"mailbox"`
	Residents    []*ResidentView `json:"residents"`
}

// steps is taken before a transaction starts; h.mu is never locked inside one.
func (h *Host) steps() map[string]string {
	h.mu.Lock()
	defer h.mu.Unlock()
	m := map[string]string{}
	for _, a := range h.running {
		m[a.runID] = lang.T(a.step)
	}
	return m
}

func (h *Host) view(tx *store.Tx, r *store.Resident, steps map[string]string) (*ResidentView, error) {
	now := h.clk.Now()
	v := &ResidentView{ID: r.ID, Name: r.Name, Role: r.Origin.Role, Purpose: h.purpose(r.ID), Appearance: r.Appearance,
		Model: ModelView{Executor: r.Agent, ExecutorTitle: r.Agent, Model: r.Model, Effort: r.Effort, ConnectionID: r.ConnectionID}}
	if e := h.executor(r.Agent); e != nil {
		v.Model.ExecutorTitle = e.Title()
	}
	if r.ConnectionID != "" {
		c, err := tx.Connection(r.ConnectionID)
		if err != nil {
			return nil, err
		}
		v.Model.ConnectionName = c.Name
	}
	if r.RestsAt(now) {
		v.Resting, v.RestUntil = true, r.RestUntil
	}
	left, err := h.allowance(tx, r)
	if err != nil {
		return nil, err
	}
	v.Limit = left.sentence(now)
	c, err := tx.Count(r.ID)
	if err != nil {
		return nil, err
	}
	v.Unread, v.Pending = c.Unread, c.Pending
	for id, step := range steps {
		run, err := tx.Run(id)
		if err == nil && run.ResidentID == r.ID && run.Status == store.RunRunning {
			v.Run = &RunBrief{run.ID, run.Kind, run.Name, step, run.StartedAt}
		} else if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
	}
	as, err := tx.Automations(r.ID)
	if err != nil {
		return nil, err
	}
	for _, a := range as {
		if a.Enabled && a.OnFolder != "" && v.Watching == "" {
			v.Watching = filepath.Base(h.folderOf(a))
		}
		t, err := h.next(tx, r, a, now)
		if err != nil {
			return nil, err
		}
		if t != nil && (v.Next == nil || t.Before(v.Next.At)) {
			v.Next = &Next{a.ID, a.Name, *t}
		}
	}
	return v, nil
}

func (h *Host) State() (*State, error) {
	steps := h.steps()
	s := &State{ServerTime: h.clk.Now(), Version: Version, Language: lang.Now(), MaxResidents: MaxResidents, Residents: []*ResidentView{}}
	return s, h.st.Do(func(tx *store.Tx) error {
		rs, err := tx.Residents()
		if err != nil {
			return err
		}
		for _, r := range rs {
			v, err := h.view(tx, r, steps)
			if err != nil {
				return err
			}
			s.Residents = append(s.Residents, v)
		}
		c, err := tx.Count("")
		s.Mailbox = Mailbox{c.Unread, c.Waiting}
		return err
	})
}

func (h *Host) Resident(id string) (v *ResidentView, err error) {
	steps := h.steps()
	err = h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		v, err = h.view(tx, r, steps)
		return err
	})
	return
}

// purpose is the first sentence of the soul. It is read each time: the owner
// may have the file open in an editor.
func (h *Host) purpose(id string) string {
	root, err := os.OpenRoot(h.dir(id))
	if err != nil {
		return ""
	}
	defer root.Close()
	b, err := root.ReadFile("SOUL.md")
	if err != nil {
		return ""
	}
	return pack.Purpose(strings.ToValidUTF8(string(b), ""))
}

// ---- the resident page ----

type ServiceView struct {
	Name    string `json:"name"`
	Title   string `json:"title"`
	BaseURL string `json:"base_url"`
	HasKey  bool   `json:"has_key"`
}

type ToolKey struct {
	Name string `json:"name"`
	Set  bool   `json:"set"`
}

type ToolView struct {
	Name    string    `json:"name"`
	URL     string    `json:"url"`
	Command string    `json:"command"`
	Args    []string  `json:"args"`
	Keys    []ToolKey `json:"keys"`
	Enabled bool      `json:"enabled"`
}

type LastOperation struct {
	ID      string    `json:"id"`
	State   string    `json:"state"`
	Summary string    `json:"summary"`
	At      time.Time `json:"at"`
}

type ActionView struct {
	Name       string         `json:"name"`
	Title      string         `json:"title"`
	Kind       string         `json:"kind"`
	Service    string         `json:"service"`
	Commands   []string       `json:"commands"`
	Definition string         `json:"definition"`
	Last       *LastOperation `json:"last"`
}

type MemoryView struct {
	Facts  int          `json:"facts"`
	Latest string       `json:"latest"`
	Files  []MemoryFile `json:"files"`
}

type Settings struct {
	Home        string            `json:"home"`
	Source      string            `json:"source"`
	MovedInAt   time.Time         `json:"moved_in_at"`
	DeliveryDir string            `json:"delivery_dir"`
	Skills      []pack.Skill      `json:"skills"`
	Memory      MemoryView        `json:"memory"`
	Automations []*AutomationView `json:"automations"`
	Tools       []ToolView        `json:"tools"`
	Actions     []ActionView      `json:"actions"`
	Services    []ServiceView     `json:"services"`

	Permission    PermissionView `json:"permission"`
	Budget        *BudgetView    `json:"budget"`
	Allowance     *AllowanceView `json:"allowance"` // nil if nothing is known
	Notifications store.Notify   `json:"notifications"`

	Problems map[string]string `json:"problems"` // files that cannot be read, by path; what was read before still counts
}

type PermissionView struct {
	Mode   string          `json:"mode"`
	Title  string          `json:"title"`
	Detail string          `json:"detail"`
	Modes  []executor.Mode `json:"modes"`
}

func permission(r *store.Resident) PermissionView {
	m, _ := executor.ModeOf(r.Permission)
	return PermissionView{Mode: m.Name, Title: m.Title, Detail: m.Detail, Modes: executor.Modes()}
}

type Card struct {
	Resident   *ResidentView     `json:"resident"`
	Settings   Settings          `json:"settings"`
	Runs       []*store.Run      `json:"runs"`
	Deliveries []*store.Delivery `json:"deliveries"`
	Messages   []*store.Message  `json:"messages"`
}

func toolSecret(tool, key string) string { return "tool:" + tool + ":" + key }

func (h *Host) Card(id string) (*Card, error) {
	h.reread(id)
	steps := h.steps()
	c := &Card{}
	s := &c.Settings
	err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		if c.Resident, err = h.view(tx, r, steps); err != nil {
			return err
		}
		*s = Settings{Home: h.dir(id), Source: r.Source, MovedInAt: r.MovedInAt, DeliveryDir: r.DeliveryDir,
			Automations: []*AutomationView{}, Tools: []ToolView{}, Actions: []ActionView{}, Services: []ServiceView{},
			Permission: permission(r), Notifications: r.Notify}
		if s.Budget, err = h.budget(tx, r); err != nil {
			return err
		}
		if s.Allowance, err = h.allowance(tx, r); err != nil {
			return err
		}
		as, err := tx.Automations(id)
		if err != nil {
			return err
		}
		for _, a := range as {
			v, err := h.showAutomation(tx, r, a, h.clk.Now())
			if err != nil {
				return err
			}
			s.Automations = append(s.Automations, v)
		}
		for _, t := range r.Tools {
			v := ToolView{t.Name, t.URL, t.Command, orEmpty(t.Args), []ToolKey{}, t.Enabled}
			for _, k := range t.Keys {
				v.Keys = append(v.Keys, ToolKey{k, h.secrets.Get(id, toolSecret(t.Name, k)) != ""})
			}
			s.Tools = append(s.Tools, v)
		}
		last, err := tx.LastOperations(id)
		if err != nil {
			return err
		}
		for i := range r.Actions {
			a := &r.Actions[i]
			v := ActionView{Name: a.Name, Title: a.Title, Kind: "http", Service: a.Service, Commands: a.Commands(), Definition: string(pack.JSON(a))}
			if len(v.Commands) > 0 {
				v.Kind = "cmd"
			}
			if o := last[a.Name]; o != nil {
				w, err := operation.Show(o)
				if err != nil {
					return err
				}
				v.Last = &LastOperation{o.ID, w.State, w.Summary, o.CreatedAt}
			}
			s.Actions = append(s.Actions, v)
		}
		for _, x := range r.Origin.Services {
			u, err := tx.ServiceURL(id, x.Name)
			if err != nil {
				return err
			}
			s.Services = append(s.Services, ServiceView{x.Name, x.Title, u, h.secrets.Get(id, "service:"+x.Name) != ""})
		}
		if c.Runs, err = tx.Runs(id, 30); err != nil {
			return err
		}
		for _, run := range c.Runs {
			run.Step = steps[run.ID]
		}
		if c.Deliveries, err = tx.Deliveries(id, 50); err != nil {
			return err
		}
		if c.Messages, err = tx.Messages(store.MessageFilter{ResidentID: id, Limit: 50, User: true}); err != nil {
			return err
		}
		return h.fill(tx, c.Messages...)
	})
	if err != nil {
		return nil, err
	}
	err = h.withHome(id, func(root *os.Root, files map[string][]byte) error {
		s.Skills = pack.Skills(files)
		s.Problems = map[string]string{}
		for n, p := range h.problems[id] {
			s.Problems[n] = p
		}
		s.Memory.Files = memoryFiles(root)
		mem, _ := root.ReadFile("MEMORY.md")
		s.Memory.Facts, s.Memory.Latest = importer.Facts(string(mem))
		return nil
	})
	return c, err
}

// withHome reads a home while nothing changes its defs.
func (h *Host) withHome(id string, fn func(root *os.Root, files map[string][]byte) error) error {
	h.homeMu.Lock()
	defer h.homeMu.Unlock()
	root, err := h.openHomeOf(id)
	if err != nil {
		return err
	}
	defer root.Close()
	files, err := tree(root, isDef)
	if err != nil {
		return err
	}
	return fn(root, files)
}

// ---- changes ----

type Patch struct {
	Name        *string                 `json:"name"`
	DeliveryDir *string                 `json:"delivery_dir"`
	Model       *ModelInput             `json:"model"`
	Services    map[string]ServiceInput `json:"services"`
	Role        *string                 `json:"role"`
	Permission  *string                 `json:"permission"`
	Budget      *float64                `json:"budget"` // dollars a month, 0 for no cap
	Notify      *NotifyPatch            `json:"notifications"`
}

type NotifyPatch struct {
	NeedsPermission *bool `json:"needs_permission"`
	TaskComplete    *bool `json:"task_complete"`
	CouldNotFinish  *bool `json:"could_not_finish"`
}

// NeedsPerson says whether this change loosens what holds the resident back.
func (p Patch) NeedsPerson() bool { return p.Permission != nil || p.Budget != nil }

// apply is the part that needs nothing but the resident itself.
func (p Patch) apply(r *store.Resident) (err error) {
	if p.Role != nil {
		s := strings.Join(strings.Fields(*p.Role), " ")
		if utf8.RuneCountInString(s) > 40 {
			return bad("岗位最多 40 个字。")
		}
		r.Origin.Role = s
	}
	if p.Permission != nil {
		if r.Permission, err = permitted(*p.Permission); err != nil {
			return err
		}
	}
	if p.Budget != nil {
		if r.Budget, err = micros(*p.Budget); err != nil {
			return err
		}
	}
	if n := p.Notify; n != nil {
		for _, f := range []struct{ to, from *bool }{{&r.Notify.NeedsPermission, n.NeedsPermission}, {&r.Notify.TaskComplete, n.TaskComplete}, {&r.Notify.CouldNotFinish, n.CouldNotFinish}} {
			if f.from != nil {
				*f.to = *f.from
			}
		}
	}
	return nil
}

func (h *Host) PatchResident(id string, in Patch) (*ResidentView, error) {
	dir := ""
	var err error
	if in.DeliveryDir != nil && strings.TrimSpace(*in.DeliveryDir) != "" {
		if dir, err = CheckFolder(*in.DeliveryDir); err != nil {
			return nil, bad("%s", err)
		}
	}
	name, old := "", ""
	if in.Name != nil {
		if name, err = checkName(*in.Name); err != nil {
			return nil, err
		}
	}
	made := ""
	err = h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		if old = r.Name; name != "" {
			r.Name = name
		}
		if in.DeliveryDir != nil {
			r.DeliveryDir = dir
		}
		if err := in.apply(r); err != nil {
			return err
		}
		if in.Model != nil {
			err := h.setModel(tx, r, *in.Model)
			if in.Model.Connection != nil {
				made = r.ConnectionID
			}
			if err != nil {
				return err
			}
		}
		for n, v := range in.Services {
			if err := h.setService(tx, r, n, v); err != nil {
				return err
			}
		}
		return tx.SaveResident(r)
	})
	if err != nil {
		if made != "" {
			h.secrets.Set(store.Connections, made, "")
		}
		return nil, err
	}
	if name != "" && name != old {
		if err := h.editDefs(id, func(files map[string][]byte) error {
			files["SOUL.md"] = []byte(renameSoul(string(files["SOUL.md"]), old, name))
			return nil
		}); err != nil {
			logf("rename %s: %v", id, err)
		}
	}
	h.changed("resident", id, id)
	if in.Model != nil {
		h.changed("connection", "", "")
	}
	if in.Budget != nil {
		h.settleNow(id)
	}
	h.refresh(id)
	if in.Permission != nil || in.DeliveryDir != nil {
		h.settleAsks(id)
	}
	return h.Resident(id)
}

// setService changes the address or key of an outside system. A key belongs to
// its address: a new address needs it again.
func (h *Host) setService(tx *store.Tx, r *store.Resident, name string, v ServiceInput) error {
	s := serviceOf(r.Origin.Services, name)
	if s == nil {
		return notFound("这个外部系统")
	}
	if err := checkService(*s, &v); err != nil {
		return err
	}
	old, err := tx.ServiceURL(r.ID, name)
	if err != nil {
		return err
	}
	if v.APIKey == "" && v.BaseURL == old {
		return nil
	}
	if v.APIKey == "" && (s.NeedsKey || h.secrets.Get(r.ID, "service:"+name) != "") {
		return bad("%s 的地址已更改，请重新填写密钥。", s.Title)
	}
	if err := tx.SaveService(r.ID, name, v.BaseURL); err != nil {
		return err
	}
	return h.secrets.Set(r.ID, "service:"+name, v.APIKey)
}

// looks is what everybody looks like, except for one of them.
func looks(rs []*store.Resident, but string) []pack.Appearance {
	out := []pack.Appearance{}
	for _, r := range rs {
		if r.ID != but && r.Appearance.Species != "" {
			out = append(out, r.Appearance)
		}
	}
	return out
}

// NewLook gives the resident another appearance.
func (h *Host) NewLook(id string) (*ResidentView, error) {
	if err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		all, err := tx.Residents()
		if err != nil {
			return err
		}
		others := looks(all, id)
		// Another animal, as long as the household leaves a choice.
		for old, tries := r.Appearance, 0; r.Appearance == old || (r.Appearance.Species == old.Species && tries < 8); tries++ {
			r.Look++
			r.Appearance = pack.Look(r.ID, r.Look, others)
		}
		return tx.SaveResident(r)
	}); err != nil {
		return nil, err
	}
	h.changed("resident", id, id)
	h.refresh(id)
	return h.Resident(id)
}

// ---- files ----

type File struct {
	Path    string `json:"path"`
	Text    string `json:"text"`
	Version string `json:"version"`
}

func version(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// openable says whether p is a file the owner reads and changes here.
func openable(p string) bool {
	if !filepath.IsLocal(filepath.FromSlash(p)) || path.Clean(p) != p || strings.Contains(p, `\`) {
		return false
	}
	parts := strings.Split(p, "/")
	switch {
	case p == "SOUL.md" || p == "MEMORY.md" || (parts[0] == "memory" && len(parts) > 1 && path.Ext(p) == ".md"):
		return true
	case p == automationsFile || p == toolsFile || (len(parts) == 2 && parts[0] == "actions" && path.Ext(p) == ".json"):
		return true
	}
	return len(parts) == 3 && parts[0] == "skills" && parts[2] == "SKILL.md"
}

// FileNeedsPerson says whether changing p could make something else happen than
// the owner agreed to: where an operation goes, which program a tool is.
func FileNeedsPerson(p string) bool { return p == toolsFile || strings.HasPrefix(p, actionsDir) }

// checkText refuses what would leave a file nobody can read. Outside the app
// that is possible, and shown; here it does not have to happen.
func (h *Host) checkText(id, p, text string) error {
	b, err := []byte(text), error(nil)
	switch parts := strings.Split(p, "/"); {
	case p == "SOUL.md":
		if strings.TrimSpace(text) == "" {
			return bad("角色设定不能为空。")
		}
	case p == automationsFile:
		_, err = parseAutomations(b)
	case p == toolsFile:
		_, err = pack.ParseTools(b)
	case parts[0] == "actions":
		r, _, e := h.stored(id)
		if e != nil {
			return e
		}
		_, err = pack.ParseAction(strings.TrimSuffix(parts[1], ".json"), b, r.Origin.Services)
	case parts[0] == "skills":
		err = pack.CheckSkill(parts[1], b)
	}
	if err != nil {
		return bad("未保存：%s。", err)
	}
	return nil
}

func (h *Host) ReadFile(id, p string) (*File, error) {
	if !openable(p) {
		return nil, notFound("这个文件")
	}
	f := &File{Path: p}
	return f, h.withHome(id, func(root *os.Root, files map[string][]byte) error {
		b, err := current(root, files, p)
		f.Text, f.Version = strings.ToValidUTF8(string(b), "\uFFFD"), version(b)
		return err
	})
}

func current(root *os.Root, files map[string][]byte, p string) ([]byte, error) {
	if top, rest, _ := strings.Cut(p, "/"); isDef(top) {
		b, ok := files[p]
		if !ok {
			b, ok = files[pack.OffDir+"/"+rest]
		}
		if !ok && p != "SOUL.md" {
			return nil, notFound("这个文件")
		}
		return b, nil
	}
	b, err := root.ReadFile(filepath.FromSlash(p))
	if errors.Is(err, os.ErrNotExist) && p == "MEMORY.md" {
		return nil, nil
	}
	if err != nil {
		return nil, notFound("这个文件")
	}
	return b, nil
}

func (h *Host) WriteFile(id string, in File) (*File, error) {
	if !openable(in.Path) {
		return nil, bad("无法在此编辑这个文件。")
	}
	if len(in.Text) > pack.MaxFile {
		return nil, bad("内容过长，最多 512 KB。")
	}
	in.Text = strings.ReplaceAll(in.Text, "\r\n", "\n")
	stale := func(b []byte) error {
		if in.Version != "" && in.Version != version(b) {
			return conflict("这个文件刚刚被修改，请重新打开。")
		}
		return nil
	}
	var err error
	if err := h.checkText(id, in.Path, in.Text); err != nil {
		return nil, err
	}
	if top, rest, _ := strings.Cut(in.Path, "/"); isDef(top) {
		err = h.editDefs(id, func(files map[string][]byte) error {
			b, err := current(nil, files, in.Path)
			if err != nil {
				return err
			}
			if err := stale(b); err != nil {
				return err
			}
			at := in.Path
			if off := pack.OffDir + "/" + rest; top == "skills" && files[at] == nil { // switched off
				at = off
			}
			files[at] = []byte(in.Text)
			return nil
		})
	} else {
		err = h.withHome(id, func(root *os.Root, _ map[string][]byte) error {
			b, err := root.ReadFile(filepath.FromSlash(in.Path))
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return notFound("这个文件")
			}
			if err := stale(b); err != nil {
				return err
			}
			if strings.TrimSpace(in.Text) == "" && in.Path != "MEMORY.md" {
				err := root.Remove(filepath.FromSlash(in.Path))
				if errors.Is(err, os.ErrNotExist) {
					err = nil
				}
				return err
			}
			return put(root, in.Path, []byte(in.Text))
		})
		if err == nil {
			h.refresh(id)
		}
	}
	if err != nil {
		return nil, err
	}
	h.changed("resident", id, id)
	return &File{in.Path, in.Text, version([]byte(in.Text))}, nil
}

// ---- skills ----

// AddSkills takes a zip, or a folder or zip on this machine.
func (h *Host) AddSkills(id string, data []byte, from string) (added, skipped []string, err error) {
	var files map[string][]byte
	self := "skill"
	if data == nil {
		p := filepath.Clean(strings.TrimSpace(from))
		st, err := os.Stat(p)
		if !filepath.IsAbs(p) || err != nil {
			return nil, nil, bad("无法读取 %s。", p)
		}
		self = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		if st.IsDir() {
			self = filepath.Base(p)
			if files, skipped, err = pack.ReadDir(p, nil); err != nil {
				return nil, nil, bad("%s。", err)
			}
		} else if st.Size() > pack.MaxZip {
			return nil, nil, &Error{"too_large", lang.T("这个文件超过 20 MB。")}
		} else if data, err = os.ReadFile(p); err != nil {
			return nil, nil, bad("无法读取 %s。", p)
		}
	}
	if files == nil {
		top := ""
		if files, top, err = pack.ReadZip(data); err != nil {
			return nil, nil, bad("%s。", err)
		}
		if top != "" {
			self = top
		}
		skipped = pack.Sift(files)
	}
	found, added, odd := pack.FindSkills(files, self)
	if len(added) == 0 {
		return nil, nil, bad("缺少 SKILL.md。")
	}
	skipped = append(orEmpty(skipped), odd...)
	err = h.editDefs(id, func(files map[string][]byte) error {
		for _, n := range added {
			dropSkill(files, n)
		}
		for n, b := range found {
			files[n] = b
		}
		return nil
	})
	if err == nil {
		h.changed("resident", id, id)
	}
	return added, skipped, err
}

func dropSkill(files map[string][]byte, name string) (found bool) {
	for n := range files {
		if strings.HasPrefix(n, "skills/"+name+"/") || strings.HasPrefix(n, pack.OffDir+"/"+name+"/") {
			delete(files, n)
			found = true
		}
	}
	return
}

func (h *Host) SwitchSkill(id, name string, on bool) error {
	from, to := "skills/"+name+"/", pack.OffDir+"/"+name+"/"
	if on {
		from, to = to, from
	}
	return h.onSkill(id, func(files map[string][]byte) bool {
		found := false
		for _, n := range keys(files) {
			if rest, ok := strings.CutPrefix(n, from); ok {
				files[to+rest] = files[n]
				delete(files, n)
				found = true
			}
			found = found || strings.HasPrefix(n, to)
		}
		return found
	})
}

func (h *Host) DeleteSkill(id, name string) error {
	return h.onSkill(id, func(files map[string][]byte) bool { return dropSkill(files, name) })
}

func (h *Host) onSkill(id string, fn func(map[string][]byte) bool) error {
	err := h.editDefs(id, func(files map[string][]byte) error {
		if !fn(files) {
			return notFound("这个技能")
		}
		return nil
	})
	if err == nil {
		h.changed("resident", id, id)
	}
	return err
}

func keys(m map[string][]byte) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// ---- tools ----

type ToolInput struct {
	URL     string            `json:"url"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Keys    []string          `json:"keys"`
	Values  map[string]string `json:"values"`
	Enabled bool              `json:"enabled"`
}

func (h *Host) PutTool(id, name string, in ToolInput) error {
	t := pack.Tool{Name: name, URL: strings.TrimSpace(in.URL), Command: strings.TrimSpace(in.Command), Args: in.Args, Keys: in.Keys, Enabled: in.Enabled}
	if err := t.Check(); err != nil {
		return bad("%s。", err)
	}
	for k := range in.Values {
		if !slices.Contains(t.Keys, k) {
			return bad("未知的密钥：%s。", k)
		}
	}
	return h.onTools(id, func(r *store.Resident) error {
		i := slices.IndexFunc(r.Tools, func(o pack.Tool) bool { return o.Name == name })
		// A key was entered for one address or program and must not reach another.
		same := i >= 0 && sameTool(r.Tools[i], t)
		values := map[string]string{}
		for _, k := range t.Keys {
			if v := strings.TrimSpace(in.Values[k]); v != "" {
				values[k] = v
			} else if same {
				values[k] = h.secrets.Get(id, toolSecret(name, k))
			}
			if t.Enabled && values[k] == "" {
				return bad("%s 缺少 %s。", name, k)
			}
		}
		if i >= 0 {
			for _, k := range r.Tools[i].Keys {
				if err := h.secrets.Set(id, toolSecret(name, k), values[k]); err != nil {
					return err
				}
			}
			r.Tools[i] = t
		} else {
			r.Tools = append(r.Tools, t)
		}
		for k, v := range values {
			if err := h.secrets.Set(id, toolSecret(name, k), v); err != nil {
				return err
			}
		}
		return nil
	})
}

func (h *Host) DeleteTool(id, name string) error {
	return h.onTools(id, func(r *store.Resident) error {
		i := slices.IndexFunc(r.Tools, func(o pack.Tool) bool { return o.Name == name })
		if i < 0 {
			return notFound("这个工具")
		}
		for _, k := range r.Tools[i].Keys {
			if err := h.secrets.Set(id, toolSecret(name, k), ""); err != nil {
				return err
			}
		}
		r.Tools = slices.Delete(r.Tools, i, i+1)
		return nil
	})
}

func (h *Host) onTools(id string, fn func(*store.Resident) error) error {
	if err := h.writable(id, toolsFile); err != nil {
		return err
	}
	if err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		if err := fn(r); err != nil {
			return err
		}
		return tx.SaveResident(r)
	}); err != nil {
		return err
	}
	h.changed("resident", id, id)
	h.rewrite(id, toolsFile)
	return nil
}

// ---- connections ----

type ConnectionView struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
	HasKey  bool   `json:"has_key"`
	UsedBy  int    `json:"used_by"`

	Prices map[string]store.Price `json:"prices"` // as entered by the owner, see store.Connection
}

func (h *Host) showConnection(c *store.Connection) *ConnectionView {
	return &ConnectionView{c.ID, c.Name, c.BaseURL, h.secrets.Get(store.Connections, c.ID) != "", c.UsedBy, c.Prices}
}

func (h *Host) Connections() ([]*ConnectionView, error) {
	out := []*ConnectionView{}
	return out, h.st.Do(func(tx *store.Tx) error {
		cs, err := tx.Connections()
		for _, c := range cs {
			out = append(out, h.showConnection(c))
		}
		return err
	})
}

// SaveConnection makes a connection, or changes the one with this id.
func (h *Host) SaveConnection(id string, in ConnectionPatch) (*ConnectionView, error) {
	var c *store.Connection
	var used []string
	fresh := id == ""
	if fresh {
		id = store.NewID("c")
	}
	err := h.st.Do(func(tx *store.Tx) error {
		used = nil
		c = &store.Connection{ID: id}
		if !fresh {
			var err error
			if c, err = tx.Connection(id); err != nil {
				return or404(err, "这个模型连接")
			}
		}
		n := ConnectionInput{Name: c.Name, BaseURL: c.BaseURL, APIKey: in.APIKey, Prices: c.Prices}
		if in.Prices != nil {
			n.Prices = in.Prices
		}
		if in.Name != nil {
			n.Name = *in.Name
		}
		if in.BaseURL != nil {
			n.BaseURL = *in.BaseURL
		}
		if err := n.check(); err != nil {
			return err
		}
		if n.APIKey == "" && (fresh || n.BaseURL != c.BaseURL) {
			return bad("密钥与地址对应，请填写新地址的密钥。")
		}
		rs, err := tx.Residents()
		if err != nil {
			return err
		}
		for _, r := range rs {
			if r.ConnectionID == id {
				used = append(used, r.ID)
				if err := h.checkModel(&ModelInput{Executor: r.Agent, Model: r.Model, Effort: r.Effort}, true, n.BaseURL); err != nil {
					return conflict("%s 正在使用此连接，请先填写模型名称。", r.Name)
				}
			}
		}
		c.Name, c.BaseURL, c.Prices = n.Name, n.BaseURL, n.Prices
		if err := tx.SaveConnection(c); err != nil {
			return err
		}
		if n.APIKey == "" {
			return nil
		}
		return h.secrets.Set(store.Connections, id, n.APIKey)
	})
	if err != nil {
		return nil, err
	}
	h.changed("connection", id, "")
	for _, r := range used {
		h.refresh(r)
	}
	return h.showConnection(c), nil
}

// ConnectionPatch changes a connection. Nil means unchanged.
type ConnectionPatch struct {
	Name    *string                `json:"name"`
	BaseURL *string                `json:"base_url"`
	APIKey  string                 `json:"api_key"`
	Prices  map[string]store.Price `json:"prices"` // all of them
}

func (h *Host) DeleteConnection(id string) error {
	if err := h.st.Do(func(tx *store.Tx) error {
		c, err := tx.Connection(id)
		if err != nil {
			return or404(err, "这个模型连接")
		}
		if c.UsedBy > 0 {
			return conflict("仍有 %d 位居民使用此连接。", c.UsedBy)
		}
		return tx.DeleteConnection(id)
	}); err != nil {
		return err
	}
	h.changed("connection", id, "")
	return h.secrets.Set(store.Connections, id, "")
}

// ---- working and resting ----

const introduce = "这是试跑。你还没有日程。读一遍自己的说明和技能，用一条 note 告诉用户：你会做什么、怎么做、还缺什么。四句以内。"

// Trial runs one automation now, the first one if id is empty.
func (h *Host) Trial(residentID, automationID string) (run *store.Run, err error) {
	err = h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(residentID)
		if err != nil {
			return or404(err, "这位居民")
		}
		recent, err := tx.Runs(residentID, 30)
		if err != nil {
			return err
		}
		for _, o := range recent {
			if o.Kind == "trial" && (o.Status == store.RunQueued || o.Status == store.RunRunning) {
				run = o
				return nil
			}
		}
		if err := h.afford(tx, r); err != nil {
			return err
		}
		as, err := tx.Automations(residentID)
		if err != nil {
			return err
		}
		for _, a := range as {
			if automationID == "" || a.ID == automationID {
				run = h.automationRun(r, a, "trial")
				return tx.AddRun(run)
			}
		}
		if automationID != "" {
			return notFound("这条日程")
		}
		run = h.newRun(r, "trial", lang.T("自我介绍"), lang.T(introduce), "trial")
		return tx.AddRun(run)
	})
	if err != nil {
		return nil, err
	}
	return h.queued(run)
}

// queued starts what can start and returns the run as it is then.
func (h *Host) queued(run *store.Run) (*store.Run, error) {
	h.changed("run", run.ID, run.ResidentID)
	h.dispatch()
	steps := h.steps()
	var cur *store.Run
	err := h.st.Do(func(tx *store.Tx) (err error) { cur, err = tx.Run(run.ID); return })
	if err != nil {
		return nil, err
	}
	cur.Step = steps[run.ID]
	return cur, nil
}

// onResident changes a resident after everything already due has been settled.
func (h *Host) onResident(id string, fn func(tx *store.Tx, r *store.Resident, now time.Time) error) (*ResidentView, error) {
	if err := h.Tick(); err != nil {
		return nil, err
	}
	h.tickMu.Lock()
	err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		if err := fn(tx, r, h.clk.Now()); err != nil {
			return err
		}
		return tx.SaveResident(r)
	})
	h.tickMu.Unlock()
	if err != nil {
		return nil, err
	}
	h.changed("resident", id, id)
	h.refresh(id)
	return h.Resident(id)
}

// resetCursors makes automations count from now.
func resetCursors(tx *store.Tx, id string, now time.Time) error {
	as, err := tx.Automations(id)
	if err != nil {
		return err
	}
	for _, a := range as {
		if a.Cursor.Before(now) {
			a.Cursor = now
			if err := tx.SaveAutomation(a); err != nil {
				return err
			}
		}
	}
	return nil
}

func (h *Host) Rest(id string, until *time.Time) (*ResidentView, error) {
	return h.onResident(id, func(tx *store.Tx, r *store.Resident, now time.Time) error {
		if until != nil && !until.After(now) {
			return bad("请选择晚于当前的时间。")
		}
		r.Resting, r.RestUntil = true, until
		return nil
	})
}

func (h *Host) Resume(id string) (*ResidentView, error) {
	return h.onResident(id, func(tx *store.Tx, r *store.Resident, now time.Time) error {
		if !r.Resting {
			return nil
		}
		r.Resting, r.RestUntil = false, nil
		return resetCursors(tx, id, now)
	})
}

// ---- leaving ----

// keepDeliveries copies everything delivered to a folder outside the home.
// Copied, not moved: if moving out fails later the resident is still whole.
func (h *Host) keepDeliveries(r *store.Resident) (string, error) {
	var ds []*store.Delivery
	if err := h.st.Do(func(tx *store.Tx) (err error) { ds, err = tx.Deliveries(r.ID, -1); return }); err != nil || len(ds) == 0 {
		return "", err
	}
	kept := filepath.Join(h.home, "kept", fmt.Sprintf("%s-%s-%s", SafeName(r.Name), h.clk.Now().Format("20060102"), r.ID[len(r.ID)-6:]))
	for _, d := range ds {
		f, err := h.OpenDelivery(d)
		if err != nil {
			logf("moveout: %s: %v", d.ID, err)
			continue
		}
		dst := filepath.Join(kept, d.ID, d.FileName)
		if err = os.MkdirAll(filepath.Dir(dst), 0o700); err == nil {
			_, err = copyTo(os.OpenFile, dst, io.LimitReader(f, maxDelivery))
		}
		f.Close()
		if err != nil {
			os.RemoveAll(kept)
			return "", err
		}
	}
	if !isDir(kept) {
		return "", nil
	}
	return kept, nil
}

// MoveOut stops the resident's work and removes everything about it. Copies in
// the user's own folder stay where they are.
func (h *Host) MoveOut(id string, keep bool) (string, error) {
	var r *store.Resident
	busy := func(tx *store.Tx) error {
		var err error
		if r, err = tx.Resident(id); err != nil {
			return or404(err, "这位居民")
		}
		ops, err := tx.OperationsIn(id, "confirmed", "submitting", "verifying", "succeeded")
		if err != nil {
			return err
		}
		for _, o := range ops {
			open := o.State != "succeeded"
			for _, f := range o.Followups {
				open = open || (o.State == "succeeded" && (f.State == "pending" || f.State == "running"))
			}
			if open {
				return conflict("“%s”正在执行，请在完成后再搬离。", o.Title)
			}
		}
		return nil
	}
	if err := h.st.Do(busy); err != nil {
		return "", err
	}
	h.mu.Lock()
	if h.leaving[id] {
		h.mu.Unlock()
		return "", conflict("正在搬离。")
	}
	h.leaving[id] = true // dispatch starts nothing new for it
	a := h.running[id]
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.leaving, id); h.mu.Unlock() }()
	if a != nil {
		a.cancel()
		<-a.done
	}
	kept := ""
	if keep {
		var err error
		if kept, err = h.keepDeliveries(r); err != nil {
			return "", err
		}
	}
	if err := h.st.Do(func(tx *store.Tx) error {
		if err := busy(tx); err != nil {
			return err
		}
		return tx.DeleteResident(id)
	}); err != nil {
		if kept != "" {
			os.RemoveAll(kept)
		}
		return "", err
	}
	if err := h.secrets.Forget(id); err != nil {
		return "", err
	}
	h.homeMu.Lock()
	if err := os.RemoveAll(h.dir(id)); err != nil {
		logf("moveout: %v", err) // e.g. a file still open on Windows; nothing refers to it any more
	}
	h.dirs.Delete(id)
	delete(h.problems, id)
	delete(h.stamps, id)
	h.homeMu.Unlock()
	h.changed("resident", id, id)
	return kept, nil
}

// portableHome is what may leave: no records, no deliveries, no journal, no
// addresses the owner typed in and no secrets.
func (h *Host) portableHome(id string) (*pack.Home, error) {
	out := &pack.Home{Files: map[string][]byte{}}
	if err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return or404(err, "这位居民")
		}
		as, err := tx.Automations(id)
		if err != nil {
			return err
		}
		out.Manifest, out.Automations, out.Actions, out.Tools = manifest(r), portable(as), r.Actions, r.Tools
		if r.ConnectionID != "" && r.Origin.Connection == nil {
			c, err := tx.Connection(r.ConnectionID)
			if err != nil {
				return err
			}
			if c.BaseURL != "" { // the name of a model only this endpoint has
				out.Manifest.Model = ""
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for i := range out.Automations {
		a := &out.Automations[i]
		a.Enabled = false
		if p := expand(a.On.Folder); filepath.IsAbs(p) { // only its name means something elsewhere
			a.On.Folder = filepath.Base(p)
		}
	}
	return out, h.withHome(id, func(root *os.Root, files map[string][]byte) error {
		for n, b := range files {
			top, _, _ := strings.Cut(n, "/")
			if top != pack.OffDir && top != automationsFile && top != toolsFile && top != "actions" { // those are fields of their own
				out.Files[n] = b
			}
		}
		for _, m := range memoryFiles(root) {
			b, err := root.ReadFile(filepath.FromSlash(m.Path))
			if err != nil {
				return err
			}
			out.Files[m.Path] = b
		}
		return nil
	})
}

// holds says whether b contains the stored key k. A short one counts only as a
// word of its own with letters and digits in it: anything less is in ordinary
// text as well, and an export that is refused for the word "test" helps nobody.
func holds(b []byte, k string) bool {
	if len(k) >= 8 {
		return bytes.Contains(b, []byte(k))
	}
	digits := strings.ContainsAny(k, "0123456789")
	letters := strings.ContainsFunc(k, unicode.IsLetter)
	return len(k) >= 5 && digits && letters && regexp.MustCompile(`(^|[^A-Za-z0-9])`+regexp.QuoteMeta(k)+`($|[^A-Za-z0-9])`).Match(b)
}

// ExportFiles is the content of an export: a .resident, or a <name>-export
// folder that Orca and others can read.
func (h *Host) ExportFiles(id string, folder, memory bool) (name string, files map[string][]byte, err error) {
	home, err := h.portableHome(id)
	if err != nil {
		return "", nil, err
	}
	if name = SafeName(home.Manifest.Name); folder {
		files = home.Folder(memory)
	} else {
		files = home.Package(memory)
	}
	for _, k := range h.secrets.All() {
		for f, b := range files {
			if holds(b, k) {
				return "", nil, conflict("%s 中包含密钥，无法导出。请先删除密钥。", f)
			}
		}
	}
	return name, files, nil
}

// Export is ExportFiles as one file to download.
func (h *Host) Export(id string, folder, memory bool) (name string, data []byte, err error) {
	name, files, err := h.ExportFiles(id, folder, memory)
	if err != nil {
		return "", nil, err
	}
	if !folder {
		data, err = pack.ZipFiles(files)
		return name + ".resident", data, err
	}
	in := map[string][]byte{}
	for n, b := range files {
		in[name+"-export/"+n] = b
	}
	data, err = pack.ZipFiles(in)
	return name + "-export.zip", data, err
}

// ExportFolder writes <name>-export into dir.
func (h *Host) ExportFolder(id, dir string, memory bool) (string, error) {
	dir, err := CheckFolder(dir)
	if err != nil {
		return "", bad("%s", err)
	}
	name, files, err := h.ExportFiles(id, true, memory)
	if err != nil {
		return "", err
	}
	p := filepath.Join(dir, name+"-export")
	if err := pack.WriteFolder(p, files); errors.Is(err, os.ErrExist) {
		return "", conflict("目标位置已有 %s-export。请更换文件夹，或先将其移走。", name)
	} else if err != nil {
		return "", bad("无法写入 %s。", p)
	}
	return p, nil
}
