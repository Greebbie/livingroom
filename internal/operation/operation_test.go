package operation

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

func raw(m map[string]string) map[string]json.RawMessage {
	out := map[string]json.RawMessage{}
	for k, v := range m {
		out[k], _ = json.Marshal(v)
	}
	return out
}

func rig(t *testing.T, a *pack.Action, content map[string]string, base string) (*Engine, *store.Store, *store.Operation) {
	t.Helper()
	home := t.TempDir()
	st, err := store.Open(home)
	if err != nil {
		t.Fatal(err)
	}
	sec, _ := store.OpenSecrets(home)
	ctx, cancel := context.WithCancel(context.Background())
	e := New(ctx, Config{RequestTimeout: 100 * time.Millisecond, Settle: []time.Duration{0}}, st, sec, clock.Real{}, func(string, string, string) {}, func(string) {})
	t.Cleanup(func() { cancel(); e.Wait(); st.Close() })
	o, err := Build(a, raw(content), map[string]string{"conn.base": base}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Do(func(tx *store.Tx) error { return Propose(tx, o) }); err != nil {
		t.Fatal(err)
	}
	return e, st, o
}

func settle(t *testing.T, e *Engine, id string) *store.Operation {
	t.Helper()
	e.Wait()
	o, err := e.get(id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func action(url string) *pack.Action {
	return &pack.Action{Name: "a", Title: "A", Fields: map[string]pack.Field{"x": {Label: "甲"}, "y": {Label: "乙"}}, Preview: []string{"x"},
		Submit: pack.Step{HTTP: &pack.HTTPStep{Method: "POST", URL: "{{conn.base}}/a", Body: json.RawMessage(`{"x":"{{x}}","y":"{{y}}"}`)}}}
}

// §6.2: content that differs from what was hashed at proposal is not sent.
func TestTamperedContentIsNotSent(t *testing.T) {
	hits := 0
	s := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits++ }))
	defer s.Close()
	e, st, o := rig(t, action(s.URL), map[string]string{"x": "一百元"}, s.URL)
	if err := st.Do(func(tx *store.Tx) error {
		_, err := tx.Exec(`UPDATE operations SET frozen=replace(frozen,'一百元','一万元')`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	e.Confirm(o.ID)
	if o := settle(t, e, o.ID); o.State != NeedsHuman || hits != 0 {
		t.Fatal(o.State, hits)
	}
}

// §6.3: no way to verify and no clear answer means a person decides, and a
// retry is refused.
func TestUnclearWithoutVerify(t *testing.T) {
	hits := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits++; w.WriteHeader(502) }))
	defer s.Close()
	e, _, o := rig(t, action(s.URL), map[string]string{"x": "1"}, s.URL)
	e.Confirm(o.ID)
	if o := settle(t, e, o.ID); o.State != NeedsHuman || o.Result != nil {
		t.Fatal(o)
	}
	if _, err := e.Retry(o.ID); err != ErrCannotRetry {
		t.Fatal(err)
	}
	if settle(t, e, o.ID); hits != 1 {
		t.Fatal(hits)
	}
}

func TestPreviewShowsEverythingSubmitted(t *testing.T) {
	var got string
	s := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var m map[string]string
		json.NewDecoder(r.Body).Decode(&m)
		got = m["x"] + "|" + m["y"]
	}))
	defer s.Close()
	x := "引号\" 换行\n {{conn.key}} {{y}} \\"
	e, _, o := rig(t, action(s.URL), map[string]string{"x": x, "y": "没列在预览里"}, s.URL)
	v, _ := Show(o)
	if len(v.Preview) != 2 || v.Preview[1].Value != "没列在预览里" {
		t.Fatal(v.Preview)
	}
	e.Confirm(o.ID)
	settle(t, e, o.ID)
	if got != x+"|没列在预览里" {
		t.Fatalf("%q", got)
	}
}

func TestParseLook(t *testing.T) {
	spec := &pack.ResultSpec{Items: "data.list", ID: "id", URL: "url", Match: map[string]string{"op": "{{op_id}}"}}
	v := vars{m: map[string]string{"op_id": "o1"}}
	for body, want := range map[string]found{
		`{"data":{"list":[]}}`: absent,
		`{"data":{"list":[{"id":7,"op":"o1","url":"http://a/"}]}}`:  present,
		`{"data":{"list":[{"id":7,"op":"o2"}]}}`:                    unclear,
		`{"data":{"list":[{"id":"","op":"o1"}]}}`:                   unclear,
		`{"data":{"list":[{"id":1,"op":"o1"},{"id":2,"op":"o1"}]}}`: unclear,
		`{"data":{"list":null}}`:                                    unclear,
		`{"data":{}}`:                                               unclear,
		`{"error":"x"}`:                                             unclear,
		`<html>login</html>`:                                        unclear,
		``:                                                          unclear,
	} {
		if got, _, _ := parseLook(spec, []byte(body), v); got != want {
			t.Errorf("%s: %v, want %v", body, got, want)
		}
	}
	_, r, _ := parseLook(&pack.ResultSpec{ID: "id", URL: "url"}, []byte(`{"id":"1","url":"javascript:alert(1)"}`), v)
	if r == nil || r.URL != "" {
		t.Fatal("a script link got through")
	}
}

func TestAppendFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "m.md")
	os.WriteFile(f, []byte("一\r\n二"), 0o644)
	for range 3 {
		if err := appendFile(dir, "m.md", "工单 T-1"); err != nil {
			t.Fatal(err)
		}
	}
	if b, _ := os.ReadFile(f); string(b) != "一\r\n二\n\n工单 T-1\n" {
		t.Fatalf("%q", b)
	}
	for _, bad := range []string{"../m.md", "/etc/hosts", "none.md"} {
		if err := appendFile(dir, bad, "x"); err == nil {
			t.Error(bad)
		}
	}
	if err := appendFile("", "m.md", "x"); err == nil || !strings.Contains(err.Error(), "文件夹") {
		t.Fatal(err)
	}
}

// "工单 T-1 建好了" comes from the pack without a full stop; the host adds the
// one of its own language.
func TestResultSentenceIsInOneLanguage(t *testing.T) {
	defer lang.Set(lang.Chinese)
	o := &store.Operation{State: Succeeded, Result: &store.Result{ID: "T-1"}}
	fz := &frozen{Action: pack.Action{Done: "Ticket {{result.id}} was created"}}
	lang.Set(lang.English)
	if s := summary(o, fz); s != "Ticket T-1 was created." {
		t.Error(s)
	}
	lang.Set(lang.Chinese)
	fz.Action.Done = "工单 {{result.id}} 建好了"
	if s := summary(o, fz); s != "工单 T-1 建好了。" {
		t.Error(s)
	}
}

func TestVerifyRejectsTrailingData(t *testing.T) {
	if state, _, _ := parseLook(&pack.ResultSpec{}, []byte(`[] {"id":123}`), vars{}); state != unclear {
		t.Fatal(state)
	}
}

type replyEmpty struct{ gets, posts int }

func (s *replyEmpty) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.Method == "GET" {
		s.gets++
	} else {
		s.posts++
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("[]"))}, nil
}

func TestRecheckAfterSuccessCannotResubmit(t *testing.T) {
	a := action("")
	a.Verify = &pack.Step{HTTP: &pack.HTTPStep{Method: "GET", URL: "{{conn.base}}/lookup"}, Result: &pack.ResultSpec{ID: "id"}}
	e, _, o := rig(t, a, nil, "http://example.invalid")
	s := &replyEmpty{}
	e.client.Transport = s
	if _, err := e.Confirm(o.ID); err != nil {
		t.Fatal(err)
	}
	if got := settle(t, e, o.ID); got.State != NeedsHuman {
		t.Fatal(got.State)
	}
	if _, err := e.Retry(o.ID); err != nil {
		t.Fatal(err)
	}
	if got := settle(t, e, o.ID); got.State != NeedsHuman || s.posts != 1 || s.gets != 2 {
		t.Fatal(got.State, s)
	}
}

func TestRecoveryChecksHashBeforeVerification(t *testing.T) {
	a := action("")
	a.Verify = &pack.Step{HTTP: &pack.HTTPStep{Method: "GET", URL: "{{conn.base}}/lookup"}, Result: &pack.ResultSpec{ID: "id"}}
	e, st, o := rig(t, a, nil, "http://example.invalid")
	s := &replyEmpty{}
	e.client.Transport = s
	if err := st.Do(func(tx *store.Tx) error {
		_, err := tx.Exec(`UPDATE operations SET state=?, frozen=replace(frozen,'/lookup','/changed')`, Submitting)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	if got := settle(t, e, o.ID); got.State != NeedsHuman || s.gets+s.posts != 0 {
		t.Fatal(got.State, s)
	}
}

func TestRecoveryWithChangedFollowups(t *testing.T) {
	a := action("")
	a.Followups = []pack.Followup{{Name: "link", Title: "Link", HTTP: &pack.HTTPStep{Method: "POST", URL: "{{conn.base}}/link"}}}
	e, st, o := rig(t, a, nil, "http://example.invalid")
	s := &replyEmpty{}
	e.client.Transport = s
	a.Followups = nil
	changed, err := Build(a, nil, map[string]string{"conn.base": "http://example.invalid"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Do(func(tx *store.Tx) error {
		_, err := tx.Exec(`UPDATE operations SET state=?,frozen=?`, Succeeded, changed.Frozen)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.Recover(); err != nil {
		t.Fatal(err)
	}
	got := settle(t, e, o.ID)
	if got.State != Succeeded || s.posts != 0 || got.Followups[0].State != NeedsHuman {
		t.Fatal(got.State, s)
	}
	if v, err := Show(got); err != nil || v.CanRetry {
		t.Fatal(v, err)
	}
}
