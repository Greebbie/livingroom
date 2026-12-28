package host_test

import (
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/clock"
)

// A run somebody expects a result from is not simply done when there is none.
func TestRunWithoutAResult(t *testing.T) {
	const refused = "Failed to create unified exec process"
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{
		"mock/morning_brief.json": `{"say":"我没能写出文件。","trouble":"` + refused + `"}`,
		"mock/weekly_review.json": `{"beats":[{"outbox":{"type":"note","text":"本周没有新内容。"}}],"say":"好"}`,
		"mock/chat.json":          `{"say":"我没能运行命令。","trouble":"` + refused + `"}`,
	}), nil)
	last := func() M {
		w.idle(r)
		return get(w.do("GET", "/api/residents/"+r, nil), "runs", 0).(M)
	}
	pending := func() float64 { return get(w.do("GET", "/api/state", nil), "residents", 0, "pending").(float64) }

	w.do("POST", "/api/residents/"+r+"/trial", nil)
	run := last()
	if str(run, "status") != "empty" || str(run, "reason") != refused {
		t.Fatal(run)
	}
	m := w.messages("resident=" + r)[0].(M)
	if str(m, "kind") != "failure" || str(m, "title") != "已结束，未交付成果" || !strings.Contains(str(m, "body"), "我没能写出文件。") || !strings.Contains(str(m, "body"), refused) ||
		m["needs_you"] != true || str(m, "actions", 0, "key") != "rerun" {
		t.Fatal(m)
	}
	// It counts like a failure: as something new, and once read as something open.
	if n := get(w.do("GET", "/api/state", nil), "residents", 0, "unread"); n != 1.0 {
		t.Fatal(n)
	}
	w.do("POST", "/api/messages/"+str(m, "id")+"/read", nil)
	if pending() != 1 {
		t.Fatal(pending())
	}
	// Again, from the button: the same is expected of it.
	w.do("POST", "/api/messages/"+str(m, "id")+"/actions/rerun", nil)
	if run := last(); str(run, "kind") != "rerun" || str(run, "status") != "empty" {
		t.Fatal(run)
	}

	// A chat is answered in words. The record still says why.
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "在吗"})
	if run := last(); str(run, "status") != "done" || str(run, "reason") != refused {
		t.Fatal(run)
	}
	if m := w.messages("resident=" + r); len(m) == 0 || str(m[0], "kind") == "failure" && str(m[0], "body") == "我没能运行命令。" {
		t.Fatal(m)
	}

	// A message it chose to send is a result.
	n := len(w.messages("resident=" + r))
	weekly := ""
	for _, a := range w.automations(r) {
		if strings.Contains(str(a, "name"), "每周") {
			weekly = str(a, "id")
		}
	}
	w.do("POST", "/api/residents/"+r+"/trial", M{"automation_id": weekly})
	if run := last(); str(run, "status") != "done" || str(run, "reason") != "" || len(w.messages("resident="+r)) != n+1 {
		t.Fatal(run, w.messages("resident="+r))
	}
	if m := w.messages("resident=" + r)[0]; str(m, "kind") != "note" || str(m, "body") != "本周没有新内容。" || get(m, "needs_you") != false {
		t.Fatal(m)
	}
}

func TestRejectedDeliveryOffersRerun(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{
		"mock/morning_brief.json": `{"beats":[{"outbox":{"type":"delivery","path":"missing.md","title":"Daily"}}],"say":"Done"}`,
	}), nil)
	w.do("POST", "/api/residents/"+r+"/trial", nil)
	w.idle(r)
	if status := str(w.do("GET", "/api/residents/"+r, nil), "runs", 0, "status"); status != "empty" {
		t.Fatal(status)
	}
	if ms := w.of(r, "failure"); len(ms) != 1 || ms[0]["needs_you"] != true || str(ms[0], "actions", 0, "key") != "rerun" {
		t.Fatal(w.messages("resident=" + r))
	}
}

func TestSilentTrialIsEmpty(t *testing.T) {
	w := newWorld(t, clock.Real{})
	r := w.moveIn(packOf(t, "scout", map[string]string{"mock/morning_brief.json": "{}"}), nil)
	w.do("POST", "/api/residents/"+r+"/trial", nil)
	w.idle(r)
	if status := str(w.do("GET", "/api/residents/"+r, nil), "runs", 0, "status"); status != "empty" {
		t.Fatal(status)
	}
}
