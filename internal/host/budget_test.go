package host_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
)

const priced = `{"beats":[],"say":"好。","usage":{"cost":4,"in":1000,"out":200}}`

func budgeted(t *testing.T) (*world, *clock.Fake, string, func() any) {
	c := clock.NewFake(at(20, 10, 0))
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/chat.json": priced, "mock/morning_brief.json": priced}), nil)
	for _, s := range w.automations(r) { // UTC+8, whatever this machine's zone is
		w.do("PATCH", "/api/automations/"+str(s, "id"), M{"timezone": "Asia/Shanghai"})
	}
	return w, c, r, func() any { return get(w.do("GET", "/api/residents/"+r, nil), "settings", "budget") }
}

func TestBudget(t *testing.T) {
	w, c, r, b := budgeted(t)
	home := "/api/residents/" + r
	w.chat(r, "一")
	if get(b(), "cap") != nil || get(b(), "used") != 4.0 || get(b(), "tokens_in") != 1000.0 {
		t.Fatal(b())
	}
	if u := get(w.do("GET", home, nil), "runs", 0, "cost"); get(u, "usd") != 4.0 || get(u, "estimated") != false {
		t.Fatal(u)
	}
	for _, bad := range []any{-1, 0.001, 1e9} {
		if code, _ := w.try("PATCH", home, M{"budget": bad}); code != 400 {
			t.Error("accepted", bad)
		}
	}
	w.do("PATCH", home, M{"budget": 10})
	w.chat(r, "二") // 8 of 10
	if n, body := w.notes(r, "本月预算已使用 80%"); n != 1 || !strings.Contains(body, "$8") {
		t.Fatal(n, body)
	}
	w.restart()
	w.tick(c, at(20, 10, 1))
	if n, _ := w.notes(r, "本月预算已使用 80%"); n != 1 || len(w.of(r, "budget")) != 0 {
		t.Fatal("one notice at 80%", n)
	}
	w.chat(r, "三") // 12 of 10: the one that was running finished
	full := w.of(r, "budget")
	if len(full) != 1 || str(full[0], "section") != "waiting" || !strings.Contains(str(full[0], "body"), "$12") || str(full[0], "actions", 0, "label") != "提高上限" || str(full[0], "actions", 1, "label") != "等待下月" {
		t.Fatal(full)
	}
	// Nothing new starts, by hand or by schedule.
	for _, p := range []string{"/chat", "/trial"} {
		if code, e := w.try("POST", home+p, M{"text": "x"}); code != 409 || !strings.Contains(str(e, "error", "message"), "已达本月预算上限") {
			t.Fatal(p, code, e)
		}
	}
	daily := str(w.automations(r)[0], "id")
	w.do("PATCH", "/api/automations/"+daily, M{"enabled": true})
	w.tick(c, at(21, 8, 0))
	w.tick(c, at(21, 8, 1))
	if len(w.scheduled(r, daily)) != 0 || str(w.automations(r)[0], "today", "status") != "budget" || len(w.of(r, "budget")) != 1 {
		t.Fatal(w.automations(r)[0])
	}
	act := "/api/messages/" + str(full[0], "id") + "/actions/"
	for _, bad := range []string{"", "很多", "11"} {
		if code, _ := w.try("POST", act+"raise", M{"text": bad}); code != 400 {
			t.Error("raised to", bad)
		}
	}
	w.do("POST", act+"raise", M{"text": "$14"})
	if get(b(), "cap") != 14.0 || get(b(), "full") != false || len(w.of(r, "failure")) != 0 {
		t.Fatal(b())
	}
	w.tick(c, at(22, 8, 0))
	w.idle(r) // 16 of 14
	if len(w.scheduled(r, daily)) != 1 || len(w.of(r, "budget")) != 2 {
		t.Fatal("works again until the new cap", w.of(r, "budget"))
	}
	w.do("POST", "/api/messages/"+str(w.of(r, "budget")[0], "id")+"/actions/wait", nil)
	w.tick(c, at(31, 23, 59))
	if get(b(), "full") != true || len(w.of(r, "budget")) != 2 {
		t.Fatal("asked again after 等待下月", b())
	}
	// The first of the month in the resident's zone, which here is still the last
	// of the old one in UTC.
	w.tick(c, time.Date(2027, 1, 1, 0, 0, 0, 0, zone))
	if get(b(), "full") != false || get(b(), "used") != 0.0 || str(b(), "timezone") != "Asia/Shanghai" {
		t.Fatal(b())
	}
	w.chat(r, "新年好")
}

// An unanswered message about the budget goes when the month does, and work
// that was held back goes on by itself.
func TestBudgetHoldsTheContinuation(t *testing.T) {
	c := clock.NewFake(at(20, 10, 0))
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", map[string]string{
		"mock/chat.json":          `{"beats":[{"outbox":{"type":"ask","question":"选哪个","options":["甲","乙"]}}],"say":"问了。","usage":{"cost":4}}`,
		"mock/chat.continue.json": `{"beats":[],"say":"接着做完了。"}`}), M{})
	w.do("PATCH", "/api/residents/"+r, M{"budget": 3})
	w.chat(r, "x")
	w.press(w.of(r, "ask")[0], "opt1")
	w.restart()
	w.idle(r)
	if n := len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)); n != 1 {
		t.Fatal("went on without a budget")
	}
	w.tick(c, time.Date(2027, 1, 2, 0, 0, 0, 0, zone))
	eventually(t, "the held run", func() bool { return len(w.of(r, "note")) == 1 })
	if m := w.of(r, "budget"); len(m) != 1 || m[0]["needs_you"] != false {
		t.Fatal(m)
	}
}

func TestCostIsEstimated(t *testing.T) {
	w, s, r := spied(t, false, nil)
	at := "/api/residents/" + r
	cost := func(u executor.Usage) any {
		s.usage = u
		w.chat(r, "x")
		return get(w.do("GET", at, nil), "runs", 0, "cost")
	}
	if c := cost(executor.Usage{}); c != nil {
		t.Fatal(c)
	}
	used := func() any { return get(w.do("GET", at, nil), "settings", "budget") }
	// A subscription: the price list, whatever the model is called.
	for _, name := range []string{"claude-opus-5-6", "anthropic/claude-opus-5-6-20261101", "claude-opus-5-6[1m]", "opus"} {
		if c := cost(executor.Usage{Cost: 1, In: 1e6, Cached: 5e5, Out: 1e5, Model: name}); get(c, "usd") != 4.1 || get(c, "estimated") != true || get(c, "tokens_cached") != 5e5 {
			t.Fatal(name, c)
		}
	}
	// A model nobody knows: the CLI's own reckoning, else tokens, and it says so.
	if c := cost(executor.Usage{Cost: 1, In: 10, Out: 2, Model: "x"}); get(c, "usd") != 1.0 || get(c, "estimated") != true {
		t.Fatal(c)
	}
	if get(used(), "unpriced") != 0.0 {
		t.Fatal(used())
	}
	if c := cost(executor.Usage{In: 10, Out: 2, Model: "x"}); get(c, "usd") != nil || get(c, "tokens_in") != 10.0 || get(used(), "unpriced") != 1.0 {
		t.Fatal(c, used())
	}
	if c := cost(executor.Usage{Cost: 1, Priced: true, In: 1e6, Model: "opus"}); get(c, "usd") != 1.0 || get(c, "estimated") != false {
		t.Fatal("a bill is a bill", c)
	}
	// Somebody else's endpoint: the CLI's own prices do not apply there.
	conn := str(w.do("PATCH", at, M{"model": M{"executor": "spy", "model": "m", "connection": M{"base_url": "https://a.example.com", "api_key": "k"}}}), "resident", "model", "connection_id")
	if c := cost(executor.Usage{Cost: 1, Priced: true, In: 1e6, Out: 1e6}); get(c, "usd") != nil {
		t.Fatal(c)
	}
	w.do("PATCH", "/api/connections/"+conn, M{"prices": M{"*": M{"in": 0.5, "out": 2}, "M": M{"in": 1, "out": 2, "cached": 0.5}}})
	if c := cost(executor.Usage{Cost: 1, Priced: true, In: 1e6, Out: 1e6}); get(c, "usd") != 2.5 || get(c, "estimated") != true {
		t.Fatal(c)
	}
	if c := cost(executor.Usage{In: 1e6, Cached: 1e6, Out: 1e6, Model: "org/m"}); get(c, "usd") != 2.5 {
		t.Fatal(c)
	}
	if code, _ := w.try("PATCH", "/api/connections/"+conn, M{"prices": M{"m": M{"in": -1}}}); code != 400 {
		t.Fatal(code)
	}
	w.do("PATCH", "/api/connections/"+conn, M{"name": "改名"})
	if c := get(w.do("GET", "/api/options", nil), "connections", 0); get(c, "prices", "*", "out") != 2.0 {
		t.Fatal("the price was forgotten", c)
	}
}

func TestRoleCanBeChanged(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	if v := w.do("PATCH", "/api/residents/"+r, M{"role": " 会议  秘书 "}); str(v, "resident", "role") != "会议 秘书" || !strings.Contains(w.read(r, "resident.json"), "会议 秘书") {
		t.Fatal(v)
	}
	if code, _ := w.try("PATCH", "/api/residents/"+r, M{"role": strings.Repeat("长", 41)}); code != 400 {
		t.Fatal(code)
	}
}
