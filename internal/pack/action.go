package pack

import (
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

type Service struct {
	Name     string `json:"name"`
	Title    string `json:"title"`
	BaseURL  string `json:"base_url"`
	NeedsKey bool   `json:"needs_key"`
}

type Field struct {
	Label    string `json:"label"`
	Required bool   `json:"required"`
	Hint     string `json:"hint,omitempty"`
	// Type "delivery_file" names a file the resident has delivered. The host
	// replaces it with the real file name before the content is frozen and sets
	// {{delivery_dir}} to the folder that file is in.
	Type string `json:"type,omitempty"`
}

type HTTPStep struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	// Body is a JSON value whose strings are templates, or one string template
	// whose values are JSON-escaped.
	Body json.RawMessage `json:"body,omitempty"`
}

// CmdStep runs a local program without a shell. The service key, if any, is in
// LIVINGROOM_CONN_KEY.
type CmdStep struct {
	Args []string `json:"args"`
}

// ResultSpec says how to read a verify response.
type ResultSpec struct {
	Items        string            `json:"items"` // dotted path to a list or an object; "" is the whole body
	ID           string            `json:"id"`
	URL          string            `json:"url"`
	Match        map[string]string `json:"match,omitempty"` // field -> template an item must equal
	AbsentStatus []int             `json:"absent_status,omitempty"`
}

type Step struct {
	HTTP   *HTTPStep   `json:"http,omitempty"`
	Cmd    *CmdStep    `json:"cmd,omitempty"`
	Result *ResultSpec `json:"result,omitempty"` // verify only
}

// FileAppend appends Text to a file. Root is where the delivery went,
// Path may come from the proposal and can never leave Root.
type FileAppend struct {
	Root string `json:"root"`
	Path string `json:"path"`
	Text string `json:"text"`
}

type Followup struct {
	Name       string      `json:"name"`
	Title      string      `json:"title"`
	FailedText string      `json:"failed_text,omitempty"`
	FileAppend *FileAppend `json:"file_append,omitempty"`
	HTTP       *HTTPStep   `json:"http,omitempty"`
	Cmd        *CmdStep    `json:"cmd,omitempty"`
	Verify     *Step       `json:"verify,omitempty"`
}

// Action is one external operation, executed by the host's own code.
type Action struct {
	Name         string           `json:"name"`
	Title        string           `json:"title"`
	Service      string           `json:"service,omitempty"`
	ConfirmLabel string           `json:"confirm_label,omitempty"`
	DeclineLabel string           `json:"decline_label,omitempty"`
	Done         string           `json:"done,omitempty"` // e.g. Ticket created: {{result.id}}
	Fields       map[string]Field `json:"fields"`
	Preview      []string         `json:"preview"`
	Submit       Step             `json:"submit"`
	Verify       *Step            `json:"verify,omitempty"`
	Followups    []Followup       `json:"followups"`
}

var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,39}$`)
var keyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// ParseAction reads actions/<name>.json and checks it against the declared services.
func ParseAction(name string, b []byte, services []Service) (*Action, error) {
	var a Action
	if err := Strict(b, &a); err != nil {
		return nil, lang.Errorf("actions/%s.json：%w", name, err)
	}
	if a.Name != name {
		return nil, lang.Errorf("actions/%s.json 中的 name 为 %q，与文件名不一致", name, a.Name)
	}
	known := map[string]bool{}
	for _, s := range services {
		known[s.Name] = true
	}
	if err := a.check(map[string]bool{"today": true, "resident": true}, known); err != nil {
		return nil, lang.Errorf("外部操作 %s：%w", name, err)
	}
	return &a, nil
}

// Commands lists the local programs the action would run.
func (a *Action) Commands() []string {
	out := []string{}
	cmd := func(c *CmdStep) {
		if c != nil {
			out = append(out, strings.Join(c.Args, " "))
		}
	}
	cmd(a.Submit.Cmd)
	if a.Verify != nil {
		cmd(a.Verify.Cmd)
	}
	for _, f := range a.Followups {
		cmd(f.Cmd)
		if f.Verify != nil {
			cmd(f.Verify.Cmd)
		}
	}
	return out
}

// URLs lists the addresses the action would reach, as the file has them.
func (a *Action) URLs() []string {
	var out []string
	add := func(s *HTTPStep) {
		if s != nil {
			out = append(out, s.URL)
		}
	}
	add(a.Submit.HTTP)
	if a.Verify != nil {
		add(a.Verify.HTTP)
	}
	for _, f := range a.Followups {
		add(f.HTTP)
		if f.Verify != nil {
			add(f.Verify.HTTP)
		}
	}
	return out
}

func checkURL(s string) error {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return lang.Errorf("地址无效：%q", s)
	}
	if u.User != nil {
		return lang.Errorf("地址中不能包含用户名或密码")
	}
	return nil
}

// CheckURL validates a base URL typed by a person or shipped in a pack.
func CheckURL(s string) error { return checkURL(s) }

func checkNames(known map[string]bool, tmpls ...string) error {
	for _, t := range tmpls {
		for _, n := range Placeholders(t) {
			if !known[n] {
				return lang.Errorf("引用了不存在的 {{%s}}", n)
			}
		}
	}
	return nil
}

func (a *Action) check(base, services map[string]bool) error {
	if !nameRe.MatchString(a.Name) || a.Title == "" {
		return lang.Errorf("必须包含有效的 name 和 title")
	}
	if a.Service != "" && !services[a.Service] {
		return lang.Errorf("未声明外部系统 %q", a.Service)
	}
	known := map[string]bool{"op_id": true}
	for k := range base {
		known[k] = true
	}
	if a.Service != "" {
		known["conn.base"] = true
	}
	if a.Fields == nil {
		a.Fields = map[string]Field{}
	}
	for _, f := range a.Preview {
		if _, ok := a.Fields[f]; !ok {
			a.Fields[f] = Field{Label: f, Required: true}
		}
	}
	hasFile := false
	for f, def := range a.Fields {
		if !keyRe.MatchString(f) || f == "op_id" || base[f] {
			return lang.Errorf("字段名 %q 不可用", f)
		}
		if def.Label == "" {
			def.Label = f
			a.Fields[f] = def
		}
		if def.Type != "" && def.Type != "delivery_file" {
			return lang.Errorf("字段 %s 的 type 无效", f)
		}
		hasFile = hasFile || def.Type != ""
		known[f] = true
	}
	if a.Submit.Result != nil {
		return lang.Errorf("编号只能来自 verify，submit 中不能使用 result")
	}
	if err := checkStep(known, a.Submit.HTTP, a.Submit.Cmd); err != nil {
		return lang.Errorf("submit：%w", err)
	}
	if err := checkVerify(known, a.Verify); err != nil {
		return err
	}
	after := map[string]bool{"result.id": true, "result.url": true}
	for k := range known {
		after[k] = true
	}
	if err := checkNames(after, a.Done); err != nil {
		return err
	}
	seen := map[string]bool{}
	for i := range a.Followups {
		f := &a.Followups[i]
		if !nameRe.MatchString(f.Name) || f.Title == "" || seen[f.Name] {
			return lang.Errorf("后续步骤 %q 的定义不正确", f.Name)
		}
		seen[f.Name] = true
		if fa := f.FileAppend; fa != nil {
			if f.HTTP != nil || f.Cmd != nil || f.Verify != nil || fa.Path == "" || fa.Text == "" {
				return lang.Errorf("后续步骤 %s：file_append 必须单独使用，且包含 path 和 text", f.Name)
			}
			// The root decides where on disk we may write, so no proposed field may be in it.
			roots := map[string]bool{"delivery_dir": hasFile}
			for k := range base {
				roots[k] = true
			}
			if err := checkNames(roots, fa.Root); err != nil {
				return err
			}
			if err := checkNames(after, fa.Path, fa.Text); err != nil {
				return err
			}
			continue
		}
		if err := checkStep(after, f.HTTP, f.Cmd); err != nil {
			return lang.Errorf("后续步骤 %s：%w", f.Name, err)
		}
		if err := checkVerify(after, f.Verify); err != nil {
			return err
		}
	}
	if a.Followups == nil {
		a.Followups = []Followup{}
	}
	return nil
}

func checkVerify(known map[string]bool, v *Step) error {
	if v == nil {
		return nil
	}
	if err := checkStep(known, v.HTTP, v.Cmd); err != nil {
		return lang.Errorf("verify：%w", err)
	}
	if v.Result == nil || v.Result.ID == "" {
		return lang.Errorf("verify 必须包含 result.id，用于指明编号所在字段")
	}
	if v.HTTP != nil && !slices.Contains([]string{"GET", "HEAD", "POST"}, v.HTTP.Method) {
		return lang.Errorf("verify 只能读取，不能使用 %s", v.HTTP.Method)
	}
	for _, t := range v.Result.Match {
		if err := checkNames(known, t); err != nil {
			return err
		}
	}
	return nil
}

func checkStep(known map[string]bool, h *HTTPStep, c *CmdStep) error {
	if (h == nil) == (c == nil) {
		return lang.Errorf("http 和 cmd 必须且只能填写一项")
	}
	if c != nil {
		if len(c.Args) == 0 || len(Placeholders(c.Args[0])) > 0 {
			return lang.Errorf("cmd.args 的第一项必须为固定的程序名")
		}
		return checkNames(known, c.Args...)
	}
	h.Method = strings.ToUpper(h.Method)
	if h.Method == "" || h.URL == "" {
		return lang.Errorf("http 必须包含 method 和 url")
	}
	if err := checkNames(known, h.URL, string(h.Body)); err != nil {
		return err
	}
	// The key may only travel in a header, never in a URL or a body.
	hdr := map[string]bool{"conn.key": known["conn.base"]}
	for k := range known {
		hdr[k] = true
	}
	for k, v := range h.Headers {
		if knownKey.MatchString(v) || (strings.EqualFold(k, "Authorization") || strings.EqualFold(k, "X-API-Key")) && v != "" && !slices.Contains(Placeholders(v), "conn.key") {
			return lang.Errorf("请求头中不能直接填写密钥，请使用 {{conn.key}}")
		}
		if err := checkNames(hdr, v); err != nil {
			return err
		}
	}
	return nil
}
