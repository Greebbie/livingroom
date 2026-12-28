package host_test

import (
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
)

var zone = time.FixedZone("CST", 8*3600)

func at(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, zone) }

func (w *world) tick(c *clock.Fake, t time.Time) {
	w.t.Helper()
	c.Set(t)
	if err := w.h.Tick(); err != nil {
		w.t.Fatal(err)
	}
}

// scheduled returns the runs of an automation, newest first.
func (w *world) scheduled(r, sched string) (out []M) {
	w.t.Helper()
	for _, x := range get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any) {
		if str(x, "automation_id") == sched {
			out = append(out, x.(M))
		}
	}
	return
}

func (w *world) notes(r, title string) (n int, body string) {
	for _, m := range w.messages("resident=" + r) {
		if str(m, "kind") == "note" && strings.Contains(str(m, "title"), title) {
			if n++; n == 1 {
				body = str(m, "body") // the newest
			}
		}
	}
	return
}

func started(t *testing.T) (*world, *clock.Fake, string, string, string) {
	c := clock.NewFake(at(21, 10, 0)) // Monday
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", nil), nil)
	s := w.automations(r)
	if get(s[0], "enabled") != false || get(s[0], "next_at") != nil {
		t.Fatal("arrived switched on", s)
	}
	for _, a := range s {
		w.do("PATCH", "/api/automations/"+str(a, "id"), M{"enabled": true})
	}
	card := w.do("GET", "/api/residents/"+r, nil)
	if str(card, "resident", "next", "at") != at(22, 8, 0).Format(time.RFC3339) {
		t.Fatal(card)
	}
	return w, c, r, str(s[0], "id"), str(s[1], "id") // daily 08:00 catch_up, weekly fri 17:00 skip
}

// §6.8: one slot, one run, across repeated ticks, restarts and clock changes.
func TestSlotRunsOnce(t *testing.T) {
	w, c, r, daily, _ := started(t)
	w.tick(c, at(22, 7, 59))
	if len(w.scheduled(r, daily)) != 0 {
		t.Fatal("early")
	}
	for range 5 {
		w.tick(c, at(22, 8, 0))
	}
	w.tick(c, at(22, 8, 1))
	w.restart()
	w.tick(c, at(22, 7, 50)) // the clock is set back
	w.tick(c, at(22, 8, 2))
	if rs := w.scheduled(r, daily); len(rs) != 1 || str(rs[0], "slot") != "2026-12-22 08:00" {
		t.Fatal(rs)
	}
	if n, _ := w.notes(r, ""); n != 0 {
		t.Fatal("an on-time run needs no explanation")
	}
	w.tick(c, at(23, 8, 0))
	if len(w.scheduled(r, daily)) != 2 {
		t.Fatal("the next day did not run")
	}
}

// Asleep over 8:00 with catch_up: one run, one note.
func TestMissedCaughtUpOnce(t *testing.T) {
	w, c, r, daily, _ := started(t)
	w.tick(c, at(22, 7, 0))
	for range 3 {
		w.tick(c, at(22, 9, 30))
	}
	if rs := w.scheduled(r, daily); len(rs) != 1 {
		t.Fatal(rs)
	}
	if n, b := w.notes(r, "补运行"); n != 1 || !strings.Contains(b, "今天 8:00") || !strings.Contains(b, "补运行一次") {
		t.Fatal(n, b)
	}
	// Three days off, service down as well: still one run.
	w.stop()
	c.Set(at(25, 12, 0))
	w.open()
	if rs := w.scheduled(r, daily); len(rs) != 2 || str(rs[0], "slot") != "2026-12-25 08:00" {
		t.Fatal(rs)
	}
	if n, b := w.notes(r, "补运行"); n != 2 || !strings.Contains(b, "另有 2 次未运行") {
		t.Fatal(n, b)
	}
}

// Asleep over Friday 17:00 with skip: no run, one note.
func TestMissedSkipped(t *testing.T) {
	w, c, r, _, weekly := started(t)
	w.tick(c, at(25, 16, 59))
	for range 3 {
		w.tick(c, at(25, 20, 0))
	}
	if rs := w.scheduled(r, weekly); len(rs) != 0 {
		t.Fatal(rs)
	}
	if n, b := w.notes(r, "未能运行"); n != 1 || !strings.Contains(b, "下次运行：1 月 1 日 17:00") {
		t.Fatal(n, b)
	}
}

func TestTodayOnly(t *testing.T) {
	w, c, r, daily, _ := started(t)
	w.tick(c, at(22, 7, 0))
	s := w.do("POST", "/api/automations/"+daily+"/today", M{"action": "postpone", "at": "10:30"})
	if str(s, "automation", "today", "status") != "postponed" || str(s, "automation", "cron") != "0 8 * * *" {
		t.Fatal(s)
	}
	w.tick(c, at(22, 8, 1))
	w.tick(c, at(22, 10, 0))
	if len(w.scheduled(r, daily)) != 0 {
		t.Fatal("ran at the old time")
	}
	w.tick(c, at(22, 10, 30))
	w.tick(c, at(22, 10, 31))
	if len(w.scheduled(r, daily)) != 1 {
		t.Fatal("postponed run missing or doubled")
	}
	if code, _ := w.try("POST", "/api/automations/"+daily+"/today", M{"action": "skip"}); code != 409 {
		t.Fatal(code)
	}
	w.tick(c, at(23, 7, 0))
	w.do("POST", "/api/automations/"+daily+"/today", M{"action": "skip"})
	w.tick(c, at(23, 9, 0))
	if len(w.scheduled(r, daily)) != 1 {
		t.Fatal("ran although skipped")
	}
	w.tick(c, at(24, 8, 0))
	if len(w.scheduled(r, daily)) != 2 {
		t.Fatal("skip lasted longer than a day")
	}
	// Moving the schedule after today's run does not run it twice today.
	w.do("PATCH", "/api/automations/"+daily, M{"cron": "0 9 * * *"})
	w.tick(c, at(24, 9, 0))
	if len(w.scheduled(r, daily)) != 2 {
		t.Fatal("ran twice in one day")
	}
	w.tick(c, at(25, 9, 0))
	if len(w.scheduled(r, daily)) != 3 {
		t.Fatal("new time ignored")
	}
}

func TestRest(t *testing.T) {
	w, c, r, daily, _ := started(t)
	st := w.do("POST", "/api/residents/"+r+"/rest", M{"until": at(24, 0, 0)})
	if get(st, "resident", "resting") != true || !strings.HasPrefix(str(st, "resident", "next", "at"), at(24, 8, 0).Format("2006-01-02T15:04")) {
		t.Fatal(st)
	}
	w.tick(c, at(22, 8, 0))
	w.tick(c, at(24, 7, 0)) // slept through the 23rd and past the end of the rest
	if n, _ := w.notes(r, ""); n != 0 || len(w.scheduled(r, daily)) != 0 {
		t.Fatal("worked or apologised while resting")
	}
	w.tick(c, at(24, 8, 0))
	if len(w.scheduled(r, daily)) != 1 {
		t.Fatal("did not wake up")
	}
	w.do("POST", "/api/residents/"+r+"/rest", nil)
	w.tick(c, at(26, 9, 0))
	st = w.do("POST", "/api/residents/"+r+"/resume", nil)
	w.tick(c, at(26, 9, 1))
	if len(w.scheduled(r, daily)) != 1 || get(st, "resident", "next") == nil {
		t.Fatal(st)
	}
}

// Several rounds a day, in another time zone: each once, whatever happens.
func TestManyRoundsInAnotherZone(t *testing.T) {
	c := clock.NewFake(at(21, 10, 0)) // 11:00 in Tokyo
	w := newWorld(t, c)
	r := w.moveIn(packOf(t, "scout", nil), nil)
	a := w.do("POST", "/api/residents/"+r+"/automations", M{"name": "巡看", "prompt": "看一眼。", "cron": "0 9-13/2 * * *", "timezone": "Asia/Tokyo"})
	id := str(a, "automation", "id")
	if s := str(a, "automation", "next_at"); !strings.HasPrefix(s, at(21, 12, 0).Format("2006-01-02T15:04")) || get(a, "automation", "enabled") != true {
		t.Fatal(a) // 13:00 in Tokyo; 11:00 is exactly now, and past
	}
	for range 3 {
		w.tick(c, at(21, 12, 0))
	}
	w.restart()
	w.tick(c, at(21, 12, 3))
	if rs := w.scheduled(r, id); len(rs) != 1 || str(rs[0], "slot") != "2026-12-21 13:00" || str(rs[0], "name") != "巡看" {
		t.Fatal(rs)
	}
	// Skip the next one only.
	w.tick(c, at(22, 7, 0))
	w.do("POST", "/api/automations/"+id+"/today", M{"action": "skip"})
	w.tick(c, at(22, 8, 0))
	w.tick(c, at(22, 10, 0))
	if rs := w.scheduled(r, id); len(rs) != 2 || str(rs[0], "slot") != "2026-12-22 11:00" {
		t.Fatal(rs)
	}
	// Asleep over several: made up for once.
	w.tick(c, at(24, 9, 0))
	if rs := w.scheduled(r, id); len(rs) != 3 || str(rs[0], "slot") != "2026-12-24 09:00" {
		t.Fatal(rs)
	}
	if n, b := w.notes(r, "补运行"); n != 1 || !strings.Contains(b, "另有 4 次未运行") {
		t.Fatal(n, b)
	}
	// Switched off for a while is not missed, and a change of name and prompt keeps the slots.
	w.do("PATCH", "/api/automations/"+id, M{"enabled": false})
	w.tick(c, at(25, 9, 0))
	w.do("PATCH", "/api/automations/"+id, M{"enabled": true, "name": "看看", "prompt": "看两眼。"})
	w.tick(c, at(25, 9, 1))
	if rs := w.scheduled(r, id); len(rs) != 3 {
		t.Fatal(rs)
	}
	w.tick(c, at(25, 10, 0))
	if rs := w.scheduled(r, id); len(rs) != 4 || str(rs[0], "name") != "看看" {
		t.Fatal(rs)
	}
	for _, bad := range []M{{"cron": "0 25 * * *"}, {"timezone": "Mars/Base"}, {"prompt": " "}, {"missed": "maybe"}} {
		if code, _ := w.try("PATCH", "/api/automations/"+id, bad); code != 400 {
			t.Error("accepted", bad)
		}
	}
	w.do("DELETE", "/api/automations/"+id, nil)
	w.tick(c, at(26, 10, 0))
	if rs := w.scheduled(r, id); len(rs) != 4 {
		t.Fatal("ran after it was deleted")
	}
}
