package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/quiet"
)

// The Agent Client Protocol, version 1: JSON-RPC 2.0, one message per line on
// the agent's stdin and stdout. https://agentclientprotocol.com
//
// We are a client that offers nothing: no file system and no terminal, so the
// agent uses its own. What is left is one conversation per process: initialize,
// open or take up a session, set the model, one prompt, hang up.

// acpAgent is what is particular about one agent. A new one is a value of this
// type and nothing else.
type acpAgent struct {
	name, title string
	bin         string            // the program, if it is not called name
	args        []string          // what makes it speak ACP on stdio
	env         map[string]string // always set
	min         string            // oldest version known to do so
	models      []string
	efforts     []string
	choosesMode bool // the mode is a setting of the session
	// setup hands over what the protocol has no place for: the key, the address,
	// the rules for asking. nil if there is nothing.
	setup func(Job, *command) error
	login string // how a person logs in to it
}

func (a acpAgent) executor() Executor {
	if a.models == nil {
		a.models = []string{}
	}
	if a.efforts == nil {
		a.efforts = []string{}
	}
	return &cli{name: a.name, title: a.title, bin: a.bin, min: a.min, build: a.build, needsDone: true,
		models: a.models, efforts: a.efforts}
}

func (a acpAgent) build(j Job) (command, error) {
	c := command{args: slices.Clone(a.args), set: map[string]string{}, talk: true}
	for k, v := range a.env {
		c.set[k] = v
	}
	t := &acpTalk{agent: a, job: j, calls: map[string]*acpCall{}, waiting: map[string]func(json.RawMessage, *acpError, *stream){}}
	for _, x := range j.Tools {
		s, err := acpServer(j.Dir, x)
		if err != nil {
			return c, err
		}
		t.servers = append(t.servers, s)
	}
	if a.setup != nil {
		if err := a.setup(j, &c); err != nil {
			return c, err
		}
	}
	first, _ := json.Marshal(t.request("initialize", map[string]any{
		"protocolVersion": 1, "clientCapabilities": map[string]any{},
		"clientInfo": map[string]string{"name": "livingroom", "title": "LivingRoom", "version": "1"},
	}, t.initialized))
	c.stdin, c.line, c.stop = string(first)+"\n", t.line, t.stop
	return c, nil
}

// acpServer describes a tool. The keys travel over the pipe and nowhere else.
func acpServer(dir string, t Tool) (map[string]any, error) {
	vals := []map[string]string{}
	for i, k := range t.Keys {
		vals = append(vals, map[string]string{"name": k, "value": t.value(i)})
	}
	if t.URL != "" {
		return map[string]any{"type": "http", "name": t.Name, "url": t.URL, "headers": vals}, nil
	}
	bin := t.Command // the protocol wants an absolute path
	if strings.ContainsAny(bin, `/\`) && !filepath.IsAbs(bin) {
		bin = filepath.Join(dir, bin)
	}
	bin, err := exec.LookPath(bin)
	if err == nil {
		bin, err = filepath.Abs(bin)
	}
	if err != nil {
		return nil, lang.Errorf("未找到工具 %s 所需的程序：%s", t.Name, t.Command)
	}
	return map[string]any{"name": t.Name, "command": bin, "args": append([]string{}, t.Args...), "env": vals}, nil
}

type acpMessage struct {
	V      string          `json:"jsonrpc"`
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Params any             `json:"params,omitempty"`
	Result any             `json:"result,omitempty"`
	Error  *acpError       `json:"error,omitempty"`
}

type acpError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

const (
	acpNoMethod  = -32601
	acpBadParams = -32602
	acpLogin     = -32000
	acpNotFound  = -32002
)

// acpTalk is the conversation with one process. Everything but the answers to
// permission requests happens on the goroutine that reads the agent's output.
type acpTalk struct {
	agent   acpAgent
	job     Job
	servers []map[string]any

	last    int
	waiting map[string]func(json.RawMessage, *acpError, *stream) // our requests by id

	session  string
	fresh    bool // not a session taken up again
	prompted bool // what comes before is history being replayed
	calls    map[string]*acpCall
	options  []acpOption
	segment  string // the message being received
	said     strings.Builder
	refused  string // the last thing the person said no to
	cost     float64
}

type acpCall struct {
	ID        string          `json:"toolCallId"`
	Name      string          `json:"name"`
	Title     string          `json:"title"`
	Kind      string          `json:"kind"`
	Input     json.RawMessage `json:"rawInput"`
	Locations []struct {
		Path string `json:"path"`
	} `json:"locations"`
	Content []struct {
		Type    string `json:"type"`
		Path    string `json:"path"`
		New     string `json:"newText"`
		Content struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"content"`
	odd json.RawMessage // the last thing said about it that we could not read
}

// acpOption is a setting of a session. Its choices may come in groups.
type acpOption struct {
	ID       string `json:"id"`
	Category string `json:"category"`
	Current  any    `json:"currentValue"`
	Options  []struct {
		Value   string `json:"value"`
		Options []struct {
			Value string `json:"value"`
		} `json:"options"`
	} `json:"options"`
}

func (o acpOption) has(v string) bool {
	for _, x := range o.Options {
		if x.Value == v {
			return true
		}
		for _, y := range x.Options {
			if y.Value == v {
				return true
			}
		}
	}
	return false
}

func (t *acpTalk) request(method string, params any, then func(json.RawMessage, *acpError, *stream)) acpMessage {
	t.last++
	id := strconv.Itoa(t.last)
	t.waiting[id] = then
	return acpMessage{V: "2.0", ID: json.RawMessage(id), Method: method, Params: params}
}

func (t *acpTalk) call(s *stream, method string, params any, then func(json.RawMessage, *acpError, *stream)) {
	s.send(t.request(method, params, then))
}

// fail ends the conversation with a reason a person can read.
func (t *acpTalk) fail(s *stream, format string, args ...any) {
	s.err = clip(lang.Sprintf(format, args...), 400)
	s.hangUp()
}

func (t *acpTalk) failed(s *stream, e *acpError) {
	switch {
	case e.Code == acpLogin:
		t.fail(s, "%s 尚未登录。%s，或在设置中指定连接", t.agent.title, lang.T(t.agent.login))
	case e.Message == "":
		t.fail(s, "%s 报告错误（%d）", t.agent.title, e.Code)
	default:
		t.fail(s, "%s：%s", t.agent.title, e.Message)
	}
}

func (t *acpTalk) line(b []byte, s *stream) {
	var ev struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
		Result json.RawMessage `json:"result"`
		Error  *acpError       `json:"error"`
	}
	if json.Unmarshal(b, &ev) != nil {
		return // some agents let a stray line slip onto stdout
	}
	isRequest := len(ev.ID) > 0 && !bytes.Equal(ev.ID, []byte("null"))
	switch ev.Method {
	case "":
		then := t.waiting[string(ev.ID)]
		if delete(t.waiting, string(ev.ID)); then != nil {
			then(ev.Result, ev.Error, s)
		}
	case "session/update":
		t.update(ev.Params, s)
	case "session/request_permission":
		if isRequest {
			t.permission(ev.ID, ev.Params, s)
		}
	case "$/cancel_request":
		var p struct {
			ID json.RawMessage `json:"requestId"`
		}
		json.Unmarshal(ev.Params, &p)
		s.withdraw(string(p.ID))
	default:
		if isRequest {
			s.send(acpMessage{V: "2.0", ID: ev.ID, Error: &acpError{Code: acpNoMethod, Message: "method not found: " + ev.Method}})
		}
	}
}

func (t *acpTalk) initialized(res json.RawMessage, e *acpError, s *stream) {
	var r struct {
		Version      int `json:"protocolVersion"`
		Capabilities struct {
			Load bool `json:"loadSession"`
			MCP  struct {
				HTTP bool `json:"http"`
			} `json:"mcpCapabilities"`
			Session struct {
				Resume *struct{} `json:"resume"`
			} `json:"sessionCapabilities"`
		} `json:"agentCapabilities"`
	}
	if e != nil {
		t.failed(s, e)
		return
	}
	if json.Unmarshal(res, &r) != nil || r.Version != 1 {
		t.fail(s, "%s 与 LivingRoom 的协议版本不兼容（对方为版本 %d，此处仅支持版本 1）", t.agent.title, r.Version)
		return
	}
	for _, x := range t.servers {
		if x["type"] == "http" && !r.Capabilities.MCP.HTTP {
			t.fail(s, "%s 不支持通过网址连接的工具（%s）", t.agent.title, x["name"])
			return
		}
	}
	p := map[string]any{"cwd": t.job.Dir, "mcpServers": append([]map[string]any{}, t.servers...)}
	method := "session/new"
	if t.job.Session != "" {
		switch p["sessionId"] = t.job.Session; {
		case r.Capabilities.Session.Resume != nil:
			method = "session/resume"
		case r.Capabilities.Load:
			method = "session/load"
		default:
			s.lost = true
			s.hangUp()
			return
		}
	}
	t.call(s, method, p, t.opened)
}

func (t *acpTalk) opened(res json.RawMessage, e *acpError, s *stream) {
	var r struct {
		ID      string      `json:"sessionId"`
		Options []acpOption `json:"configOptions"`
	}
	if e != nil {
		// The protocol has a code for a session that is gone; not every agent uses it.
		if t.job.Session != "" && (e.Code == acpNotFound || (e.Code != acpLogin && strings.Contains(strings.ToLower(e.Message), "not found"))) {
			s.lost = true
			s.hangUp()
			return
		}
		t.failed(s, e)
		return
	}
	json.Unmarshal(res, &r)
	if t.session = t.job.Session; t.session == "" {
		t.session, t.fresh = r.ID, true
	}
	if t.session == "" {
		t.fail(s, "%s 未能建立会话", t.agent.title)
		return
	}
	s.mu.Lock()
	s.session = t.session
	s.mu.Unlock()
	if s.started != nil {
		s.started(t.session)
	}
	t.options = r.Options
	t.configure(s, []string{"mode", "model", "thought_level"})
}

// configure sets what the job asks for, one after the other: the choice of
// model decides which efforts there are.
func (t *acpTalk) configure(s *stream, rest []string) {
	for i, category := range rest {
		want, what := t.job.Conn.Model, lang.T("模型")
		switch category {
		case "thought_level":
			want, what = t.job.Conn.Effort, lang.T("思考深度")
		case "mode":
			want, what = "", lang.T("权限")
			if l := launchOf(t.agent.name, t.job.Mode); t.agent.choosesMode && l.by != byEngine {
				want = l.native
			}
		}
		at := slices.IndexFunc(t.options, func(o acpOption) bool { return o.Category == category })
		if want == "" || (at >= 0 && t.options[at].Current == want) {
			continue
		}
		if at < 0 && category == "mode" { // taken up again, a session may not list its settings
			t.call(s, "session/set_mode", map[string]string{"sessionId": t.session, "modeId": want}, func(_ json.RawMessage, e *acpError, s *stream) {
				if e != nil {
					t.failed(s, e)
					return
				}
				t.configure(s, rest[i+1:])
			})
			return
		}
		if at < 0 {
			if category == "thought_level" {
				t.fail(s, "此模型不支持调整思考深度，请在设置中改回默认")
				return
			}
			continue // it was told in another way, see setup
		}
		if !t.options[at].has(want) {
			t.fail(s, "%s 不支持此%s：%s", t.agent.title, what, want)
			return
		}
		t.call(s, "session/set_config_option", map[string]any{"sessionId": t.session, "configId": t.options[at].ID, "value": want},
			func(res json.RawMessage, e *acpError, s *stream) {
				if e != nil {
					t.failed(s, e)
					return
				}
				var r struct {
					Options []acpOption `json:"configOptions"`
				}
				if json.Unmarshal(res, &r) == nil && r.Options != nil {
					t.options = r.Options
				}
				t.configure(s, rest[i+1:])
			})
		return
	}
	if s.usage.Model = t.job.Conn.Model; s.usage.Model == "" {
		for _, o := range t.options {
			if v, ok := o.Current.(string); ok && o.Category == "model" {
				s.usage.Model = v
			}
		}
	}
	t.prompted = true
	t.call(s, "session/prompt", map[string]any{"sessionId": t.session, "prompt": []any{map[string]string{"type": "text", "text": t.job.Prompt}}}, t.ended)
}

func (t *acpTalk) ended(res json.RawMessage, e *acpError, s *stream) {
	if e != nil {
		t.failed(s, e)
		return
	}
	var r struct {
		Reason string `json:"stopReason"`
		Usage  struct {
			In         int64 `json:"inputTokens"`
			Out        int64 `json:"outputTokens"`
			Total      int64 `json:"totalTokens"`
			CacheRead  int64 `json:"cachedReadTokens"`
			CacheWrite int64 `json:"cachedWriteTokens"`
			Thought    int64 `json:"thoughtTokens"`
		} `json:"usage"`
		Meta struct {
			Quota struct {
				Models []struct {
					Model string `json:"model"`
				} `json:"model_usage"`
			} `json:"quota"`
		} `json:"_meta"`
	}
	json.Unmarshal(res, &r)
	u := r.Usage
	s.usage.In, s.usage.Out, s.usage.Cached = u.In, u.Out+u.Thought, u.CacheRead
	// The protocol does not say whether inputTokens includes the cached ones, and
	// agents differ. The total gives it away.
	if cached := u.CacheRead + u.CacheWrite; cached > u.In || (cached > 0 && u.Total >= u.In+u.Out+cached) {
		s.usage.In += cached
	}
	if t.fresh { // otherwise it covers what came before as well
		s.usage.Cost = t.cost
	}
	if m := r.Meta.Quota.Models; len(m) > 0 && m[0].Model != "" {
		s.usage.Model = m[0].Model
	}
	s.text = t.said.String()
	s.mu.Lock()
	refused := t.refused
	s.mu.Unlock()
	switch r.Reason {
	case "end_turn":
	case "cancelled":
		if refused == "" {
			t.fail(s, "%s 取消了本次运行", t.agent.title)
			return
		}
	case "max_tokens":
		t.fail(s, "%s 的输出达到长度上限", t.agent.title)
		return
	case "max_turn_requests":
		t.fail(s, "%s 达到单次运行的步数上限", t.agent.title)
		return
	case "refusal":
		t.fail(s, "模型拒绝执行此任务")
		return
	default:
		t.fail(s, "%s 已停止，原因未知：%s", t.agent.title, r.Reason)
		return
	}
	if refused != "" && strings.TrimSpace(s.text) == "" {
		s.text = lang.Sprintf("已停在此步骤：%s。由于未获批准，我没有执行后续步骤。", refused)
	}
	s.done = true
	s.hangUp()
}

// stop asks the agent to end its turn. The requests a person still has in front
// of them are answered "cancelled" as they are withdrawn, see permission.
func (t *acpTalk) stop(s *stream) {
	s.mu.Lock()
	session := s.session
	s.mu.Unlock()
	if session == "" {
		s.hangUp()
		return
	}
	s.send(acpMessage{V: "2.0", Method: "session/cancel", Params: map[string]string{"sessionId": session}})
}

func (t *acpTalk) update(params json.RawMessage, s *stream) {
	var p struct {
		Session string `json:"sessionId"`
		Update  struct {
			Kind    string          `json:"sessionUpdate"`
			Message string          `json:"messageId"`
			Content json.RawMessage `json:"content"`
			Cost    struct {
				Amount   float64 `json:"amount"`
				Currency string  `json:"currency"`
			} `json:"cost"`
			Options []acpOption    `json:"configOptions"`
			Meta    map[string]any `json:"_meta"`
		} `json:"update"`
		Meta map[string]any `json:"_meta"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	_, child := p.Meta["opencode/child-session"]
	if _, inner := p.Update.Meta["opencode/child-session"]; inner || (t.session != "" && p.Session != t.session) {
		child = true
	}
	u := p.Update
	switch u.Kind {
	case "agent_message_chunk":
		var c struct {
			Text string `json:"text"`
		}
		json.Unmarshal(u.Content, &c)
		if !t.prompted || child {
			return
		}
		if u.Message != t.segment { // the last message is the closing one
			t.said.Reset()
			t.segment = u.Message
		}
		if t.said.Len() < 64<<10 {
			t.said.WriteString(c.Text)
		}
		s.step(Working)
	case "tool_call", "tool_call_update":
		var c struct {
			Update json.RawMessage `json:"update"`
		}
		json.Unmarshal(params, &c)
		call := t.merge(c.Update)
		if !t.prompted || call == nil {
			return
		}
		if u.Kind == "tool_call" && !child { // what comes next is a new message, id or not
			t.said.Reset()
		}
		s.step(t.stepOf(call))
	case "agent_thought_chunk", "plan":
		if t.prompted {
			s.step(Working)
		}
	case "usage_update":
		if !child && (u.Cost.Currency == "USD" || u.Cost.Currency == "") {
			t.cost = u.Cost.Amount // of the session so far
		}
	case "config_option_update":
		if !child && u.Options != nil {
			t.options = u.Options
		}
	}
}

// merge adds what an update says about a tool call to what is known of it.
func (t *acpTalk) merge(raw json.RawMessage) *acpCall {
	var id struct {
		ID string `json:"toolCallId"`
	}
	if json.Unmarshal(raw, &id) != nil || id.ID == "" {
		return nil
	}
	c := t.calls[id.ID]
	if c == nil {
		c = &acpCall{}
		t.calls[id.ID] = c
	}
	next := *c
	next.Content, next.Locations = nil, nil // a list replaces the earlier one
	if json.Unmarshal(raw, &next) != nil {
		c.odd = raw // what was known before may no longer be true
		return c
	}
	if next.Content == nil {
		next.Content = c.Content
	}
	if next.Locations == nil {
		next.Locations = c.Locations
	}
	if string(next.Input) == "null" {
		next.Input = c.Input
	}
	*c = next
	return c
}

// acpInput are the fields agents commonly put into rawInput.
type acpInput struct {
	Command  json.RawMessage `json:"command"` // a string, or a list of words
	Code     string          `json:"code"`    // opencode calls MCP tools from small scripts
	Cwd      string          `json:"cwd"`
	Query    string          `json:"query"`
	URL      string          `json:"url"`
	Path     string          `json:"path"`
	FilePath string          `json:"filePath"`
	File     string          `json:"file_path"`
	Absolute string          `json:"absolute_path"`
	Dir      string          `json:"dir_path"`
	Files    json.RawMessage `json:"files"`
	Paths    json.RawMessage `json:"paths"`
	Patch    json.RawMessage `json:"patchText"` // opencode with OpenAI's models: several files in one
	// Only a move means files by these; elsewhere they are lines or text.
	Source      json.RawMessage `json:"source"`
	Destination json.RawMessage `json:"destination"`
	From        json.RawMessage `json:"from"`
	To          json.RawMessage `json:"to"`
}

func (c *acpCall) input() (in acpInput) { json.Unmarshal(c.Input, &in); return }

func (in acpInput) command() string {
	var one string
	if json.Unmarshal(in.Command, &one) == nil {
		return one
	}
	var words []string
	json.Unmarshal(in.Command, &words)
	return strings.Join(words, " ")
}

// patched are the lines of a patch that name a file.
var patched = regexp.MustCompile(`(?m)^\s*\*\*\* (?:(?:Add|Update|Delete) File|Move to): *(.*?)\s*$`)

// names reads one name or a list of them. ok is false for anything else.
func names(raw json.RawMessage) (out []string, ok bool) {
	var one string
	if len(raw) == 0 || string(raw) == "null" {
		return nil, true
	} else if json.Unmarshal(raw, &one) == nil {
		return []string{one}, true
	}
	return out, json.Unmarshal(raw, &out) == nil
}

// paths is every file a call says it touches, wherever it says so. whole is
// false if there is something about it we cannot read, so that there may be more.
func (c *acpCall) paths() (out []string, whole bool) {
	var in acpInput
	whole = c.odd == nil && (len(c.Input) == 0 || json.Unmarshal(c.Input, &in) == nil)
	add := func(ps ...string) {
		for _, p := range ps {
			if p != "" && in.Cwd != "" && !filepath.IsAbs(p) {
				p = in.Cwd + "/" + p // not cleaned: see target
			}
			if p != "" && !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	for _, l := range c.Locations {
		add(l.Path)
	}
	for _, x := range c.Content {
		add(x.Path)
	}
	add(in.Path, in.FilePath, in.File, in.Absolute, in.Dir)
	lists := []json.RawMessage{in.Files, in.Paths}
	if c.Kind == "move" {
		lists = append(lists, in.Source, in.Destination, in.From, in.To)
	}
	for _, raw := range lists {
		ps, ok := names(raw)
		add(ps...)
		whole = whole && ok
	}
	if text, ok := names(in.Patch); !ok || len(text) > 1 {
		whole = false
	} else if len(text) == 1 {
		found := patched.FindAllStringSubmatch(text[0], -1)
		whole = whole && len(found) > 0
		for _, m := range found {
			add(m[1])
		}
	}
	return out, whole && (c.Kind != "move" || len(out) > 1)
}

func (t *acpTalk) stepOf(c *acpCall) string {
	in, file := c.input(), ""
	if p, _ := c.paths(); len(p) > 0 {
		file = " " + base(p[0])
	}
	for _, x := range t.job.Tools {
		if strings.Contains(c.Name, x.Name) {
			return lang.T("正在使用 ") + clip(x.Name, 40)
		}
	}
	switch c.Kind {
	case "read":
		return lang.T("正在读取") + file
	case "edit":
		return lang.T("正在写入") + file
	case "delete":
		return lang.T("正在删除") + file
	case "move":
		return lang.T("正在移动") + file
	case "search":
		if in.Query != "" {
			return search(in.Query)
		}
		return lang.T("正在查找文件")
	case "execute":
		return lang.T("正在使用命令行")
	case "fetch":
		if in.Query != "" {
			return search(in.Query)
		}
		return reading(in.URL)
	}
	return Working
}

// acpChoice is one answer a request can be given.
type acpChoice struct {
	ID   string `json:"optionId"`
	Kind string `json:"kind"`
}

func (t *acpTalk) permission(id, params json.RawMessage, s *stream) {
	var p struct {
		Call    json.RawMessage `json:"toolCall"`
		Options []acpChoice     `json:"options"`
	}
	json.Unmarshal(params, &p)
	c := t.merge(p.Call)
	if c == nil || len(p.Options) == 0 {
		s.send(acpMessage{V: "2.0", ID: id, Error: &acpError{Code: acpBadParams, Message: "toolCall.toolCallId and options are required"}})
		return
	}
	choose := func(kind string) bool { // never one for good: it would outlive the run, where nobody here can take it back
		for _, o := range p.Options {
			if o.Kind == kind {
				s.send(acpMessage{V: "2.0", ID: id, Result: map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": o.ID}}})
				return true
			}
		}
		return false
	}
	cancel := func() {
		s.send(acpMessage{V: "2.0", ID: id, Result: map[string]any{"outcome": map[string]string{"outcome": "cancelled"}}})
	}
	q := c.ask(t.job.Tools)
	q.Held = launchOf(t.agent.name, t.job.Mode).by == byReview
	refuse := func(why string) {
		what := q.Title
		if q.Title == lang.T(runs) || q.Title == lang.T(scripts) {
			what += " " + clip(q.Detail, 120)
		}
		s.mu.Lock()
		t.refused = what + why
		s.mu.Unlock()
		if !choose("reject_once") {
			cancel()
		}
	}
	// opencode and Grok always offer "once". An engine that does not could not be
	// told yes for now only, so nobody is asked a question whose answer would not be kept.
	if !slices.ContainsFunc(p.Options, func(o acpChoice) bool { return o.Kind == "allow_once" }) {
		refuse(lang.T("（运行引擎仅提供永久授权）"))
		return
	}
	s.request(string(id), q, func(a Answer, err error) {
		if err != nil {
			cancel()
		} else if a.Allow {
			choose("allow_once")
		} else {
			refuse("")
		}
	})
}

const (
	runs    = "运行命令" // both are sentences for lang.T
	scripts = "运行脚本"
)

// act is the kind of a call, as far as what it says about itself agrees.
func (c *acpCall) act(tools []Tool) (Act, []string) {
	if c.odd != nil {
		return Unclear, nil
	}
	in := c.input()
	paths, whole := c.paths()
	command := !slices.Contains([]string{"", "null", `""`}, string(in.Command)) || in.Code != ""
	switch c.Kind {
	case "execute":
		return Command, nil
	case "edit", "delete", "move", "read":
		if !whole || command || in.URL != "" {
			return Unclear, nil
		}
		if c.Kind == "read" {
			return Read, paths
		}
		return Edit, paths
	case "fetch":
		if !whole || command {
			return Unclear, nil
		}
		if in.URL != "" {
			return Web, nil
		} else if in.Query != "" {
			return Search, nil
		}
	case "", "other":
		if in.Code != "" && in.command() == "" && len(paths) == 0 {
			return Command, nil
		}
		for _, x := range tools {
			if n := x.Name; strings.HasPrefix(c.Name, n+"_") || strings.HasPrefix(c.Name, "mcp__"+n+"__") {
				return Use, nil
			}
		}
	}
	return Unclear, nil
}

func (c *acpCall) ask(tools []Tool) Request {
	in := c.input()
	paths, _ := c.paths()
	q := Request{Tool: c.Kind, Title: clip(c.Title, 80)}
	q.Act, q.Paths = c.act(tools)
	if q.Act == Use {
		q.Tool = c.Name
	}
	if q.Tool == "" {
		q.Tool = "other"
	}
	text := ""
	for _, x := range c.Content {
		text += x.New + x.Content.Text + "\n"
	}
	name := ""
	if len(paths) > 0 {
		name = " " + base(paths[0])
	}
	switch cmd := in.command(); {
	case c.Kind == "execute" && cmd != "":
		q.Title, q.Detail = lang.T(runs), cmd
	case c.Kind == "execute":
		q.Title, q.Detail = lang.T(runs), strings.TrimSpace(c.Title+"\n"+text)
	case c.Kind == "edit":
		q.Title, q.Detail = lang.T("写入")+name, strings.Join(paths, "\n")+"\n\n"+excerpt(text, 1200)
	case c.Kind == "delete":
		q.Title, q.Detail = lang.T("删除")+name, strings.Join(paths, "\n")
	case c.Kind == "move":
		q.Title, q.Detail = lang.T("移动")+name, strings.Join(paths, "\n")
	case c.Kind == "read":
		q.Title, q.Detail = lang.T("读取")+name, strings.Join(paths, "\n")
	case in.Code != "":
		q.Title, q.Detail = lang.T(scripts), in.Code
	case in.URL != "":
		q.Title, q.Detail = lang.T("打开网页"), in.URL
	default:
		if c.Name != "" {
			q.Title = lang.T("使用 ") + clip(c.Name, 60)
		}
		q.Detail = c.Title + "\n" + strings.Join(paths, "\n") + "\n" + excerpt(string(c.Input)+"\n"+text, 1200)
	}
	if q.Act == Unclear && slices.Contains([]string{"edit", "delete", "move", "read"}, c.Kind) { // the files may not be all there is to it
		q.Detail = strings.Join(paths, "\n") + "\n" + excerpt(string(c.odd)+string(c.Input)+"\n"+text, 1200)
	}
	if q.Detail = strings.TrimSpace(q.Detail); q.Detail == "" {
		q.Detail = c.Title
	}
	if q.Title == "" {
		q.Title = lang.T("使用工具")
	}
	// The same request again must have the same key, however it is worded.
	same := map[string]json.RawMessage{}
	json.Unmarshal(c.Input, &same)
	delete(same, "description")
	delete(same, "timeout")
	key := []any{c.Name, same, paths}
	if len(same) == 0 {
		key = append(key, q.Detail, c.Content)
	}
	b, _ := json.Marshal(key)
	q.Key = string(b)
	return q
}

// ---- versions ----

// checked remembers versions by program, until the file changes.
var checked sync.Map

// recent refuses a CLI that is too old to be spoken to.
func (c *cli) recent(ctx context.Context, bin string) error {
	if c.min == "" {
		return nil
	}
	out, err := c.version(ctx, bin)
	if err != nil {
		return err
	}
	if v := version(out); v == nil || slices.Compare(v, version(c.min)) < 0 {
		return lang.Errorf("%s 版本过旧：需要 %s 或更高版本，本机为 %s", c.Title(), c.min, clip(out, 40))
	}
	return nil
}

// version is what the CLI says to --version, asked once per file.
func (c *cli) version(ctx context.Context, bin string) (string, error) {
	key := bin
	if st, err := os.Stat(bin); err == nil {
		key = fmt.Sprint(bin, st.Size(), st.ModTime().UnixNano())
	}
	if out, ok := checked.Load(key); ok {
		return out.(string), nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd, err := quiet.Command(ctx, bin, "--version")
	if err != nil {
		return "", err
	}
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	if err != nil {
		return "", lang.Errorf("无法获取 %s 的版本（%w）", c.Title(), err)
	}
	checked.Store(key, string(b))
	return string(b), nil
}

// version finds the first number like 1.2.3 in a text.
func version(s string) []int {
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r != '.' && (r < '0' || r > '9') }) {
		parts := strings.Split(f, ".")
		if len(parts) < 3 {
			continue
		}
		var v []int
		for _, p := range parts[:3] {
			n, err := strconv.Atoi(p)
			if err != nil {
				break
			}
			v = append(v, n)
		}
		if len(v) == 3 {
			return v
		}
	}
	return nil
}
