package executor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// Codex runs `codex app-server`, the JSON-RPC protocol behind Codex's own editor
// plugins. Checked against `codex app-server generate-json-schema` 0.178.0. All
// modes go this way, as in Orca: `codex exec` cannot put a question to a person.
func Codex() Executor {
	return &cli{name: "codex", title: "Codex", build: buildCodex, needsDone: true, about: aboutCodex, meter: meterCodex,
		models: []string{}, efforts: []string{"low", "medium", "high", "xhigh"}}
}

// codexSpeak is said where a command has to wait: a resident speaks through files,
// and writing them from the shell would be such a command.
const codexSpeak = "写 outbox/ 里的文件用 apply_patch，不要用命令行：那样不需要批准。"

// toml writes a value for -c. JSON strings and lists of them are valid TOML.
func toml(v any) string { b, _ := json.Marshal(v); return string(b) }

func buildCodex(j Job) (command, error) {
	c := command{set: map[string]string{}}
	conf := []string{
		"-c", "web_search=live",
		"-c", "project_doc_max_bytes=131072", // AGENTS.md holds the soul and the memory
	}
	if launchOf("codex", j.Mode).by == byHost { // also for what the owner has connected to Codex
		conf = append(conf, "-c", "apps._default.default_tools_approval_mode=prompt")
	}
	if j.Conn.Effort != "" {
		conf = append(conf, "-c", "model_reasoning_effort="+j.Conn.Effort)
	}
	for i, t := range j.Tools {
		at := "mcp_servers." + t.Name + "."
		// Left to itself, Codex refuses calls nobody approved.
		conf = append(conf, "-c", at+"default_tools_approval_mode="+map[bool]string{true: "prompt", false: "approve"}[launchOf("codex", j.Mode).by == byHost])
		if t.URL != "" {
			conf = append(conf, "-c", at+"url="+toml(t.URL))
			for k, name := range t.Keys {
				conf = append(conf, "-c", at+"env_http_headers."+name+"="+KeyVar(i, k))
				c.set[KeyVar(i, k)] = t.value(k)
			}
			continue
		}
		conf = append(conf, "-c", at+"command="+toml(t.Command), "-c", at+"args="+toml(t.Args))
		// Codex hands a program variables by name only, so the name is the key's own.
		for k, name := range t.Keys {
			v, up := t.value(k), strings.ToUpper(name)
			if old, ok := c.set[name]; (ok && old != v) || strings.HasPrefix(up, "CODEX_") || strings.HasPrefix(up, "OPENAI_") || up == "PATH" || up == "HOME" {
				return c, lang.Errorf("Codex 无法将 %s 单独提供给工具 %s，请更换运行引擎或关闭此工具", name, t.Name)
			}
			c.set[name] = v
		}
		if len(t.Keys) > 0 {
			conf = append(conf, "-c", at+"env_vars="+toml(t.Keys))
		}
	}
	if j.Conn.Model != "" {
		conf = append(conf, "-c", "model="+toml(j.Conn.Model))
	}
	if j.Conn.BaseURL != "" || j.Conn.Key != "" {
		c.drop = []string{"OPENAI_", "CODEX_API_KEY="}
	}
	if j.Conn.BaseURL != "" {
		conf = append(conf,
			"-c", "model_provider=livingroom",
			"-c", "model_providers.livingroom.name=livingroom",
			"-c", "model_providers.livingroom.base_url="+j.Conn.BaseURL,
			"-c", "model_providers.livingroom.env_key=RESIDENT_MODEL_KEY")
		c.set["RESIDENT_MODEL_KEY"] = j.Conn.Key
	} else if j.Conn.Key != "" {
		c.set["CODEX_API_KEY"] = j.Conn.Key
	}
	t := &codexTalk{job: j, files: map[string][]string{}, diffs: map[string]string{}}
	first, _ := json.Marshal(rpc{ID: 1, Method: "initialize", Params: map[string]any{"clientInfo": map[string]string{"name": "livingroom", "title": "LivingRoom", "version": "0"}}})
	c.args, c.stdin, c.talk, c.line = append([]string{"app-server"}, conf...), string(first)+"\n", true, t.line
	return c, nil
}

// ---- codex app-server ----

type rpc struct {
	ID     any    `json:"id,omitempty"`
	Method string `json:"method,omitempty"`
	Params any    `json:"params,omitempty"`
	Result any    `json:"result,omitempty"`
	Error  any    `json:"error,omitempty"`
}

// codexTalk is one conversation: initialize, open a thread, one turn, hang up.
type codexTalk struct {
	job   Job
	files map[string][]string // item id -> what a file change touches
	diffs map[string]string
}

func (t *codexTalk) line(b []byte, s *stream) {
	var ev struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
		Result struct {
			Thread struct {
				ID string `json:"id"`
			} `json:"thread"`
			Model string `json:"model"`
		} `json:"result"`
		Params json.RawMessage `json:"params"`
	}
	if json.Unmarshal(b, &ev) != nil {
		return
	}
	if ev.Method == "" { // an answer to one of ours
		id := string(ev.ID)
		if ev.Error != nil {
			s.err = clip(ev.Error.Message, 400)
			s.lost = id == "2" && t.job.Session != ""
			s.hangUp()
			return
		}
		switch id {
		case "1":
			s.send(rpc{Method: "initialized"})
			mode := strings.Split(launchOf("codex", t.job.Mode).native, ", ")
			p := map[string]any{"cwd": t.job.Dir, "approvalPolicy": mode[0], "sandbox": mode[1], "approvalsReviewer": mode[2]}
			method := "thread/start"
			if t.job.Session != "" {
				method, p["threadId"] = "thread/resume", t.job.Session
			}
			s.send(rpc{ID: 2, Method: method, Params: p})
		case "2":
			s.usage.Model = ev.Result.Model
			if s.started != nil {
				s.started(ev.Result.Thread.ID)
			}
			in := []any{map[string]string{"type": "text", "text": t.job.Prompt}}
			if launchOf("codex", t.job.Mode).by == byHost {
				in = append(in, map[string]string{"type": "text", "text": lang.T(codexSpeak)})
			}
			s.send(rpc{ID: 3, Method: "turn/start", Params: map[string]any{"threadId": ev.Result.Thread.ID, "input": in}})
		}
		return
	}
	var p struct {
		Item struct {
			ID      string `json:"id"`
			Type    string `json:"type"`
			Text    string `json:"text"`
			Query   string `json:"query"`
			Server  string `json:"server"`
			Status  string `json:"status"`
			Exit    *int   `json:"exitCode"`
			Took    int64  `json:"durationMs"`
			Output  string `json:"aggregatedOutput"`
			Changes []struct {
				Path string `json:"path"`
				Diff string `json:"diff"`
				Kind struct {
					Move     string `json:"move_path"`
					MovePath string `json:"movePath"`
				} `json:"kind"`
			} `json:"changes"`
		} `json:"item"`
		TokenUsage struct {
			Last struct {
				In     int64 `json:"inputTokens"`
				Cached int64 `json:"cachedInputTokens"`
				Out    int64 `json:"outputTokens"`
			} `json:"last"`
		} `json:"tokenUsage"`
		Turn struct {
			Status string `json:"status"`
			Error  *struct {
				Message string          `json:"message"`
				Info    json.RawMessage `json:"codexErrorInfo"` // a word or an object
			} `json:"error"`
		} `json:"turn"`
		Limits    codexLimits     `json:"rateLimits"`
		RequestID json.RawMessage `json:"requestId"`

		ItemID    string          `json:"itemId"`
		GrantRoot string          `json:"grantRoot"`
		Network   json.RawMessage `json:"networkApprovalContext"`
		Meta      struct {
			Kind string `json:"codex_approval_kind"`
			Tool string `json:"tool_name"`
		} `json:"_meta"`
		Command     string          `json:"command"`
		Cwd         string          `json:"cwd"`
		Reason      string          `json:"reason"`
		Message     string          `json:"message"`
		ServerName  string          `json:"serverName"`
		Permissions json.RawMessage `json:"permissions"`
	}
	paramsErr := json.Unmarshal(ev.Params, &p)
	switch ev.Method {
	case "item/started", "item/completed":
		switch p.Item.Type {
		case "webSearch":
			s.step(search(p.Item.Query))
		case "commandExecution":
			s.step(lang.T("正在使用命令行"))
			if x := p.Item.Exit; ev.Method == "item/completed" && x != nil {
				if s.trouble = ""; p.Item.Status == "failed" && *x < 0 && p.Item.Took == 0 {
					s.trouble = clip(p.Item.Output, 400) // it never started, so this is Codex speaking
				}
			}
		case "mcpToolCall":
			s.step(lang.T("正在使用 ") + clip(p.Item.Server, 40))
		case "fileChange":
			if paramsErr != nil {
				// A partial update must not leave an earlier file list in force.
				delete(t.files, p.Item.ID)
				t.diffs[p.Item.ID] = string(ev.Params)
				return
			}
			var paths []string
			diff := ""
			for _, c := range p.Item.Changes {
				paths = append(paths, c.Path)
				name := c.Path
				for _, dest := range []string{c.Kind.Move, c.Kind.MovePath} {
					if dest != "" {
						paths = append(paths, dest)
						name += " → " + dest
					}
				}
				diff += name + "\n" + c.Diff + "\n"
			}
			if len(paths) > 1 { // all of them first: a long change must not push one out of sight
				diff = strings.Join(paths, "\n") + "\n\n" + diff
			}
			if t.files[p.Item.ID] = paths; len(paths) > 0 {
				s.step(lang.T("正在写入 ") + base(paths[0]))
			}
			t.diffs[p.Item.ID] = diff
		case "agentMessage":
			if ev.Method == "item/completed" {
				s.text = p.Item.Text
			}
			s.step(Working)
		}
	case "thread/tokenUsage/updated": // the total would include what came before a resume
		s.usage.In += p.TokenUsage.Last.In
		s.usage.Cached += p.TokenUsage.Last.Cached
		s.usage.Out += p.TokenUsage.Last.Out
	case "account/rateLimits/updated":
		if p.Limits.ID == "" || p.Limits.ID == "codex" { // others belong to a single model
			s.allowance(Allowance{Windows: p.Limits.windows(), Partial: true})
		}
	case "serverRequest/resolved":
		// Also sent after our own answer, when there is nothing left to withdraw.
		s.withdraw(string(p.RequestID))
	case "turn/completed":
		s.done = true
		if p.Turn.Status != "completed" {
			if s.err = lang.T("Codex 报告失败"); p.Turn.Error != nil {
				s.err = clip(p.Turn.Error.Message, 400)
				s.limited = string(p.Turn.Error.Info) == `"usageLimitExceeded"`
			}
		}
		s.hangUp()
	case "item/commandExecution/requestApproval":
		detail, act := p.Command, Command
		network := ""
		if string(p.Network) != "null" {
			network = string(p.Network)
		}
		key := toml([]string{p.Command, p.Cwd, network})
		if paramsErr != nil {
			act, key, detail = Unclear, string(ev.Params), excerpt(string(ev.Params), 1200)
		} else if p.Command == "" || network != "" { // about the network, or something newer than this
			act, detail = Unclear, strings.TrimSpace(p.Command+"\n"+network)
		}
		if p.Reason != "" {
			detail += lang.T("\n\n理由：") + p.Reason
		}
		t.ask(s, ev.ID, Request{Tool: "command", Title: lang.T("运行命令"), Detail: detail, Key: key, Act: act}, decision)
	case "item/fileChange/requestApproval":
		paths := t.files[p.ItemID]
		act := Edit
		key := toml([]string{t.diffs[p.ItemID], p.GrantRoot})
		detail := t.diffs[p.ItemID] + "\n" + p.Reason
		if p.GrantRoot != "" { // more than this one change
			act, detail = Unclear, p.GrantRoot+"\n"+detail
		}
		if paramsErr != nil || len(paths) == 0 {
			act, key = Unclear, string(ev.Params)
		}
		title := lang.T("修改文件")
		if len(paths) == 1 {
			title = lang.T("写入 ") + base(paths[0])
		}
		t.ask(s, ev.ID, Request{Tool: "file", Title: title, Detail: excerpt(detail, 1200), Key: key, Act: act, Paths: paths}, decision)
	case "item/permissions/requestApproval":
		t.ask(s, ev.ID, Request{Tool: "permissions", Title: lang.T("扩大访问范围"), Detail: excerpt(p.Reason+"\n"+string(p.Permissions), 1200), Key: string(p.Permissions)}, func(a Answer) any {
			if a.Allow {
				return map[string]any{"permissions": p.Permissions, "scope": "turn"}
			}
			return map[string]any{"permissions": map[string]any{}, "scope": "turn"}
		})
	case "mcpServer/elicitation/request":
		act := Unclear // a form a tool wants filled in
		if paramsErr == nil && p.Meta.Kind == "mcp_tool_call" && p.ServerName != "" && p.Meta.Tool != "" {
			act = Use
		}
		t.ask(s, ev.ID, Request{Act: act, Tool: "mcp " + toml([]string{p.ServerName, p.Meta.Tool}), Title: lang.T("使用工具 ") + clip(p.ServerName, 40), Detail: excerpt(p.Message, 1200), Key: string(ev.Params)}, func(a Answer) any {
			if a.Allow {
				return map[string]any{"action": "accept", "content": map[string]any{}}
			}
			return map[string]any{"action": "decline"}
		})
	default:
		if len(ev.ID) > 0 { // a request we do not know, such as a form to fill in
			s.send(rpc{ID: ev.ID, Error: map[string]any{"code": -32601, "message": "not supported"}})
		}
	}
}

func decision(a Answer) any {
	d := "decline"
	if a.Allow {
		d = "accept"
	}
	return map[string]string{"decision": d}
}

func (t *codexTalk) ask(s *stream, id json.RawMessage, q Request, result func(Answer) any) {
	q.Held = launchOf("codex", t.job.Mode).by == byReview
	s.request(string(id), q, func(a Answer, err error) {
		if err == nil {
			s.send(rpc{ID: id, Result: result(a)})
		}
	})
}

// inOutbox says whether every path is really inside the outbox of the home dir:
// writing there is how a resident speaks, so nobody is asked about it.
func inOutbox(dir string, paths []string) bool {
	box := filepath.Join(real(dir), "outbox")
	for _, p := range paths {
		rel, err := filepath.Rel(box, target(dir, p))
		if err != nil || rel == "." || !filepath.IsLocal(rel) {
			return false
		}
	}
	return len(paths) > 0
}

// target is where p really leads, seen from home, or "" if that is not certain.
// It must not be cleaned before: .. after a link leads somewhere else than it
// looks. The forms of the other system count too, as engines translate them.
func target(home, p string) string {
	if p == "" || home == "" || slices.Contains(strings.Split(strings.ReplaceAll(p, `\`, "/"), "/"), "..") {
		return ""
	}
	if !filepath.IsAbs(p) {
		if strings.ContainsRune(`~/\`, rune(p[0])) || len(p) > 1 && p[1] == ':' {
			return ""
		}
		p = filepath.Join(home, p)
	}
	return real(p)
}

// real follows the links in p, as far as it exists.
func real(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 || err != nil && !os.IsNotExist(err) {
		return "" // leads nowhere yet, and writing to it would; or nobody can tell
	}
	if d := filepath.Dir(p); d != p {
		if parent := real(d); parent != "" {
			return filepath.Join(parent, filepath.Base(p))
		}
		return ""
	}
	return p
}
