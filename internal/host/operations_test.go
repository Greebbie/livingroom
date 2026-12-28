package host_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/faketickets"
)

// §6.1: 50 confirms at once, from both entrances, make one ticket.
func TestConfirmTakesEffectOnce(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	op := str(m, "operation", "id")
	if get(m, "operation", "result") != nil {
		t.Fatal("a result before anything was submitted")
	}
	var wg sync.WaitGroup
	for i := range 50 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			path := "/api/operations/" + op + "/confirm"
			if i%2 == 0 {
				path = "/api/messages/" + str(m, "id") + "/actions/confirm"
			}
			if code, out := w.try("POST", path, nil); code != 200 {
				t.Error(code, out)
			}
		}()
	}
	wg.Wait()
	o := w.opState(op, "succeeded")
	w.confirm(op)
	w.do("POST", "/api/operations/"+op+"/decline", nil) // too late, changes nothing
	w.do("POST", "/api/operations/"+op+"/retry", nil)
	time.Sleep(30 * time.Millisecond)
	if n := w.tickets.Posts(); n != 1 {
		t.Fatalf("%d submissions", n)
	}
	tk := w.tickets.Tickets()[0]
	if str(o, "result", "id") != tk.ID || str(o, "result", "url") != tk.URL || w.op(op)["state"] != "succeeded" {
		t.Fatal(o)
	}
	// §6.2: what was previewed is what arrived.
	got := map[string]string{"客户": tk.Customer, "设备": tk.Device, "任务内容": tk.Task, "负责人": tk.Owner, "截止日期": tk.Due}
	for _, row := range get(m, "operation", "preview").([]any) {
		if v, ok := got[str(row, "label")]; ok && v != str(row, "value") {
			t.Errorf("%s: previewed %q, submitted %q", str(row, "label"), str(row, "value"), v)
		}
	}
	if count(w.minutes(), tk.ID+"]") != 1 {
		t.Fatal(w.minutes())
	}
}

// §6.3: the ticket is made but the answer never comes, twenty times over.
func TestCreatedButTimedOut(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	for i := range 20 {
		op := str(w.proposal(r), "operation", "id")
		w.tickets.Inject(faketickets.CreateHang, 1)
		w.confirm(op)
		w.opState(op, "succeeded")
		n := 0
		for _, tk := range w.tickets.Tickets() {
			if tk.Op == op {
				n++
			}
		}
		if n != 1 || w.tickets.Posts() != i+1 {
			t.Fatalf("round %d: %d tickets, %d submissions in total", i, n, w.tickets.Posts())
		}
	}
}

// The service is stopped while the submission is in flight.
func TestRestartWhileSubmitting(t *testing.T) {
	w := newWorld(t, clock.Real{})
	w.cfg.RequestTimeout = time.Minute // it must be the restart that ends the request
	w.restart()
	r := w.moveIn(packOf(t, "penny", nil), nil)
	op := str(w.proposal(r), "operation", "id")
	w.tickets.Inject(faketickets.CreateHang, 1)
	w.confirm(op)
	<-w.tickets.Created()
	w.restart()
	o := w.opState(op, "succeeded")
	if len(w.tickets.Tickets()) != 1 || w.tickets.Posts() != 1 {
		t.Fatal(w.tickets.Tickets(), w.tickets.Posts())
	}
	if !strings.Contains(fmt.Sprint(o["log"]), "曾中途退出") {
		t.Fatal(o["log"])
	}
}

// The ticket shows up only after we have given up and looked once: looking
// again before resubmitting is what prevents a second one.
func TestSlowServerIsNotAskedTwice(t *testing.T) {
	w := newWorld(t, clock.Real{})
	w.cfg.Settle = []time.Duration{0, 30 * time.Millisecond, 300 * time.Millisecond}
	w.restart()
	w.tickets.Delay = 100 * time.Millisecond
	r := w.moveIn(packOf(t, "penny", nil), nil)
	op := str(w.proposal(r), "operation", "id")
	w.tickets.Inject(faketickets.LateCreate, 1)
	w.confirm(op)
	w.opState(op, "succeeded")
	if n := w.tickets.Posts(); n != 1 {
		t.Fatal(n)
	}
}

func TestResubmitOnlyAfterExplicitAbsence(t *testing.T) {
	for _, c := range []struct {
		fault   faketickets.Fault
		times   int
		state   string
		posts   int
		tickets int
	}{
		{faketickets.Drop, 1, "succeeded", 2, 1},           // verified absent, submitted again
		{faketickets.Drop, -1, "failed", 3, 0},             // gives up after three
		{faketickets.Forbidden, 1, "failed", 1, 0},         // a clear no
		{faketickets.LookupDown, -1, "needs_human", 1, 1},  // cannot verify: never again
		{faketickets.AcceptNoSave, 1, "needs_human", 1, 0}, // it said yes but has nothing
	} {
		t.Run(string(c.fault)+fmt.Sprint(c.times), func(t *testing.T) {
			w := newWorld(t, clock.Real{})
			r := w.moveIn(packOf(t, "penny", nil), nil)
			m := w.proposal(r)
			op := str(m, "operation", "id")
			w.do("POST", "/api/messages/"+str(m, "id")+"/read", nil)
			w.tickets.Inject(c.fault, c.times)
			w.confirm(op)
			o := w.opState(op, c.state)
			if w.tickets.Posts() != c.posts || len(w.tickets.Tickets()) != c.tickets {
				t.Fatalf("%d submissions, %d tickets", w.tickets.Posts(), len(w.tickets.Tickets()))
			}
			if c.state == "succeeded" {
				return
			}
			if o["result"] != nil || str(o, "reason") == "" || o["can_retry"] != true {
				t.Fatal(o)
			}
			if strings.Contains(fmt.Sprint(o), serviceKey) {
				t.Fatal("the key leaked into the operation")
			}
			// It is back in front of the user, unread, with the draft intact.
			ws := w.messages("status=waiting")
			if len(ws) != 1 || get(ws[0], "read_at") != nil || len(get(ws[0], "operation", "preview").([]any)) != 6 {
				t.Fatal(ws)
			}
		})
	}
}

// A lookup that ignores its filter must not be read as found, nor as absent.
func TestLooseLookupIsUnclear(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	first := str(w.proposal(r), "operation", "id")
	w.confirm(first)
	w.opState(first, "succeeded")
	op := str(w.proposal(r), "operation", "id")
	w.tickets.Inject(faketickets.LookupLoose, -1)
	w.confirm(op)
	if o := w.opState(op, "needs_human"); o["result"] != nil {
		t.Fatal("somebody else's ticket shown as ours:", o)
	}
	if w.tickets.Posts() != 2 {
		t.Fatal(w.tickets.Posts())
	}
}

// needs_human puts the message back in front of the user; retry looks first.
func TestNeedsHumanThenRetry(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	op := str(m, "operation", "id")
	w.tickets.Inject(faketickets.LookupDown, -1)
	w.confirm(op)
	w.opState(op, "needs_human")
	waiting := w.messages("status=waiting")
	if len(waiting) != 1 || str(waiting[0], "id") != str(m, "id") || get(waiting[0], "read_at") != nil || str(waiting[0], "actions", 0, "key") != "retry" {
		t.Fatal(waiting)
	}
	w.tickets.Inject(faketickets.None, 0)
	w.do("POST", "/api/operations/"+op+"/retry", nil)
	w.opState(op, "succeeded")
	if w.tickets.Posts() != 1 || len(w.tickets.Tickets()) != 1 {
		t.Fatal("retry submitted again although the ticket was there")
	}
	if len(w.messages("status=waiting")) != 0 {
		t.Fatal("still waiting after it was done")
	}
}

// The user took care of it: nothing may be submitted any more.
func TestHandledIsFinal(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	op := str(m, "operation", "id")
	w.tickets.Inject(faketickets.Drop, -1)
	w.confirm(op)
	w.opState(op, "failed")
	n := w.tickets.Posts()
	w.tickets.Inject(faketickets.None, 0)
	w.do("POST", "/api/messages/"+str(m, "id")+"/actions/handled", nil)
	w.do("POST", "/api/operations/"+op+"/retry", nil)
	w.restart()
	time.Sleep(50 * time.Millisecond)
	if w.tickets.Posts() != n || w.op(op)["state"] != "failed" {
		t.Fatal(w.op(op))
	}
}

// §6.5: the ticket is there, the minutes are not updated; retry does only that.
func TestFollowupRetriedAlone(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	op := str(m, "operation", "id")
	file := filepath.Join(w.out, "周会纪要.md")
	if err := os.Rename(file, file+".away"); err != nil {
		t.Fatal(err)
	}
	w.confirm(op)
	o := w.opState(op, "succeeded")
	tk := w.tickets.Tickets()[0].ID
	if str(o, "followups", 0, "state") != "failed" || o["can_retry"] != true ||
		!strings.Contains(str(o, "summary"), tk) || !strings.Contains(str(o, "summary"), "纪要未更新") {
		t.Fatal(o)
	}
	if ws := w.messages("status=waiting"); len(ws) != 1 {
		t.Fatal("a half-done operation must stay with the user", ws)
	}
	if err := os.Rename(file+".away", file); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() { defer wg.Done(); w.try("POST", "/api/operations/"+op+"/retry", nil) }()
	}
	wg.Wait()
	eventually(t, "the minutes updated", func() bool { return str(w.op(op), "followups", 0, "state") == "succeeded" })
	if w.tickets.Posts() != 1 || count(w.minutes(), tk+"]") != 1 {
		t.Fatal(w.tickets.Posts(), w.minutes())
	}
}

// A declined proposal stays declined, and the resident hears about it once.
func TestDeclineAndContinuation(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	op := str(m, "operation", "id")
	w.do("POST", "/api/messages/"+str(m, "id")+"/actions/decline", nil)
	w.confirm(op) // no way back
	eventually(t, "the continuation", func() bool {
		return len(get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)) == 2
	})
	w.restart() // must not continue a second time
	time.Sleep(50 * time.Millisecond)
	runs := get(w.do("GET", "/api/residents/"+r, nil), "runs").([]any)
	if len(runs) != 2 || str(runs[0], "kind") != "continuation" || str(runs[1], "status") != "done" {
		t.Fatal(runs)
	}
	if w.tickets.Posts() != 0 || w.op(op)["state"] != "declined" {
		t.Fatal(w.op(op))
	}
}

// §6.7: reading is not deciding.
func TestReadIsNotResolved(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "penny", nil), nil)
	m := w.proposal(r)
	for _, x := range w.messages("") {
		w.do("POST", "/api/messages/"+str(x, "id")+"/read", nil)
	}
	got := w.do("POST", "/api/messages/"+str(m, "id")+"/read", nil)["message"]
	if get(got, "read_at") == nil || get(got, "resolved_at") != nil || str(got, "section") != "waiting" {
		t.Fatal(got)
	}
	if ws := w.messages("status=waiting"); len(ws) != 1 || str(ws[0], "id") != str(m, "id") {
		t.Fatal(ws)
	}
	st := w.do("GET", "/api/state", nil)
	if get(st, "residents", 0, "unread") != 0.0 || get(st, "residents", 0, "pending") != 1.0 || get(st, "mailbox", "waiting") != 1.0 {
		t.Fatal(st)
	}
	w.confirm(str(m, "operation", "id"))
	eventually(t, "resolved", func() bool { return len(w.messages("status=waiting")) == 0 })
}
