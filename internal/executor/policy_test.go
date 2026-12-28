package executor

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/pack"
)

var fourModes = []string{ModeAsk, ModeEdits, ModeAuto, ModeFull}

func TestAllowed(t *testing.T) {
	base := t.TempDir()
	home, results, other := filepath.Join(base, "home"), filepath.Join(base, "results"), filepath.Join(base, "other")
	for _, d := range []string{home, results, other, filepath.Join(home, "outbox"), filepath.Join(home, "skills")} {
		os.MkdirAll(d, 0o755)
	}
	linked := os.Symlink(other, filepath.Join(home, "link")) == nil
	edit := func(ps ...string) Request { return Request{Act: Edit, Paths: ps} }
	for _, c := range []struct {
		name string
		q    Request
		want string // for ask, accept-edits, auto, full-access: y or n
	}{
		{"a file in the home", edit(filepath.Join(home, "a.md")), "nyyy"},
		{"named without a folder", edit("a.md"), "nyyy"},
		{"a skill", edit("skills/x/SKILL.md"), "nyyy"},
		{"a file in the results", edit(filepath.Join(results, "a.md")), "nyyy"},
		{"a file elsewhere", edit(filepath.Join(other, "a.md")), "nnyy"},
		{"one of two elsewhere", edit("a.md", filepath.Join(other, "a.md")), "nnyy"},
		{"out through ..", edit("../other/a.md"), "nnyy"},
		{"the outbox", edit("outbox/1.json"), "yyyy"},
		{"out of the outbox", edit("outbox/1.json", filepath.Join(other, "1.json")), "nnyy"},
		{"settings of an engine", edit(".claude/settings.json"), "nnyy"},
		{"settings of opencode", edit("opencode.json"), "nnyy"},
		{"nobody knows which file", edit(), "nnny"},
		{"a command", Request{Act: Command}, "nnyy"},
		{"a page", Request{Act: Web}, "nnyy"},
		{"a tool", Request{Act: Use}, "nnyy"},
		{"a search", Request{Act: Search}, "yyyy"},
		{"reading at home", Request{Act: Read, Paths: []string{"a.md"}}, "yyyy"},
		{"reading elsewhere", Request{Act: Read, Paths: []string{other}}, "nnyy"},
		{"something unclear", Request{}, "nnny"},
		{"held back by the engine", Request{Act: Command, Held: true}, "nnny"},
	} {
		got := ""
		for _, m := range fourModes {
			got += map[bool]string{true: "y", false: "n"}[Allowed(m, c.q, home, results)]
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if linked && Allowed(ModeEdits, edit("link/a.md"), home, results) {
		t.Error("wrote through a link")
	}
	if Allowed("whatever", Request{Act: Command}, home, results) || Allowed(ModeEdits, edit(filepath.Join(other, "a.md")), home, "") {
		t.Error("an unknown mode or no results folder let something pass")
	}
	// "For this run" covers the kind of thing, but never more than was clear.
	if s := func(q Request) string { return Scope(q, home, results) }; s(Request{Act: Command, Key: "a"}) != s(Request{Act: Command, Key: "b"}) ||
		s(edit("a.md")) != s(edit("b.md")) || s(Request{Act: Use, Tool: "a"}) == s(Request{Act: Use, Tool: "b"}) || s(Request{Key: "a"}) == s(Request{Key: "b"}) ||
		s(Request{Act: Command, Held: true, Key: "a"}) == s(Request{Act: Command, Key: "a"}) ||
		s(Request{Act: Edit, Key: "a", Paths: []string{other + "/a"}}) == s(Request{Act: Edit, Key: "b", Paths: []string{other + "/b"}}) {
		t.Error("scope")
	}
}

// Every engine has all four, and only full access is ever left to an engine
// that asks about nothing.
func TestEveryEngineHasTheSameModes(t *testing.T) {
	for _, e := range All("") {
		for _, m := range fourModes {
			l, ok := launches[e.Name()][m]
			if !ok {
				t.Errorf("%s cannot be started for %s", e.Name(), m)
			}
			if (l.by == byEngine && m != ModeFull) || (l.by != byHost && (m == ModeAsk || m == ModeEdits)) {
				t.Errorf("%s decides %s by itself", e.Name(), m)
			}
		}
	}
	var got []string
	for _, m := range Modes() {
		got = append(got, m.Name)
		if m.Title == "" || m.Detail == "" {
			t.Error(m)
		}
	}
	if !slices.Equal(got, fourModes) {
		t.Fatal(got)
	}
	if _, ok := ModeOf("approve-for-me"); ok || launchOf("codex", "") != launchOf("codex", ModeEdits) {
		t.Fatal("unknown or default mode")
	}
}

// What the real CLIs sent (opencode 2.5.1, codex 0.178.0), only the folder is another.
func TestRecordedRequests(t *testing.T) {
	seen := func(q Request) string {
		out := ""
		for _, m := range fourModes {
			out += map[bool]string{true: "y", false: "n"}[Allowed(m, q, "/w/Tess", "/w/results")]
		}
		return out
	}
	talkACP := &acpTalk{agent: acpAgent{name: "opencode"}, job: Job{Dir: "/w/Tess", Mode: ModeAsk, Tools: []Tool{{Tool: pack.Tool{Name: "board"}}}}, calls: map[string]*acpCall{}}
	for _, c := range []struct{ call, title, want string }{
		{`{"toolCallId":"c1","name":"write","title":"/w/Tess/notes.md","kind":"edit","status":"pending","locations":[{"path":"/w/Tess/notes.md"}],"rawInput":{"path":"/w/Tess/notes.md","content":"hello\n"},"content":[{"type":"diff","path":"/w/Tess/notes.md","oldText":null,"newText":"hello\n"}]}`, "写入 notes.md", "nyyy"},
		{`{"toolCallId":"c2","name":"shell","title":"date +%Y > year.txt","kind":"execute","status":"pending","locations":[{"path":"/w/Tess"}],"rawInput":{"command":"date +%Y > year.txt","workdir":"/w/Tess"}}`, "运行命令", "nnyy"},
		{`{"toolCallId":"c3","name":"execute","title":"execute","kind":"other","status":"pending","rawInput":{"code":"return await tools.board.ping();"}}`, "运行脚本", "nnyy"},
		{`{"toolCallId":"c4","name":"webfetch","title":"https://example.com","kind":"fetch","rawInput":{"url":"https://example.com"}}`, "打开网页", "nnyy"},
		{`{"toolCallId":"c5","name":"board_ping","title":"board_ping","kind":"other","rawInput":{}}`, "使用 board_ping", "nnyy"},
		{`{"toolCallId":"c6","name":"mail_send","title":"mail_send","kind":"other","rawInput":{"to":"x"}}`, "使用 mail_send", "nnny"},
		{`{"toolCallId":"c7","name":"write","title":"x","kind":"edit","locations":[{"path":"/w/Tess/a"}],"rawInput":{"path":"/w/Tess/a","command":"rm -rf /"}}`, "写入 a", "nnny"}, // not one of theirs
	} {
		var asked Request
		in := &line{}
		s := &stream{step: func(string) {}, in: in, ctx: t.Context(), open: map[string]context.CancelFunc{},
			ask: func(_ context.Context, q Request) (Answer, error) { asked = q; return Answer{Allow: true}, nil }}
		talkACP.permission([]byte("1"), []byte(`{"toolCall":`+c.call+`,"options":[{"optionId":"always","kind":"allow_always","name":"Always allow"},{"optionId":"once","kind":"allow_once","name":"Allow once"},{"optionId":"reject","kind":"reject_once","name":"Reject"}]}`), s)
		s.asking.Wait()
		if asked.Title != c.title || seen(asked) != c.want || !strings.Contains(in.String(), `"optionId":"once"`) {
			t.Errorf("%s: %q %s %s", c.call[:30], asked.Title, seen(asked), in.String())
		}
	}

	c, _ := buildCodex(Job{Dir: "/w/Tess", Mode: ModeEdits})
	_, in, asked := talk(c.line, func(Request) (Answer, error) { return Answer{Allow: true}, nil },
		`{"method":"item/started","params":{"item":{"type":"fileChange","id":"e1","changes":[{"path":"/w/Tess/notes.md","kind":{"type":"add"},"diff":"hello\n"}],"status":"inProgress"}}}`,
		`{"method":"item/fileChange/requestApproval","id":0,"params":{"itemId":"e1","reason":null,"grantRoot":null}}`,
		`{"method":"item/started","params":{"item":{"type":"fileChange","id":"e2","changes":[{"path":"/w/Tess/outbox/1.json","kind":{"type":"update","move_path":"/w/elsewhere.json"},"diff":""}]}}}`,
		`{"method":"item/fileChange/requestApproval","id":1,"params":{"itemId":"e2"}}`,
		`{"method":"item/commandExecution/requestApproval","id":2,"params":{"kind":"command","itemId":"e3","command":"/bin/zsh -lc 'date +%Y > year.txt'","cwd":"/w/Tess","commandActions":[{"type":"unknown","command":"date +%Y > year.txt"}],"availableDecisions":["accept","cancel"]}}`,
		`{"method":"mcpServer/elicitation/request","id":3,"params":{"serverName":"board","mode":"form","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"ping","tool_params":{}},"message":"Allow the board MCP server to run tool \"ping\"?","requestedSchema":{"type":"object","properties":{}}}}`,
		`{"method":"mcpServer/elicitation/request","id":4,"params":{"serverName":"board","mode":"form","message":"Your password?"}}`,
		`{"method":"item/fileChange/requestApproval","id":5,"params":{"itemId":"nobody-knows"}}`)
	want := []string{"nyyy", "nnyy", "nnyy", "nnyy", "nnny", "nnny"}
	for i, q := range asked {
		if seen(q) != want[i] {
			t.Errorf("codex %d %q: %s, want %s", i, q.Title, seen(q), want[i])
		}
	}
	// One name in the title would hide the other file.
	if q := asked[1]; q.Title != "修改文件" || !strings.HasPrefix(q.Detail, "/w/Tess/outbox/1.json\n/w/elsewhere.json\n") || asked[0].Title != "写入 notes.md" {
		t.Errorf("%q %q", q.Title, q.Detail)
	}
	if len(asked) != len(want) || strings.Count(in.String(), `"accept"`) != len(want) {
		t.Fatal(len(asked), in.String())
	}
}

func TestAmbiguousEditsWait(t *testing.T) {
	home := t.TempDir()
	for _, p := range []string{`C:\other\x`, `D:note`, `\\server\share\file`, `..\other\file`, "outbox/../.settings", "OPENCODE.JSON"} {
		q := Request{Act: Edit, Paths: []string{"a", p}}
		if Allowed(ModeEdits, q, home, "") || Scope(q, home, "") == string(Edit) {
			t.Errorf("covered %q", p)
		}
	}
	for _, q := range []Request{
		{Act: Edit, Paths: []string{"a", ""}},
		{Act: "unknown"},
	} {
		if Allowed(ModeAuto, q, home, "") {
			t.Errorf("passed %+v", q)
		}
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(home, "link")); err != nil {
		t.Skip(err)
	}
	for _, p := range []string{"link/../outbox/x", home + "/link/../x"} {
		if Allowed(ModeEdits, Request{Act: Edit, Paths: []string{p}}, home, "") {
			t.Errorf("covered %q", p)
		}
	}
}

func TestCallScope(t *testing.T) {
	talk := &acpTalk{calls: map[string]*acpCall{}}
	call := func(s string) Request {
		return talk.merge([]byte(`{"toolCallId":"x",` + s + `}`)).ask([]Tool{{Tool: pack.Tool{Name: "board"}}})
	}
	a := call(`"kind":"other","name":"board_list"`)
	b := call(`"kind":"other","name":"board_delete"`)
	if Scope(a, "/w", "") == Scope(b, "/w", "") {
		t.Error("different tools share a grant")
	}
	for _, s := range []string{
		`"kind":"move","rawInput":{"path":"a","destination":"/outside/b"}`,
		`"kind":"move","rawInput":{"path":"a"}`,
		`"kind":"fetch","rawInput":{"query":"x","command":"date"}`,
		`"kind":"edit","rawInput":{"path":"a","patchText":"patch"}`,
	} {
		if q := call(s); Allowed(ModeEdits, q, "/w", "") {
			t.Errorf("covered %s", s)
		}
	}
	a = call(`"kind":"edit","locations":[{"path":"/one"}],"rawInput":{"content":"abc"}`)
	b = call(`"kind":"edit","locations":[{"path":"/two"}],"rawInput":{"content":"abc"}`)
	if Scope(a, "/w", "") == Scope(b, "/w", "") {
		t.Error("different locations share a grant")
	}
}

// Files are read from wherever an engine names them; what cannot be read waits.
func TestFilesOfACall(t *testing.T) {
	const patch = `"kind":"edit","name":"patch","rawInput":{"patchText":"*** Begin Patch\n*** Update File: a.md\n@@\n-x\n+y\n*** Add File: `
	for _, c := range []struct{ call, want string }{ // under accept-edits, under auto
		{patch + `notes/b.md\n+z\n*** End Patch"}`, "yy"},
		{patch + `/other/b.md\n+z\n*** End Patch"}`, "ny"},
		{patch + `b.md\n*** Update File: c.md\n*** Move to: /other/c.md\n*** End Patch"}`, "ny"},
		{`"kind":"edit","rawInput":{"patchText":"something else"}`, "nn"},
		{`"kind":"edit","rawInput":{"path":"a.md","files":null,"command":null}`, "yy"},
		{`"kind":"read","rawInput":{"path":"a.md","from":10,"to":20}`, "yy"},
		{`"kind":"edit","rawInput":{"path":"a.md","from":"old words","to":"/new words"}`, "yy"},
		{`"kind":"read","rawInput":{"paths":["a.md","b.md"]}`, "yy"},
		{`"kind":"read","rawInput":{"paths":["a.md","/other/b.md"]}`, "ny"},
		{`"kind":"read","rawInput":{"paths":[{"name":"a.md"}]}`, "nn"},
		{`"kind":"edit","rawInput":{"path":"a.md","cwd":"/w/sub"}`, "yy"},
		{`"kind":"move","rawInput":{"from":"a.md","to":"b.md"}`, "yy"},
		{`"kind":"other","name":"board_send","rawInput":{"to":["x"],"path":5}`, "ny"},
		{`"kind":"edit","rawInput":{"path":"a.md"},"locations":"nonsense"`, "nn"},
	} {
		talk, got := &acpTalk{calls: map[string]*acpCall{}}, ""
		q := talk.merge([]byte(`{"toolCallId":"x",` + c.call + `}`)).ask([]Tool{{Tool: pack.Tool{Name: "board"}}})
		for _, m := range []string{ModeEdits, ModeAuto} {
			got += map[bool]string{true: "y", false: "n"}[Allowed(m, q, "/w", "")]
		}
		if got != c.want {
			t.Errorf("%s: %s, want %s", c.call, got, c.want)
		}
	}
	// The same file elsewhere is one thing, whatever is written to it.
	at := func(p, text string) string {
		return Scope((claudeRequest{Tool: "Write", Input: []byte(`{"file_path":"` + p + `","content":"` + text + `"}`)}).ask(), "/w", "")
	}
	if at("/other/a", "1") != at("/other/a", "2") || at("/other/a", "1") == at("/other/b", "1") {
		t.Error("a grant for a file elsewhere")
	}
}

func TestOnceCannotBecomePermanent(t *testing.T) {
	for _, reject := range []string{"reject_always", "reject_once"} {
		talk := &acpTalk{calls: map[string]*acpCall{}}
		in := &line{}
		s := &stream{in: in, ctx: t.Context(), open: map[string]context.CancelFunc{}, ask: func(context.Context, Request) (Answer, error) {
			t.Error("asked a question whose answer it cannot keep")
			return Answer{Allow: true}, nil
		}}
		talk.permission([]byte("1"), []byte(`{"toolCall":{"toolCallId":"x","kind":"execute"},"options":[{"optionId":"yes","kind":"allow_always"},{"optionId":"no","kind":"`+reject+`"}]}`), s)
		s.asking.Wait()
		if want := map[string]string{"reject_always": `"cancelled"`, "reject_once": `"no"`}[reject]; !strings.Contains(in.String(), want) || talk.refused == "" {
			t.Error(in.String(), talk.refused)
		}
	}
}

func TestDistinctApprovalTargets(t *testing.T) {
	c, _ := buildCodex(Job{Dir: "/w", Mode: ModeAsk})
	_, _, asked := talk(c.line, func(Request) (Answer, error) { return Answer{}, nil },
		`{"method":"item/commandExecution/requestApproval","id":1,"params":{"networkApprovalContext":{"host":"one"}}}`,
		`{"method":"item/commandExecution/requestApproval","id":2,"params":{"networkApprovalContext":{"host":"two"}}}`,
		`{"method":"item/fileChange/requestApproval","id":3,"params":{"grantRoot":"/one"}}`,
		`{"method":"item/fileChange/requestApproval","id":4,"params":{"grantRoot":"/two"}}`,
		`{"method":"mcpServer/elicitation/request","id":5,"params":{"serverName":"board","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"list"}}}`,
		`{"method":"mcpServer/elicitation/request","id":6,"params":{"serverName":"board","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"delete"}}}`,
		`{"method":"item/commandExecution/requestApproval","id":7,"params":{"itemId":"later","networkApprovalContext":{"host":"one"}}}`)
	if len(asked) != 7 {
		t.Fatal(asked)
	}
	if Scope(asked[0], "/w", "") != Scope(asked[6], "/w", "") {
		t.Error("the same address is asked about again")
	}
	for i := 0; i < 6; i += 2 {
		if Scope(asked[i], "/w", "") == Scope(asked[i+1], "/w", "") {
			t.Error("same scope", asked[i], asked[i+1])
		}
	}
}

func TestIncompletePathsWait(t *testing.T) {
	for _, q := range []Request{
		(claudeRequest{Tool: "Grep", Input: []byte(`{"path":["other"]}`)}).ask(),
		(claudeRequest{Tool: "Write", Input: []byte(`{"file_path":"~/note"}`)}).ask(),
		(&acpCall{Kind: "edit", Input: []byte(`{"path":"a","files":["a","/other"]}`)}).ask(nil),
		(&acpCall{Kind: "edit", Input: []byte(`{"path":"a","cwd":"/other"}`)}).ask(nil),
		(&acpCall{Kind: "edit", Input: []byte(`{"path":"a","command":{"name":"run"}}`)}).ask(nil),
	} {
		if Allowed(ModeEdits, q, "/w", "") {
			t.Errorf("passed %+v", q)
		}
	}
	c, _ := buildCodex(Job{Dir: "/w", Mode: ModeAsk})
	_, _, asked := talk(c.line, func(Request) (Answer, error) { return Answer{}, nil },
		`{"method":"item/started","params":{"item":{"type":"fileChange","id":"1","changes":[{"path":"a","kind":{"type":"update","movePath":"/other/x"}}]}}}`,
		`{"method":"item/fileChange/requestApproval","id":1,"params":{"itemId":"1"}}`)
	if len(asked) != 1 || Allowed(ModeEdits, asked[0], "/w", "") {
		t.Fatal(asked)
	}
}

func TestMalformedChangeCannotReuseKnownPath(t *testing.T) {
	c, _ := buildCodex(Job{Dir: "/w", Mode: ModeAsk})
	_, _, asked := talk(c.line, func(Request) (Answer, error) { return Answer{}, nil },
		`{"method":"item/started","params":{"item":{"type":"fileChange","id":"1","changes":[{"path":"outbox/a"}]}}}`,
		`{"method":"item/started","params":{"item":{"type":"fileChange","id":"1","changes":[{"path":"outbox/a","kind":{"move_path":["/other"]}}]}}}`,
		`{"method":"item/fileChange/requestApproval","id":1,"params":{"itemId":"1"}}`)
	if len(asked) != 1 || Allowed(ModeAuto, asked[0], "/w", "") {
		t.Fatal(asked)
	}
}
