package host

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
	"github.com/Greebbie/livingroom/internal/userpath"
	"github.com/Greebbie/livingroom/packs"
)

// ---- what can be chosen ----

type SourceView struct {
	Kind      string `json:"kind"`
	Available bool   `json:"available"`
	Path      string `json:"path"`
}

// SampleView is a resident that comes with LivingRoom.
type SampleView struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Role       string           `json:"role"`
	Purpose    string           `json:"purpose"`
	Appearance *pack.Appearance `json:"appearance"`
}

type Options struct {
	Executors   []ExecutorView    `json:"executors"`
	Looked      []string          `json:"looked"` // the folders programs were looked for in
	Install     InstallView       `json:"install"`
	Connections []*ConnectionView `json:"connections"`
	Sources     []SourceView      `json:"sources"`
	Documents   string            `json:"documents"`
	Samples     []SampleView      `json:"samples"`

	Modes  []executor.Mode        `json:"modes"`  // the permission setting, the same for every executor
	Prices map[string]store.Price `json:"prices"` // what estimates go by, unless a connection says otherwise
}

// Options is what can be chosen. fresh asks the CLIs again.
func (h *Host) Options(fresh bool) (*Options, error) {
	all := h.executors(fresh)
	h.signedOut(all)
	o := &Options{Executors: all, Looked: userpath.Dirs(), Install: h.Install(), Modes: executor.Modes(), Prices: prices}
	for _, n := range packs.Names {
		d, err := importer.Sample(n)
		if err != nil {
			return nil, err
		}
		m := d.Home.Manifest
		o.Samples = append(o.Samples, SampleView{n, m.Name, m.Role, pack.Purpose(string(d.Home.Files["SOUL.md"])), m.Appearance})
	}
	claw := ""
	if home, err := os.UserHomeDir(); err == nil {
		if p := filepath.Join(home, ".openclaw", "workspace"); isDir(p) {
			claw = p
		}
	}
	o.Sources = []SourceView{{"sample", true, ""}, {"new", true, ""}, {"resident", true, ""}, {"orca", h.cfg.Orca().Available(), ""}, {"openclaw", true, claw}, {"folder", true, ""}}
	if d := documents(); d != "" {
		o.Documents = filepath.Join(d, "LivingRoom")
	}
	var err error
	o.Connections, err = h.Connections()
	return o, err
}

func (h *Host) OrcaBots(ctx context.Context) ([]importer.OrcaBot, error) {
	bots, err := h.cfg.Orca().Bots(ctx)
	if err != nil {
		return nil, bad("%s。", err)
	}
	return bots, nil
}

// ---- preview ----

type preview struct {
	draft   *importer.Draft
	id      string // the resident's id to be; its looks depend on it
	expires time.Time
}

type ModelBrief struct {
	Executor string `json:"executor"`
	Model    string `json:"model"`
	Effort   string `json:"effort"`
}

type Preview struct {
	Token              string             `json:"token"`
	ExpiresAt          time.Time          `json:"expires_at"`
	Source             string             `json:"source"`
	Name               string             `json:"name"`
	Purpose            string             `json:"purpose"`
	Appearance         pack.Appearance    `json:"appearance"`
	Model              ModelBrief         `json:"model"`
	Connection         *pack.Endpoint     `json:"connection"`
	Rows               []importer.Row     `json:"rows"`
	Abilities          []importer.Ability `json:"abilities"`
	Unverified         bool               `json:"unverified"` // made by somebody else, and nothing proves by whom
	Permission         string             `json:"suggested_permission"`
	PermissionWhy      string             `json:"suggested_permission_reason"`
	Blanks             []pack.Blank       `json:"blanks"`
	Services           []pack.Service     `json:"services"`
	DefaultDeliveryDir string             `json:"default_delivery_dir"`
}

// SourceInput says where a resident comes from.
type SourceInput struct {
	Source  string `json:"source"`
	Name    string `json:"name"`
	Purpose string `json:"purpose"`
	ID      string `json:"id"`
	Path    string `json:"path"`
}

func (h *Host) PreviewSource(ctx context.Context, in SourceInput) (*Preview, error) {
	var d *importer.Draft
	var err error
	switch in.Source {
	case "sample":
		d, err = importer.Sample(in.ID)
	case "new":
		d, err = importer.New(in.Name, in.Purpose)
	case "orca":
		d, err = h.cfg.Orca().Read(ctx, in.ID)
	case "openclaw", "folder", "resident":
		d, err = importer.FromPath(in.Source, in.Path)
	default:
		return nil, bad("未知的来源：%q。", in.Source)
	}
	return h.preview(d, err)
}

func (h *Host) PreviewZip(data []byte) (*Preview, error) { return h.preview(importer.FromZip(data)) }

// appearance is the one the resident brings, unless somebody here has it.
func appearance(d *importer.Draft, id string, house []pack.Appearance) pack.Appearance {
	if a := d.Home.Manifest.Appearance; a != nil && pack.Fits(*a, house) {
		return *a
	}
	return pack.Look(id, 0, house)
}

func (h *Host) preview(d *importer.Draft, err error) (*Preview, error) {
	if err != nil {
		return nil, bad("%s。", lang.Bare(err.Error()))
	}
	m := d.Home.Manifest
	id := store.NewID("r")
	var house []pack.Appearance
	if err := h.st.Do(func(tx *store.Tx) error {
		all, err := tx.Residents()
		house = looks(all, id)
		return err
	}); err != nil {
		return nil, err
	}
	v := &Preview{Token: store.NewID("p"), ExpiresAt: h.clk.Now().Add(30 * time.Minute), Source: d.Source, Name: m.Name,
		Purpose: pack.Purpose(string(d.Home.Files["SOUL.md"])), Appearance: appearance(d, id, house), Model: h.modelFor(m),
		Connection: m.Connection, Rows: orEmpty(d.Rows), Abilities: d.Abilities(), Permission: m.Permission, PermissionWhy: m.PermissionWhy,
		Unverified: d.Source != "new" && d.Source != "orca" && !d.Ours, Blanks: orEmpty(m.Blanks), Services: orEmpty(m.Services)}
	if d := documents(); d != "" {
		v.DefaultDeliveryDir = filepath.Join(d, "LivingRoom", SafeName(m.Name))
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for t, old := range h.previews {
		if h.clk.Now().After(old.expires) {
			delete(h.previews, t)
		}
	}
	if len(h.previews) >= 8 { // uploads are held in memory; keep that bounded
		clear(h.previews)
	}
	h.previews[v.Token] = &preview{d, id, v.ExpiresAt}
	return v, nil
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// ---- moving in ----

type ConnectionInput struct {
	Name    string                 `json:"name"`
	BaseURL string                 `json:"base_url"`
	APIKey  string                 `json:"api_key"`
	Prices  map[string]store.Price `json:"prices"`
}

// ModelInput is the whole model setting. Connection makes a new connection;
// otherwise ConnectionID names one, "" being this machine's own login.
type ModelInput struct {
	Executor     string           `json:"executor"`
	Model        string           `json:"model"`
	Effort       string           `json:"effort"`
	ConnectionID string           `json:"connection_id"`
	Connection   *ConnectionInput `json:"connection"`
}

type ServiceInput struct {
	BaseURL string `json:"base_url"`
	APIKey  string `json:"api_key"`
}

type MoveIn struct {
	Token       string                  `json:"token"`
	Name        *string                 `json:"name"`
	Model       *ModelInput             `json:"model"`
	Blanks      map[string]string       `json:"blanks"`
	Services    map[string]ServiceInput `json:"services"`
	DeliveryDir string                  `json:"delivery_dir"`
	Permission  string                  `json:"permission"` // "" is the default
}

// NeedsPerson: a mode looser than the default is the owner's to choose, also for
// a resident that is only just moving in.
func (in MoveIn) NeedsPerson() bool { return executor.Looser(in.Permission) }

func checkName(s string) (string, error) {
	s = strings.Join(strings.Fields(s), " ")
	if n := utf8.RuneCountInString(s); n == 0 || n > 40 {
		return "", bad("名称须为 1 到 40 个字。")
	}
	return s, nil
}

func (c *ConnectionInput) check() error {
	c.Name, c.BaseURL, c.APIKey = strings.TrimSpace(c.Name), strings.TrimSpace(c.BaseURL), strings.TrimSpace(c.APIKey)
	if err := pack.CheckURL(c.BaseURL); err != nil {
		return bad("%s。", err)
	}
	if len(c.Prices) > 100 {
		return bad("单价条目过多。")
	}
	for m, x := range c.Prices {
		for _, p := range []float64{x.In, x.Out, x.Cached} {
			if m == "" || !(p >= 0 && p <= 10000) {
				return bad("单价必须为不小于 0 的数字，单位为美元/百万词元。")
			}
		}
	}
	if c.Name == "" {
		c.Name = lang.T("官方服务")
		if u, err := url.Parse(c.BaseURL); err == nil && u.Host != "" {
			c.Name = u.Host
		}
	}
	return nil
}

// checkModel validates a model setting. baseURL is the address of its
// connection, connected says whether it has one.
func (h *Host) checkModel(in *ModelInput, connected bool, baseURL string) error {
	in.Model, in.Effort = strings.TrimSpace(in.Model), strings.TrimSpace(in.Effort)
	e := h.executor(in.Executor)
	if e == nil {
		return bad("未知的运行引擎：%q。", in.Executor)
	}
	if strings.HasPrefix(in.Model, "-") || strings.ContainsAny(in.Model, " \t\n\"") {
		return bad("模型名称无效：%q。", in.Model)
	}
	if in.Effort != "" && !slices.Contains(e.Efforts(), in.Effort) {
		return bad("%s 不支持此思考深度：%q。", e.Title(), in.Effort)
	}
	if in.Executor == "opencode" && ((connected && in.Model == "") || (in.Model != "" && !strings.Contains(in.Model, "/"))) {
		return bad("opencode 的模型格式为 服务商/模型，例如 deepseek/deepseek-flash。")
	}
	if baseURL != "" && in.Model == "" {
		return bad("使用自己的模型服务时，请填写模型名称。")
	}
	return nil
}

// setModel checks in, makes its new connection if there is one, and puts the
// result on r. The key is stored inside the transaction, so a failure there
// changes nothing.
func (h *Host) setModel(tx *store.Tx, r *store.Resident, in ModelInput) error {
	base, connected := "", in.ConnectionID != ""
	if n := in.Connection; n != nil {
		if err := n.check(); err != nil {
			return err
		}
		if n.APIKey == "" {
			// Otherwise the CLI could send its own login to somebody else's endpoint.
			return bad("新的模型连接需要填写密钥。")
		}
		base, connected = n.BaseURL, true
	} else if connected {
		c, err := tx.Connection(in.ConnectionID)
		if err != nil {
			return or404(err, "这个模型连接")
		}
		base = c.BaseURL
	}
	if err := h.checkModel(&in, connected, base); err != nil {
		return err
	}
	if n := in.Connection; n != nil {
		c := &store.Connection{ID: store.NewID("c"), Name: n.Name, BaseURL: n.BaseURL, Prices: n.Prices}
		if err := tx.SaveConnection(c); err != nil {
			return err
		}
		if err := h.secrets.Set(store.Connections, c.ID, n.APIKey); err != nil {
			return err
		}
		in.ConnectionID = c.ID
	}
	r.Agent, r.Model, r.Effort, r.ConnectionID = in.Executor, in.Model, in.Effort, in.ConnectionID
	return nil
}

// fillBlanks turns the answers into lines for MEMORY.md.
func fillBlanks(blanks []pack.Blank, given map[string]string, now time.Time) (string, error) {
	known := map[string]bool{}
	var b strings.Builder
	for _, q := range blanks {
		known[q.Key] = true
		a, ok := given[q.Key]
		if !ok {
			a = q.Default
		}
		a = strings.Join(strings.Fields(a), " ")
		if a == "" {
			if q.Required {
				return "", bad("请填写：%s。", q.Label)
			}
			continue
		}
		if len(q.Options) > 0 && !slices.Contains(q.Options, a) {
			return "", bad("“%s”只能从选项中选择。", q.Label)
		}
		if utf8.RuneCountInString(a) > 2000 {
			return "", bad("“%s”内容过长。", q.Label)
		}
		fmt.Fprintf(&b, lang.T("- %s %s：%s\n"), now.Format(day), q.Label, a)
	}
	for k := range given {
		if !known[k] {
			return "", bad("未知的填写项：%s。", k)
		}
	}
	return b.String(), nil
}

// CheckFolder makes sure we can write there, by writing and removing a file.
func CheckFolder(p string) (string, error) {
	p = expand(p)
	if !filepath.IsAbs(p) {
		return p, lang.Errorf("请填写完整的文件夹路径。")
	}
	p = filepath.Clean(p)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return p, lang.Errorf("无法创建这个文件夹。")
	}
	f, err := os.CreateTemp(p, "livingroom-test-*.txt")
	if err != nil {
		return p, lang.Errorf("无法写入这个文件夹。")
	}
	_, err = f.WriteString(lang.T("LivingRoom 写入测试\n"))
	f.Close()
	if rerr := os.Remove(f.Name()); err != nil || rerr != nil {
		return p, lang.Errorf("无法写入这个文件夹。")
	}
	return p, nil
}

// checkService validates an address and key for one of the declared systems.
func checkService(s pack.Service, v *ServiceInput) error {
	v.BaseURL, v.APIKey = strings.TrimSpace(v.BaseURL), strings.TrimSpace(v.APIKey)
	if err := pack.CheckURL(v.BaseURL); err != nil {
		return bad("%s：%s。", s.Title, err)
	}
	if v.BaseURL == "" {
		return bad("请填写 %s 的地址。", s.Title)
	}
	return nil
}

func serviceOf(all []pack.Service, name string) *pack.Service {
	for i := range all {
		if all[i].Name == name {
			return &all[i]
		}
	}
	return nil
}

func (h *Host) MoveIn(in MoveIn) (*ResidentView, error) {
	h.mu.Lock()
	pv := h.previews[in.Token]
	h.mu.Unlock()
	if pv == nil || h.clk.Now().After(pv.expires) {
		return nil, bad("预览已过期，请重新选择。")
	}
	home := pv.draft.Home
	m := home.Manifest
	now := h.clk.Now()

	name, soul := m.Name, string(home.Files["SOUL.md"])
	if in.Name != nil {
		var err error
		if name, err = checkName(*in.Name); err != nil {
			return nil, err
		}
		soul = renameSoul(soul, m.Name, name)
	}
	model := in.Model
	if model == nil {
		if m.Connection != nil {
			return nil, bad("模型服务缺少密钥。")
		}
		b := h.modelFor(m)
		model = &ModelInput{Executor: b.Executor, Model: b.Model, Effort: b.Effort}
	}
	if in.Permission == "" && m.Permission == executor.ModeAsk {
		in.Permission = m.Permission // a suggestion counts by itself only if it is the stricter one
	}
	mode, err := permitted(in.Permission)
	if err != nil {
		return nil, err
	}
	facts, err := fillBlanks(m.Blanks, in.Blanks, now)
	if err != nil {
		return nil, err
	}
	for n := range in.Services {
		if serviceOf(m.Services, n) == nil {
			return nil, bad("未知的外部系统：%s。", n)
		}
	}
	services := map[string]ServiceInput{}
	for _, s := range m.Services {
		v := in.Services[s.Name]
		if strings.TrimSpace(v.BaseURL) == "" {
			v.BaseURL = s.BaseURL
		}
		if strings.TrimSpace(v.BaseURL) == "" {
			continue // its operations wait until there is an address
		}
		if err := checkService(s, &v); err != nil {
			return nil, err
		}
		if s.NeedsKey && v.APIKey == "" {
			return nil, bad("请填写 %s 的密钥。", s.Title)
		}
		services[s.Name] = v
	}
	out := ""
	if strings.TrimSpace(in.DeliveryDir) != "" {
		if out, err = CheckFolder(in.DeliveryDir); err != nil {
			return nil, bad("%s", err)
		}
	}
	r := &store.Resident{ID: pv.id, Name: name, DeliveryDir: out, Source: pv.draft.Source,
		Actions: orEmpty(home.Actions), Tools: orEmpty(home.Tools), MovedInAt: now, Permission: mode,
		Notify: store.Notify{NeedsPermission: true, TaskComplete: true, CouldNotFinish: true},
		Origin: store.Origin{ID: m.ID, Services: m.Services, Blanks: m.Blanks, Connection: m.Connection, Role: m.Role, Permission: m.Permission, Reason: m.PermissionWhy}}
	for i := range r.Tools {
		r.Tools[i].Enabled = false
	}

	// The token is spent here, so two clicks cannot move the same resident in twice.
	h.mu.Lock()
	if h.previews[in.Token] != pv {
		h.mu.Unlock()
		return nil, conflict("正在入住。")
	}
	delete(h.previews, in.Token)
	h.mu.Unlock()
	undo := func(err error) (*ResidentView, error) {
		h.secrets.Forget(r.ID)
		if r.ConnectionID != "" && model.Connection != nil {
			h.secrets.Set(store.Connections, r.ConnectionID, "")
		}
		if r.Dir != "" {
			os.RemoveAll(h.dir(r.ID))
			h.dirs.Delete(r.ID)
		}
		h.mu.Lock()
		h.previews[in.Token] = pv
		h.mu.Unlock()
		return nil, err
	}
	if r.Dir, err = h.makeDir(name); err != nil {
		return undo(err)
	}
	h.dirs.Store(r.ID, r.Dir)
	files := map[string][]byte{}
	for n, b := range home.Files {
		files[n] = b
	}
	files["SOUL.md"] = []byte(soul)
	if facts != "" || files["MEMORY.md"] != nil {
		files["MEMORY.md"] = append([]byte(facts), files["MEMORY.md"]...)
	}
	if err := h.fillHome(r.ID, files); err != nil {
		return undo(err)
	}
	for n, s := range services {
		if err := h.secrets.Set(r.ID, "service:"+n, s.APIKey); err != nil {
			return undo(err)
		}
	}
	err = h.st.Do(func(tx *store.Tx) error {
		all, err := tx.Residents()
		if err != nil {
			return err
		}
		if len(all) >= MaxResidents {
			return conflict("房间已满，最多入住 %d 位居民。", MaxResidents)
		}
		// As in the preview, unless somebody else moved in meanwhile.
		r.Appearance = appearance(pv.draft, r.ID, looks(all, r.ID))
		if err := h.setModel(tx, r, *model); err != nil {
			return err
		}
		if err := tx.AddResident(r); err != nil {
			return err
		}
		for n, s := range services {
			if err := tx.SaveService(r.ID, n, s.BaseURL); err != nil {
				return err
			}
		}
		for _, a := range home.Automations {
			on := a.On
			if on.Folder != "" && out != "" && !filepath.IsAbs(expand(on.Folder)) {
				// Next to the results, where the owner finds it.
				on.Folder = filepath.Join(out, filepath.FromSlash(on.Folder))
			}
			if err := tx.AddAutomation(&store.Automation{ID: store.NewID("s"), ResidentID: r.ID, Key: a.ID, Name: a.Name, Prompt: a.Prompt,
				Cron: a.Cron, OnFolder: on.Folder, OnMatch: on.Match, Timezone: a.Timezone, Missed: a.Missed, Cursor: now}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return undo(err)
	}
	h.refresh(r.ID)
	h.changed("resident", r.ID, r.ID)
	return h.Resident(r.ID)
}

func (h *Host) fillHome(id string, files map[string][]byte) error {
	root, err := h.openHome(id)
	if err != nil {
		return err
	}
	defer root.Close()
	for n, b := range files {
		if err := put(root, n, b); err != nil {
			return err
		}
	}
	return nil
}

// renameSoul keeps the heading in step with the name, if it was the name.
func renameSoul(soul, old, name string) string {
	if old == name || pack.SoulName(soul) != old {
		return soul
	}
	return strings.Replace(soul, "# "+old, "# "+name, 1)
}
