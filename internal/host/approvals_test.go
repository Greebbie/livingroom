package host_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/host"
)

const asks = `{"beats":[{"ask":{"command":"echo hi"}},{"write":"made.txt","content":"hi"}],"say":"跑完了。"}`

func (w *world) of(r, kind string) (out []M) {
	w.t.Helper()
	for _, m := range w.messages("resident=" + r) {
		if str(m, "kind") == kind {
			out = append(out, m.(M))
		}
	}
	return
}

// asking moves in a resident whose chats need approval, and lets it ask.
func asking(t *testing.T, w *world) (r string, m M) {
	r = w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": asks, "mock/chat.continue.json": asks}), M{"permission": "ask"})
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "跑一下"})
	return r, w.asked(r, 1)
}

func (w *world) asked(r string, n int) (m M) {
	w.t.Helper()
	eventually(w.t, "a permission request", func() bool {
		if ms := w.of(r, "permission"); len(ms) == n && ms[0]["needs_you"] == true {
			m = ms[0]
		}
		return m != nil
	})
	return m
}

func (w *world) press(m M, key string) M {
	w.t.Helper()
	return w.do("POST", "/api/messages/"+str(m, "id")+"/actions/"+key, M{})["message"].(M)
}

func TestPermissionWaitsForTheOwner(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r, m := asking(t, w)
	if str(m, "section") != "waiting" || str(m, "body") != "echo hi" || str(m, "actions", 0, "key") != "allow" || str(m, "actions", 1, "key") != "always" || str(m, "actions", 2, "key") != "deny" || str(m, "actions", 3, "key") != "auto" {
		t.Fatal(m)
	}
	v := func() any { return get(w.do("GET", "/api/state", nil), "residents", 0) }
	if get(v(), "unread") != 0.0 || get(v(), "pending") != 1.0 || str(v(), "run", "step") != "等待批准" {
		t.Fatal("a hollow ring and a run that waits:", v())
	}
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(w.where(r, "made.txt")); err == nil || len(w.of(r, "permission")) != 1 {
		t.Fatal("did not wait")
	}
	if got := w.press(m, "allow"); str(got, "resolution") != "已允许一次" {
		t.Fatal(got)
	}
	w.press(m, "deny") // too late, changes nothing
	w.idle(r)
	if w.read(r, "made.txt") != "hi" || str(w.of(r, "note")[0], "body") != "跑完了。" || get(v(), "pending") != 0.0 {
		t.Fatal(w.messages("resident=" + r))
	}

	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "再来"})
	w.press(w.asked(r, 2), "deny")
	w.idle(r)
	if n := w.of(r, "note"); len(n) != 2 || !strings.Contains(str(n[0], "body"), "未获批准") || len(w.of(r, "failure")) != 0 {
		t.Fatal(n)
	}

	// "For this run" is for this run: the next one asks again.
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "再来"})
	w.press(w.asked(r, 3), "always")
	w.idle(r)
	at := "/api/residents/" + r
	if p := get(w.do("GET", at, nil), "settings", "permission"); str(p, "mode") != "ask" || !strings.Contains(str(p, "detail"), "等待确认") {
		t.Fatal(p)
	}
	w.do("POST", at+"/chat", M{"text": "再来"})
	w.asked(r, 4)
}

// Invariant 6: the question survives, nothing is decided for the owner, and the
// answer takes the work up again without asking the same thing twice.
func TestRestartWhileWaitingForPermission(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r, _ := asking(t, w)
	w.restart()
	m := w.asked(r, 1)
	if !strings.Contains(str(m, "body"), "重新启动") || len(w.of(r, "failure")) != 0 {
		t.Fatal(m, w.of(r, "failure"))
	}
	runs := get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)
	if len(runs) != 1 || str(runs[0], "status") != "interrupted" {
		t.Fatal(runs)
	}
	w.restart() // once more changes nothing
	if ms := w.of(r, "permission"); len(ms) != 1 || count(str(ms[0], "body"), "重新启动") != 1 {
		t.Fatal(ms)
	}
	w.press(m, "allow")
	eventually(t, "the work done", func() bool { _, err := os.Stat(w.where(r, "made.txt")); return err == nil })
	w.idle(r)
	if n := len(w.of(r, "permission")); n != 1 {
		t.Fatal("asked again for what was approved", n)
	}
	if runs := get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any); len(runs) != 2 || str(runs[0], "kind") != "continuation" || str(runs[0], "status") != "done" {
		t.Fatal(runs)
	}
}

// Answered, but LivingRoom died before the follow-up run was stored.
func TestOldQuestionAnsweredNo(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r, m := asking(t, w)
	w.restart()
	w.press(m, "deny")
	w.asked(r, 2) // the script asks again; a no is not remembered as a yes
	if _, err := os.Stat(w.where(r, "made.txt")); err == nil {
		t.Fatal("did it anyway")
	}
}

// Waiting neither uses up the run's time nor keeps the others from working.
func TestWaitingIsNotWorking(t *testing.T) {
	w := newWorld(t, clock.Real{})
	w.limit = 400 * time.Millisecond
	w.restart()
	var first M
	var ids []string
	for range 3 {
		r, m := asking(t, w) // the third could not start if two were taken
		ids = append(ids, r)
		if first == nil {
			first = m
		}
	}
	time.Sleep(600 * time.Millisecond)
	w.press(first, "allow")
	w.idle(ids[0])
	if len(w.of(ids[0], "failure")) != 0 || w.read(ids[0], "made.txt") != "hi" {
		t.Fatal(w.of(ids[0], "failure"))
	}
}

// The four modes mean the same whatever runs the resident, and the host is who
// decides: here through the whole of it, with a script for an engine.
func TestPermissionModes(t *testing.T) {
	w := newWorld(t, clock.Real{})
	w.exec = []executor.Executor{executor.Mock{}, executor.OpenCode(), executor.Codex(), executor.Grok()}
	w.restart()
	results, elsewhere := t.TempDir(), t.TempDir()
	js := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	script := `{"beats":[{"ask":{"edit":"a.md"}},{"ask":{"edit":` + js(filepath.Join(results, "a.md")) + `}},{"ask":{"edit":` + js(filepath.Join(elsewhere, "a.md")) + `}},{"ask":{"command":"echo hi"}}],"say":"好"}`
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": script}), M{"delivery_dir": results})
	at := "/api/residents/" + r
	mode := func() string { return str(w.do("GET", at, nil), "settings", "permission", "mode") }
	if mode() != "accept-edits" {
		t.Fatal("not the default:", mode())
	}
	n := 0
	for _, c := range []struct {
		mode string
		asks int
	}{{"ask", 4}, {"accept-edits", 2}, {"auto", 0}, {"full-access", 0}} {
		w.do("PATCH", at, M{"permission": c.mode})
		w.do("POST", at+"/chat", M{"text": "跑"})
		for range c.asks {
			n++
			w.press(w.asked(r, n), "allow")
		}
		w.idle(r)
		if got := len(w.of(r, "permission")); got != n {
			t.Fatalf("%s: asked %d times too often", c.mode, got-n)
		}
	}
	// Another engine changes nothing about it.
	for _, e := range []string{"codex", "opencode", "grok", "mock"} {
		for _, m := range []string{"auto", "accept-edits", "ask", "full-access"} {
			w.do("PATCH", at, M{"permission": m})
			w.do("PATCH", at, M{"model": M{"executor": e}})
			if mode() != m {
				t.Fatal(e, m, mode())
			}
		}
	}
	if code, _ := w.try("PATCH", at, M{"permission": "approve-for-me"}); code != 400 {
		t.Fatal(code)
	}
	pv := w.do("POST", "/api/previews", M{"source": "new", "name": "小账", "purpose": "对账。"})
	v := w.do("POST", "/api/residents", M{"token": pv["token"], "model": M{"executor": "codex"}})
	if p := get(w.do("GET", "/api/residents/"+str(v, "resident", "id"), nil), "settings", "permission"); str(p, "mode") != "accept-edits" {
		t.Fatal(p)
	}
}

func TestAllowForThisRun(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": `{"beats":[{"ask":{"command":"echo 1"}},{"ask":{"command":"echo 2"}},{"ask":{"edit":"/elsewhere/a"}},{"ask":{"command":"echo 3"}},{"write":"made.txt","content":"hi"}],"say":"好"}`}), nil)
	at := "/api/residents/" + r
	w.do("POST", at+"/chat", M{"text": "跑"})
	if got := w.press(w.asked(r, 1), "always"); str(got, "resolution") != "已允许本次运行" {
		t.Fatal(got)
	}
	m := w.asked(r, 2) // the other commands are covered, a file elsewhere is not
	if str(m, "body") != "/elsewhere/a" {
		t.Fatal(m)
	}
	w.press(m, "allow")
	w.idle(r)
	if w.read(r, "made.txt") != "hi" || len(w.of(r, "permission")) != 2 {
		t.Fatal(w.of(r, "permission"))
	}
	w.do("POST", at+"/chat", M{"text": "再来"})
	w.asked(r, 3)
}

// The line under the buttons: this one goes on, the rest of the run and the
// next one do not ask, and the setting says so.
func TestSwitchToAutoFromACard(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": `{"beats":[{"ask":{"command":"echo 1"}},{"ask":{"edit":"/elsewhere/a"}},{"write":"made.txt","content":"hi"}],"say":"好"}`}), nil)
	at := "/api/residents/" + r
	w.do("POST", at+"/chat", M{"text": "跑"})
	m := w.asked(r, 1)
	w.bare = true
	if code, _ := w.try("POST", "/api/messages/"+str(m, "id")+"/actions/auto", nil); code != 403 {
		t.Fatal("changed without the token:", code)
	}
	w.bare = false
	if got := w.press(m, "auto"); str(got, "resolution") != "已允许，权限改为自动运行" {
		t.Fatal(got)
	}
	w.idle(r)
	w.chat(r, "再来")
	if w.read(r, "made.txt") != "hi" || len(w.of(r, "permission")) != 1 || str(w.do("GET", at, nil), "settings", "permission", "mode") != "auto" {
		t.Fatal(w.of(r, "permission"))
	}
	if !strings.Contains(w.read(r, "resident.json"), `"suggested_permission": "auto"`) {
		t.Fatal("does not travel:", w.read(r, "resident.json"))
	}
}

// Changing the setting on its page settles what waits for it, and only that.
func TestLooserSettingAnswersWhatWaits(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r, _ := asking(t, w)
	at := "/api/residents/" + r
	w.do("PATCH", at, M{"permission": "accept-edits"})
	if m := w.of(r, "permission")[0]; m["needs_you"] != true {
		t.Fatal("a command went through as a file:", m)
	}
	w.do("PATCH", at, M{"permission": "auto"})
	w.idle(r)
	if m := w.of(r, "permission")[0]; w.read(r, "made.txt") != "hi" || str(m, "resolution") != "已允许" {
		t.Fatal(m)
	}
}

// One click declines. An engine that tries the same again is told no again.
func TestNoIsNotAskedTwice(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": `{"beats":[{"ask":{"command":"echo 1","insist":true}},{"write":"made.txt","content":"hi"}],"say":"好"}`}), nil)
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "跑"})
	w.press(w.asked(r, 1), "deny")
	w.idle(r)
	if _, err := os.Stat(w.where(r, "made.txt")); err == nil || len(w.of(r, "permission")) != 1 {
		t.Fatal(w.of(r, "permission"))
	}
}

// Whoever made the file may suggest a mode. More than the default is never taken
// from there, only less. What travels on is the setting as it is now, and the
// reason as long as it is still about that.
func TestTheMakerOnlySuggests(t *testing.T) {
	w := newWorld(t, clock.Real{})
	for suggested, want := range map[string]string{"": "accept-edits", "ask": "ask", "accept-edits": "accept-edits", "auto": "accept-edits", "full-access": "accept-edits"} {
		z := packOf(t, "penny", map[string]string{"resident.json": `{"name":"小秘","services":[{"name":"tickets","title":"工单系统"}],"suggested_permission":"` + suggested + `","suggested_permission_reason":"网页很多"}`})
		if pv := w.do("POST", "/api/previews", z); str(pv, "suggested_permission") != suggested || str(pv, "suggested_permission_reason") != "网页很多" {
			t.Error(suggested, pv["suggested_permission"])
		}
		r := w.moveIn(z, nil)
		if got := str(w.do("GET", "/api/residents/"+r, nil), "settings", "permission", "mode"); got != want {
			t.Errorf("%q became %q", suggested, got)
		}
		w.do("PATCH", "/api/residents/"+r, M{"permission": "full-access"})
		if b := w.read(r, "resident.json"); !strings.Contains(b, `"suggested_permission": "full-access"`) || strings.Contains(b, "网页很多") != (suggested == "full-access") {
			t.Error(suggested, b)
		}
	}
	if code, _ := w.try("POST", "/api/previews", packOf(t, "penny", map[string]string{"resident.json": `{"name":"小秘","suggested_permission":"everything"}`})); code != 400 {
		t.Error("a mode nobody has:", code)
	}
}

// Nobody is there at eight in the morning. Under the default a command waits in
// the mailbox, for as long as it takes, and the work goes on after the yes.
func TestScheduledCommandWaitsUnderTheDefault(t *testing.T) {
	c := clock.NewFake(at(21, 10, 0))
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/morning_brief.json": asks}), nil)
	s := str(w.automations(r)[0], "id")
	w.do("PATCH", "/api/automations/"+s, M{"enabled": true})
	w.tick(c, at(22, 8, 0))
	m := w.asked(r, 1)
	if str(m, "section") != "waiting" || str(m, "body") != "echo hi" {
		t.Fatal(m)
	}
	w.tick(c, at(22, 20, 0)) // twelve hours later
	time.Sleep(50 * time.Millisecond)
	if _, err := os.Stat(w.where(r, "made.txt")); err == nil || w.of(r, "permission")[0]["needs_you"] != true || len(w.of(r, "failure")) != 0 {
		t.Fatal("did not wait")
	}
	if runs := w.scheduled(r, s); len(runs) != 1 || str(runs[0], "status") != "running" {
		t.Fatal(runs)
	}
	w.press(m, "allow")
	w.idle(r)
	if w.read(r, "made.txt") != "hi" {
		t.Fatal("not done after the yes")
	}
}

// What an approval or a confirmation needs is not to be had over HTTP, in the
// data directory or in a resident's environment.
func TestOnlyTheWindowDecides(t *testing.T) {
	var env []string
	spy := func(j executor.Job) string { env = os.Environ(); return "好" }
	w, _, s := spied(t, false, spy)
	w.chat(s, "x")
	r, m := asking(t, w)
	x := w.moveIn(packOf(t, "penny", nil), nil)
	p := w.proposal(x)
	op := "/api/operations/" + str(p, "operation", "id")
	code := w.gate.Code()

	arriving := w.do("POST", "/api/previews", M{"source": "new", "name": "小记", "purpose": "记账。"})["token"]

	w.bare = true
	for _, c := range []struct {
		method, path string
		body         M
	}{
		{"POST", op + "/confirm", nil}, {"POST", op + "/decline", nil}, {"POST", op + "/retry", nil},
		{"POST", "/api/messages/" + str(p, "id") + "/actions/confirm", nil}, {"POST", "/api/messages/" + str(p, "id") + "/actions/handled", nil},
		{"POST", "/api/messages/" + str(m, "id") + "/actions/allow", nil}, {"POST", "/api/messages/" + str(m, "id") + "/actions/always", nil}, {"POST", "/api/messages/" + str(m, "id") + "/actions/deny", nil},
		{"PATCH", "/api/residents/" + r, M{"permission": "full-access"}}, {"PATCH", "/api/residents/" + r, M{"budget": 0}},
		{"POST", "/api/residents", M{"token": arriving, "permission": "auto"}}, {"POST", "/api/residents", M{"token": arriving, "permission": "full-access"}},
		{"POST", "/api/session", M{"code": "guess"}}, {"POST", "/api/session", nil},
	} {
		if status, e := w.try(c.method, c.path, c.body); status != 403 || str(e, "error", "code") != "no_token" {
			t.Error(c.path, status, e)
		}
	}
	if w.op(str(p, "operation", "id"))["state"] != "proposed" || len(w.tickets.Tickets()) != 0 || w.of(r, "permission")[0]["needs_you"] != true {
		t.Fatal("something was decided")
	}
	secret := w.gate.Token()
	look := func(where, s string) {
		if strings.Contains(s, secret) || strings.Contains(s, code) {
			t.Error("the token is in ", where)
		}
	}
	for _, p := range []string{"/api/state", "/api/options", "/api/messages", "/api/connections", "/api/residents/" + r, op} {
		b, _ := json.Marshal(w.do("GET", p, nil))
		look(p, string(b))
	}
	look("the environment", strings.Join(env, "\n"))
	filepath.WalkDir(w.home, func(p string, d os.DirEntry, _ error) error {
		if d != nil && d.Type().IsRegular() {
			b, _ := os.ReadFile(p)
			look(p, string(b))
		}
		return nil
	})
	// Other things still work without it, and the code works once.
	w.do("POST", "/api/messages/"+str(p, "id")+"/read", nil)
	w.do("PATCH", "/api/residents/"+r, M{"role": "跑腿"})
	if got := w.do("POST", "/api/session", M{"code": code}); got["token"] != secret {
		t.Fatal("the window's code was refused")
	}
	if status, _ := w.try("POST", "/api/session", M{"code": code}); status != 403 {
		t.Fatal("a code worked twice")
	}
	w.bare = false
	if o := w.confirm(str(p, "operation", "id")); o["state"] == "proposed" {
		t.Fatal(o)
	}
}

// notices listens to the event stream like the desktop app.
func (w *world) notices() (<-chan host.Notice, func()) {
	ctx, stop := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", w.srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Fatal(err)
	}
	got, ready := make(chan host.Notice, 20), make(chan bool)
	go func() {
		defer res.Body.Close()
		event, first := "", true
		for sc := bufio.NewScanner(res.Body); sc.Scan(); {
			if v, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				if event = v; v == "state" && first {
					close(ready)
					first = false
				}
			} else if v, ok := strings.CutPrefix(sc.Text(), "data: "); ok && event == "notice" {
				var n host.Notice
				json.Unmarshal([]byte(v), &n)
				got <- n
			}
		}
	}()
	select {
	case <-ready:
	case <-time.After(5 * time.Second):
		w.t.Fatal("no stream")
	}
	return got, stop
}

func TestNotices(t *testing.T) {
	w := newWorld(t, clock.Real{})
	got, stop := w.notices()
	defer stop()
	next := func(kind string) host.Notice {
		t.Helper()
		select {
		case n := <-got:
			if n.Kind != kind {
				t.Fatal(kind, n)
			}
			return n
		case <-time.After(5 * time.Second):
			t.Fatal("no notice ", kind)
			return host.Notice{}
		}
	}
	r, m := asking(t, w)
	if n := next("needs_permission"); n.MessageID != str(m, "id") || n.ResidentID != r || n.Title != "小研 请求批准" {
		t.Fatal(n)
	}
	w.press(m, "allow")
	next("task_complete")
	w.idle(r)
	at := "/api/residents/" + r
	w.do("PATCH", at, M{"notifications": M{"needs_permission": false}})
	if n := get(w.do("GET", at, nil), "settings", "notifications"); get(n, "needs_permission") != false || get(n, "could_not_finish") != true {
		t.Fatal(n)
	}
	w.do("POST", at+"/chat", M{"text": "x"})
	w.press(w.asked(r, 2), "allow")
	next("task_complete") // the request itself was silent
	f := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": `{"beats":[{"fail":"坏了"}]}`}), nil)
	w.do("POST", "/api/residents/"+f+"/chat", M{"text": "x"})
	next("could_not_finish")
}

func TestDeniedRequestStaysDeniedAfterAnotherGrant(t *testing.T) {
	got := make(chan bool, 3)
	w, _, r := spied(t, false, func(j executor.Job) string {
		for _, key := range []string{"one", "two", "one"} {
			a, err := j.Ask(t.Context(), executor.Request{Tool: "run", Act: executor.Command, Key: key, Detail: key})
			if err != nil {
				t.Error(err)
			}
			got <- a.Allow
		}
		return "ok"
	})
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "run"})
	w.press(w.asked(r, 1), "deny")
	w.press(w.asked(r, 2), "always")
	w.idle(r)
	if <-got || !<-got || <-got {
		t.Fatal("a later grant overrode an explicit refusal")
	}
}
