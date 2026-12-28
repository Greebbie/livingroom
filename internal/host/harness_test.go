package host_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/faketickets"
	"github.com/Greebbie/livingroom/internal/getcli"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/pack"
)

const serviceKey = "ticket-key-SENTINEL"

// world is a room, a ticket service and the HTTP API in between. Tests talk
// to the API, like the window does.
type world struct {
	t       *testing.T
	home    string
	out     string
	clk     clock.Clock
	cfg     operation.Config
	exec    []executor.Executor
	orca    func() importer.Orca
	copy    bool
	limit   time.Duration
	detect  func(context.Context, executor.Executor) executor.Status
	release getcli.Release
	meter   func(context.Context, executor.Executor) (executor.Allowance, error)
	h       *host.Host
	srv     *httptest.Server
	gate    *api.Gate
	bare    bool // send no token, like anybody who is not the window
	tickets *faketickets.Service
	tsrv    *httptest.Server
}

type M = map[string]any

func newWorld(t *testing.T, clk clock.Clock) *world {
	w := &world{t: t, home: t.TempDir(), out: t.TempDir(), clk: clk, tickets: faketickets.New(), orca: func() importer.Orca { return importer.Orca{} },
		// The machine that runs the tests is not asked what it has.
		detect: func(_ context.Context, e executor.Executor) executor.Status {
			return executor.Status{Found: e.Name() == "mock" || e.Name() == "spy", Login: executor.SignedIn}
		},
		cfg: operation.Config{RequestTimeout: 150 * time.Millisecond, Settle: []time.Duration{0, 5 * time.Millisecond, 10 * time.Millisecond}}}
	w.tickets.Key = serviceKey
	w.tsrv = httptest.NewServer(w.tickets)
	t.Cleanup(w.tsrv.Close)
	w.open()
	t.Cleanup(w.stop)
	return w
}

func (w *world) open() {
	w.t.Helper()
	h, err := host.Open(host.Config{Home: w.home, Clock: w.clk, Operations: w.cfg, PollOutbox: 5 * time.Millisecond, Executors: w.exec, Orca: w.orca, CopySkills: w.copy, RunTimeout: w.limit, Detect: w.detect, Release: w.release,
		Metered: func(e executor.Executor) bool { return w.meter != nil }, Meter: func(ctx context.Context, e executor.Executor) (executor.Allowance, error) { return w.meter(ctx, e) }})
	if err != nil {
		w.t.Fatal(err)
	}
	w.h, w.gate = h, api.NewGate()
	w.srv = httptest.NewServer(api.New(h, fstest.MapFS{}, w.gate))
	if err := h.Start(); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) stop() {
	if w.h != nil {
		w.srv.Close()
		if err := w.h.Close(); err != nil {
			w.t.Error(err)
		}
		w.h = nil
	}
}

func (w *world) restart() { w.t.Helper(); w.stop(); w.open() }

func (w *world) try(method, path string, body any) (int, M) {
	w.t.Helper()
	var rd io.Reader
	ct := "application/json"
	if b, ok := body.([]byte); ok {
		rd, ct = bytes.NewReader(b), "application/octet-stream"
	} else if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			w.t.Fatal(err)
		}
		rd = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, w.srv.URL+path, rd)
	req.Header.Set("Content-Type", ct)
	if !w.bare {
		req.Header.Set(api.TokenHeader, w.gate.Token())
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		w.t.Error(err)
		return 0, nil
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var out M
	if err := json.Unmarshal(b, &out); err != nil {
		w.t.Errorf("%s %s: %v: %s", method, path, err, b)
	}
	return res.StatusCode, out
}

func (w *world) do(method, path string, body any) M {
	w.t.Helper()
	code, out := w.try(method, path, body)
	if code < 200 || code > 299 {
		w.t.Fatalf("%s %s: %d %v", method, path, code, out)
	}
	return out
}

// get walks a decoded JSON value: get(m, "resident", "id").
func get(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(M)
			v = m[k]
		case int:
			l, _ := v.([]any)
			if k >= len(l) {
				return nil
			}
			v = l[k]
		}
	}
	return v
}

func str(v any, path ...any) string { s, _ := get(v, path...).(string); return s }

func eventually(t *testing.T, what string, fn func() bool) {
	t.Helper()
	for end := time.Now().Add(15 * time.Second); time.Now().Before(end); time.Sleep(3 * time.Millisecond) {
		if fn() {
			return
		}
	}
	t.Fatal("never happened: ", what)
}

var waits = regexp.MustCompile(`"wait_ms": \d+`)

// packOf loads a sample pack with files replaced. It adds what the Mock executor
// plays for it, which is in testdata because it is no part of the product.
func packOf(t *testing.T, name string, replace map[string]string) []byte {
	t.Helper()
	files, _, err := pack.ReadDir(filepath.Join("..", "..", "packs", "zh", name), nil)
	if err != nil {
		t.Fatal(err)
	}
	mock, _, err := pack.ReadDir(filepath.Join("testdata", "mock", name), nil)
	if err != nil {
		t.Fatal(err)
	}
	for f, b := range mock {
		files["mock/"+f] = waits.ReplaceAll(b, []byte(`"wait_ms": 0`))
	}
	for f, s := range replace {
		files[f] = []byte(s)
	}
	z, err := pack.ZipFiles(files)
	if err != nil {
		t.Fatal(err)
	}
	return z
}

// moveIn takes a zip, or the JSON body of a preview.
func (w *world) moveIn(from any, extra M) string {
	w.t.Helper()
	pv := w.do("POST", "/api/previews", from)
	in := M{"token": pv["token"], "model": M{"executor": "mock"}, "delivery_dir": w.out}
	if get(pv, "services", 0) != nil {
		in["services"] = M{"tickets": M{"base_url": w.tsrv.URL, "api_key": serviceKey}}
	}
	for k, v := range extra {
		in[k] = v
	}
	return str(w.do("POST", "/api/residents", in), "resident", "id")
}

func (w *world) messages(query string) []any {
	w.t.Helper()
	l, _ := w.do("GET", "/api/messages?"+query, nil)["messages"].([]any)
	return l
}

// proposal runs a trial and returns the message that proposes a ticket.
func (w *world) proposal(resident string) M {
	w.t.Helper()
	run := str(w.do("POST", "/api/residents/"+resident+"/trial", nil), "run", "id")
	var found M
	eventually(w.t, "a proposal", func() bool {
		for _, m := range w.messages("resident=" + resident) {
			if str(m, "kind") == "propose" && str(m, "run_id") == run {
				found = m.(M)
			}
		}
		return found != nil && w.run(resident, run)["status"] == "waiting"
	})
	return found
}

func (w *world) run(resident, id string) M {
	w.t.Helper()
	for _, r := range get(w.do("GET", "/api/residents/"+resident, nil), "runs").([]any) {
		if str(r, "id") == id {
			return r.(M)
		}
	}
	w.t.Fatal("no run ", id)
	return nil
}

func (w *world) op(id string) M {
	w.t.Helper()
	return w.do("GET", "/api/operations/"+id, nil)["operation"].(M)
}

func (w *world) opState(id, state string) M {
	w.t.Helper()
	var o M
	eventually(w.t, "operation "+state, func() bool {
		o = w.op(id)
		if o["state"] != state {
			return false
		}
		for _, f := range o["followups"].([]any) {
			if state == "succeeded" && (str(f, "state") == "pending" || str(f, "state") == "running") {
				return false
			}
		}
		return true
	})
	return o
}

func (w *world) confirm(op string) M {
	w.t.Helper()
	return w.do("POST", "/api/operations/"+op+"/confirm", nil)["operation"].(M)
}

func (w *world) minutes() string {
	b, _ := os.ReadFile(filepath.Join(w.out, "周会纪要.md"))
	return string(b)
}

func count(s, sub string) int { return strings.Count(s, sub) }

// where is a path inside a resident's home, as the API reports it.
func (w *world) where(resident string, parts ...string) string {
	w.t.Helper()
	return filepath.Join(append([]string{str(w.do("GET", "/api/residents/"+resident, nil), "settings", "home")}, parts...)...)
}

func (w *world) read(resident string, parts ...string) string {
	w.t.Helper()
	b, err := os.ReadFile(w.where(resident, parts...))
	if err != nil {
		w.t.Fatal(err)
	}
	return string(b)
}

func (w *world) automations(resident string) []any {
	w.t.Helper()
	return get(w.do("GET", "/api/residents/"+resident, nil), "settings", "automations").([]any)
}

// idle waits until nothing runs and nothing is queued.
func (w *world) idle(resident string) {
	w.t.Helper()
	eventually(w.t, "idle", func() bool {
		for _, r := range get(w.do("GET", "/api/residents/"+resident, nil), "runs").([]any) {
			if s := str(r, "status"); s == "queued" || s == "running" {
				return false
			}
		}
		return get(w.do("GET", "/api/residents/"+resident, nil), "resident", "run") == nil
	})
}
