package executor

import (
	"encoding/json"
	"net/url"
	"path"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
)

// Claude runs Claude Code. Flags checked against `claude --help` 2.1.354.
//
// Everything in the home is loaded by the CLI itself: CLAUDE.md, .claude/skills
// and whatever else it knows, next to the owner's own settings, skills and MCP
// servers. Approvals travel over the CLI's own protocol for programs that host
// it: --permission-prompt-tool stdio puts a control_request on stdout and waits
// for the control_response on stdin. "stdio" is not spelled out in --help; it is
// what the vendor's SDK passes, and it was tried against this version.
func Claude() Executor {
	return &cli{name: "claude", title: "Claude Code", build: buildClaude, needsDone: true, about: aboutClaude,
		models: []string{"haiku", "sonnet", "opus", "fable"}, efforts: []string{"low", "medium", "high", "xhigh", "max"}}
}

// claudeAllowed are the rules every resident has: writing to the outbox is how
// it speaks, so that is not something to ask about.
const claudeAllowed = "Edit(/outbox/**)"

func buildClaude(j Job) (command, error) {
	mode := launchOf("claude", j.Mode)
	rules := map[string]any{"allow": []string{claudeAllowed}}
	if mode.by == byHost {
		// Rules that ask come before rules that allow, so that what the owner has
		// allowed Claude Code elsewhere does not count for a resident.
		ask := []string{"Bash", "PowerShell", "Edit", "Write", "NotebookEdit", "WebFetch"}
		for _, t := range j.Tools {
			ask = append(ask, "mcp__"+t.Name)
		}
		rules = map[string]any{"ask": ask}
	}
	first, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": j.Prompt}})
	settings, _ := json.Marshal(map[string]any{"permissions": rules})
	c := command{stdin: string(first) + "\n", talk: true, set: map[string]string{}, args: []string{
		"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--permission-mode", mode.native, "--permission-prompts", "host", "--permission-prompt-tool", "stdio",
		"--settings", string(settings),
		"--disallowedTools", "AskUserQuestion", // questions go to the outbox
	}}
	if j.Session != "" {
		c.args = append(c.args, "--resume", j.Session)
	}
	if len(j.Tools) > 0 {
		// Not tools.json itself: that also lists what is switched off.
		plain := make([]pack.Tool, len(j.Tools))
		for i, t := range j.Tools {
			plain[i] = t.Tool
		}
		c.args = append(c.args, "--mcp-config", string(pack.ServersJSON(plain, KeyVar)))
		toolEnv(j, c.set)
	}
	if j.Conn.Model != "" {
		c.args = append(c.args, "--model", j.Conn.Model)
	}
	if j.Conn.Effort != "" {
		c.args = append(c.args, "--effort", j.Conn.Effort)
	}
	if j.Conn.BaseURL != "" || j.Conn.Key != "" {
		// A key meant for one endpoint must never reach another.
		c.drop = []string{"ANTHROPIC_", "CLAUDE_CODE_OAUTH_TOKEN=", "CLAUDE_CODE_USE_"}
	}
	if j.Conn.BaseURL != "" {
		c.set["ANTHROPIC_BASE_URL"] = j.Conn.BaseURL
		c.set["ANTHROPIC_AUTH_TOKEN"] = j.Conn.Key
		if j.Conn.Model != "" { // compatible endpoints do not know the small default model
			c.set["ANTHROPIC_DEFAULT_HAIKU_MODEL"] = j.Conn.Model
		}
	} else if j.Conn.Key != "" {
		c.set["ANTHROPIC_API_KEY"] = j.Conn.Key
	}
	c.line = func(b []byte, s *stream) { claudeLine(b, s, mode.by == byReview) }
	return c, nil
}

// claudeLine reads one line. review: a request is one its own check held back.
func claudeLine(b []byte, s *stream, review bool) {
	var ev struct {
		Type      string        `json:"type"`
		Subtype   string        `json:"subtype"`
		IsError   bool          `json:"is_error"`
		Result    string        `json:"result"`
		Errors    []string      `json:"errors"`
		Session   string        `json:"session_id"`
		KeyFrom   string        `json:"apiKeySource"`
		Model     string        `json:"model"`
		Cost      float64       `json:"total_cost_usd"`
		Usage     claudeUsage   `json:"usage"`
		Limits    claudeLimits  `json:"rate_limit_info"`
		RequestID string        `json:"request_id"`
		Request   claudeRequest `json:"request"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(b, &ev) != nil {
		return
	}
	switch ev.Type {
	case "system":
		if ev.Subtype == "init" {
			// "none" is a subscription login. The CLI names an amount then too, but
			// nobody is charged it.
			s.usage.Model = ev.Model
			s.usage.Priced = ev.KeyFrom != "" && ev.KeyFrom != "none"
			if s.started != nil {
				s.started(ev.Session)
			}
		}
	case "rate_limit_event":
		s.limited = ev.Limits.rejected()
		s.allowance(ev.Limits.allowance())
	case "control_request":
		if ev.Request.Subtype != "can_use_tool" {
			s.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "error", "request_id": ev.RequestID, "error": "not supported"}})
			return
		}
		q := ev.Request.ask()
		q.Held = review
		s.request(ev.RequestID, q, func(a Answer, err error) {
			if err != nil {
				return
			}
			r := map[string]any{"behavior": "allow", "updatedInput": ev.Request.Input}
			if !a.Allow {
				r = map[string]any{"behavior": "deny", "message": a.Note}
			}
			s.send(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": ev.RequestID, "response": r}})
		})
	case "control_cancel_request":
		s.withdraw(ev.RequestID)
	case "assistant":
		var parts []struct {
			Type  string `json:"type"`
			Name  string `json:"name"`
			Input struct {
				Query    string `json:"query"`
				URL      string `json:"url"`
				FilePath string `json:"file_path"`
				Skill    string `json:"skill"`
			} `json:"input"`
		}
		if json.Unmarshal(ev.Message.Content, &parts) != nil {
			return
		}
		step := Working
		for _, p := range parts {
			if p.Type != "tool_use" {
				continue
			}
			switch p.Name {
			case "WebSearch":
				step = search(p.Input.Query)
			case "WebFetch":
				step = reading(p.Input.URL)
			case "Read":
				step = lang.T("正在读取 ") + base(p.Input.FilePath)
			case "Write", "Edit":
				step = lang.T("正在写入 ") + base(p.Input.FilePath)
			case "Glob", "Grep":
				step = lang.T("正在查找文件")
			case "Bash", "PowerShell":
				step = lang.T("正在使用命令行")
			case "Skill":
				step = lang.T("正在查看技能 ") + clip(p.Input.Skill[strings.LastIndex(p.Input.Skill, ":")+1:], 40)
			default:
				if server, _, ok := strings.Cut(strings.TrimPrefix(p.Name, "mcp__"), "__"); ok {
					step = lang.T("正在使用 ") + clip(server, 40)
				}
			}
		}
		s.step(step)
	case "result":
		s.done = true
		s.hangUp()
		s.usage.Cost, s.usage.Out = ev.Cost, ev.Usage.Out
		s.usage.Cached = ev.Usage.CacheRead
		s.usage.In = ev.Usage.In + ev.Usage.CacheRead + ev.Usage.CacheWrite
		if ev.IsError || (ev.Subtype != "" && ev.Subtype != "success") {
			s.err = clip(ev.Result+strings.Join(ev.Errors, lang.T("；")), 400)
			s.lost = strings.Contains(s.err, "No conversation found")
			if s.err == "" {
				s.err = lang.T("Claude Code 报告失败：") + ev.Subtype
			}
			return
		}
		s.text = ev.Result
	}
}

type claudeUsage struct {
	In         int64 `json:"input_tokens"`
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
	Out        int64 `json:"output_tokens"`
}

type claudeRequest struct {
	Subtype string          `json:"subtype"`
	Tool    string          `json:"tool_name"`
	Input   json.RawMessage `json:"input"`
}

// act is the kind of a tool, by its name.
func (r claudeRequest) act() (Act, []string) {
	var in struct {
		File     string `json:"file_path"`
		Notebook string `json:"notebook_path"`
		Path     string `json:"path"`
	}
	if json.Unmarshal(r.Input, &in) != nil {
		return Unclear, nil
	}
	one := func(p string) []string {
		if p == "" {
			return nil
		}
		return []string{p}
	}
	switch r.Tool {
	case "Bash", "PowerShell":
		return Command, nil
	case "Edit", "MultiEdit", "Write":
		return Edit, one(in.File)
	case "NotebookEdit":
		return Edit, one(in.Notebook)
	case "Read":
		return Read, one(in.File)
	case "Glob", "Grep":
		if in.Path != "" {
			return Read, one(in.Path)
		}
		return Search, nil
	case "WebSearch":
		return Search, nil
	case "WebFetch":
		return Web, nil
	}
	if strings.HasPrefix(r.Tool, "mcp__") {
		return Use, nil
	}
	return Unclear, nil
}

func (r claudeRequest) ask() Request {
	q := Request{Tool: r.Tool, Title: lang.T("使用 ") + clip(r.Tool, 60)}
	q.Act, q.Paths = r.act()
	same := map[string]json.RawMessage{} // the model words the description anew each time
	json.Unmarshal(r.Input, &same)
	delete(same, "description")
	delete(same, "timeout")
	key, _ := json.Marshal(same)
	q.Key = r.Tool + " " + string(key)
	var in struct {
		Command  string `json:"command"`
		FilePath string `json:"file_path"`
		Content  string `json:"content"`
		New      string `json:"new_string"`
		URL      string `json:"url"`
		Query    string `json:"query"`
	}
	json.Unmarshal(r.Input, &in)
	switch {
	case in.Command != "":
		q.Title, q.Detail = lang.T("运行命令"), in.Command
	case in.FilePath != "":
		q.Title, q.Detail = lang.T("写入 ")+base(in.FilePath), strings.TrimSpace(in.FilePath+"\n\n"+excerpt(in.Content+in.New, 1200))
		if r.Tool == "Read" {
			q.Title = lang.T("读取 ") + base(in.FilePath)
		}
	case in.URL != "":
		q.Title, q.Detail = lang.T("打开网页"), in.URL
	case in.Query != "":
		q.Title, q.Detail = lang.T("搜索"), in.Query
	default:
		q.Detail = excerpt(string(r.Input), 1200)
	}
	return q
}

func search(q string) string {
	if q == "" {
		return lang.T("正在搜索")
	}
	return lang.T("正在搜索 ") + clip(q, 24)
}

func reading(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Host != "" {
		return lang.T("正在查看 ") + clip(u.Hostname(), 40)
	}
	return lang.T("正在查看网页")
}

func base(p string) string { return clip(path.Base(strings.ReplaceAll(p, `\`, "/")), 40) }
