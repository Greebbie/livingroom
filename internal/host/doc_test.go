package host_test

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/clock"
)

// docs/api.md is what the UI is written against. Its examples must have exactly
// the keys the server sends.
func TestAPIDocIsTrue(t *testing.T) {
	b, err := os.ReadFile("../../docs/api.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(b), "\r\n", "\n")
	example := func(heading string) M {
		_, rest, ok := strings.Cut(doc, "\n"+heading)
		if !ok {
			t.Fatal("no section ", heading)
		}
		_, rest, _ = strings.Cut(rest, "```json\n")
		code, _, _ := strings.Cut(rest, "```")
		var m M
		if err := json.Unmarshal([]byte(code), &m); err != nil {
			t.Fatal(heading, err)
		}
		return m
	}
	same := func(name string, want, got any) {
		t.Helper()
		w, _ := want.(M)
		g, _ := got.(M)
		a, b := slices.Sorted(maps.Keys(w)), slices.Sorted(maps.Keys(g))
		if len(a) == 0 || !slices.Equal(a, b) {
			t.Errorf("%s\n documented %v\n sent       %v", name, a, b)
		}
	}

	w := newWorld(t, clock.Real{})
	z := packOf(t, "penny", map[string]string{"mock/chat.json": `{"allowance":{"windows":[{"minutes":300,"used":38,"resets_at":"2099-01-01T00:00:00Z"}]},"beats":[{"step":"x","wait_ms":60000}]}`, "mock/day_end.continue.json": `{"say":"记进待办了。","usage":{"cost":0.01,"in":10,"out":2}}`})
	pv, dpv := w.do("POST", "/api/previews", z), example("## POST /api/previews")
	same("preview", dpv, pv)
	same("preview.model", dpv["model"], pv["model"])
	same("preview.appearance", example("### Resident")["appearance"], pv["appearance"])
	for _, k := range []string{"rows", "blanks", "services"} {
		same("preview."+k, get(dpv, k, 0), get(pv, k, 0))
	}
	r := w.moveIn(z, M{"model": M{"executor": "mock", "model": "m", "connection": M{"base_url": "https://m.example.com", "api_key": "k"}}})
	w.do("PATCH", "/api/automations/"+str(w.automations(r)[0], "id"), M{"enabled": true})
	w.do("PATCH", "/api/automations/"+str(w.automations(r)[1], "id"), M{"enabled": true})
	w.do("PUT", "/api/residents/"+r+"/tools/notion", M{"url": "https://t.example.com", "keys": []string{"Authorization"}})
	m := w.proposal(r)
	w.confirm(str(m, "operation", "id"))
	o := w.opState(str(m, "operation", "id"), "succeeded")
	eventually(t, "idle", func() bool {
		return get(w.do("GET", "/api/state", nil), "residents", 0, "run") == nil && len(w.messages("resident="+r)) == 3
	})
	w.do("POST", "/api/residents/"+r+"/chat", M{"text": "在吗"})

	st, res := w.do("GET", "/api/state", nil), example("### Resident")
	same("state", example("## GET /api/state"), st)
	same("mailbox", example("## GET /api/state")["mailbox"], st["mailbox"])
	same("resident", res, get(st, "residents", 0))
	same("resident.run", res["run"], get(st, "residents", 0, "run"))
	same("resident.model", res["model"], get(st, "residents", 0, "model"))
	same("resident.next", res["next"], get(st, "residents", 0, "next"))
	same("message", example("### Message"), m)
	same("message.action", get(example("### Message"), "actions", 0), get(m, "actions", 0))
	same("operation", example("### Operation"), o)
	for _, k := range []string{"preview", "followups", "log"} {
		same("operation."+k, get(example("### Operation"), k, 0), get(o, k, 0))
	}
	same("operation.result", example("### Operation")["result"], o["result"])
	card, dcard := w.do("GET", "/api/residents/"+r, nil), example("## GET /api/residents/:id")
	same("card", dcard, card)
	set, dset := card["settings"], dcard["settings"]
	same("settings", dset, set)
	for _, k := range []string{"skills", "tools", "actions", "services"} {
		same("settings."+k, get(dset, k, 0), get(set, k, 0))
	}
	same("settings.memory", get(dset, "memory"), get(set, "memory"))
	for _, k := range []string{"permission", "budget", "notifications"} {
		same("settings."+k, get(dset, k), get(set, k))
	}
	same("run.cost", example("### Run")["cost"], get(card, "runs", 1, "cost"))
	same("settings.memory.files", get(dset, "memory", "files", 0), get(set, "memory", "files", 0))
	same("settings.tools.keys", get(dset, "tools", 0, "keys", 0), get(set, "tools", 0, "keys", 0))
	same("settings.actions.last", get(dset, "actions", 0, "last"), get(set, "actions", 0, "last"))
	same("automation", example("### Automation"), get(set, "automations", 0))
	same("automation.today", example("### Automation")["today"], get(set, "automations", 0, "today"))
	opt, dopt := w.do("GET", "/api/options", nil), example("## GET /api/options")
	same("options", dopt, opt)
	same("options.executors", get(dopt, "executors", 0), get(opt, "executors", 0))
	same("options.modes", get(dopt, "modes", 0), get(opt, "modes", 0))
	same("options.install", dopt["install"], opt["install"])
	same("options.sources", get(dopt, "sources", 0), get(opt, "sources", 0))
	same("connection", example("### Connection"), get(opt, "connections", 0))
	same("run", example("### Run"), get(card, "runs", 0))
	same("delivery", example("### DeliveryBrief"), get(card, "deliveries", 0))

	own := w.moveIn(z, nil) // with the login of the machine, so there is an allowance
	w.do("POST", "/api/residents/"+own+"/chat", M{"text": "在吗"})
	var left any
	eventually(t, "an allowance", func() bool {
		left = w.do("POST", "/api/residents/"+own+"/allowance", nil)["allowance"]
		return left != nil
	})
	same("settings.allowance", dset.(M)["allowance"], left)
	same("settings.allowance.windows", get(dset, "allowance", "windows", 0), get(left, "windows", 0))
}
