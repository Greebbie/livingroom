package executor

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/acptest"
	"github.com/Greebbie/livingroom/internal/pack"
)

func TestMain(m *testing.M) {
	acptest.Main()
	os.Exit(m.Run())
}

// acpRun gives the fake agent a prompt. pick answers what the mode does not.
func acpRun(t *testing.T, e Executor, job Job, pick func(Request) bool) (res Result, steps []string, asked []Request, err error) {
	t.Helper()
	if job.Dir == "" {
		job.Dir = t.TempDir()
	}
	if pick == nil {
		job.Mode = cmp.Or(job.Mode, ModeFull) // nobody is there to answer
	}
	os.MkdirAll(filepath.Join(job.Dir, "outbox"), 0o755)
	job.Step = func(s string) { steps = append(steps, s) }
	job.Ask = func(_ context.Context, q Request) (Answer, error) {
		if Allowed(job.Mode, q, job.Dir, "") { // as the host does
			return Answer{Allow: true}, nil
		}
		asked = append(asked, q)
		return Answer{Allow: pick(q)}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	res, err = e.Run(ctx, job)
	return
}

func TestACPPrompt(t *testing.T) {
	dir := acptest.Install(t, "opencode")
	session := ""
	job := Job{Dir: t.TempDir(), Prompt: "说一句\n第二行", Started: func(s string) { session = s },
		Conn: Conn{Model: "maker/clever", Effort: "high", Key: "sk-secret-model", BaseURL: "https://m.example.com/v1"},
		Tools: []Tool{{pack.Tool{Name: "board", URL: "https://b.example.com/mcp", Keys: []string{"Authorization"}}, []string{"key-1"}},
			{pack.Tool{Name: "shop", Command: "opencode", Args: []string{"-y"}, Keys: []string{"SHOP_KEY"}}, []string{"key-2"}}}}
	res, steps, _, err := acpRun(t, OpenCode(), job, nil)
	if err != nil || res.Text != "写好了。" {
		t.Fatalf("%q %v", res.Text, err)
	}
	if !slices.Contains(steps, "正在读取 MEMORY.md") || !slices.Contains(steps, "正在查看 news.example.com") {
		t.Fatal(steps)
	}
	if res.Usage != (Usage{Cost: 0.5, In: 2000, Out: 100, Cached: 1200, Model: "maker/clever"}) {
		t.Fatalf("%+v", res.Usage)
	}
	log := acptest.Log(dir)
	for _, want := range []string{"start acp\n", `"protocolVersion":1`, `"cwd":"` + job.Dir, `"type":"http"`, `{"name":"Authorization","value":"Bearer key-1"}`,
		`{"name":"SHOP_KEY","value":"key-2"}`, `"configId":"model"`, `"configId":"effort"`, "stdin closed"} {
		if !strings.Contains(log, want) {
			t.Errorf("missing %s in %s", want, log)
		}
	}
	if strings.Contains(log, "sk-secret-model") || strings.Contains(log, `"command":"opencode"`) || strings.Index(log, `"model"`) > strings.Index(log, `"effort"`) {
		t.Fatal(log)
	}

	// Going on takes the session up again, and what is replayed is not said anew.
	for _, caps := range []string{`{"sessionCapabilities":{"resume":{}}}`, `{"loadSession":true}`} {
		acptest.Caps(t, caps)
		res, _, _, err = acpRun(t, OpenCode(), Job{Prompt: "[shell]", Session: session}, nil)
		if err != nil || res.Text != "跑完了，once" || res.Usage.Cost != 0 {
			t.Fatalf("%+v %v", res, err)
		}
	}
	if _, _, _, err = acpRun(t, OpenCode(), Job{Session: "gone"}, nil); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	acptest.Caps(t, `{}`)
	if _, _, _, err = acpRun(t, OpenCode(), Job{Session: session}, nil); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	if _, _, _, err = acpRun(t, OpenCode(), Job{Tools: job.Tools[:1]}, nil); err == nil || !strings.Contains(err.Error(), "board") {
		t.Fatal("a tool the agent cannot reach was left out silently:", err)
	}
}

func TestACPPermission(t *testing.T) {
	acptest.Install(t, "opencode")
	home := t.TempDir()
	pick := false
	run := func(prompt string) (Result, []Request) {
		res, _, asked, err := acpRun(t, OpenCode(), Job{Dir: home, Prompt: prompt, Mode: ModeAsk}, func(Request) bool { return pick })
		if err != nil {
			t.Fatal(prompt, err)
		}
		return res, asked
	}
	made := func() bool { return os.Remove(filepath.Join(home, "shell.txt")) == nil }

	pick = true
	res, asked := run("[shell]")
	if len(asked) != 1 || asked[0].Title != "运行命令" || asked[0].Detail != "echo hi > shell.txt" || !made() || res.Text != "跑完了，once" {
		t.Fatalf("%+v %+v", res, asked)
	}
	key := asked[0].Key
	pick = false
	res, asked = run("[shell]")
	if made() || !strings.HasPrefix(res.Text, "已停在此步骤：运行命令 echo hi") || asked[0].Key != key {
		t.Fatalf("%+v %+v", res, asked)
	}
	// However the agent words its options, yes is the narrowest yes there is.
	pick = true
	res, asked = run("[own words]")
	if res.Text != "a" || len(asked) != 1 || !strings.Contains(asked[0].Detail, "prod") {
		t.Fatalf("%+v %+v", res, asked)
	}
	// The outbox is how it speaks. A path that only looks like it is something else.
	pick = false
	if res, asked = run("[outbox]"); len(asked) != 0 || res.Text != "once" {
		t.Fatalf("%+v %+v", res, asked)
	}
	for _, p := range []string{"[write]", "[escape]"} {
		if res, asked = run(p); len(asked) != 1 || res.Text != "no" {
			t.Fatalf("%s %+v %+v", p, res, asked)
		}
	}
	os.RemoveAll(filepath.Join(home, "outbox"))
	if os.Symlink(t.TempDir(), filepath.Join(home, "outbox")) == nil {
		if _, asked = run("[outbox]"); len(asked) != 1 {
			t.Fatal("wrote through a link without asking")
		}
	}
	// The default lets it edit files. A command still waits for a yes.
	pick = false
	made() // clears what an earlier yes left
	if _, _, asked, err := acpRun(t, OpenCode(), Job{Dir: home, Prompt: "[shell]"}, func(Request) bool { return pick }); err != nil || len(asked) != 1 || made() {
		t.Fatalf("%+v %v", asked, err)
	}
	// Full access: the client picks "once" for everything.
	res, _, asked, err := acpRun(t, OpenCode(), Job{Dir: home, Prompt: "[own words]", Mode: ModeFull}, nil)
	if err != nil || res.Text != "a" || len(asked) != 0 {
		t.Fatal(res, asked, err)
	}
}

func TestACPFailures(t *testing.T) {
	leaveTime, stopTime = 300*time.Millisecond, 300*time.Millisecond
	defer func() { leaveTime, stopTime = 10*time.Second, 3*time.Second }()
	dir := acptest.Install(t, "opencode")
	for prompt, want := range map[string]string{"[die]": "panic: out of luck", "[vanish]": "在完成前停止", "[length]": "长度上限"} {
		if _, _, _, err := acpRun(t, OpenCode(), Job{Prompt: prompt}, nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", prompt, err)
		}
	}
	if res, _, _, err := acpRun(t, OpenCode(), Job{Prompt: "[garbage]", Mode: ModeAsk}, nil); err != nil || res.Text != "都没有吓到它" {
		t.Error(res, err)
	}
	if log := acptest.Log(dir); !strings.Contains(log, `"id":"q-1","error":{"code":-32601`) || !strings.Contains(log, `"id":"q-2","error":{"code":-32602`) {
		t.Error(log)
	}
	if res, _, _, err := acpRun(t, OpenCode(), Job{Prompt: "[stay]"}, nil); err != nil || res.Text != "好了" {
		t.Error("an agent that finished but does not leave:", res, err)
	}
	for _, c := range []struct{ env, want string }{{"ACPTEST_LOGIN", "opencode auth login"}, {"ACPTEST_PROTOCOL", "版本 7"}} {
		t.Setenv(c.env, "1")
		if _, _, _, err := acpRun(t, OpenCode(), Job{Prompt: "x"}, nil); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", c.env, err)
		}
		os.Unsetenv(c.env)
	}
	for _, bad := range []Conn{{Model: "maker/unknown"}, {Model: "plain"}, {Effort: "low"}, {Model: "maker/clever", Effort: "extreme"}} {
		if _, _, _, err := acpRun(t, OpenCode(), Job{Prompt: "x", Conn: bad}, nil); err == nil {
			t.Errorf("ran with %+v", bad)
		}
	}
	checked.Clear()
	acptest.Version(t, "1.17.9")
	if _, _, _, err := acpRun(t, OpenCode(), Job{Prompt: "x"}, nil); err == nil || !strings.Contains(err.Error(), "版本过旧") {
		t.Error(err)
	}
	checked.Clear()
}

// Stopping asks first: the turn is cancelled and an open request answered.
func TestACPCancel(t *testing.T) {
	leaveTime, stopTime = 5*time.Second, 5*time.Second
	defer func() { leaveTime, stopTime = 10*time.Second, 3*time.Second }()
	dir := acptest.Install(t, "opencode")
	for _, prompt := range []string{"[hang]", "[shell]"} {
		ctx, cancel := context.WithCancel(context.Background())
		job := Job{Dir: t.TempDir(), Prompt: prompt, Mode: ModeAsk, Step: func(string) {
			if prompt == "[hang]" {
				cancel()
			}
		}, Ask: func(ctx context.Context, _ Request) (Answer, error) {
			cancel()
			<-ctx.Done()
			return Answer{}, ctx.Err()
		}}
		start := time.Now()
		if _, err := OpenCode().Run(ctx, job); !errors.Is(err, context.Canceled) || time.Since(start) > 4*time.Second {
			t.Fatal(prompt, err, time.Since(start))
		}
	}
	if log := acptest.Log(dir); strings.Count(log, `"method":"session/cancel"`) != 2 || !strings.Contains(log, `{"outcome":{"outcome":"cancelled"}}`) || strings.Count(log, "stdin closed") != 2 {
		t.Fatal(log)
	}
	stopTime = 200 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	if _, err := OpenCode().Run(ctx, Job{Dir: t.TempDir(), Prompt: "[deaf]", Step: func(string) { cancel() }}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestAgentDefinitions(t *testing.T) {
	c, err := OpenCode().(*cli).build(Job{Mode: ModeAsk, Tools: []Tool{{pack.Tool{Name: "board", URL: "https://b.example.com"}, nil}},
		Conn: Conn{Model: "deep-seek/v/4", BaseURL: "https://x.example.com/v1", Key: "sk-3"}})
	cfg := c.set["OPENCODE_CONFIG_CONTENT"]
	if err != nil || strings.Contains(cfg, "sk-3") || c.set["DEEP_SEEK_API_KEY"] != "sk-3" || !strings.Contains(cfg, `"model":"deep-seek/v/4"`) || !strings.Contains(cfg, `"models":{"v/4"`) ||
		!strings.Contains(cfg, `{"action":"*","resource":"*","effect":"ask"}`) {
		t.Fatal(cfg, err)
	}
	c, _ = OpenCode().(*cli).build(Job{Mode: ModeEdits})
	if cfg := c.set["OPENCODE_CONFIG_CONTENT"]; !strings.Contains(cfg, `"permissions":[{"action":"*","resource":"*","effect":"ask"}`) || strings.Contains(cfg, `"shell"`) || !strings.Contains(cfg, `{"action":"external_directory","resource":"*","effect":"ask"}`) {
		t.Fatal(cfg)
	}
	c, _ = OpenCode().(*cli).build(Job{Mode: ModeFull})
	if cfg := c.set["OPENCODE_CONFIG_CONTENT"]; strings.Contains(cfg, `"ask"`) || !strings.Contains(cfg, `"question"`) || strings.Join(c.args, " ") != "acp" {
		t.Fatal(cfg)
	}

	for mode, args := range map[string]string{ModeAsk: "acp", ModeEdits: "acp", ModeFull: "acp --dangerously-skip-permissions"} {
		if c, err := Antigravity().(*cli).build(Job{Mode: mode}); err != nil || strings.Join(c.args, " ") != args {
			t.Fatal(c.args, err)
		}
	}
	log := acptest.Install(t, "agy")
	t.Setenv("ACPTEST_MODES", "1")
	if _, _, _, err := acpRun(t, Antigravity(), Job{Mode: ModeAuto, Prompt: "x"}, nil); err != nil || !strings.Contains(acptest.Log(log), `"configId":"mode"`) || !strings.Contains(acptest.Log(log), `"value":"auto"`) {
		t.Fatal(err, acptest.Log(log))
	}
	// It must not work with other permissions than the owner chose.
	t.Setenv("ACPTEST_MODES", "")
	if _, _, _, err := acpRun(t, Antigravity(), Job{Mode: ModeAuto, Prompt: "x"}, nil); err == nil {
		t.Fatal("went on in some other mode")
	}
	if c, err := Grok().(*cli).build(Job{Mode: ModeFull}); err != nil || strings.Join(c.args, " ") != "agent --no-leader --always-approve stdio" {
		t.Fatal(c.args, err)
	}
	if _, err := Grok().(*cli).build(Job{Mode: ModeFull, Conn: Conn{Key: "sk-5"}}); err == nil {
		t.Fatal("a key it would not use was accepted")
	}

	t.Setenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH", filepath.Join(t.TempDir(), "none.json"))
	c, err = Gemini().(*cli).build(Job{Conn: Conn{Model: "gemini-4-argon", Key: "sk-4"}})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(c.set["GEMINI_CLI_SYSTEM_SETTINGS_PATH"])
	if strings.Join(c.args, " ") != "--acp --approval-mode default -m gemini-4-argon" || c.set["GEMINI_API_KEY"] != "sk-4" || !strings.Contains(string(b), `"selectedType":"gemini-api-key"`) || strings.Contains(string(b), "sk-4") {
		t.Fatal(c.args, string(b))
	}
	c.cleanup()
	if _, err := os.Stat(c.set["GEMINI_CLI_SYSTEM_SETTINGS_PATH"]); err == nil {
		t.Fatal("left a file behind")
	}
	// The same client, another definition.
	acptest.Install(t, "gemini")
	if res, _, _, err := acpRun(t, Gemini(), Job{Prompt: "[shell]"}, nil); err != nil || res.Text != "跑完了，once" {
		t.Fatal(res, err)
	}
	acptest.Install(t, "cursor-agent")
	other := acpAgent{name: "cursor", title: "Cursor", bin: "cursor-agent", args: []string{"--disable-auto-update", "acp"}}.executor()
	if res, _, _, err := acpRun(t, other, Job{Prompt: "[shell]"}, nil); err != nil || res.Text != "跑完了，once" {
		t.Fatal(res, err)
	}
}
