package host_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/faketickets"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/pack"
)

// spy stands in for a CLI: it remembers each job and looks around in the home
// it was started in.
type spy struct {
	mu   sync.Mutex
	jobs []executor.Job
	look func(executor.Job) string // its closing words

	usage executor.Usage
}

func (*spy) Name() string      { return "spy" }
func (*spy) Title() string     { return "Spy" }
func (*spy) Available() bool   { return true }
func (*spy) Models() []string  { return []string{} }
func (*spy) Efforts() []string { return []string{"low", "high"} }
func (s *spy) Run(_ context.Context, j executor.Job) (executor.Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.jobs = append(s.jobs, j)
	if s.look != nil {
		return executor.Result{Text: s.look(j), Usage: s.usage}, nil
	}
	return executor.Result{Text: "好", Usage: s.usage}, nil
}
func (s *spy) last() executor.Job { s.mu.Lock(); defer s.mu.Unlock(); return s.jobs[len(s.jobs)-1] }

// speaks is a spy whose conversation can be taken up again.
type speaks struct{ *spy }

func (s speaks) Run(ctx context.Context, j executor.Job) (executor.Result, error) {
	j.Started("talk-1")
	return s.spy.Run(ctx, j)
}

// What the host could not take in goes back to the resident once, in the same
// conversation, and only then to the owner.
func TestRefusedItemsAreMendedOnce(t *testing.T) {
	good := `{"type":"note","text":"这次写对了。"}`
	for _, mends := range []bool{true, false} {
		s := &spy{usage: executor.Usage{In: 100, Out: 10, Model: "gpt-6-luna"}}
		s.look = func(j executor.Job) string {
			text := `{"type":"propose","action":"没有这个","content":{"a":"b"}}`
			if len(s.jobs) > 1 && mends {
				text = good
			}
			os.WriteFile(filepath.Join(j.Dir, "outbox", strconv.Itoa(len(s.jobs))+".json"), []byte(text), 0o600)
			return ""
		}
		w := newWorld(t, clock.Real{})
		w.exec = []executor.Executor{speaks{s}, executor.Mock{}}
		w.restart()
		r := w.moveIn(packOf(t, "penny", nil), M{"model": M{"executor": "spy"}})
		w.chat(r, "x")
		if len(s.jobs) != 2 || s.jobs[1].Session != "talk-1" || !strings.Contains(s.jobs[1].Prompt, "没有这个") || !strings.Contains(s.jobs[1].Prompt, "1.json") {
			t.Fatal(len(s.jobs), s.last().Prompt)
		}
		n, _ := w.notes(r, "有一项内容未能交付")
		if mends != (n == 0) || n > 1 {
			t.Fatal(mends, n)
		}
		if mends && str(w.messages("resident=" + r)[0], "body") != "这次写对了。" {
			t.Fatal(w.messages("resident=" + r))
		}
		if c := get(w.do("GET", "/api/residents/"+r, nil), "runs", 0, "cost", "tokens_in"); c != 200.0 {
			t.Fatal("the second turn is not on the bill", c)
		}
	}
}

// A resident that writes the same thing twice, or improves its report after
// handing it over, delivers one report: the last one. The next run may say the
// same words again.
func TestHandedOverTwice(t *testing.T) {
	w, _, r := spied(t, false, func(j executor.Job) string {
		put := func(name, text string) {
			if err := os.WriteFile(filepath.Join(j.Dir, name), []byte(text), 0o600); err != nil {
				t.Error(err)
			}
		}
		item := `{"type":"delivery","title":"简报","file":"简报.md","summary":"三件事。"}`
		put("简报.md", "第一稿")
		put("outbox/1.json", item)
		put("outbox/2.json", `{"type":"note","text":"写好了。"}`)
		time.Sleep(200 * time.Millisecond) // several collections go by
		if _, err := os.Stat(filepath.Join(j.Dir, "outbox", "2.json")); err != nil {
			t.Error("taken away under its hands:", err)
		}
		put("简报.md", "第二稿")
		put("outbox/1.json", item)
		put("outbox/3.json", item)
		time.Sleep(50 * time.Millisecond)
		return ""
	})
	for i := 1; i <= 2; i++ {
		w.chat(r, "x")
		if ds := get(w.do("GET", "/api/residents/"+r, nil), "deliveries").([]any); len(ds) != i {
			t.Fatal(i, ds)
		}
		n := 0
		for _, m := range w.messages("resident=" + r) {
			if str(m, "body") == "写好了。" {
				n++
			}
		}
		if n != i {
			t.Fatal(i, n)
		}
	}
	ps, _ := filepath.Glob(w.where(r, "deliveries", "*", "简报.md"))
	if len(ps) != 2 {
		t.Fatal(ps)
	}
	if b, _ := os.ReadFile(ps[0]); string(b) != "第二稿" {
		t.Fatal(string(b))
	}
}

func spied(t *testing.T, copy bool, look func(executor.Job) string) (*world, *spy, string) {
	s := &spy{look: look}
	w := newWorld(t, clock.Real{})
	w.exec, w.copy = []executor.Executor{s, executor.Mock{}}, copy
	w.restart()
	r := w.moveIn(packOf(t, "penny", nil), M{"model": M{"executor": "spy"}})
	return w, s, r
}

func (w *world) chat(r, text string) {
	w.t.Helper()
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": text})
	w.idle(r)
}

// What a CLI finds in the home it starts in, with links and with copies.
func TestHomeAsTheCLISeesIt(t *testing.T) {
	for _, copy := range []bool{false, true} {
		var seen map[string]string
		w, s, r := spied(t, copy, func(j executor.Job) string {
			seen = map[string]string{}
			for _, n := range []string{"AGENTS.md", "CLAUDE.md", "SOUL.md", "MEMORY.md", "tools.json", "automations.json", "resident.json", "actions/create_ticket.json",
				".claude/skills/minutes/SKILL.md", ".agents/skills/minutes/SKILL.md", ".claude/settings.json"} {
				b, err := os.ReadFile(filepath.Join(j.Dir, filepath.FromSlash(n)))
				if err == nil {
					seen[n] = string(b)
				}
			}
			return "好"
		})
		// What a CLI keeps in the home is its own and stays; what version 0.2 left
		// there to hold the CLI back goes.
		os.MkdirAll(w.where(r, ".claude"), 0o700)
		os.MkdirAll(w.where(r, ".livingroom", "skills"), 0o700)
		os.WriteFile(w.where(r, ".claude", "settings.json"), []byte(`{"hooks":{}}`), 0o600)
		w.chat(r, "JOB-MARK")
		j := s.last()
		if j.Dir != w.where(r) || !strings.Contains(j.Prompt, "JOB-MARK") || strings.Contains(j.Prompt, "How I work") || strings.Contains(j.Prompt, "outbox") || strings.Contains(j.Prompt, "minutes") {
			t.Fatal("the prompt is only the job:", j.Prompt)
		}
		if len(seen) != 11 || seen[".claude/settings.json"] != `{"hooks":{}}` {
			t.Fatal(len(seen), seen)
		}
		if _, err := os.Stat(w.where(r, ".livingroom")); err == nil {
			t.Fatal("the old plugin is still there")
		}
		if seen["CLAUDE.md"] != "@AGENTS.md\n" || seen[".claude/skills/minutes/SKILL.md"] != seen[".agents/skills/minutes/SKILL.md"] {
			t.Fatal(seen)
		}
		for _, want := range []string{"## Never", "纪要详细程度：仅结论和待办", "create_ticket", "outbox/", "- minutes：将会议记录整理为纪要", `"action":"create_ticket"`, `"minutes_file":"〈来源纪要〉"`, w.out} {
			if !strings.Contains(seen["AGENTS.md"], want) {
				t.Errorf("AGENTS.md lacks %q", want)
			}
		}
		if b := w.read(r, "memory", "journal", time.Now().Format("2006-01")+".md"); !strings.Contains(b, "你的请求：已完成") {
			t.Error(b)
		}
	}
}

func TestSkillSwitchReachesTheRun(t *testing.T) {
	for _, copy := range []bool{false, true} {
		var names []string
		w, _, r := spied(t, copy, func(j executor.Job) string {
			names = nil
			for _, d := range []string{"skills", ".claude/skills", ".agents/skills"} {
				es, _ := os.ReadDir(filepath.Join(j.Dir, d))
				for _, e := range es {
					names = append(names, d+"/"+e.Name())
				}
			}
			agents, _ := os.ReadFile(filepath.Join(j.Dir, "AGENTS.md"))
			if strings.Contains(string(agents), "- minutes：") {
				names = append(names, "AGENTS")
			}
			return "好"
		})
		count := func(name string) (n int) {
			w.chat(r, "x")
			for _, s := range names {
				if strings.HasSuffix(s, name) {
					n++
				}
			}
			return
		}
		at := "/api/residents/" + r + "/skills/minutes"
		if n := count("/minutes"); n != 3 {
			t.Fatal(n, names)
		}
		w.do("PATCH", at, M{"enabled": false})
		if n := count("/minutes"); n != 0 || slices.Contains(names, "AGENTS") || count("/follow-up") != 3 {
			t.Fatal("still there", names)
		}
		if s := get(w.do("GET", "/api/residents/"+r, nil), "settings", "skills", 1); str(s, "name") != "minutes" || get(s, "enabled") != false {
			t.Fatal(s)
		}
		w.do("PATCH", at, M{"enabled": true})
		if n := count("/minutes"); n != 3 {
			t.Fatal(n, names)
		}
		// Added from a zip, then removed.
		z, _ := pack.ZipFiles(map[string][]byte{"tide/SKILL.md": []byte("# 潮汐\n\n看潮汐表。\n"), "tide/data.md": []byte("d"), "tide/.env": []byte("K=1")})
		got := w.do("POST", "/api/residents/"+r+"/skills", z)
		if str(got, "added", 0) != "tide" || str(got, "skipped", 0) != ".env" || count("/tide") != 3 {
			t.Fatal(got, names)
		}
		w.do("DELETE", "/api/residents/"+r+"/skills/tide", nil)
		if count("/tide") != 0 {
			t.Fatal(names)
		}
		if code, _ := w.try("PATCH", "/api/residents/"+r+"/skills/nope", M{"enabled": true}); code != 404 {
			t.Fatal(code)
		}
	}
}

func TestModelEditAppliesToTheNextRun(t *testing.T) {
	w, s, r := spied(t, false, nil)
	w.chat(r, "x")
	if c := s.last().Conn; c != (executor.Conn{}) {
		t.Fatal(c)
	}
	at := "/api/residents/" + r
	got := w.do("PATCH", at, M{"model": M{"executor": "spy", "model": "m1", "effort": "low", "connection": M{"name": "甲", "base_url": "https://a.example.com", "api_key": "key-a"}}})
	id := str(got, "resident", "model", "connection_id")
	if id == "" || str(got, "resident", "model", "connection_name") != "甲" || str(got, "resident", "model", "model") != "m1" {
		t.Fatal(got)
	}
	w.chat(r, "x")
	if c := s.last().Conn; c != (executor.Conn{Model: "m1", Effort: "low", BaseURL: "https://a.example.com", Key: "key-a"}) {
		t.Fatal(c)
	}
	for _, bad := range []M{
		{"executor": "nobody"}, {"executor": "spy", "effort": "huge"}, {"executor": "spy", "model": "-x"}, {"executor": "spy", "connection_id": id},
		{"executor": "spy", "connection_id": "c_no", "model": "m"}, {"executor": "spy", "model": "m", "connection": M{"base_url": "https://b.example.com"}},
	} {
		if code, _ := w.try("PATCH", at, M{"model": bad}); code != 400 && code != 404 {
			t.Error("accepted", bad, code)
		}
	}
	// A connection is shared. It cannot go while in use, and its key does not
	// follow it to another address.
	if code, _ := w.try("DELETE", "/api/connections/"+id, nil); code != 409 {
		t.Fatal(code)
	}
	if code, _ := w.try("PATCH", "/api/connections/"+id, M{"base_url": "https://evil.example.com"}); code != 400 {
		t.Fatal(code)
	}
	w.do("PATCH", "/api/connections/"+id, M{"base_url": "https://c.example.com", "api_key": "key-c"})
	w.chat(r, "x")
	if c := s.last().Conn; c.BaseURL != "https://c.example.com" || c.Key != "key-c" {
		t.Fatal(c)
	}
	w.do("PATCH", at, M{"model": M{"executor": "spy"}})
	w.chat(r, "x")
	if c := s.last().Conn; c != (executor.Conn{}) {
		t.Fatal(c)
	}
	w.do("DELETE", "/api/connections/"+id, nil)
	if b, _ := os.ReadFile(filepath.Join(w.home, "secrets.json")); strings.Contains(string(b), `"key-`) {
		t.Fatal(string(b))
	}
}

func TestFiles(t *testing.T) {
	w, _, r := spied(t, false, nil)
	at := "/api/residents/" + r + "/files"
	f := w.do("GET", at+"?path=SOUL.md", nil)
	got := w.do("PUT", at, M{"path": "SOUL.md", "text": "# 小秘\r\n\r\n改过的用途。第二句。\r\n", "version": f["version"]})
	if got["text"] != "# 小秘\n\n改过的用途。第二句。\n" || str(w.do("GET", "/api/state", nil), "residents", 0, "purpose") != "改过的用途。" {
		t.Fatal(got)
	}
	if code, _ := w.try("PUT", at, M{"path": "SOUL.md", "text": "x", "version": f["version"]}); code != 409 {
		t.Fatal("overwrote a newer version", code)
	}
	w.do("PUT", at, M{"path": "memory/people/lin.md", "text": "林：老板"})
	w.do("PUT", at, M{"path": "MEMORY.md", "text": "- 新的\n- 旧的\n"})
	m := get(w.do("GET", "/api/residents/"+r, nil), "settings", "memory")
	if get(m, "facts") != 2.0 || str(m, "latest") != "新的" || str(m, "files", 1, "path") != "memory/people/lin.md" {
		t.Fatal(m)
	}
	w.do("PUT", at, M{"path": "memory/people/lin.md", "text": ""})
	if code, _ := w.try("GET", at+"?path=memory/people/lin.md", nil); code != 404 {
		t.Fatal(code)
	}
	for _, p := range []string{"../../secrets.json", "resident.json", "tools.json", "memory/../tools.json", "/etc/hosts", "memory/x.txt", "outbox/a.md", "", "skills/minutes/SKILL.md"} {
		if code, _ := w.try("PUT", at, M{"path": p, "text": "x"}); code != 400 {
			t.Error("wrote", p, code)
		}
	}
	if w.do("GET", at+"?path=skills/minutes/SKILL.md", nil)["text"] == "" {
		t.Error("a skill can be read")
	}
	if code, _ := w.try("PUT", at, M{"path": "SOUL.md", "text": " "}); code != 400 {
		t.Error("empty soul")
	}
}

func TestLookIsStableAndRerolls(t *testing.T) {
	w := newWorld(t, clock.Real{})
	pv := w.do("POST", "/api/previews", M{"source": "new", "name": "小记", "purpose": "替我记账。"})
	r := w.do("POST", "/api/residents", M{"token": pv["token"], "model": M{"executor": "mock"}})
	id, look := str(r, "resident", "id"), func(v any) string { return string(pack.JSON(get(v, "appearance"))) }
	if look(pv) != look(r["resident"]) || str(r, "resident", "purpose") != "替我记账。" {
		t.Fatal(pv, r)
	}
	a := w.do("POST", "/api/residents/"+id+"/look", nil)["resident"]
	w.restart()
	if b := get(w.do("GET", "/api/state", nil), "residents", 0); look(a) == look(pv) || look(b) != look(a) {
		t.Fatal(a, b)
	}
	// Without an automation, a trial is an introduction.
	if run := w.do("POST", "/api/residents/"+id+"/trial", nil); str(run, "run", "name") != "自我介绍" {
		t.Fatal(run)
	}
}

func TestToolNeedsItsKeysAndTheyStayPut(t *testing.T) {
	w, s, r := spied(t, false, nil)
	at := "/api/residents/" + r + "/tools/board"
	tool := func(url, value string, on bool) M {
		m := M{"url": url, "keys": []string{"Authorization"}, "enabled": on}
		if value != "" {
			m["values"] = M{"Authorization": value}
		}
		return m
	}
	if code, _ := w.try("PUT", at, tool("https://a.example.com", "", true)); code != 400 {
		t.Fatal("on without its key", code)
	}
	w.do("PUT", at, tool("https://a.example.com", "k1", true))
	w.chat(r, "x")
	if ts := s.last().Tools; len(ts) != 1 || ts[0].Name != "board" || ts[0].Values[0] != "k1" {
		t.Fatal(ts)
	}
	w.do("PUT", at, tool("https://a.example.com", "", false)) // keeps the key
	w.chat(r, "x")
	if len(s.last().Tools) != 0 || !strings.Contains(w.read(r, "tools.json"), `"enabled": false`) {
		t.Fatal("a tool that is off reached the run")
	}
	w.do("PUT", at, tool("https://a.example.com", "", true))
	if code, _ := w.try("PUT", at, tool("https://evil.example.com", "", true)); code != 400 {
		t.Fatal("the key went along to another address")
	}
	w.do("DELETE", at, nil)
	if b, _ := os.ReadFile(filepath.Join(w.home, "secrets.json")); strings.Contains(string(b), "k1") {
		t.Fatal(string(b))
	}
}

// The key typed for a new address is never sent to the one in an old proposal.
func TestServiceKeyStaysWithItsAddress(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	op := str(w.proposal(r), "operation", "id")
	w.tickets.Key = "" // would take any key
	if code, _ := w.try("PATCH", "/api/residents/"+r, M{"services": M{"tickets": M{"base_url": "http://127.0.0.1:1"}}}); code != 400 {
		t.Fatal(code)
	}
	w.do("PATCH", "/api/residents/"+r, M{"services": M{"tickets": M{"base_url": "http://127.0.0.1:1", "api_key": "NEW-KEY-SENTINEL"}}})
	w.tickets.Key = "NEW-KEY-SENTINEL"
	w.tickets.Inject(faketickets.None, 0)
	w.confirm(op)
	w.opState(op, "failed")
	if n := len(w.tickets.Tickets()); n != 0 {
		t.Fatal("the new key reached the old address")
	}
}

func TestOrcaThroughTheAPI(t *testing.T) {
	dir, _ := filepath.Abs("../importer/testdata/orca")
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("the stand-in is a shell script")
	}
	w := newWorld(t, clock.Real{})
	w.orca = func() importer.Orca {
		return importer.Orca{Dir: filepath.Join(dir, "bots"), Bin: filepath.Join(dir, "orca")}
	}
	w.detect = func(_ context.Context, e executor.Executor) executor.Status { return executor.Status{Found: true} }
	w.restart()
	if get(w.do("GET", "/api/options", nil), "sources", 3, "available") != true {
		t.Fatal("not offered")
	}
	bots := w.do("GET", "/api/sources/orca", nil)
	pv := w.do("POST", "/api/previews", M{"source": "orca", "id": str(bots, "bots", 0, "id")})
	if str(pv, "name") != "潮汐" || str(pv, "model", "executor") != "codex" || len(get(w.do("GET", "/api/state", nil), "residents").([]any)) != 0 {
		t.Fatal(pv)
	}
	r := str(w.do("POST", "/api/residents", M{"token": pv["token"], "model": M{"executor": "mock"}}), "resident", "id")
	c := w.do("GET", "/api/residents/"+r, nil)
	as := get(c, "settings", "automations").([]any)
	if len(as) != 2 || get(as[0], "enabled") != false || str(as[0], "timezone") != "Asia/Taipei" || str(c, "settings", "skills", 0, "name") != "tide-table" ||
		get(c, "settings", "tools", 0, "enabled") != false || str(c, "settings", "source") != "orca" || get(c, "settings", "memory", "facts") != 2.0 {
		t.Fatal(c)
	}
}

// Everybody who moves in looks different, a file's own appearance gives way
// when somebody here has it, and re-rolling keeps to the same rule.
func TestNoTwoLookAlike(t *testing.T) {
	w := newWorld(t, clock.Real{})
	z := packOf(t, "scout", nil)
	first := w.moveIn(z, nil)
	look := func(i int) pack.Appearance {
		var a pack.Appearance
		if err := json.Unmarshal(pack.JSON(get(w.do("GET", "/api/state", nil), "residents", i, "appearance")), &a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	if a := look(0); a.Species != "bear" || a.Coat != "cream" || a.Hat != "beret" {
		t.Fatal("the sample has a face of its own", a)
	}
	if r := get(w.do("GET", "/api/state", nil), "residents", 0); str(r, "role") != "行业研究" {
		t.Fatal(r)
	}
	// Both previews are taken before either moves in.
	new := M{"source": "new", "name": "小记", "purpose": "替我记账。"}
	pv := []M{w.do("POST", "/api/previews", z), w.do("POST", "/api/previews", new)}
	for _, p := range pv {
		w.do("POST", "/api/residents", M{"token": p["token"], "model": M{"executor": "mock"}})
	}
	for range host.MaxResidents - 3 {
		w.moveIn(new, nil)
	}
	check := func() {
		t.Helper()
		species, coats := map[string]int{}, map[string]bool{}
		for i := range host.MaxResidents {
			a := look(i)
			if coats[a.Species+a.Coat] {
				t.Fatalf("two %s %s", a.Coat, a.Species)
			}
			species[a.Species]++
			coats[a.Species+a.Coat] = true
		}
		if len(species) != 18 {
			t.Fatal("a species came back too early", species)
		}
	}
	check()
	before := look(0)
	w.do("POST", "/api/residents/"+first+"/look", nil)
	if look(0) == before {
		t.Fatal("the same again")
	}
	check()
	if code, e := w.try("POST", "/api/residents", M{"token": w.do("POST", "/api/previews", new)["token"], "model": M{"executor": "mock"}}); code != 409 || !strings.Contains(str(e, "error", "message"), "最多入住 24 位") {
		t.Fatal(code, e)
	}
}
