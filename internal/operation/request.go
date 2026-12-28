package operation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/quiet"
	"github.com/Greebbie/livingroom/internal/store"
)

// outcome of sending something. unknown is the default for anything that is
// not an explicit answer: timeouts, broken connections, 5xx, redirects.
type outcome string

const (
	unknown  outcome = "unknown"
	accepted outcome = "accepted"
	rejected outcome = "rejected"
)

// vars are the values a template may use. key is separate: it is only offered
// to header templates and never frozen, logged or shown.
type vars struct {
	m   map[string]string
	key string
}

func (v vars) with(r *store.Result) vars {
	m := map[string]string{"result.id": "", "result.url": ""}
	for k, x := range v.m {
		m[k] = x
	}
	if r != nil {
		m["result.id"], m["result.url"] = r.ID, r.URL
	}
	return vars{m, v.key}
}

func (v vars) plain(k string) (string, bool) { x, ok := v.m[k]; return x, ok }

func (v vars) header(k string) (string, bool) {
	if k == "conn.key" {
		return v.key, true
	}
	return v.plain(k)
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func (v vars) body(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		out, err := pack.Render(s, v.plain, jsonEscape)
		return []byte(out), err
	}
	// A JSON value: render inside its strings, where escaping keeps it valid.
	out, err := pack.Render(string(raw), v.plain, jsonEscape)
	if err == nil && !json.Valid([]byte(out)) {
		err = lang.Errorf("请求内容不是有效的 JSON")
	}
	return []byte(out), err
}

func (e *Engine) request(ctx context.Context, h *pack.HTTPStep, v vars) (int, []byte, error) {
	u, err := pack.Render(h.URL, v.plain, url.QueryEscape)
	if err != nil {
		return 0, nil, err
	}
	b, err := v.body(h.Body)
	if err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, e.cfg.RequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, h.Method, u, bytes.NewReader(b))
	if err != nil {
		return 0, nil, err
	}
	if len(b) > 0 {
		req.Header.Set("Content-Type", "application/json")
	}
	// Servers that know this header will refuse a duplicate by themselves.
	req.Header.Set("Idempotency-Key", v.m["op_id"])
	for k, t := range h.Headers {
		val, err := pack.Render(t, v.header, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set(k, val)
	}
	// Go may silently resend a request that carries an Idempotency-Key when a
	// reused connection breaks. Without GetBody it cannot; we decide on resends.
	req.GetBody = nil
	res, err := e.client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	out, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	return res.StatusCode, out, err
}

func (e *Engine) command(ctx context.Context, c *pack.CmdStep, v vars) ([]byte, error) {
	args := make([]string, len(c.Args))
	for i, a := range c.Args {
		s, err := pack.Render(a, v.plain, nil)
		if err != nil {
			return nil, err
		}
		args[i] = s
	}
	ctx, cancel := context.WithTimeout(ctx, e.cfg.RequestTimeout)
	defer cancel()
	cmd, err := quiet.Command(ctx, args[0], args[1:]...)
	if err != nil {
		return nil, err
	}
	cmd.Env = append(os.Environ(), "LIVINGROOM_CONN_KEY="+v.key, "LIVINGROOM_OP_ID="+v.m["op_id"])
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil && errb.Len() > 0 {
		err = lang.Errorf("%w：%s", err, clip(errb.String()))
	}
	return out, err
}

func clip(s string) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "")), " ")
	if utf8.RuneCountInString(s) > 160 {
		s = string([]rune(s)[:160]) + "…"
	}
	return s
}

// send performs a submit-like step once and classifies what came back.
func (e *Engine) send(ctx context.Context, h *pack.HTTPStep, c *pack.CmdStep, v vars) (outcome, string) {
	if c != nil {
		if _, err := e.command(ctx, c, v); err != nil {
			if errors.Is(err, exec.ErrNotFound) {
				return rejected, lang.T("本机未找到 ") + c.Args[0]
			}
			if errors.Is(err, quiet.ErrArguments) {
				return rejected, lang.Sprintf("内容中有换行，无法安全地传递给 %s，命令未执行", c.Args[0])
			}
			return unknown, lang.T("命令未正常结束：") + e.scrub(err.Error(), v)
		}
		return accepted, ""
	}
	code, body, err := e.request(ctx, h, v)
	switch {
	case err != nil:
		return unknown, lang.T("未收到对方系统的答复：") + e.scrub(transport(err), v)
	case code >= 200 && code < 300:
		return accepted, ""
	case slices.Contains([]int{400, 401, 403, 404, 405, 410, 413, 415, 422}, code):
		return rejected, lang.Sprintf("对方系统已拒绝（%d%s）%s", code, codeText(code), detail(e.scrub(string(body), v)))
	}
	return unknown, lang.Sprintf("无法根据对方系统的答复确定是否已接收（%d）", code)
}

func codeText(c int) string {
	switch c {
	case 401:
		return lang.T("，密钥无效或已过期")
	case 403:
		return lang.T("，没有权限")
	case 404:
		return lang.T("，地址无效")
	}
	return ""
}

// transport drops the URL from Go's client errors; the reason is enough.
func transport(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		if ue.Timeout() {
			return lang.T("超时")
		}
		err = ue.Err
	}
	return clip(err.Error())
}

// detail pulls a readable sentence out of an error body, if there is one.
func detail(body string) string {
	var m map[string]any
	if json.Unmarshal([]byte(body), &m) == nil {
		for _, k := range []string{"message", "error", "msg", "detail"} {
			if s, ok := m[k].(string); ok && s != "" {
				return lang.T("：") + clip(s)
			}
		}
	}
	return ""
}

func (e *Engine) scrub(s string, v vars) string {
	if v.key != "" {
		s = strings.ReplaceAll(s, v.key, "…")
	}
	return s
}

type found int

const (
	unclear found = iota // could not tell; never a licence to submit again
	present
	absent // the other side explicitly has no such record
)

// look runs a verify step once.
func (e *Engine) look(ctx context.Context, s *pack.Step, v vars) (found, *store.Result, string) {
	var body []byte
	if s.Cmd != nil {
		out, err := e.command(ctx, s.Cmd, v)
		if err != nil {
			return unclear, nil, lang.T("核实命令未正常结束：") + e.scrub(clip(err.Error()), v)
		}
		body = out
	} else {
		code, out, err := e.request(ctx, s.HTTP, v)
		if err != nil {
			return unclear, nil, lang.T("核实时无法连接对方系统：") + e.scrub(transport(err), v)
		}
		if slices.Contains(s.Result.AbsentStatus, code) {
			return absent, nil, ""
		}
		if code < 200 || code > 299 {
			return unclear, nil, lang.Sprintf("核实时对方系统返回 %d%s", code, codeText(code))
		}
		body = out
	}
	return parseLook(s.Result, body, v)
}

func parseLook(spec *pack.ResultSpec, body []byte, v vars) (found, *store.Result, string) {
	const odd = "无法识别核实结果"
	d := json.NewDecoder(bytes.NewReader(body))
	d.UseNumber()
	var doc any
	if d.Decode(&doc) != nil || d.Decode(new(any)) != io.EOF {
		return unclear, nil, lang.T(odd)
	}
	if spec.Items != "" {
		var ok bool
		if doc, ok = dig(doc, spec.Items); !ok {
			return unclear, nil, lang.T(odd) // a missing field is not the same as an empty list
		}
	}
	var items []any
	switch x := doc.(type) {
	case []any:
		items = x
	case map[string]any:
		items = []any{x}
	default:
		return unclear, nil, lang.T(odd)
	}
	if len(items) == 0 {
		return absent, nil, ""
	}
	var hits []store.Result
	for _, it := range items {
		ok := true
		for field, tmpl := range spec.Match {
			want, err := pack.Render(tmpl, v.plain, nil)
			got, has := dig(it, field)
			if err != nil || !has || text(got) != want {
				ok = false
			}
		}
		if !ok {
			continue
		}
		id, _ := dig(it, spec.ID)
		if text(id) == "" {
			return unclear, nil, lang.T(odd)
		}
		r := store.Result{ID: text(id)}
		if spec.URL != "" {
			link, _ := dig(it, spec.URL)
			if pack.CheckURL(text(link)) == nil {
				r.URL = text(link)
			}
		}
		hits = append(hits, r)
	}
	switch len(hits) {
	case 0:
		// The filter was ignored or the list is something else. Not an "absent".
		return unclear, nil, lang.T("核实时对方系统返回了其他记录，无法确定此记录是否存在")
	case 1:
		return present, &hits[0], ""
	}
	return unclear, nil, lang.Sprintf("对方系统中有 %d 条匹配的记录，请前往确认", len(hits))
}

func dig(v any, dotted string) (any, bool) {
	for _, k := range strings.Split(dotted, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = m[k]; !ok {
			return nil, false
		}
	}
	return v, true
}

func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}

// appendFile adds text to an existing file inside root, once: if the text is
// already there it changes nothing, so a retry after a crash is harmless.
func appendFile(rootDir, name, add string) error {
	if !filepath.IsAbs(rootDir) {
		return lang.Errorf("未设置文件夹")
	}
	root, err := os.OpenRoot(rootDir)
	if err != nil {
		return lang.Errorf("无法打开文件夹：%s", rootDir)
	}
	defer root.Close()
	name = filepath.FromSlash(name)
	if !filepath.IsLocal(name) {
		return lang.Errorf("文件不在指定的文件夹中：%s", name)
	}
	old, err := root.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return lang.Errorf("文件不存在：%s", name)
	}
	if err != nil {
		return lang.Errorf("无法读取文件：%s", name)
	}
	add = strings.TrimRight(add, "\n")
	if strings.Contains(strings.ReplaceAll(string(old), "\r\n", "\n"), add) {
		return nil
	}
	if len(old) > 0 && old[len(old)-1] != '\n' {
		add = "\n" + add
	}
	// In Markdown a line of its own needs an empty one before it.
	if len(bytes.TrimSpace(old)) > 0 && strings.EqualFold(filepath.Ext(name), ".md") {
		add = "\n" + add
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return lang.Errorf("无法写入文件：%s", name)
	}
	_, err = f.WriteString(add + "\n")
	if serr := f.Sync(); err == nil {
		err = serr
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return lang.Errorf("无法写入文件：%s", name)
	}
	return nil
}
