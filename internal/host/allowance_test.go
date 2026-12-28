package host_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
)

func windowOf(minutes, used int, resets time.Time) executor.Window {
	return executor.Window{Minutes: minutes, Used: &used, ResetsAt: &resets, Reached: used >= 100}
}

func TestAllowanceBelongsToTheLogin(t *testing.T) {
	c := clock.NewFake(at(21, 10, 0)) // a Monday
	w := newWorld(t, c)
	week := at(24, 9, 0)
	// The first run says 38 % of five hours and 95 % of the week; the second only
	// speaks of the week, which is gone.
	z := packOf(t, "scout", map[string]string{
		"mock/chat.json": `{"say":"好。","allowance":{"windows":[{"minutes":300,"used":38,"resets_at":"` + at(21, 14, 0).Format(time.RFC3339) + `"},{"minutes":10080,"used":95,"resets_at":"` + week.Format(time.RFC3339) + `"}]}}`})
	a, b := w.moveIn(z, nil), w.moveIn(z, nil)
	keyed := w.moveIn(z, M{"model": M{"executor": "mock", "model": "m", "connection": M{"base_url": "https://m.example.com", "api_key": "k"}}})
	of := func(r string) any { return get(w.do("GET", "/api/residents/"+r, nil), "settings", "allowance") }
	limit := func(r string) string { return str(w.do("GET", "/api/residents/"+r, nil), "resident", "limit") }
	if of(a) != nil || limit(a) != "" {
		t.Fatal("nothing is known yet", of(a))
	}
	w.chat(a, "一")
	if get(of(b), "windows", 0, "used") != 38.0 || get(of(b), "windows", 1, "minutes") != 10080.0 || get(of(b), "title") != "剧本" || str(of(b), "as_of") == "" {
		t.Fatal(of(b))
	}
	if limit(b) != "剧本 本周额度已使用 95%，周四 9:00 重置。" {
		t.Fatal(limit(b))
	}
	if of(keyed) != nil || limit(keyed) != "" {
		t.Fatal("whoever pays with a key has no part in it")
	}
	w.restart()
	if get(of(a), "windows", 1, "used") != 95.0 {
		t.Fatal("kept", of(a))
	}

	// What has started over says nothing any more.
	c.Set(at(21, 14, 1))
	if n := len(get(of(a), "windows").([]any)); n != 1 {
		t.Fatal(of(a))
	}
	c.Set(week.Add(time.Minute))
	if of(a) != nil || limit(a) != "" {
		t.Fatal(of(a))
	}
}

func TestARunThatTheAllowanceEnds(t *testing.T) {
	c := clock.NewFake(at(21, 10, 0))
	w := newWorld(t, c)
	z := packOf(t, "scout", map[string]string{
		"mock/chat.json": `{"limited":true,"allowance":{"partial":true,"windows":[{"minutes":300,"reached":true,"resets_at":"` + at(21, 14, 0).Format(time.RFC3339) + `"}]},"beats":[{"fail":"429 usage_limit_reached"}]}`})
	r := w.moveIn(z, nil)
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "写"})
	w.idle(r)
	m := w.of(r, "failure")
	if len(m) != 1 || !strings.Contains(str(m[0], "body"), "剧本 5 小时额度已用完，今天 14:00 重置。") || strings.Contains(str(m[0], "body"), "429") {
		t.Fatal(m)
	}
	if get(w.do("GET", "/api/residents/"+r, nil), "settings", "allowance", "windows", 0, "used") != nil {
		t.Fatal("no number was given, so there is none")
	}
	defer lang.Set(lang.Chinese)
	w.do("PATCH", "/api/settings", M{"language": "en"})
	if s := str(w.do("GET", "/api/residents/"+r, nil), "resident", "limit"); s != "剧本's 5-hour limit is reached. It resets today 14:00." {
		t.Fatal(s)
	}
}

func TestAllowanceIsAskedForWhenLookedAt(t *testing.T) {
	w := newWorld(t, clock.Real{})
	asked, answer := 0, errors.New("offline")
	soon := time.Now().Add(time.Hour)
	reply := executor.Allowance{Windows: []executor.Window{windowOf(300, 12, soon)}}
	w.stop()
	w.meter = func(context.Context, executor.Executor) (executor.Allowance, error) { asked++; return reply, answer }
	w.open()
	r := w.moveIn(packOf(t, "scout", nil), nil)
	look := func() any { return w.do("POST", "/api/residents/"+r+"/allowance", nil)["allowance"] }
	if look() != nil || asked != 1 {
		t.Fatal(asked)
	}
	w.do("GET", "/api/residents/"+r, nil)
	look() // at once again
	if asked != 1 {
		t.Fatal("asked again within seconds, or by looking at the page:", asked)
	}
	answer = nil
	w.chat(r, "一")
	eventually(t, "a look after the run", func() bool { return get(look(), "windows", 0, "used") == 12.0 })
	w.restart()
	reply = executor.Allowance{} // signed in with a key since then
	if look() != nil {
		t.Fatal("a login without limits has none")
	}
}
