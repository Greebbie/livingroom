package executor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/pack"
)

func feed(line func([]byte, *stream), lines string) (*stream, []string) {
	var steps []string
	s := &stream{step: func(x string) { steps = append(steps, x) }}
	readLines(strings.NewReader(lines), func(b []byte) { line(b, s) })
	return s, steps
}

func TestClaudeCommand(t *testing.T) {
	c, err := buildClaude(Job{Prompt: "写一页", Conn: Conn{Model: "deepseek-chat", BaseURL: "https://api.example.com/anthropic", Key: "sk-1"}})
	if err != nil {
		t.Fatal(err)
	}
	var first struct {
		Message struct{ Content string }
	}
	if json.Unmarshal([]byte(c.stdin), &first); first.Message.Content != "写一页" || slices.Contains(c.args, "写一页") {
		t.Fatal("prompt must travel on stdin")
	}
	all := strings.Join(c.args, " ")
	for _, want := range []string{"-p --input-format stream-json --output-format stream-json --verbose", "--permission-mode manual", "--permission-prompt-tool stdio", "--model deepseek-chat"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	// Everything in the home and of the owner is loaded by the CLI itself.
	for _, no := range []string{"sk-1", "--restricted", "--append-system-prompt", "--plugin-dir", "--strict-mcp-config", "--no-session-persistence", "--allowedTools", "--tools"} {
		if strings.Contains(all, no) {
			t.Fatal(no, all)
		}
	}
	for mode, native := range map[string]string{ModeAsk: "manual", ModeEdits: "manual", ModeAuto: "auto", ModeFull: "bypassPermissions"} {
		c, _ := buildClaude(Job{Mode: mode, Session: "s-1"})
		if all := strings.Join(c.args, " "); !strings.Contains(all, "--permission-mode "+native+" ") || !strings.Contains(all, "--resume s-1") {
			t.Error(all)
		}
		// What the owner allows Claude Code elsewhere must not count here.
		if asks := strings.Contains(strings.Join(c.args, " "), `"ask":["Bash"`); asks != (native == "manual") {
			t.Error(mode, all)
		}
	}
	env := environ([]string{"PATH=/bin", "ANTHROPIC_API_KEY=owner", "LIVINGROOM_HOME=/x", "CLAUDECODE=1"}, c.set, c.drop)
	got := strings.Join(env, "\n")
	if strings.Contains(got, "owner") || strings.Contains(got, "LIVINGROOM") || strings.Contains(got, "CLAUDECODE") {
		t.Fatal("inherited something it must not:", got)
	}
	for _, want := range []string{"PATH=/bin", "ANTHROPIC_BASE_URL=https://api.example.com/anthropic", "ANTHROPIC_AUTH_TOKEN=sk-1"} {
		if !slices.Contains(env, want) {
			t.Errorf("missing %s", want)
		}
	}
	// With no connection the CLI keeps its own login.
	c, _ = buildClaude(Job{})
	if env := environ([]string{"ANTHROPIC_API_KEY=owner"}, c.set, c.drop); !slices.Contains(env, "ANTHROPIC_API_KEY=owner") {
		t.Fatal(env)
	}
}

func TestToolsReachEachCLI(t *testing.T) {
	j := Job{Dir: t.TempDir(), Conn: Conn{Effort: "low"}, Tools: []Tool{
		{pack.Tool{Name: "board", URL: "https://b.example.com/mcp", Keys: []string{"Authorization"}}, []string{"key-1"}},
		{pack.Tool{Name: "shop", Command: "npx", Args: []string{"-y", "a b"}, Keys: []string{"SHOP_KEY"}}, []string{"key-2"}}}}
	c, err := buildClaude(j)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(c.args, " ")
	for _, want := range []string{"--mcp-config {", `"Authorization": "${LIVINGROOM_TOOL_0_0}"`, "--effort low"} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in %s", want, all)
		}
	}
	if c.set["LIVINGROOM_TOOL_0_0"] != "Bearer key-1" || c.set["LIVINGROOM_TOOL_1_0"] != "key-2" || strings.Contains(all, "key-") {
		t.Fatal(c.set, all)
	}
	if env := environ([]string{"LIVINGROOM_TOOL_0_0=x"}, c.set, c.drop); !slices.Contains(env, "LIVINGROOM_TOOL_0_0=Bearer key-1") {
		t.Fatal(env)
	}

	c, err = buildCodex(j)
	all = strings.Join(c.args, " ")
	if err != nil || strings.Contains(all, "key-") || c.set["SHOP_KEY"] != "key-2" || !strings.Contains(all, `mcp_servers.shop.args=["-y","a b"]`) ||
		!strings.Contains(all, "mcp_servers.board.env_http_headers.Authorization=LIVINGROOM_TOOL_0_0") || !strings.Contains(all, "model_reasoning_effort=low") || strings.Contains(all, "--ignore-") || !strings.Contains(all, "mcp_servers.shop.default_tools_approval_mode=prompt") {
		t.Fatal(err, all)
	}
	j.Tools[1].Keys[0] = "CODEX_API_KEY"
	if _, err := buildCodex(j); err == nil {
		t.Fatal("a tool's key replaced the login")
	}
}

func TestClaudeStream(t *testing.T) {
	s, steps := feed(claudeTest, `{"type":"system","subtype":"init","cwd":"/w","tools":["Read"],"session_id":"s-9","model":"claude-opus-5-6","apiKeySource":"ANTHROPIC_API_KEY"}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"我先查一下。"}]}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"WebSearch","input":{"query":"谐波减速器 12 月"}}]}}
{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"..."}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"WebFetch","input":{"url":"https://news.example.com/a?b=1"}}]}}
not json
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Write","input":{"file_path":"C:\\w\\brief.md"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"resident:brief"}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__board__add_item","input":{}}]}}
{"type":"result","subtype":"success","is_error":false,"result":"写好了。","total_cost_usd":0.0123,"usage":{"input_tokens":10,"cache_creation_input_tokens":20,"cache_read_input_tokens":30,"output_tokens":4}}
`)
	if s.usage != (Usage{Cost: 0.0123, Priced: true, In: 60, Cached: 30, Out: 4, Model: "claude-opus-5-6"}) {
		t.Fatal(s.usage)
	}
	if sub, _ := feed(claudeTest, `{"type":"system","subtype":"init","apiKeySource":"none"}`); sub.usage.Priced {
		t.Fatal("a subscription is not charged by the run")
	}
	if gone, _ := feed(claudeTest, `{"type":"result","is_error":true,"errors":["No conversation found with session ID: x"]}`); !gone.lost {
		t.Fatal("a lost session was not noticed")
	}
	want := []string{Working, "正在搜索 谐波减速器 12 月", "正在查看 news.example.com", "正在写入 brief.md", "正在查看技能 brief", "正在使用 board"}
	if !slices.Equal(steps, want) || !s.done || s.err != "" || s.text != "写好了。" {
		t.Fatalf("%q %+v", steps, s)
	}
	s, _ = feed(claudeTest, `{"type":"result","subtype":"error_max_turns","is_error":true}`)
	if s.err == "" {
		t.Fatal("error result not reported")
	}
}

func TestCodexCommand(t *testing.T) {
	c, _ := buildCodex(Job{Prompt: "p", Conn: Conn{Key: "sk-2"}})
	if c.args[0] != "app-server" || c.set["CODEX_API_KEY"] != "sk-2" || strings.Contains(c.stdin, `"p"`) {
		t.Fatal(c)
	}
	c, _ = buildCodex(Job{Conn: Conn{Key: "sk-2", BaseURL: "https://m.example.com/v1"}})
	all := strings.Join(c.args, " ")
	if !strings.Contains(all, "model_providers.livingroom.base_url=https://m.example.com/v1") || strings.Contains(all, "sk-2") || c.set["RESIDENT_MODEL_KEY"] != "sk-2" {
		t.Fatal(all)
	}
	// Where the host decides, Codex asks before the sandbox has a say.
	for mode, want := range map[string]string{
		ModeAsk: `"approvalPolicy":"untrusted","approvalsReviewer":"user","cwd":"/w","sandbox":"read-only"`, ModeEdits: `"approvalPolicy":"untrusted","approvalsReviewer":"user","cwd":"/w","sandbox":"read-only"`,
		ModeAuto: `"approvalPolicy":"on-request","approvalsReviewer":"auto_review","cwd":"/w","sandbox":"workspace-write"`,
		ModeFull: `"approvalPolicy":"never","approvalsReviewer":"user","cwd":"/w","sandbox":"danger-full-access"`, "": `"approvalPolicy":"untrusted"`,
	} {
		c, _ := buildCodex(Job{Dir: "/w", Mode: mode})
		if _, in, _ := talk(c.line, nil, `{"id":1,"result":{}}`); !strings.Contains(in.String(), want) {
			t.Errorf("%s: %s", mode, in.String())
		}
	}
}

type line struct {
	bytes.Buffer
	shut bool
}

func (l *line) Close() error { l.shut = true; return nil }

// talk feeds lines one by one and returns what was written back. Every request
// is answered before the next line is read.
func talk(fn func([]byte, *stream), answer func(Request) (Answer, error), lines ...string) (*stream, *line, []Request) {
	var asked []Request
	in := &line{}
	s := &stream{step: func(string) {}, in: in, ctx: context.Background(), open: map[string]context.CancelFunc{},
		ask: func(_ context.Context, q Request) (Answer, error) { asked = append(asked, q); return answer(q) }}
	for _, l := range lines {
		fn([]byte(l), s)
		s.asking.Wait()
	}
	return s, in, asked
}

func TestClaudeAsks(t *testing.T) {
	bash := func(id, note string) string {
		return `{"type":"control_request","request_id":"` + id + `","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"curl x","description":"` + note + `"},
"permission_suggestions":[{"type":"addRules","rules":[{"toolName":"Bash","ruleContent":"curl *"}],"behavior":"allow","destination":"localSettings"},{"type":"setMode","mode":"acceptEdits"}]}}`
	}
	n := 0
	_, in, asked := talk(claudeTest, func(Request) (Answer, error) {
		n++
		return []Answer{{Allow: true}, {Note: "不行"}, {Allow: true}}[n-1], nil
	}, bash("r1", "one"), bash("r2", "another wording"),
		`{"type":"control_request","request_id":"r3","request":{"subtype":"can_use_tool","tool_name":"Write","input":{"file_path":"/w/a.md","content":"hi"}}}`)
	if len(asked) != 3 || asked[0].Detail != "curl x" || asked[0].Act != Command || asked[2].Act != Edit || asked[0].Key != asked[1].Key || asked[2].Title != "写入 a.md" {
		t.Fatalf("%+v", asked)
	}
	out := strings.Split(strings.TrimSpace(in.String()), "\n")
	if len(out) != 3 || !strings.Contains(out[0], `"behavior":"allow"`) || !strings.Contains(out[0], `"updatedInput":{"command":"curl x"`) || !strings.Contains(out[0], `"request_id":"r1"`) ||
		!strings.Contains(out[1], `"behavior":"deny"`) || !strings.Contains(out[1], "不行") {
		t.Fatal(out)
	}
	// "For this run" is remembered by the host; no rule reaches the CLI's settings.
	if strings.Contains(in.String(), "updatedPermissions") {
		t.Fatal(out)
	}
	// Without an answer nothing is said: neither yes nor no.
	if _, in, _ := talk(claudeTest, func(Request) (Answer, error) { return Answer{}, errors.New("stopping") }, bash("r1", "")); in.Len() != 0 {
		t.Fatal(in.String())
	}
	if s, in, _ := talk(claudeTest, nil, `{"type":"result","result":"ok"}`); !in.shut || !s.done {
		t.Fatal("the CLI waits for us to hang up")
	}
}

func TestCodexAsks(t *testing.T) {
	c, err := buildCodex(Job{Dir: "/w", Prompt: "做事", Mode: ModeAsk})
	if err != nil || c.args[0] != "app-server" || !c.talk || strings.Contains(c.stdin, "做事") {
		t.Fatal(c.args, err)
	}
	s, in, asked := talk(c.line, func(q Request) (Answer, error) {
		return Answer{Allow: q.Detail == "echo hi" || Allowed(ModeAsk, q, "/w", "")}, nil
	},
		`{"id":1,"result":{}}`,
		`{"id":2,"result":{"model":"gpt-6.2-sol","thread":{"id":"th-1"}}}`,
		`{"id":3,"result":{"turn":{"id":"tu"}}}`,
		`{"method":"item/commandExecution/requestApproval","id":0,"params":{"itemId":"i1","command":"echo hi","cwd":"/w"}}`,
		`{"method":"item/commandExecution/requestApproval","id":1,"params":{"itemId":"i2","command":"rm x","cwd":"/w"}}`,
		`{"method":"item/started","params":{"item":{"id":"i3","type":"fileChange","changes":[{"path":"/w/outbox/1.json","diff":"+a"}]}}}`,
		`{"method":"item/fileChange/requestApproval","id":2,"params":{"itemId":"i3"}}`,
		`{"method":"item/started","params":{"item":{"id":"i4","type":"fileChange","changes":[{"path":"/w/outbox/2.json","diff":"+a"},{"path":"/w/outbox/../SOUL.md","diff":"+b"}]}}}`,
		`{"method":"item/fileChange/requestApproval","id":3,"params":{"itemId":"i4"}}`,
		`{"method":"thread/tokenUsage/updated","params":{"tokenUsage":{"total":{"inputTokens":900,"outputTokens":90},"last":{"inputTokens":7,"cachedInputTokens":5,"outputTokens":1}}}}`,
		`{"method":"thread/tokenUsage/updated","params":{"tokenUsage":{"last":{"inputTokens":8,"outputTokens":2}}}}`,
		`{"method":"item/completed","params":{"item":{"id":"i5","type":"agentMessage","text":"好了"}}}`,
		`{"method":"turn/completed","params":{"turn":{"status":"completed"}}}`)
	if len(asked) != 4 || asked[3].Title != "修改文件" {
		t.Fatalf("%+v", asked) // the outbox alone needs no asking, together with the soul it does
	}
	if s.text != "好了" || !s.done || s.err != "" || !in.shut || s.usage != (Usage{In: 15, Out: 3, Cached: 5, Model: "gpt-6.2-sol"}) {
		t.Fatalf("%+v", s)
	}
	out := in.String()
	for _, want := range []string{`"method":"thread/start"`, `"sandbox":"read-only"`, `"approvalPolicy":"untrusted"`, `"threadId":"th-1"`, codexSpeak, `{"id":0,"result":{"decision":"accept"}}`,
		`{"id":1,"result":{"decision":"decline"}}`, `{"id":2,"result":{"decision":"accept"}}`, `{"id":3,"result":{"decision":"decline"}}`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %s in %s", want, out)
		}
	}
	// Where nobody is asked there is nothing to explain.
	c, _ = buildCodex(Job{Mode: ModeFull})
	if _, in, _ := talk(c.line, nil, `{"id":1,"result":{}}`, `{"id":2,"result":{"thread":{"id":"th-1"}}}`); strings.Contains(in.String(), codexSpeak) || !strings.Contains(in.String(), "turn/start") {
		t.Fatal(in.String())
	}
	c, _ = buildCodex(Job{Mode: ModeAsk, Session: "th-1"})
	if s, in, _ := talk(c.line, nil, `{"id":1,"result":{}}`, `{"id":2,"error":{"message":"no rollout found"}}`); !s.lost || !strings.Contains(in.String(), "thread/resume") {
		t.Fatalf("%+v", s)
	}
}

// A whole process: what it starts ends with it, and it is asked over its stdin.
func TestProcessIsAskedAndEnded(t *testing.T) {
	sh, err := os.Stat("/bin/sh")
	if err != nil || sh.IsDir() {
		t.Skip("needs a shell")
	}
	bin, home := t.TempDir(), t.TempDir()
	script := `#!/bin/sh
read first
echo '{"type":"system","subtype":"init","session_id":"s-1","apiKeySource":"none"}'
echo '{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"x"}}}'
read answer
case "$answer" in *allow*) ;; *) exit 3 ;; esac
if [ -f hang ]; then sleep 600 & echo $! > child; echo '{"type":"assistant","message":{"content":[{"type":"text"}]}}'; wait; fi
echo '{"type":"result","result":"done"}'
cat > /dev/null
`
	os.WriteFile(filepath.Join(bin, "claude"), []byte(script), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	job := Job{Dir: home, Prompt: "p", Step: func(string) {}, Ask: func(context.Context, Request) (Answer, error) { return Answer{Allow: true}, nil }}
	if res, err := Claude().Run(context.Background(), job); err != nil || res.Text != "done" {
		t.Fatal(res, err)
	}
	os.WriteFile(filepath.Join(home, "hang"), nil, 0o600)
	ctx, cancel := context.WithCancel(context.Background())
	job.Step = func(string) { cancel() }
	if _, err := Claude().Run(ctx, job); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	pid, _ := os.ReadFile(filepath.Join(home, "child"))
	for range 100 {
		if exec.Command("kill", "-0", strings.TrimSpace(string(pid))).Run() != nil {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("what the CLI had started is still running")
}

// A made-up Codex that fails the way the real one does on Windows when its desktop
// app started LivingRoom, and that otherwise says what it was answered.
func TestCodexAsAProcess(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs a shell")
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "codex"), []byte(`#!/bin/sh
[ "$1" = app-server ] || exit 9
read l; echo '{"id":1,"result":{}}'
read l; read l; echo '{"id":2,"result":{"thread":{"id":"th"}}}'
read l; echo '{"id":3,"result":{}}'
echo '{"method":"item/commandExecution/requestApproval","id":41,"params":{"itemId":"a","command":"first","cwd":"/w"}}'
read one
echo '{"method":"item/commandExecution/requestApproval","id":"x-42","params":{"itemId":"b","command":"second","cwd":"/w"}}'
read two
if [ -n "$CODEX_WINDOWS_REGISTERED_CORE$Codex_Windows_Sandbox_Package_Family" ]; then
echo '{"method":"item/completed","params":{"item":{"id":"a","type":"commandExecution","status":"failed","exitCode":-1,"durationMs":0,"aggregatedOutput":"no package identity"}}}'
fi
printf '{"method":"item/completed","params":{"item":{"type":"agentMessage","text":"%s"}}}\n' "$(echo "$one $two $CODEX_HOME $CODEX_API_KEY $OPENAI_BASE_URL" | tr -d '"')"
echo '{"method":"turn/completed","params":{"turn":{"status":"completed"}}}'
cat > /dev/null
`), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	for k, v := range map[string]string{"CODEX_WINDOWS_REGISTERED_CORE": "1", "Codex_Windows_Sandbox_Package_Family": "OpenAI.Codex", "CODEX_HOME": "/their/codex", "CODEX_API_KEY": "their-key", "OPENAI_BASE_URL": "their-url"} {
		t.Setenv(k, v)
	}
	job := Job{Dir: t.TempDir(), Mode: ModeAsk, Step: func(string) {}, Ask: func(_ context.Context, q Request) (Answer, error) { return Answer{Allow: q.Detail == "first"}, nil }}
	const answers = "{id:41,result:{decision:accept}} {id:x-42,result:{decision:decline}} /their/codex"
	if res, err := Codex().Run(context.Background(), job); err != nil || res.Trouble != "" || res.Text != answers+" their-key their-url" {
		t.Fatal(res, err)
	}
	job.Conn = Conn{Key: "own-key"}
	if res, err := Codex().Run(context.Background(), job); err != nil || res.Text != answers+" own-key" {
		t.Fatal(res, err)
	}
}

func TestCodexSaysWhatDidNotStart(t *testing.T) {
	item := func(status string, exit, took int, out string) string {
		return fmt.Sprintf(`{"method":"item/completed","params":{"item":{"type":"commandExecution","status":%q,"exitCode":%d,"durationMs":%d,"aggregatedOutput":%q}}}`, status, exit, took, out)
	}
	const why = "Failed to create unified exec process: registered Core process has no package identity"
	for _, x := range []struct {
		want  string
		lines []string
	}{
		{why, []string{item("failed", -1, 0, why)}},
		{"", []string{item("failed", -1, 0, why), item("completed", 0, 12, "ok")}}, // it went on
		{"", []string{item("failed", 1, 40, "Access is denied")}},                  // it ran, and said no itself
		{"", []string{`{"method":"item/completed","params":{"item":{"type":"commandExecution","status":"declined"}}}`}},
	} {
		c, _ := buildCodex(Job{})
		if s, _, _ := talk(c.line, nil, x.lines...); s.trouble != x.want {
			t.Errorf("%q for %s", s.trouble, x.lines)
		}
	}
}

// What a resident is asked to do goes in through stdin. A command line would be
// read by cmd.exe where npm installed the CLI.
func TestPromptIsNeverAnArgument(t *testing.T) {
	const prompt = "say \"hi\" & calc\n%PATH%"
	for _, e := range All("") {
		c := e.(*cli)
		for _, mode := range []string{ModeAsk, ModeEdits, ModeAuto, ModeFull} {
			spec, err := c.build(Job{Prompt: prompt, Mode: mode, Dir: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if spec.cleanup != nil {
				spec.cleanup()
			}
			if all := strings.Join(spec.args, " "); !spec.talk || strings.Contains(all, "calc") || strings.ContainsAny(all, "\r\n") {
				t.Error(c.name, spec.args)
			}
		}
	}
}

func claudeTest(b []byte, s *stream) { claudeLine(b, s, false) }
