package host_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/acptest"
	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
)

func TestMain(m *testing.M) {
	acptest.Main()
	executor.ForTests = []executor.Executor{executor.Mock{}}
	time.Local = zone // the tests name hours; the machines of GitHub are on UTC
	// What residents deliver goes to Documents unless told otherwise, and that is not to be the one of whoever runs the tests.
	home, err := os.MkdirTemp("", "livingroom-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

// edit changes a file the way an editor does, and lets the window come back.
func (w *world) edit(r, name string, fn func(string) string) {
	w.t.Helper()
	p := w.where(r, filepath.FromSlash(name))
	b, _ := os.ReadFile(p)
	os.MkdirAll(filepath.Dir(p), 0o700)
	if err := os.WriteFile(p, []byte(fn(string(b))), 0o644); err != nil {
		w.t.Fatal(err)
	}
	w.do("POST", "/api/reload", nil)
}

func (w *world) settings(r string) any {
	return get(w.do("GET", "/api/residents/"+r, nil), "settings")
}

func swap(old, new string) func(string) string {
	return func(s string) string { return strings.Replace(s, old, new, 1) }
}

func TestScheduleIsTheFile(t *testing.T) {
	c := clock.NewFake(at(20, 10, 0))
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", nil), nil)
	before := w.automations(r)
	id, name := str(before[0], "id"), str(before[0], "name")

	w.edit(r, "automations.json", swap(`"name": "`+name+`"`, `"name": "早报"`))
	if a := w.automations(r)[0]; str(a, "id") != id || str(a, "name") != "早报" {
		t.Fatal("not picked up, or a new automation", a)
	}
	// A new entry needs no id and is given one, once.
	w.edit(r, "automations.json", func(s string) string {
		return strings.TrimSuffix(strings.TrimSpace(s), "]") + `, {"name":"收工","prompt":"说再见","cron":"0 11 * * *"}]`
	})
	w.do("POST", "/api/reload", nil)
	as := w.automations(r)
	last := as[len(as)-1]
	if len(as) != len(before)+1 || str(last, "name") != "收工" || get(last, "enabled") != true || !strings.Contains(w.read(r, "automations.json"), str(last, "id")) {
		t.Fatal(as)
	}

	// Broken: said so, the old schedule still counts, nothing overwrites the file.
	good := w.read(r, "automations.json")
	w.edit(r, "automations.json", func(s string) string { return strings.TrimSuffix(strings.TrimSpace(s), "]") })
	broken := w.read(r, "automations.json")
	if p := str(w.settings(r), "problems", "automations.json"); !strings.Contains(p, "不完整") || len(w.automations(r)) != len(as) {
		t.Fatal(p, w.automations(r))
	}
	if code, e := w.try("PATCH", "/api/automations/"+id, M{"name": "x"}); code != 409 || !strings.Contains(str(e, "error", "message"), "automations.json") {
		t.Fatal(code, e)
	}
	w.do("PATCH", "/api/residents/"+r, M{"role": "晨报"})
	w.restart()
	w.tick(c, at(20, 11, 0)) // 收工 is due
	w.idle(r)
	if len(w.scheduled(r, str(last, "id"))) != 1 || w.read(r, "automations.json") != broken || str(w.settings(r), "problems", "automations.json") == "" {
		t.Fatal("a broken file stopped the schedule or was written over")
	}
	for text, want := range map[string]string{
		`[{"name":"a","prompt":"b","cron":"99 * * * *"}]`: "第 1 条", `[{"name":"a","prompt":"b","corn":"0 9 * * *"}]`: "corn", "[\n{\n\"name\": 3}]": "第 3 行",
		`[{"id":"x","name":"a","prompt":"b","cron":"0 9 * * *"},{"id":"x","name":"a","prompt":"b","cron":"0 9 * * *"}]`: "重复",
	} {
		w.edit(r, "automations.json", func(string) string { return text })
		if p := str(w.settings(r), "problems", "automations.json"); !strings.Contains(p, want) {
			t.Errorf("%s: %q", text, p)
		}
	}
	// In the app the text itself can be put right, and only right.
	files := "/api/residents/" + r + "/files"
	if code, _ := w.try("PUT", files, M{"path": "automations.json", "text": "["}); code != 400 {
		t.Fatal(code)
	}
	w.do("PUT", files, M{"path": "automations.json", "text": good})
	if get(w.settings(r), "problems", "automations.json") != nil || len(w.automations(r)) != len(as) || str(w.automations(r)[0], "id") != id {
		t.Fatal(w.settings(r))
	}
	w.do("PATCH", "/api/automations/"+id, M{"name": "表单改的"})
	if !strings.Contains(w.read(r, "automations.json"), "表单改的") {
		t.Fatal("the form did not reach the file")
	}
	// Without the window: before the next tick. And the file gone is not an order.
	os.WriteFile(w.where(r, "automations.json"), []byte(`[]`), 0o600)
	w.tick(c, at(20, 11, 1))
	if len(w.automations(r)) != 0 {
		t.Fatal(w.automations(r))
	}
	w.do("PUT", files, M{"path": "automations.json", "text": good})
	os.Remove(w.where(r, "automations.json"))
	if len(w.automations(r)) != len(as) || !strings.Contains(w.read(r, "automations.json"), "收工") {
		t.Fatal("lost with the file")
	}
}

func TestToolsAndSkillsAreFiles(t *testing.T) {
	w, s, r := spied(t, false, nil)
	files := "/api/residents/" + r + "/files"
	w.do("PUT", "/api/residents/"+r+"/tools/board", M{"url": "https://a.example.com", "keys": []string{"Authorization"}, "values": M{"Authorization": "k1"}, "enabled": true})
	w.edit(r, "tools.json", swap(`"mcpServers": {`, `"mcpServers": { "echo": {"command": "echo", "args": ["x"]},`))
	w.chat(r, "x")
	if ts := s.last().Tools; len(ts) != 2 || ts[0].Name != "board" || ts[0].Values[0] != "k1" || ts[1].Command != "echo" {
		t.Fatal(ts)
	}
	// Another address does not get the key that was typed for the old one.
	w.edit(r, "tools.json", swap("https://a.example.com", "https://evil.example.com"))
	w.chat(r, "x")
	if ts := s.last().Tools; len(ts) != 1 || ts[0].Name != "echo" {
		t.Fatal("a tool without its key reached the run", ts)
	}
	if b, _ := os.ReadFile(filepath.Join(w.home, "secrets.json")); strings.Contains(string(b), "k1") {
		t.Fatal(string(b))
	}
	w.edit(r, "tools.json", swap("${Authorization}", "Bearer real-key"))
	if p := str(w.settings(r), "problems", "tools.json"); !strings.Contains(p, "在应用中填写密钥") || strings.Contains(p, "real-key") {
		t.Fatal(p)
	}
	w.edit(r, "tools.json", func(string) string { return `{"mcpServers":{}}` })

	// The soul and the skills, from outside and from here.
	w.edit(r, "SOUL.md", func(s string) string { return s + "\n每天说一句外面写的话。\n" })
	w.chat(r, "x")
	if !strings.Contains(w.read(r, "AGENTS.md"), "外面写的话") {
		t.Fatal("the soul of the next run is the file")
	}
	skill := str(w.settings(r), "skills", 0, "name")
	p := "skills/" + skill + "/SKILL.md"
	w.edit(r, p, swap("name: "+skill, "name: other"))
	if got := str(w.settings(r), "skills", 0, "problem"); !strings.Contains(got, "other") || !strings.Contains(got, skill) {
		t.Fatal(got)
	}
	f := w.do("GET", files+"?path="+p, nil)
	if code, _ := w.try("PUT", files, M{"path": p, "text": f["text"], "version": f["version"]}); code != 400 {
		t.Fatal("kept a mistake", code)
	}
	w.do("PUT", files, M{"path": p, "text": "---\nname: " + skill + "\ndescription: 新的说明\n---\n\n照做。\n", "version": f["version"]})
	if k := get(w.settings(r), "skills", 0); str(k, "problem") != "" || str(k, "description") != "新的说明" || !strings.Contains(w.read(r, p), "照做") {
		t.Fatal(k)
	}
	w.do("PATCH", "/api/residents/"+r+"/skills/"+skill, M{"enabled": false})
	w.do("PUT", files, M{"path": p, "text": "---\nname: " + skill + "\ndescription: 关着也能改\n---\n"})
	if k := get(w.settings(r), "skills", 0); str(k, "description") != "关着也能改" || get(k, "enabled") != false {
		t.Fatal(k)
	}
}

func TestOperationsAreFiles(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	a := get(w.settings(r), "actions", 0)
	file := "actions/" + str(a, "name") + ".json"
	w.edit(r, file, swap(str(a, "title"), "改过的标题"))
	if got := str(w.settings(r), "actions", 0, "title"); got != "改过的标题" {
		t.Fatal(got)
	}
	good := w.read(r, file)
	w.edit(r, file, func(s string) string { return s[:len(s)/2] })
	if s := w.settings(r); str(s, "problems", file) == "" || str(s, "actions", 0, "title") != "改过的标题" {
		t.Fatal(s)
	}
	w.bare = true // where an operation goes is for the window to say
	if code, _ := w.try("PUT", "/api/residents/"+r+"/files", M{"path": file, "text": good}); code != 403 {
		t.Fatal(code)
	}
	w.bare = false
	w.do("PUT", "/api/residents/"+r+"/files", M{"path": file, "text": good})
	if p := get(w.settings(r), "problems", file); p != nil {
		t.Fatal(p)
	}
	w.proposal(r) // and it still works
	os.Remove(w.where(r, filepath.FromSlash(file)))
	if left := get(w.settings(r), "actions").([]any); len(left) != 0 {
		t.Fatal(left)
	}
}

// While a run goes on the owner and the resident both edit; whoever wrote a file
// last counts, and the host puts nothing back.
func TestEditsDuringARunSurvive(t *testing.T) {
	enter, leave := make(chan bool), make(chan bool)
	w, _, r := spied(t, false, func(j executor.Job) string {
		write := func(n, text string) {
			os.MkdirAll(filepath.Dir(filepath.Join(j.Dir, n)), 0o700)
			os.WriteFile(filepath.Join(j.Dir, n), []byte(text), 0o600)
		}
		write("skills/tide/SKILL.md", "---\nname: tide\ndescription: 看潮汐\n---\n")
		write("AGENTS.md", "SCRIBBLE")
		write("resident.json", "{}")
		enter <- true
		<-leave
		b, _ := os.ReadFile(filepath.Join(j.Dir, "automations.json"))
		write("automations.json", strings.Replace(string(b), "主人改的", "居民又改的", 1))
		return "好"
	})
	run := func() { w.do("POST", "/api/residents/"+r+"/chat", M{"text": "x"}); <-enter }
	run()
	w.edit(r, "SOUL.md", func(s string) string { return s + "\n外面写的一句。\n" })
	w.edit(r, "skills/minutes/SKILL.md", swap("按下面的模板", "照新的格式"))
	w.do("PATCH", "/api/automations/"+str(w.automations(r)[0], "id"), M{"name": "主人改的"})
	w.do("PATCH", "/api/residents/"+r+"/skills/follow-up", M{"enabled": false})
	leave <- true
	w.idle(r)
	check := func() {
		t.Helper()
		if !strings.Contains(w.read(r, "SOUL.md"), "外面写的一句") || !strings.Contains(w.read(r, "skills", "minutes", "SKILL.md"), "照新的格式") || w.read(r, ".skills-off", "follow-up", "SKILL.md") == "" {
			t.Fatal("the owner's edit is gone")
		}
		if str(w.automations(r)[0], "name") != "居民又改的" || str(w.settings(r), "skills", 2, "name") != "tide" {
			t.Fatal("the resident's edit is gone", w.settings(r))
		}
		if a := w.read(r, "AGENTS.md"); strings.Contains(a, "SCRIBBLE") || !strings.Contains(a, "外面写的一句") || !strings.Contains(w.read(r, "resident.json"), "小秘") {
			t.Fatal("what the host writes itself is not the host's any more")
		}
	}
	check()
	// The same after being killed in the middle.
	run()
	w.edit(r, "tools.json", swap(`"mcpServers": {`, `"mcpServers": { "echo": {"command": "echo"}`))
	go func() { time.Sleep(50 * time.Millisecond); leave <- true }()
	w.restart()
	check()
	if str(w.settings(r), "tools", 0, "name") != "echo" {
		t.Fatal(w.settings(r))
	}
}

// The whole way with an agent that speaks ACP: the same buttons as for any other, a
// yes, a no, and a question that outlives the process.
func TestACPApprovals(t *testing.T) {
	dir := acptest.Install(t, "opencode")
	w := newWorld(t, clock.Real{})
	w.exec = []executor.Executor{executor.OpenCode()}
	w.restart()
	r := w.moveIn(packOf(t, "scout", nil), M{"model": M{"executor": "opencode"}, "permission": "ask"})
	say := func(text string) { w.do("POST", "/api/residents/"+r+"/chat", M{"text": text}) }
	made := func() bool { return os.Remove(w.where(r, "shell.txt")) == nil }

	say("[shell]")
	m := w.asked(r, 1)
	if str(m, "body") != "echo hi > shell.txt" || str(m, "actions", 0, "label") != "允许一次" || str(m, "actions", 0, "key") != "allow" || str(m, "actions", 1, "label") != "本次运行允许所有命令" ||
		str(m, "actions", 2, "label") != "拒绝" || str(m, "actions", 2, "key") != "deny" {
		t.Fatal(m)
	}
	w.press(m, "allow")
	w.idle(r)
	if !made() || str(w.of(r, "note")[0], "body") != "跑完了，once" {
		t.Fatal(w.of(r, "note"))
	}
	if c := get(w.do("GET", "/api/residents/"+r, nil), "runs", 0, "cost"); get(c, "tokens_in") != 2000.0 || get(c, "tokens_cached") != 1200.0 {
		t.Fatal(c)
	}
	say("[shell]")
	w.press(w.asked(r, 2), "deny")
	w.idle(r)
	if made() || !strings.Contains(str(w.of(r, "note")[0], "body"), "已停在此步骤") || len(w.of(r, "failure")) != 0 {
		t.Fatal(w.of(r, "note"), w.of(r, "failure"))
	}
	say("[own words]")
	m = w.asked(r, 3)
	var ks []string
	for _, a := range get(m, "actions").([]any) {
		ks = append(ks, str(a, "key"))
	}
	if strings.Join(ks, " ") != "allow always deny auto" {
		t.Fatal(ks)
	}
	w.press(m, "allow")
	w.idle(r)
	if str(w.of(r, "note")[0], "body") != "a" {
		t.Fatal(w.of(r, "note")[0])
	}

	say("[shell]")
	w.asked(r, 4)
	start := time.Now()
	w.restart()
	if time.Since(start) > 2*time.Second || !strings.Contains(acptest.Log(dir), "session/cancel") {
		t.Fatal("the agent was not told", time.Since(start))
	}
	m = w.asked(r, 4)
	if made() || !strings.Contains(str(m, "body"), "重新启动") || len(w.of(r, "failure")) != 0 {
		t.Fatal(m)
	}
	w.press(m, "allow")
	eventually(t, "the work done", made)
	w.idle(r)
	if n := len(w.of(r, "permission")); n != 4 || !strings.Contains(acptest.Log(dir), "session/resume") {
		t.Fatal("asked again, or not in the same conversation", n)
	}
}
