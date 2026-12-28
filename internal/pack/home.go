// Package pack knows the shape of a resident's home: SOUL.md, MEMORY.md,
// memory/, skills/, automations, tools and actions. It reads and writes the
// zip (.resident) and the plain folder a home travels in, and keeps secrets
// out of both.
package pack

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/schedule"
)

const (
	MaxZip   = 20 << 20
	maxTotal = 60 << 20
	maxFiles = 2000
)

// Blank is something the package wants to know about its new owner. The answer
// becomes a line in MEMORY.md.
type Blank struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Hint     string   `json:"hint"`
	Options  []string `json:"options"`
	Default  string   `json:"default"`
	Required bool     `json:"required"`
}

// Endpoint is the model connection a package was made for, without its key.
type Endpoint struct {
	Name    string `json:"name"`
	BaseURL string `json:"base_url"`
}

// Manifest is resident.json as it travels.
type Manifest struct {
	ID         string      `json:"id"`
	Name       string      `json:"name"`
	Agent      string      `json:"agent"`
	Model      string      `json:"model"`
	Effort     string      `json:"effort"`
	Connection *Endpoint   `json:"connection,omitempty"`
	Role       string      `json:"role,omitempty"` // a job title; without one the purpose stands in
	Appearance *Appearance `json:"appearance,omitempty"`
	Services   []Service   `json:"services,omitempty"`
	Blanks     []Blank     `json:"blanks,omitempty"`
	// What the maker suggests. The owner sees it and decides; see host.MoveIn.
	Permission    string `json:"suggested_permission,omitempty"`
	PermissionWhy string `json:"suggested_permission_reason,omitempty"`
}

// On is a trigger that is not a time: a file that is new in a folder.
type On struct {
	Folder string `json:"folder"` // a full path, or one next to the results once it moved in
	Match  string `json:"match"`  // what the file name looks like, "" for any
}

// Automation starts either by Cron or by On.
type Automation struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Prompt   string `json:"prompt"`
	Cron     string `json:"cron,omitempty"`
	On       On     `json:"on,omitzero"`
	Timezone string `json:"timezone,omitempty"`
	Enabled  bool   `json:"enabled"`
	Missed   string `json:"missed"` // catch_up, skip
}

// Check fills in what may be left out and refuses what cannot run.
func (a *Automation) Check() error {
	a.Name, a.Prompt = strings.TrimSpace(a.Name), strings.TrimSpace(a.Prompt)
	if a.Name == "" || a.Prompt == "" {
		return lang.Errorf("日程必须包含名称和任务内容")
	}
	if len(a.Prompt) > 64<<10 {
		return lang.Errorf("任务内容过长")
	}
	if a.On != (On{}) {
		if err := a.On.check(); err != nil {
			return err
		}
		if a.Cron != "" {
			return lang.Errorf("cron 和 on 只能填写一项")
		}
		a.Timezone = ""
	} else {
		spec, err := schedule.Parse(a.Cron)
		if err != nil {
			return err
		}
		a.Cron = spec.String()
		if _, err := schedule.Zone(a.Timezone, nil); err != nil {
			return err
		}
	}
	if a.Missed == "" {
		a.Missed = "catch_up"
	}
	if a.Missed != "catch_up" && a.Missed != "skip" {
		return lang.Errorf("missed 只能为 catch_up 或 skip")
	}
	return nil
}

func (o *On) check() error {
	if o.Folder = strings.TrimSpace(o.Folder); o.Folder == "" {
		return lang.Errorf("on 必须包含 folder")
	}
	if o.Match = strings.TrimSpace(o.Match); o.Match == "*" {
		o.Match = ""
	}
	if _, err := path.Match(o.Match, ""); err != nil || strings.ContainsAny(o.Match, `/\`) {
		return lang.Errorf("文件名格式不正确：%q，正确示例：*.md", o.Match)
	}
	return nil
}

// Matches says whether a file of this name counts. Case makes no difference.
func (o On) Matches(name string) bool {
	if o.Match == "" {
		return true
	}
	ok, _ := path.Match(strings.ToLower(o.Match), strings.ToLower(name))
	return ok
}

// Text is the trigger in words.
func (o On) Text() string {
	name := path.Base(strings.ReplaceAll(strings.TrimRight(o.Folder, `/\`), `\`, "/"))
	if o.Match != "" {
		return lang.Sprintf("“%s”有新的 %s 时", name, o.Match)
	}
	return lang.Sprintf("“%s”有新文件时", name)
}

// When is the trigger in words, whichever it is.
func (a Automation) When() string {
	if a.On.Folder != "" {
		return a.On.Text()
	}
	spec, _ := schedule.Parse(a.Cron) // checked when it was read
	return spec.Text()
}

// ParseAutomations reads the automations.json of a home, which its owner may
// have edited. An entry may come without an id; without "enabled" it is on.
func ParseAutomations(b []byte) ([]Automation, error) {
	var in []struct {
		Automation
		Enabled *bool `json:"enabled"`
	}
	if err := Strict(b, &in); err != nil {
		return nil, err
	}
	out, seen := []Automation{}, map[string]bool{}
	for i, x := range in {
		a := x.Automation
		a.Enabled = x.Enabled == nil || *x.Enabled
		if err := a.Check(); err != nil {
			return nil, lang.Errorf("第 %d 条：%w", i+1, err)
		}
		if a.ID != "" && seen[a.ID] {
			return nil, lang.Errorf("第 %d 条：id 重复：%q", i+1, a.ID)
		}
		seen[a.ID] = true
		out = append(out, a)
	}
	return out, nil
}

// Tool is an MCP server. Keys are names only: headers for a URL, environment
// variables for a command. The values live in secrets.json.
type Tool struct {
	Name    string   `json:"name"`
	URL     string   `json:"url"`
	Command string   `json:"command"`
	Args    []string `json:"args"`
	Keys    []string `json:"keys"`
	Enabled bool     `json:"enabled"`
}

var toolName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,39}$`)
var toolKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)

func (t *Tool) Check() error {
	if !toolName.MatchString(t.Name) || strings.Contains(t.Name, "__") {
		return lang.Errorf("工具名称只能包含字母、数字、- 和 _：%q", t.Name)
	}
	if (t.URL == "") == (t.Command == "") {
		return lang.Errorf("工具 %s 必须填写地址或命令中的一项", t.Name)
	}
	if err := CheckURL(t.URL); err != nil {
		return err
	}
	if t.Args == nil {
		t.Args = []string{}
	}
	if t.Keys == nil {
		t.Keys = []string{}
	}
	for _, k := range t.Keys {
		if !toolKey.MatchString(k) {
			return lang.Errorf("工具 %s 的密钥名称无效：%q", t.Name, k)
		}
	}
	return nil
}

type mcpServer struct {
	Name    string            `json:"name,omitempty"` // Orca writes a list
	Type    string            `json:"type,omitempty"`
	URL     string            `json:"url,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
	Command string            `json:"command,omitempty"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Enabled *bool             `json:"enabled,omitempty"` // ours; absent is on
}

func servers(ts []Tool, ref func(tool, key int) string, flag bool) []byte {
	m := map[string]mcpServer{}
	for i, t := range ts {
		s, vals := mcpServer{URL: t.URL, Command: t.Command, Args: t.Args}, map[string]string{}
		for j, k := range t.Keys {
			vals[k] = "${" + ref(i, j) + "}"
		}
		if t.URL != "" {
			s.Type, s.Headers = "http", vals
		} else {
			s.Env = vals
		}
		if on := t.Enabled; flag {
			s.Enabled = &on
		}
		m[t.Name] = s
	}
	return indent(map[string]any{"mcpServers": m})
}

// ServersJSON is an MCP config as CLIs read it. ref names the variable that
// holds a key when the CLI starts.
func ServersJSON(ts []Tool, ref func(tool, key int) string) []byte { return servers(ts, ref, false) }

// ToolsJSON is tools.json: the same, with what is switched off as well. Where a
// value would be there is only the name of the key.
func ToolsJSON(ts []Tool) []byte {
	return servers(ts, func(i, j int) string { return ts[i].Keys[j] }, true)
}

// mcpFile is the common {"mcpServers":{name:…}} or Orca's {"servers":[{"name":…}]}.
type mcpFile struct {
	MCP     map[string]mcpServer `json:"mcpServers"`
	Servers []mcpServer          `json:"servers"`
}

func (f *mcpFile) list() []mcpServer {
	for n, s := range f.MCP {
		s.Name = n
		f.Servers = append(f.Servers, s)
	}
	slices.SortFunc(f.Servers, func(a, b mcpServer) int { return strings.Compare(a.Name, b.Name) })
	return f.Servers
}

func (s mcpServer) tool() Tool {
	t := Tool{Name: s.Name, URL: s.URL, Command: s.Command, Args: s.Args}
	for _, m := range []map[string]string{s.Headers, s.Env} {
		for k := range m {
			t.Keys = append(t.Keys, k)
		}
	}
	sort.Strings(t.Keys)
	return t
}

// ReadTools takes in somebody else's tools. Header and environment values are
// dropped here and never leave this function. cut names the tools that lost
// something else.
func ReadTools(b []byte) (ts []Tool, cut []string, err error) {
	var f mcpFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, nil, lang.Errorf("无法识别工具清单：%w", err)
	}
	for _, s := range f.list() {
		t := s.tool()
		if CleanTool(&t) {
			cut = append(cut, t.Name)
		}
		if err := t.Check(); err != nil {
			cut = append(cut, lang.Sprintf("%s（%s）", s.Name, err))
			continue
		}
		ts = append(ts, t)
	}
	sort.Strings(cut)
	return ts, cut, nil
}

// ParseTools reads the tools.json of a home, which its owner may have edited.
// Nothing is dropped silently: whatever is wrong is an error.
func ParseTools(b []byte) ([]Tool, error) {
	var f mcpFile
	if err := Strict(b, &f); err != nil {
		return nil, err
	}
	out := []Tool{}
	for _, s := range f.list() {
		t := s.tool()
		t.Enabled = s.Enabled == nil || *s.Enabled
		if err := t.Check(); err != nil {
			return nil, err
		}
		for _, m := range []map[string]string{s.Headers, s.Env} {
			for k, v := range m {
				if v != "" && !(strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}")) {
					return nil, lang.Errorf("工具 %s 的 %s 直接填写了密钥。请在文件中写 \"${%s}\"，并在应用中填写密钥", t.Name, k, k)
				}
			}
		}
		if slices.ContainsFunc(out, func(o Tool) bool { return strings.EqualFold(o.Name, t.Name) }) {
			return nil, lang.Errorf("工具名称重复：%s", t.Name)
		}
		out = append(out, t)
	}
	return out, nil
}

// Strict decodes JSON, refuses unknown fields and says where it went wrong.
func Strict(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		if _, e := d.Token(); e != io.EOF {
			err = lang.Errorf("末尾有多余内容")
		}
	}
	if err == nil {
		return nil
	}
	at := d.InputOffset()
	var syntax *json.SyntaxError
	if errors.As(err, &syntax) {
		at = syntax.Offset
	}
	line := 1 + bytes.Count(b[:min(max(int(at), 0), len(b))], []byte("\n"))
	var kind *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
		return lang.Errorf("JSON 不完整")
	case errors.As(err, &kind):
		return lang.Errorf("第 %d 行附近，%s 的类型不正确", line, kind.Field)
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return lang.Errorf("第 %d 行附近有未知字段 %s", line, strings.TrimPrefix(err.Error(), "json: unknown field "))
	}
	return lang.Errorf("第 %d 行附近格式有误：%s", line, strings.TrimPrefix(err.Error(), "json: "))
}

// Home is a resident at rest: everything that makes it who it is, and nothing
// it has done. Files holds SOUL.md, MEMORY.md, memory/, skills/ and mock/.
type Home struct {
	Manifest    Manifest
	Files       map[string][]byte
	Automations []Automation
	Tools       []Tool
	Actions     []Action
}

// ---- files in and out ----

var litter = []string{".DS_Store", "Thumbs.db", "desktop.ini"}

// ReadZip unpacks a zip into memory. If everything is inside one folder, that
// folder is taken off and returned as top.
func ReadZip(data []byte) (files map[string][]byte, top string, err error) {
	if len(data) > MaxZip {
		return nil, "", lang.Errorf("这个文件超过 20 MB")
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, "", lang.Errorf("这不是 .resident 或 zip 文件")
	}
	files = map[string][]byte{}
	total := int64(0)
	names := map[string]bool{}
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") || strings.HasPrefix(f.Name, "__MACOSX/") || slices.Contains(litter, path.Base(f.Name)) {
			continue
		}
		if !fs.ValidPath(f.Name) || strings.ContainsAny(f.Name, "\\:\x00") || !f.Mode().IsRegular() ||
			slices.ContainsFunc(strings.Split(f.Name, "/"), func(part string) bool { return strings.TrimRight(part, ". ") != part }) {
			return nil, "", lang.Errorf("包含不安全的路径：%q", f.Name)
		}
		// An archive must also unpack unambiguously on case-insensitive volumes.
		key := strings.ToLower(f.Name)
		if names[key] || len(files) >= maxFiles {
			return nil, "", lang.Errorf("包含重复或过多的文件：%q", f.Name)
		}
		names[key] = true
		r, err := f.Open()
		if err != nil {
			return nil, "", err
		}
		b, err := io.ReadAll(io.LimitReader(r, maxTotal-total+1))
		r.Close()
		if err != nil {
			return nil, "", lang.Errorf("无法读取这个文件：%w", err)
		}
		if total += int64(len(b)); total > maxTotal {
			return nil, "", lang.Errorf("解压后过大")
		}
		files[f.Name] = b
	}
	for n := range names {
		for i, c := range n {
			if c == '/' && names[n[:i]] {
				return nil, "", lang.Errorf("包含不安全的路径：%q", n)
			}
		}
	}
	for n := range files {
		dir, _, ok := strings.Cut(n, "/")
		if !ok || (top != "" && dir != top) {
			return files, "", nil
		}
		top = dir
	}
	if slices.Contains([]string{"skills", "memory", "actions", "mock"}, top) {
		return files, "", nil
	}
	out := map[string][]byte{}
	for n, b := range files {
		out[strings.TrimPrefix(n, top+"/")] = b
	}
	return out, top, nil
}

// ReadDir reads a folder. Links are not followed. Refused and oversized files
// are not even opened; they come back in skipped. keep, if set, decides which
// folders to look into.
func ReadDir(dir string, keep func(string) bool) (files map[string][]byte, skipped []string, err error) {
	files = map[string][]byte{}
	total := int64(0)
	fsys := os.DirFS(dir)
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == "." {
				return err
			}
			skipped = append(skipped, p)
			return nil
		}
		if d.IsDir() {
			if p != "." && (RefusedDir(d.Name()) || (keep != nil && !keep(p))) {
				skipped = append(skipped, p+"/")
				return fs.SkipDir
			}
			return nil
		}
		if slices.Contains(litter, d.Name()) {
			return nil
		}
		st, err := d.Info()
		if err != nil || !d.Type().IsRegular() || Refused(p) || st.Size() > MaxFile {
			skipped = append(skipped, p)
			return nil
		}
		if total += st.Size(); total > maxTotal || len(files) >= maxFiles {
			return lang.Errorf("文件夹过大，请仅保留需要迁移的文件")
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			skipped = append(skipped, p)
			return nil
		}
		files[p] = b
		return nil
	})
	return files, skipped, err
}

// Sift applies the refuse list and the size limit to files already in memory.
func Sift(files map[string][]byte) (skipped []string) {
	for n, b := range files {
		if Refused(n) || len(b) > MaxFile {
			skipped = append(skipped, n)
			delete(files, n)
		}
	}
	sort.Strings(skipped)
	return skipped
}

// ZipFiles writes files in a stable order, so the same files give the same bytes.
func ZipFiles(files map[string][]byte) ([]byte, error) {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: n, Method: zip.Deflate})
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(files[n]); err != nil {
			return nil, err
		}
	}
	err := zw.Close()
	return buf.Bytes(), err
}

func indent(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.SetIndent("", "  ")
	if err := e.Encode(v); err != nil {
		panic(err) // plain structs only
	}
	return b.Bytes()
}

// JSON is how the host writes its own files in a home.
func JSON(v any) []byte { return indent(v) }

// ---- .resident ----

// generated files are written by the host in every home and mean nothing here.
func generated(n string) bool {
	top, _, _ := strings.Cut(n, "/")
	return slices.Contains([]string{"AGENTS.md", "CLAUDE.md", "GEMINI.md", ".claude", ".agents", ".livingroom", "outbox", "deliveries"}, top)
}

// ParseHome reads the files of a .resident package or of a home. What it does
// not know, or may not take, is returned in left. Every text is scrubbed;
// scrubbed counts the lines that were taken out.
func ParseHome(files map[string][]byte) (h *Home, left []string, scrubbed int, err error) {
	h = &Home{Files: map[string][]byte{}}
	left = Sift(files)
	mb, ok := files["resident.json"]
	if !ok {
		return nil, nil, 0, lang.Errorf("缺少 resident.json")
	}
	if err := json.Unmarshal(mb, &h.Manifest); err != nil {
		return nil, nil, 0, lang.Errorf("resident.json：%w", err)
	}
	if err := h.Manifest.check(); err != nil {
		return nil, nil, 0, err
	}
	if _, ok := files["SOUL.md"]; !ok || !utf8.Valid(files["SOUL.md"]) {
		return nil, nil, 0, lang.Errorf("缺少 SOUL.md")
	}
	actions := map[string][]byte{}
	for n, b := range files {
		dir, rest, _ := strings.Cut(n, "/")
		switch {
		case n == "resident.json" || generated(n):
		case n == "automations.json":
			if err := json.Unmarshal(b, &h.Automations); err != nil {
				return nil, nil, 0, lang.Errorf("automations.json：%w", err)
			}
		case n == "tools.json":
			var cut []string
			if h.Tools, cut, err = ReadTools(b); err != nil {
				return nil, nil, 0, err
			}
			for _, c := range cut {
				left = append(left, lang.Sprintf("工具 %s 中疑似密钥的参数", c))
			}
		case dir == "actions" && path.Ext(rest) == ".json" && !strings.Contains(rest, "/"):
			actions[strings.TrimSuffix(rest, ".json")] = b
		case n == "SOUL.md" || n == "MEMORY.md" || (dir == "memory" && path.Ext(n) == ".md") || dir == "skills" || (dir == "mock" && path.Ext(n) == ".json"):
			b, c := scrubFile(n, b)
			if scrubbed += c; b == nil {
				left = append(left, n)
				continue
			}
			h.Files[n] = b
		default:
			left = append(left, n)
		}
	}
	for i := range h.Automations {
		a := &h.Automations[i]
		if err := a.Check(); err != nil {
			return nil, nil, 0, lang.Errorf("日程 %q：%w", a.Name, err)
		}
		c := 0
		a.Prompt, c = Scrub(a.Prompt, false)
		scrubbed += c
	}
	for n, b := range actions {
		a, err := ParseAction(n, b, h.Manifest.Services)
		if err != nil {
			return nil, nil, 0, err
		}
		h.Actions = append(h.Actions, *a)
	}
	slices.SortFunc(h.Actions, func(a, b Action) int { return strings.Compare(a.Name, b.Name) })
	sort.Strings(left)
	return h, left, scrubbed, nil
}

// scrubFile takes the lines with keys out of a text. It is nil for any other file
// with a key in it, which cannot be passed on: without a line it would be broken.
func scrubFile(n string, b []byte) ([]byte, int) {
	if !utf8.Valid(b) {
		if knownKey.Match(b) || pemStart.Match(b) {
			return nil, 1
		}
		return b, 0
	}
	s, c := Scrub(string(b), path.Ext(n) != ".md")
	return []byte(s), c
}

func (m *Manifest) check() error {
	if m.Name = strings.TrimSpace(m.Name); m.Name == "" || utf8.RuneCountInString(m.Name) > 40 {
		return lang.Errorf("resident.json 必须包含 name，最多 40 个字")
	}
	if !nameRe.MatchString(m.ID) {
		m.ID = ""
	}
	if m.Role = strings.Join(strings.Fields(m.Role), " "); utf8.RuneCountInString(m.Role) > 20 {
		return lang.Errorf("resident.json 中的 role 最多 20 个字")
	}
	if !slices.Contains([]string{"", "ask", "accept-edits", "auto", "full-access"}, m.Permission) {
		return lang.Errorf("resident.json 中的 suggested_permission 无效：%q", m.Permission)
	}
	if m.PermissionWhy = strings.Join(strings.Fields(m.PermissionWhy), " "); utf8.RuneCountInString(m.PermissionWhy) > 80 {
		return lang.Errorf("resident.json 中的 suggested_permission_reason 最多 80 个字")
	}
	if m.Appearance != nil && m.Appearance.Species == "" {
		m.Appearance = nil // the room deals one
	}
	if m.Appearance != nil {
		if err := m.Appearance.check(); err != nil {
			return err
		}
	}
	if c := m.Connection; c != nil {
		if err := CheckURL(c.BaseURL); err != nil {
			return err
		}
		if c.BaseURL == "" {
			m.Connection = nil
		}
	}
	seen := map[string]bool{}
	for _, s := range m.Services {
		if !nameRe.MatchString(s.Name) || s.Title == "" || seen[s.Name] {
			return lang.Errorf("外部系统 %q 的定义不正确", s.Name)
		}
		if err := CheckURL(s.BaseURL); err != nil {
			return err
		}
		seen[s.Name] = true
	}
	clear(seen)
	for i := range m.Blanks {
		b := &m.Blanks[i]
		if b.Options == nil {
			b.Options = []string{}
		}
		if !keyRe.MatchString(b.Key) || b.Label == "" || seen[b.Key] || (b.Default != "" && len(b.Options) > 0 && !slices.Contains(b.Options, b.Default)) {
			return lang.Errorf("填写项 %q 的定义不正确", b.Key)
		}
		seen[b.Key] = true
	}
	return nil
}

func isMemory(n string) bool  { return n == "MEMORY.md" || strings.HasPrefix(n, "memory/") }
func isJournal(n string) bool { return strings.HasPrefix(n, "memory/journal/") }

// out collects the files that may leave, scrubbed once more.
func (h *Home) out(memory bool) map[string][]byte {
	out := map[string][]byte{}
	for n, b := range h.Files {
		if isJournal(n) || (isMemory(n) && !memory) || Refused(n) {
			continue
		}
		if b, _ = scrubFile(n, b); b != nil {
			out[n] = b
		}
	}
	return out
}

func (h *Home) cleanTools() []Tool {
	ts := slices.Clone(h.Tools)
	for i := range ts {
		CleanTool(&ts[i])
	}
	return ts
}

// Package is the content of a .resident file.
func (h *Home) Package(memory bool) map[string][]byte {
	out := h.out(memory)
	out["resident.json"] = indent(h.Manifest)
	if len(h.Automations) > 0 {
		as := slices.Clone(h.Automations)
		for i := range as {
			as[i].Prompt, _ = Scrub(as[i].Prompt, false)
		}
		out["automations.json"] = indent(as)
	}
	if len(h.Tools) > 0 {
		ts := h.cleanTools()
		out["tools.json"] = ServersJSON(ts, func(i, j int) string { return ts[i].Keys[j] })
	}
	for _, a := range h.Actions {
		out["actions/"+a.Name+".json"] = indent(a)
	}
	return out
}

// Folder is the content of a <name>-export folder: only what another app's
// "import from another app" understands.
func (h *Home) Folder(memory bool) map[string][]byte {
	out := h.out(memory)
	for n := range out {
		if strings.HasPrefix(n, "mock/") {
			delete(out, n)
		}
	}
	if len(h.Automations) > 0 {
		out["automations.md"] = []byte(AutomationsMD(h.Automations))
	}
	return out
}

// AutomationsMD lists automations for a person or another app to set up again.
func AutomationsMD(as []Automation) string {
	var b strings.Builder
	b.WriteString("# Automations\n")
	for _, a := range as {
		tz := a.Timezone
		if tz == "" {
			tz = "local"
		}
		prompt, _ := Scrub(a.Prompt, false)
		fence := "```"
		for strings.Contains(prompt, fence) {
			fence += "`"
		}
		when := fmt.Sprintf("- cron: %s\n- timezone: %s\n- missed: %s\n", a.Cron, tz, a.Missed)
		if a.On.Folder != "" {
			when = fmt.Sprintf("- folder: %s\n- match: %s\n", a.On.Folder, a.On.Match)
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n%stext\n%s\n%s\n", a.Name, when, fence, strings.TrimSpace(prompt), fence)
	}
	return b.String()
}

// ReadAutomationsMD reads back what AutomationsMD writes.
func ReadAutomationsMD(s string) (as []Automation, bad int) {
	var a *Automation
	fence := ""
	var body []string
	done := func() {
		if a == nil {
			return
		}
		a.Prompt = strings.Join(body, "\n")
		if a.Check() == nil {
			as = append(as, *a)
		} else {
			bad++
		}
		a, body = nil, nil
	}
	for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n") {
		if fence != "" {
			if l == fence {
				fence = ""
			} else {
				body = append(body, l)
			}
			continue
		}
		if n, ok := strings.CutPrefix(l, "## "); ok {
			done()
			a = &Automation{Name: strings.TrimSpace(n)}
			continue
		}
		if a == nil {
			continue
		}
		if t := strings.TrimLeft(l, "`"); len(l)-len(t) >= 3 {
			fence = l[:len(l)-len(t)]
			continue
		}
		k, v, _ := strings.Cut(strings.TrimPrefix(l, "- "), ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "cron":
			a.Cron = v
		case "folder":
			a.On.Folder = v
		case "match":
			a.On.Match = v
		case "timezone":
			if v != "local" {
				a.Timezone = v
			}
		case "missed":
			a.Missed = v
		}
	}
	done()
	return as, bad
}

// ---- SOUL.md ----

// NewSoul is the smallest useful soul.
func NewSoul(name, purpose string) string {
	return lang.Sprintf("# %s\n\n%s\n\n## How I work\n\n- 完成后立即交付，不确定的事先询问。\n- 区分事实与个人判断。\n\n## Never\n\n- 未完成的事，不说已完成。\n", name, purpose)
}

// SoulName is the first top heading.
func SoulName(soul string) string {
	for _, l := range strings.Split(soul, "\n") {
		if n, ok := strings.CutPrefix(l, "# "); ok {
			return strings.TrimSpace(n)
		}
	}
	return ""
}

// Purpose is the first sentence of the first paragraph.
func Purpose(soul string) string {
	for _, p := range strings.Split(strings.ReplaceAll(soul, "\r\n", "\n"), "\n\n") {
		var ls []string
		for _, l := range strings.Split(strings.TrimSpace(p), "\n") {
			if !strings.HasPrefix(l, "#") && !strings.HasPrefix(l, "<!--") && l != "---" {
				ls = append(ls, strings.TrimSpace(l))
			}
		}
		if s := strings.TrimSpace(strings.Join(ls, " ")); s != "" {
			return firstSentence(s)
		}
	}
	return ""
}

func firstSentence(s string) string {
	for i, r := range s {
		if r == '。' {
			s = s[:i+len("。")]
			break
		}
		if r == '.' && strings.HasPrefix(s[i:], ". ") {
			s = s[:i+1]
			break
		}
	}
	if r := []rune(s); len(r) > 120 {
		s = string(r[:120]) + "…"
	}
	return s
}

// AddHow puts text at the end of the "How I work" section, making one if needed.
func AddHow(soul, text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return soul
	}
	lines := strings.Split(strings.TrimRight(soul, "\n"), "\n")
	at, end := -1, len(lines)
	for i, l := range lines {
		if at >= 0 && (strings.HasPrefix(l, "## ") || strings.HasPrefix(l, "# ")) {
			end = i
			break
		}
		if strings.EqualFold(strings.TrimSpace(l), "## how i work") {
			at = i
		}
	}
	add := "\n" + text + "\n"
	if at < 0 {
		add = "\n## How I work\n" + add
	}
	head := strings.TrimRight(strings.Join(lines[:end], "\n"), "\n")
	tail := strings.Join(lines[end:], "\n")
	return strings.TrimRight(head+"\n"+add+"\n"+tail, "\n") + "\n"
}

// ---- skills ----

// OffDir is where a skill waits while it is switched off. No CLI looks there.
const OffDir = ".skills-off"

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Enabled     bool   `json:"enabled"`
	Problem     string `json:"problem"` // why a CLI may not find it, "" if it will
}

// CheckSkill says what is wrong with the SKILL.md in the folder name.
func CheckSkill(name string, b []byte) error {
	m, _ := FrontMatter(string(b))
	switch n := Text(m, "name"); {
	case len(m) == 0:
		return lang.Errorf("SKILL.md 开头缺少 --- 之间的 name 和 description")
	case n == "":
		return lang.Errorf("SKILL.md 缺少 name，应与文件夹名 %s 一致", name)
	case n != name:
		return lang.Errorf("SKILL.md 中的 name 为 %s，文件夹名为 %s，两者必须一致", n, name)
	case Text(m, "description") == "":
		return lang.Errorf("SKILL.md 缺少 description，居民无法判断何时使用")
	}
	return nil
}

// Skills lists the skills among a home's files.
func Skills(files map[string][]byte) []Skill {
	out := []Skill{}
	for n, b := range files {
		p := strings.Split(n, "/")
		if len(p) == 3 && (p[0] == "skills" || p[0] == OffDir) && p[2] == "SKILL.md" {
			m, body := FrontMatter(string(b))
			d := Text(m, "description")
			if d == "" {
				d = Purpose(body)
			}
			k := Skill{Name: p[1], Description: strings.Join(strings.Fields(d), " "), Enabled: p[0] == "skills"}
			if err := CheckSkill(p[1], b); err != nil {
				k.Problem = err.Error()
			}
			out = append(out, k)
		}
	}
	slices.SortFunc(out, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })
	return out
}

var skillName = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_.-]{0,63}$`)

// FindSkills picks every folder with a SKILL.md out of files and returns them
// as skills/<name>/…. self is the name for a SKILL.md that lies at the top.
func FindSkills(files map[string][]byte, self string) (out map[string][]byte, names, skipped []string) {
	out = map[string][]byte{}
	roots := map[string]string{} // folder -> skill name
	for n := range files {
		if path.Base(n) != "SKILL.md" {
			continue
		}
		dir := path.Dir(n)
		name := path.Base(dir)
		if dir == "." {
			m, _ := FrontMatter(string(files[n]))
			if name = Text(m, "name"); name == "" {
				name = self
			}
		}
		if !skillName.MatchString(name) || strings.HasSuffix(name, ".") || slices.Contains(names, name) {
			skipped = append(skipped, n)
			continue
		}
		roots[dir], names = name, append(names, name)
	}
	for n, b := range files {
		for dir := path.Dir(n); ; dir = path.Dir(dir) {
			if name, ok := roots[dir]; ok {
				rel := n
				if dir != "." {
					rel = strings.TrimPrefix(n, dir+"/")
				}
				if rel == "SKILL.md" {
					b = fixSkill(name, b)
				}
				out["skills/"+name+"/"+rel] = b
				break
			}
			if dir == "." {
				break
			}
		}
	}
	sort.Strings(names)
	sort.Strings(skipped)
	return out, names, skipped
}

// fixSkill makes sure the front matter has a description and the folder's name;
// the CLIs find a skill by these two.
func fixSkill(name string, b []byte) []byte {
	m, body := FrontMatter(string(b))
	desc := Text(m, "description")
	if Text(m, "name") == name && desc != "" {
		return b
	}
	if desc == "" {
		if desc = Purpose(body); desc == "" {
			desc = name
		}
	}
	quote := func(s string) string { q, _ := json.Marshal(s); return string(q) }
	var rest []string
	if len(m) > 0 {
		head, _, _ := strings.Cut(strings.TrimPrefix(strings.ReplaceAll(string(b), "\r\n", "\n"), "---\n"), "\n---\n")
		skip := false
		for _, l := range strings.Split(head, "\n") {
			if indentOf(l) == 0 && strings.TrimSpace(l) != "" {
				k, _ := splitKey(l)
				skip = k == "name" || k == "description"
			}
			if !skip {
				rest = append(rest, l+"\n")
			}
		}
	}
	return []byte("---\nname: " + name + "\ndescription: " + quote(strings.Join(strings.Fields(desc), " ")) + "\n" + strings.Join(rest, "") + "---\n\n" + body)
}

// WriteFolder writes files under dir, which must not exist yet.
func WriteFolder(dir string, files map[string][]byte) error {
	if err := os.Mkdir(dir, 0o755); err != nil {
		return err
	}
	for n, b := range files {
		f := filepath.Join(dir, filepath.FromSlash(n))
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
