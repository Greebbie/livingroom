// Package importer turns what other apps keep about an agent into a resident's
// home. It only reads. Each source ends in the same Draft: a home, plus a table
// that says what came over, what needs reconnecting and what stays behind.
package importer

import (
	"encoding/json"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/packs"
)

const (
	Ready     = "ready"
	Reconnect = "reconnect"
	Left      = "left"
)

type Row struct {
	Group  string `json:"group"`
	Kind   string `json:"kind"` // "automation", "service" or "connection"; "" for what nobody has to tell apart
	What   string `json:"what"`
	Detail string `json:"detail"`
}

type Draft struct {
	Source string // new, resident, orca, openclaw, folder
	Ours   bool   // comes with LivingRoom
	Home   *pack.Home
	Rows   []Row

	scrubbed int
	left     []string
}

var kinds = map[string]string{"日程": "automation", "外部系统": "service", "模型服务": "connection"}

func (d *Draft) add(group, what, detail string, a ...any) {
	if len(a) == 0 {
		detail = lang.T(detail)
	} else {
		detail = lang.Sprintf(detail, a...)
	}
	d.Rows = append(d.Rows, Row{group, kinds[what], lang.T(what), detail})
}

func list(names []string) string {
	const most = 8
	if len(names) > most {
		return lang.Comma(names[:most]) + lang.Sprintf(" 等 %d 个", len(names))
	}
	return lang.Comma(names)
}

// Facts counts the one-line facts of a MEMORY.md and returns the newest.
func Facts(md string) (n int, latest string) {
	for _, l := range strings.Split(md, "\n") {
		if f, ok := strings.CutPrefix(strings.TrimSpace(l), "- "); ok {
			if n++; n == 1 {
				latest = strings.TrimSpace(f)
			}
		}
	}
	return
}

// finish describes the home. It runs last, so the table cannot disagree with it.
func (d *Draft) finish() *Draft {
	h, own := d.Home, d.Rows
	d.Rows = nil
	d.add(Ready, "角色设定", "%s", pack.Purpose(string(h.Files["SOUL.md"])))
	var topics []string
	for n := range h.Files {
		if t, ok := strings.CutPrefix(n, "memory/"); ok {
			topics = append(topics, strings.TrimSuffix(t, ".md"))
		}
	}
	sort.Strings(topics)
	if n, _ := Facts(string(h.Files["MEMORY.md"])); n > 0 || h.Files["MEMORY.md"] != nil {
		d.add(Ready, "记忆", "MEMORY.md（%d 条）", n)
	}
	if len(topics) > 0 {
		d.add(Ready, "记忆文件", "%s", list(topics))
	}
	var skills []string
	for _, s := range pack.Skills(h.Files) {
		skills = append(skills, s.Name)
	}
	if len(skills) > 0 {
		d.add(Ready, "技能", "%s", list(skills))
	}
	for i := range h.Automations {
		a := &h.Automations[i]
		a.Enabled = false
		zone := ""
		if a.Timezone != "" {
			zone = lang.Sprintf("（%s）", a.Timezone)
		}
		d.add(Ready, "日程", "%s · %s%s · 默认关闭", a.Name, a.When(), zone)
	}
	titles := map[string]string{}
	for _, s := range h.Manifest.Services {
		titles[s.Name] = s.Title
	}
	for _, a := range h.Actions {
		if c := a.Commands(); len(c) > 0 {
			d.add(Reconnect, "外部操作", "%s，确认后将在本机运行：%s", a.Title, strings.Join(c, "；"))
		} else {
			d.add(Ready, "外部操作", "%s · 每次执行前确认", a.Title)
		}
	}
	for _, s := range h.Manifest.Services {
		what := lang.T("填写地址，可稍后补充")
		if s.NeedsKey {
			what = lang.T("填写地址和密钥，可稍后补充")
		}
		d.add(Reconnect, "外部系统", "%s，%s", s.Title, what)
	}
	if c := h.Manifest.Connection; c != nil {
		d.add(Reconnect, "模型服务", "%s，需填写密钥", c.BaseURL)
	}
	for i := range h.Tools {
		t := &h.Tools[i]
		t.Enabled = false
		where := t.URL
		if where == "" {
			where = lang.T("在本机运行 ") + strings.Join(append([]string{t.Command}, t.Args...), " ")
		}
		if len(t.Keys) > 0 {
			where += lang.T("，需填写 ") + lang.Comma(t.Keys)
		}
		d.add(Reconnect, "工具", "%s · %s · 默认关闭", t.Name, where)
	}
	d.Rows = append(d.Rows, own...)
	if len(d.left) > 0 {
		sort.Strings(d.left)
		d.add(Left, "文件", "%s", list(slices.Compact(d.left)))
	}
	if d.scrubbed > 0 {
		d.add(Left, "密钥", "已移除 %d 行疑似密钥的内容", d.scrubbed)
	}
	order := []string{Ready, Reconnect, Left}
	slices.SortStableFunc(d.Rows, func(a, b Row) int { return slices.Index(order, a.Group) - slices.Index(order, b.Group) })
	return d
}

func cleanName(s string) string {
	s = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)), " ")
	if r := []rune(s); len(r) > 40 {
		s = string(r[:40])
	}
	return s
}

// New is a resident made from a name and one sentence.
func New(name, purpose string) (*Draft, error) {
	name, purpose = cleanName(name), strings.Join(strings.Fields(purpose), " ")
	if name == "" || purpose == "" {
		return nil, lang.Errorf("请填写名称和用途")
	}
	if len(purpose) > 2000 {
		return nil, lang.Errorf("用途过长，请用一句话说明")
	}
	h := &pack.Home{Manifest: pack.Manifest{Name: name}, Files: map[string][]byte{"SOUL.md": []byte(pack.NewSoul(name, purpose))}}
	return (&Draft{Source: "new", Home: h}).finish(), nil
}

// Sample is one of the residents that come with LivingRoom.
func Sample(name string) (*Draft, error) {
	if !slices.Contains(packs.Names, name) {
		return nil, lang.Errorf("没有这位示例居民")
	}
	files := map[string][]byte{}
	from := packs.Files()
	err := fs.WalkDir(from, name, func(p string, e fs.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			files[strings.TrimPrefix(p, name+"/")], err = fs.ReadFile(from, p)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	d, err := fromFiles("resident", files, nil, name)
	if err == nil {
		d.Ours = true
	}
	return d, err
}

// FromZip reads an uploaded file. What is inside decides what it is.
func FromZip(data []byte) (*Draft, error) {
	files, top, err := pack.ReadZip(data)
	if err != nil {
		return nil, err
	}
	return fromFiles("", files, pack.Sift(files), top)
}

// FromPath reads a folder or a zip on this machine.
func FromPath(kind, p string) (*Draft, error) {
	if rest, ok := strings.CutPrefix(strings.TrimSpace(p), "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			p = home + rest
		}
	}
	p = filepath.Clean(strings.TrimSpace(p))
	if !filepath.IsAbs(p) {
		return nil, lang.Errorf("请填写完整路径")
	}
	st, err := os.Stat(p)
	if err != nil {
		return nil, lang.Errorf("无法读取 %s", p)
	}
	if !st.IsDir() {
		if st.Size() > pack.MaxZip {
			return nil, lang.Errorf("这个文件超过 20 MB")
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, lang.Errorf("无法读取 %s", p)
		}
		files, top, err := pack.ReadZip(b)
		if err != nil {
			return nil, err
		}
		if top == "" {
			top = strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))
		}
		return fromFiles(kind, files, pack.Sift(files), top)
	}
	files, skipped, err := pack.ReadDir(p, notGenerated)
	if err != nil {
		return nil, err
	}
	if _, ok := files["resident.json"]; !ok {
		projectSkills(p, files)
	}
	return fromFiles(kind, files, skipped, filepath.Base(p))
}

// projectSkills adds the skills of a folder somebody worked in with Claude Code
// or Codex. Where they are only copies of what is in skills/, that one counts.
func projectSkills(dir string, files map[string][]byte) {
	have := map[string]bool{}
	for n := range files {
		if parts := strings.SplitN(n, "/", 3); len(parts) == 3 && parts[0] == "skills" {
			have[parts[1]] = true
		}
	}
	for _, hidden := range []string{".claude", ".agents"} {
		// WalkDir skips links below its root, but not in the root itself.
		parent := filepath.Join(dir, hidden)
		if st, err := os.Lstat(parent); err != nil || !st.IsDir() {
			continue
		}
		root := filepath.Join(parent, "skills")
		if st, err := os.Lstat(root); err != nil || !st.IsDir() {
			continue
		}
		more, _, err := pack.ReadDir(root, nil)
		if err != nil {
			continue // most folders have none
		}
		found := map[string]bool{}
		for n, b := range more {
			if name, _, ok := strings.Cut(n, "/"); ok && !have[name] {
				files["skills/"+n], found[name] = b, true
			}
		}
		maps.Copy(have, found)
	}
}

// notGenerated keeps out copies the apps make for the CLIs, and records.
func notGenerated(p string) bool {
	return !slices.Contains([]string{".claude", ".agents", ".codex", ".orca", ".livingroom", "memory/journal", "outbox", "deliveries"}, p)
}

func fromFiles(kind string, files map[string][]byte, skipped []string, name string) (*Draft, error) {
	if _, ok := files["resident.json"]; ok {
		return resident(files, skipped)
	}
	if kind == "resident" {
		return nil, lang.Errorf("这不是有效的 .resident 文件：缺少 resident.json")
	}
	if kind == "" {
		if kind = "folder"; files["CLAW.md"] != nil || files["IDENTITY.md"] != nil {
			kind = "openclaw"
		}
	}
	d := &Draft{Source: kind, Home: &pack.Home{Files: map[string][]byte{}}, left: skipped}
	return d.gather(files, strings.TrimSuffix(name, "-export"))
}

func resident(files map[string][]byte, skipped []string) (*Draft, error) {
	h, left, n, err := pack.ParseHome(files)
	if err != nil {
		return nil, err
	}
	for f := range h.Files {
		if strings.HasPrefix(f, "memory/journal/") {
			delete(h.Files, f)
		}
	}
	d := &Draft{Source: "resident", Home: h, left: append(skipped, left...), scrubbed: n}
	return d.finish(), nil
}

// ---- workspaces and plain folders ----

var identityName = regexp.MustCompile(`(?im)^[\s\-*_]*name[\s*_]*[:：][\s*_]*(.+?)[\s*_]*$`)

func (d *Draft) text(b []byte) string {
	s, n := pack.Scrub(strings.TrimPrefix(strings.ToValidUTF8(string(b), ""), "\ufeff"), false)
	d.scrubbed += n
	return s
}

// rules turns an instruction file into something that fits under "How I work".
func rules(s string) string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if strings.HasPrefix(l, "# ") || strings.TrimSpace(l) == "@AGENTS.md" {
			continue
		}
		if strings.HasPrefix(l, "## ") {
			l = "#" + l
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func slug(p string) string {
	s := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return '-'
	}, strings.TrimSuffix(p, path.Ext(p)))
	return strings.Trim(regexp.MustCompile(`-+`).ReplaceAllString(s, "-"), "-")
}

func (d *Draft) skills(files map[string][]byte) {
	out, _, skipped := pack.FindSkills(files, "")
	for n, b := range out {
		if s, c := pack.Scrub(string(b), path.Ext(n) != ".md"); c > 0 {
			b, d.scrubbed = []byte(s), d.scrubbed+c
		}
		d.Home.Files[n] = b
	}
	d.left = append(d.left, skipped...)
}

func (d *Draft) tools(b []byte, from string) {
	ts, cut, err := pack.ReadTools(b)
	if err != nil {
		d.left = append(d.left, from)
		return
	}
	d.Home.Tools = append(d.Home.Tools, ts...)
	for _, c := range cut {
		d.add(Left, "工具", "%s：地址或参数中疑似密钥的部分已移除", c)
	}
}

func (d *Draft) gather(files map[string][]byte, name string) (*Draft, error) {
	h := d.Home
	take := func(n string) (string, bool) {
		b, ok := files[n]
		delete(files, n)
		return d.text(b), ok
	}
	soul, hasSoul := take("SOUL.md")
	if b, ok := files["CLAW.md"]; ok {
		delete(files, "CLAW.md")
		body, n, err := d.claw(b, files)
		if err != nil {
			return nil, err
		}
		if n != "" {
			name = n
		}
		if !hasSoul {
			soul, hasSoul = body, strings.TrimSpace(body) != ""
		}
	}
	found := hasSoul
	how := ""
	for _, n := range []string{"AGENTS.md", "CLAUDE.md"} {
		if s, ok := take(n); ok && (how == "" || n == "AGENTS.md") {
			how, found = rules(s), true
		}
	}
	identity, hasIdentity := take("IDENTITY.md")
	if n := pack.SoulName(soul); d.Source == "orca" {
		// the app knows what its bot is called
	} else if n != "" && !strings.Contains(strings.ToLower(n), "soul") {
		name = n
	} else if m := identityName.FindStringSubmatch(identity); m != nil && !strings.HasPrefix(m[1], "(") {
		name = m[1]
	}
	if name = cleanName(name); name == "" {
		name = lang.T("新居民")
	}
	h.Manifest.Name = name

	skills := map[string][]byte{}
	for n, b := range files {
		dir, rest, _ := strings.Cut(n, "/")
		md := strings.EqualFold(path.Ext(n), ".md")
		switch {
		case dir == "skills" && rest != "":
			skills[n] = b
		case n == "MEMORY.md" || (dir == "memory" && md && !strings.HasPrefix(n, "memory/journal/")):
			h.Files[n], found = []byte(d.text(b)), true
		case n == "USER.md":
			h.Files["memory/user.md"], found = []byte(d.text(b)), true
		case n == "automations.md":
			as, bad := pack.ReadAutomationsMD(d.text(b))
			h.Automations = append(h.Automations, as...)
			if bad > 0 {
				d.add(Left, "日程", "automations.md（%d 条无法识别）", bad)
			}
		case n == "tools.json" || n == "mcp.json" || n == ".mcp.json":
			d.tools(b, n)
		case md && !(d.Source == "openclaw" && slices.Contains([]string{"README.md", "HEARTBEAT.md", "BOOTSTRAP.md"}, n)):
			h.Files["memory/imported-"+slug(n)+".md"], found = []byte(d.text(b)), true
		case n == "package.json" && d.Source == "openclaw":
		default:
			d.left = append(d.left, n)
		}
	}
	d.skills(skills)
	if !found && len(skills) == 0 {
		return nil, lang.Errorf("没有可识别的内容：至少需要一个 Markdown 文件")
	}
	if hasIdentity {
		h.Files["memory/identity.md"] = []byte(identity)
	}
	switch {
	case !hasSoul:
		soul = pack.NewSoul(name, lang.T("从其他应用迁入，用途待填写。"))
		d.add(Reconnect, "角色设定", "缺少 SOUL.md，已创建简单版本，请在入住后修改")
	case pack.SoulName(soul) == "":
		soul = "# " + name + "\n\n" + strings.TrimSpace(soul) + "\n"
	case pack.SoulName(soul) != name && d.Source != "orca":
		soul = strings.Replace(soul, "# "+pack.SoulName(soul), "# "+name, 1)
	}
	h.Files["SOUL.md"] = []byte(pack.AddHow(soul, how))
	if d.Source == "openclaw" {
		if len(h.Automations) == 0 {
			d.add(Left, "日程", "工作区文件夹不含日程，需重新创建")
		}
		d.add(Left, "登录凭据和会话", "不迁移")
	}
	return d.finish(), nil
}

// claw reads an OpenClaw template: front matter plus the soul.
func (d *Draft) claw(b []byte, files map[string][]byte) (body, name string, err error) {
	m, body := pack.FrontMatter(d.text(b))
	switch a := m["agent"].(type) {
	case string:
		name = a
	case map[string]any:
		if name = pack.Text(a, "name"); name == "" {
			name = pack.Text(a, "id")
		}
		if pack.Text(a, "model") != "" {
			d.add(Reconnect, "模型", "原为 %s，请重新选择", pack.Text(a, "model"))
		}
	}
	if name == "" {
		var p struct{ Name string }
		json.Unmarshal(files["package.json"], &p)
		name = path.Base(p.Name)
		if name == "." {
			name = ""
		}
	}
	if l, ok := m["skills"].([]any); ok {
		for _, x := range l {
			n, _ := x.(string)
			if o, ok := x.(map[string]any); ok {
				if n = pack.Text(o, "name"); n == "" {
					n = pack.Text(o, "id")
				}
			}
			if n = path.Base(strings.TrimSuffix(n, "/SKILL.md")); files["skills/"+n+"/SKILL.md"] == nil {
				d.add(Left, "技能", "%s 未包含在内，需另行添加", n)
			}
		}
	}
	if s, ok := m["mcpServers"].(map[string]any); ok && len(s) > 0 {
		j, _ := json.Marshal(map[string]any{"mcpServers": s})
		d.tools(j, lang.T("CLAW.md 中的 mcpServers"))
	}
	if l, ok := m["automations"].([]any); ok {
		for _, x := range l {
			o, _ := x.(map[string]any)
			s, _ := o["schedule"].(map[string]any)
			a := pack.Automation{ID: pack.Text(o, "id"), Name: pack.Text(o, "name"), Prompt: pack.Text(o, "message"), Cron: pack.Text(s, "cron"), Timezone: pack.Text(s, "timezone")}
			if a.Name == "" {
				a.Name = a.ID
			}
			d.automation(a)
		}
	}
	return body, name, nil
}

func (d *Draft) automation(a pack.Automation) {
	s, n := pack.Scrub(a.Prompt, false)
	a.Prompt, d.scrubbed = s, d.scrubbed+n
	if err := a.Check(); err != nil {
		d.add(Left, "日程", "%s：%s", a.Name, err)
		return
	}
	d.Home.Automations = append(d.Home.Automations, a)
}
