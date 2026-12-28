package host

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/outbox"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

// A home has three kinds of files.
//
//   - Defs: SOUL.md, skills/, .skills-off/, automations.json, tools.json and
//     actions/. The disk is the truth. The owner edits them in any editor or
//     here, the resident may edit them while it works, and whoever wrote last
//     counts; nothing is ever put back. files.go says how the last three get
//     from there to the database.
//   - Generated: AGENTS.md, CLAUDE.md, GEMINI.md, resident.json and the skills
//     folders the CLIs look into, written again before every run and after every
//     change. These are the only files the host rewrites by itself.
//   - The resident's own: MEMORY.md, memory/, outbox/, deliveries/, its drafts,
//     and whatever a CLI keeps in the home for itself, such as .claude/ settings.
//
// homeMu guards defs and generated files. Never take it inside a transaction.

func isDef(top string) bool {
	return top == "SOUL.md" || top == "skills" || top == pack.OffDir || top == automationsFile || top == toolsFile || top == "actions"
}

// skillDirs are where the CLIs look for a project's skills by themselves:
// Claude Code in the first, Codex, opencode and Gemini in the second.
var skillDirs = []string{".claude", ".agents"}

// oldPlugin is what version 0.2 kept its restrictions in.
const oldPlugin = ".livingroom"

// dir is a path inside a resident's home.
func (h *Host) dir(residentID string, parts ...string) string {
	d, ok := h.dirs.Load(residentID)
	if !ok {
		d = ".gone"
	}
	return filepath.Join(append([]string{h.home, "residents", d.(string)}, parts...)...)
}

// makeDir creates a folder named after the resident that nobody has yet.
func (h *Host) makeDir(name string) (string, error) {
	slug := strings.TrimLeft(SafeName(name), ".")
	if slug == "" {
		slug = "resident"
	}
	for i := 1; i < 1000; i++ {
		d := slug
		if i > 1 {
			d = fmt.Sprintf("%s-%d", slug, i)
		}
		err := os.Mkdir(filepath.Join(h.home, "residents", d), 0o700)
		if err == nil || !errors.Is(err, os.ErrExist) {
			return d, err
		}
	}
	return "", errors.New("no free folder name")
}

// openHome opens a home as a root that cannot be left.
func (h *Host) openHome(id string) (*os.Root, error) {
	root, err := os.OpenRoot(h.dir(id))
	if err != nil {
		return nil, err
	}
	for _, d := range []string{"outbox", "memory", "skills", "deliveries"} {
		if err := root.MkdirAll(d, 0o700); err != nil {
			root.Close()
			return nil, err
		}
	}
	return root, nil
}

// put writes a file unless it already says so. Whatever is in the way, a link
// for example, is replaced and never written through.
func put(root *os.Root, name string, b []byte) error {
	name = filepath.FromSlash(name)
	if st, err := root.Lstat(name); err == nil {
		if st.Mode().IsRegular() {
			if old, err := root.ReadFile(name); err == nil && bytes.Equal(old, b) {
				return nil
			}
		}
		if err := root.RemoveAll(name); err != nil {
			return err
		}
	}
	if d := filepath.Dir(name); d != "." {
		if err := root.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return root.WriteFile(name, b, 0o600)
}

// tree reads the regular files whose first path element is wanted. Links and
// other things that are neither files nor folders are left out.
func tree(root *os.Root, want func(top string) bool) (files map[string][]byte, err error) {
	files = map[string][]byte{}
	fsys := root.FS()
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			return nil // gone or unreadable: not ours to judge
		}
		top, _, _ := strings.Cut(p, "/")
		switch {
		case p == ".":
		case !want(top):
			if d.IsDir() {
				return fs.SkipDir
			}
		case d.IsDir():
		case !d.Type().IsRegular():
		default:
			b, err := fs.ReadFile(fsys, p)
			if err != nil {
				return err
			}
			files[p] = b
		}
		return nil
	})
	return files, err
}

// change writes what differs between two states of the defs and leaves every
// other file alone: somebody else may just be writing it.
func change(root *os.Root, was, files map[string][]byte) error {
	for n := range was {
		if _, ok := files[n]; ok {
			continue
		}
		if err := root.RemoveAll(filepath.FromSlash(n)); err != nil {
			return err
		}
		for d := path.Dir(n); d != "." && d != "skills"; d = path.Dir(d) {
			if root.Remove(filepath.FromSlash(d)) != nil { // not empty
				break
			}
		}
	}
	for n, b := range files {
		if old, ok := was[n]; ok && bytes.Equal(old, b) {
			continue
		}
		if err := put(root, n, b); err != nil {
			return err
		}
	}
	return nil
}

// busy says whether a CLI is at work in this home.
func (h *Host) busy(id string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.running[id] != nil
}

// renew takes over what changed in the defs and rewrites the generated files.
// Call with homeMu held.
func (h *Host) renew(id string, root *os.Root, all bool) error {
	files, err := tree(root, isDef)
	if err != nil {
		return err
	}
	if err := h.sync(id, root, files); err != nil {
		return err
	}
	return h.generate(id, root, files, all)
}

// begin gets a home ready for a run.
func (h *Host) begin(id string) (*os.Root, error) {
	h.homeMu.Lock()
	defer h.homeMu.Unlock()
	root, err := h.openHome(id)
	if err != nil {
		return nil, err
	}
	if err := h.renew(id, root, true); err != nil {
		root.Close()
		return nil, err
	}
	return root, nil
}

// end takes over what a run changed.
func (h *Host) end(id string) error {
	h.homeMu.Lock()
	defer h.homeMu.Unlock()
	root, err := h.openHome(id)
	if err != nil {
		return err
	}
	defer root.Close()
	return h.renew(id, root, true)
}

// editDefs is the owner changing a def from here, whether or not a run is on.
// A running CLI may or may not notice; the next run will.
func (h *Host) editDefs(id string, fn func(files map[string][]byte) error) error {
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
	was := maps.Clone(files)
	if err := fn(files); err != nil {
		return err
	}
	if err := change(root, was, files); err != nil {
		return err
	}
	return h.renew(id, root, !h.busy(id))
}

// openHomeOf is openHome for requests: a resident that does not exist is a 404.
func (h *Host) openHomeOf(id string) (*os.Root, error) {
	if _, ok := h.dirs.Load(id); !ok {
		return nil, notFound("这位居民")
	}
	return h.openHome(id)
}

// refresh is renew at any time.
func (h *Host) refresh(id string) {
	h.homeMu.Lock()
	defer h.homeMu.Unlock()
	root, err := h.openHome(id)
	if err == nil {
		defer root.Close()
		err = h.renew(id, root, !h.busy(id))
	}
	if err != nil && h.ctx.Err() == nil { // written again before the next run anyway
		logf("refresh %s: %v", id, err)
	}
}

// record is resident.json in a home: what travels, plus what only matters here.
type record struct {
	pack.Manifest
	Paused bool `json:"paused"`
}

// generate writes everything the host owns in a home. all also rebuilds the
// folders the CLIs look into; that is left alone while a CLI is running.
func (h *Host) generate(id string, root *os.Root, files map[string][]byte, all bool) error {
	var r *store.Resident
	var conn *store.Connection
	var ready []pack.Action // those whose outside system has an address
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		if r, err = tx.Resident(id); err != nil {
			return err
		}
		ready = nil
		for _, a := range r.Actions {
			if a.Service != "" {
				if u, err := tx.ServiceURL(id, a.Service); err != nil {
					return err
				} else if u == "" {
					continue
				}
			}
			ready = append(ready, a)
		}
		if r.ConnectionID != "" {
			if conn, err = tx.Connection(r.ConnectionID); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	rec := record{Manifest: manifest(r), Paused: r.RestsAt(h.clk.Now())}
	if rec.Connection = nil; conn != nil {
		rec.Connection = &pack.Endpoint{Name: conn.Name, BaseURL: conn.BaseURL}
	}
	out := map[string][]byte{
		"resident.json":       pack.JSON(rec),
		executor.Instructions: []byte(instructions(r, files, root, ready)),
		"CLAUDE.md":           []byte("@" + executor.Instructions + "\n"),
		"GEMINI.md":           []byte("@./" + executor.Instructions + "\n"),
	}
	if all {
		if err := root.RemoveAll(oldPlugin); err != nil {
			return err
		}
		for _, d := range skillDirs {
			// A link in place of the folder would lead somewhere else.
			if st, err := root.Lstat(d); err == nil && !st.IsDir() {
				if err := root.RemoveAll(d); err != nil {
					return err
				}
			}
			if err := root.RemoveAll(filepath.Join(d, "skills")); err != nil {
				return err
			}
		}
	}
	for n, b := range out {
		if err := put(root, n, b); err != nil {
			return err
		}
	}
	if !all {
		return nil
	}
	for _, d := range skillDirs {
		if err := root.MkdirAll(d, 0o700); err != nil {
			return err
		}
		if h.cfg.CopySkills || root.Symlink(filepath.Join("..", "skills"), filepath.Join(d, "skills")) != nil {
			// Windows without developer mode: a copy, renewed before every run.
			for n, b := range files {
				if strings.HasPrefix(n, "skills/") {
					if err := put(root, d+"/"+n, b); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

// manifest is the part of a resident that can travel.
func manifest(r *store.Resident) pack.Manifest {
	look := r.Appearance
	id := r.Origin.ID
	if id == "" {
		id = r.ID
	}
	why := "" // the maker's, as long as it is still about the same thing
	if r.Permission == r.Origin.Permission {
		why = r.Origin.Reason
	}
	return pack.Manifest{ID: id, Name: r.Name, Agent: r.Agent, Model: r.Model, Effort: r.Effort, Connection: r.Origin.Connection,
		Role: r.Origin.Role, Appearance: &look, Services: r.Origin.Services, Blanks: r.Origin.Blanks, Permission: r.Permission, PermissionWhy: why}
}

func portable(as []*store.Automation) []pack.Automation {
	out := []pack.Automation{}
	for _, a := range as {
		id := a.Key
		if id == "" {
			id = a.ID
		}
		out = append(out, pack.Automation{ID: id, Name: a.Name, Prompt: a.Prompt, Cron: a.Cron, On: trigger(a), Timezone: a.Timezone, Enabled: a.Enabled, Missed: a.Missed})
	}
	return out
}

// enabledTools are those a run gets: switched on, and with every key there. One
// that was switched on in the file may still wait for its keys.
func (h *Host) enabledTools(r *store.Resident) []pack.Tool {
	out := []pack.Tool{}
	for _, t := range r.Tools {
		if t.Enabled && !slices.ContainsFunc(t.Keys, func(k string) bool { return h.secrets.Get(r.ID, toolSecret(t.Name, k)) == "" }) {
			out = append(out, t)
		}
	}
	return out
}

const (
	memoryLines = 60
	memoryBytes = 12 << 10
)

// instructions is AGENTS.md: who the resident is, what it remembers and how it
// hands things over. It holds nothing about the job at hand.
func instructions(r *store.Resident, files map[string][]byte, root *os.Root, actions []pack.Action) string {
	var b strings.Builder
	b.WriteString(lang.T("<!-- LivingRoom 每次开工前重写这个文件，改它没有用。要改就改 SOUL.md。 -->\n\n"))
	soul := strings.TrimSpace(string(files["SOUL.md"]))
	if pack.SoulName(soul) != r.Name {
		fmt.Fprintf(&b, lang.T("你的名字是%s。\n\n"), r.Name)
	}
	b.WriteString(soul + lang.T("\n\n---\n\n## 你记得的事\n\n"))

	mem, _ := root.ReadFile("MEMORY.md")
	text, cut := newest(strings.ToValidUTF8(string(mem), ""))
	if text == "" {
		text = lang.T("（MEMORY.md 还是空的）")
	}
	b.WriteString(text + "\n")
	if cut {
		b.WriteString(lang.T("\n（只放了最新的一部分，其余在 MEMORY.md 里）\n"))
	}
	if topics := memoryFiles(root); len(topics) > 0 {
		var names []string
		for _, t := range topics {
			if t.Path != "MEMORY.md" && !strings.HasPrefix(t.Path, "memory/journal/") {
				names = append(names, t.Path)
			}
		}
		if len(names) > 40 {
			names = names[:40]
		}
		if len(names) > 0 {
			b.WriteString(lang.T("\n长一点的记录，用得上就读：") + lang.Comma(names) + "\n")
		}
	}
	b.WriteString(lang.T(`
值得以后记住的：一句话能说清的，写进 MEMORY.md，一行一条，新的放最上面，写成 "- 2026-01-31 事实"；长一点的写进 memory/<主题>.md。过时的改掉或删掉。不记密码和密钥。

SOUL.md、skills/、automations.json 你和用户都能改，谁后改的算谁的。用户要你以后换个做法时，就改对应的那一个文件，再用一条 note 说清改了哪里。没有人要求就不要动。AGENTS.md、CLAUDE.md、GEMINI.md、resident.json 由宿主生成，改了没有用。
`))
	if s := pack.Skills(files); slices.ContainsFunc(s, func(s pack.Skill) bool { return s.Enabled }) {
		b.WriteString(lang.T("\n## 你的技能\n\n在 skills/ 里，每个一份 SKILL.md。做事之前先看有没有对得上的，有就照着做。\n\n"))
		for _, k := range s {
			if k.Enabled {
				fmt.Fprintf(&b, lang.T("- %s：%s\n"), k.Name, k.Description)
			}
		}
	}
	b.WriteString("\n" + lang.T(outbox.Help))
	b.WriteString(lang.T("- 交给用户的一切都用中文写，包括成果、标题和按钮，除非 SOUL.md 里说了用别的语言。\n"))
	if r.DeliveryDir != "" {
		b.WriteString(lang.T("\n交付的成果宿主会另存一份到用户的文件夹：") + r.DeliveryDir + lang.T("。你不用自己放过去。\n"))
	}
	if len(actions) == 0 {
		b.WriteString(lang.T("\n你现在没有可以提议的对外操作，不要写 propose。\n"))
		return b.String()
	}
	b.WriteString(lang.T("\n可以提议的操作：\n"))
	for _, a := range actions {
		fmt.Fprintf(&b, lang.T("\n- %s（%s），content 的字段：\n"), a.Name, a.Title)
		keys := slices.Clone(a.Preview)
		var rest []string
		for k := range a.Fields {
			if !slices.Contains(keys, k) {
				rest = append(rest, k)
			}
		}
		sort.Strings(rest)
		for _, k := range append(keys, rest...) {
			f, must := a.Fields[k], ""
			if f.Required {
				must = lang.T("，必填")
			}
			fmt.Fprintf(&b, lang.T("  - %s：%s\n"), k, strings.TrimSpace(f.Label+must+" "+f.Hint))
		}
		b.WriteString(lang.T("\n  提议它时，文件里就是这样一个对象，把〈〉里的换成真的：\n\n  ") + example(a, append(keys, rest...)) + "\n")
	}
	return b.String()
}

// example is a whole proposal of a, for a small model to copy.
func example(a pack.Action, keys []string) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	var fields []string
	for _, k := range keys {
		fields = append(fields, q(k)+":"+q("〈"+a.Fields[k].Label+"〉"))
	}
	return `{"type":"propose","action":` + q(a.Name) + lang.T(`,"text":"〈一两句话：为什么现在要办〉","content":{`) + strings.Join(fields, ",") + "}}"
}

// newest is the top of MEMORY.md, where the newest facts are.
func newest(s string) (text string, cut bool) {
	var out []string
	size := 0
	for _, l := range strings.Split(strings.TrimSpace(s), "\n") {
		if size += len(l) + 1; len(out) >= memoryLines || size > memoryBytes {
			return strings.Join(out, "\n"), true
		}
		out = append(out, l)
	}
	return strings.Join(out, "\n"), false
}

type MemoryFile struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// memoryFiles lists MEMORY.md and the topic files.
func memoryFiles(root *os.Root) []MemoryFile {
	out := []MemoryFile{}
	add := func(p string) {
		if st, err := root.Lstat(filepath.FromSlash(p)); err == nil && st.Mode().IsRegular() {
			out = append(out, MemoryFile{p, st.Size()})
		}
	}
	add("MEMORY.md")
	fs.WalkDir(root.FS(), "memory", func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && path.Ext(p) == ".md" {
			add(p)
		}
		return nil
	})
	return out
}

// journal adds one line about a run that ended.
func (h *Host) journal(run *store.Run, line string) {
	root, err := h.openHome(run.ResidentID)
	if err != nil {
		return
	}
	defer root.Close()
	start := run.CreatedAt
	if run.StartedAt != nil {
		start = *run.StartedAt
	}
	start = start.In(h.clk.Now().Location())
	if err := root.MkdirAll("memory/journal", 0o700); err != nil {
		return
	}
	f, err := root.OpenFile(filepath.Join("memory", "journal", start.Format("2006-01")+".md"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	fmt.Fprintf(f, "- %s %s\n", start.Format("01-02 15:04"), strings.Join(strings.Fields(line), " "))
	f.Close()
}
