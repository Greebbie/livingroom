// Package operation carries out external operations the user has confirmed.
//
// The rules it exists for (docs/DESIGN.md §6):
//   - a confirmation takes effect once, however often it arrives;
//   - content is frozen and hashed when proposed, and nothing after that goes
//     through a model;
//   - "submitting" is on disk before the request leaves, so whatever happens
//     next (timeout, crash), the following step is always verify;
//   - only an explicit "no such record" allows another submit;
//   - external numbers come from the verify read-back and nowhere else;
//   - follow-ups have their own state and are retried on their own.
package operation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

const (
	Proposed   = "proposed"
	Confirmed  = "confirmed"
	Submitting = "submitting"
	Verifying  = "verifying"
	Succeeded  = "succeeded"
	Declined   = "declined"
	Failed     = "failed"
	NeedsHuman = "needs_human"

	Pending = "pending"
	Running = "running"
)

// ErrCannotRetry means the action has no way to find out whether an earlier
// attempt went through, so sending it again would be a gamble.
var ErrCannotRetry error = lang.Error("无法核实上一次是否已提交，因此不能重新提交。请在对方系统中确认。")

const maxRounds = 3 // submits per confirm or retry, each preceded by an explicit "absent"

type Config struct {
	RequestTimeout time.Duration
	// Settle is when to look after an unclear submit. All looks must come back
	// "absent" before submitting again: a slow server may still be creating the
	// record when we first ask.
	Settle []time.Duration
}

func DefaultConfig() Config {
	return Config{RequestTimeout: 20 * time.Second, Settle: []time.Duration{0, 2 * time.Second, 5 * time.Second, 10 * time.Second}}
}

type Engine struct {
	cfg     Config
	st      *store.Store
	secrets *store.Secrets
	clk     clock.Clock
	client  *http.Client
	changed func(opID, residentID, messageID string)
	settled func(runID string)

	ctx   context.Context
	wg    sync.WaitGroup
	locks sync.Map // op id -> *sync.Mutex; one driver per operation
}

// New makes an engine. changed is called after every state change, settled when
// an operation needs nothing more from anyone.
func New(ctx context.Context, cfg Config, st *store.Store, sec *store.Secrets, clk clock.Clock, changed func(string, string, string), settled func(string)) *Engine {
	return &Engine{cfg: cfg, st: st, secrets: sec, clk: clk, ctx: ctx, changed: changed, settled: settled,
		client: &http.Client{
			Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}}
}

// Wait blocks until all drivers have stopped. Cancel the context first.
func (e *Engine) Wait() { e.wg.Wait() }

// frozen is everything a submission depends on. It is fixed at proposal time.
type frozen struct {
	changed bool              // the stored definition no longer matches its hash
	Action  pack.Action       `json:"action"`
	Content map[string]string `json:"content"`
	Vars    map[string]string `json:"vars"` // conn.base, op_id, …
}

type PreviewRow struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return "sha256:" + hex.EncodeToString(h[:])
}

// Build freezes a proposal into an operation. It does not store it.
func Build(a *pack.Action, content map[string]json.RawMessage, env map[string]string, now time.Time) (*store.Operation, error) {
	o := &store.Operation{ID: store.NewID("o"), Name: a.Name, Title: a.Title, State: Proposed, CreatedAt: now,
		Followups: []store.FollowupState{}, Log: []store.LogEntry{{At: now, State: Proposed}}}
	fz := frozen{Action: *a, Content: map[string]string{}, Vars: map[string]string{"op_id": o.ID}}
	for k, v := range env {
		fz.Vars[k] = v
	}
	for k, raw := range content {
		def, ok := a.Fields[k]
		if !ok {
			return nil, lang.Errorf("“%s”没有字段 %s", a.Title, k)
		}
		d := json.NewDecoder(strings.NewReader(string(raw)))
		d.UseNumber()
		var v any
		if d.Decode(&v) != nil {
			return nil, lang.Errorf("%s 无法识别", def.Label)
		}
		if _, isObj := v.(map[string]any); isObj {
			return nil, lang.Errorf("%s 必须为文本", def.Label)
		}
		if _, isList := v.([]any); isList {
			return nil, lang.Errorf("%s 必须为文本", def.Label)
		}
		s := strings.TrimSpace(text(v))
		if len(s) > 16<<10 {
			return nil, lang.Errorf("%s 过长", def.Label)
		}
		fz.Content[k] = s
	}
	for k, def := range a.Fields {
		if _, ok := fz.Content[k]; !ok {
			fz.Content[k] = "" // shown empty in the preview, submitted empty
		}
		if def.Required && fz.Content[k] == "" {
			return nil, lang.Errorf("缺少%s", def.Label)
		}
	}
	for _, f := range a.Followups {
		o.Followups = append(o.Followups, store.FollowupState{Name: f.Name, Title: f.Title, State: Pending})
	}
	// Fail now rather than after the user has confirmed.
	v := fz.vars("")
	if h := a.Submit.HTTP; h != nil {
		u, err := pack.Render(h.URL, v.plain, url.QueryEscape)
		if err == nil {
			err = pack.CheckURL(u)
		}
		if err != nil || u == "" {
			return nil, lang.Errorf("外部系统的地址尚未填写")
		}
		if _, err := v.body(h.Body); err != nil {
			return nil, err
		}
		p, _ := url.Parse(u)
		o.Target = p.Scheme + "://" + p.Host
	} else {
		o.Target = a.Submit.Cmd.Args[0]
	}
	b, err := json.Marshal(fz)
	if err != nil {
		return nil, err
	}
	o.Frozen, o.Hash = string(b), hash(string(b))
	return o, nil
}

func (f *frozen) vars(key string) vars {
	m := map[string]string{}
	for k, v := range f.Content {
		m[k] = v
	}
	for k, v := range f.Vars { // ours win; field names cannot collide anyway
		m[k] = v
	}
	return vars{m, key}
}

func thaw(o *store.Operation) (*frozen, error) {
	if hash(o.Frozen) != o.Hash {
		// Keep the record readable without trusting its templates or labels.
		return &frozen{changed: true}, nil
	}
	var f frozen
	return &f, json.Unmarshal([]byte(o.Frozen), &f)
}

// Preview lists every field that will be submitted: the action's own order
// first, then whatever it forgot to list.
func (f *frozen) preview() []PreviewRow {
	rows, seen := []PreviewRow{}, map[string]bool{}
	add := func(k string) {
		if !seen[k] {
			seen[k] = true
			rows = append(rows, PreviewRow{k, f.Action.Fields[k].Label, f.Content[k]})
		}
	}
	for _, k := range f.Action.Preview {
		add(k)
	}
	var rest []string
	for k := range f.Action.Fields {
		rest = append(rest, k)
	}
	sort.Strings(rest)
	for _, k := range rest {
		add(k)
	}
	return rows
}

// ---- what the user can do ----

// Propose stores an operation with its message, inside the caller's transaction.
func Propose(tx *store.Tx, o *store.Operation) error {
	if err := tx.AddOperation(o); err != nil {
		return err
	}
	return mirror(tx, o)
}

func (e *Engine) get(id string) (o *store.Operation, err error) {
	err = e.st.Do(func(tx *store.Tx) error { o, err = tx.Operation(id); return err })
	return
}

// decide applies fn to the operation in one transaction. fn returns false when
// the call no longer applies.
func (e *Engine) decide(id string, fn func(*store.Operation) (bool, error)) (*store.Operation, bool, error) {
	var o *store.Operation
	var ok bool
	err := e.st.Do(func(tx *store.Tx) (err error) {
		if o, err = tx.Operation(id); err != nil {
			return err
		}
		if ok, err = fn(o); err != nil || !ok {
			return err
		}
		if err = tx.SaveOperation(o); err != nil {
			return err
		}
		if err = tx.ReadMessage(o.MessageID, e.clk.Now()); err != nil {
			return err
		}
		return mirror(tx, o)
	})
	if err == nil && ok {
		e.changed(o.ID, o.ResidentID, o.MessageID)
	}
	return o, ok, err
}

func (e *Engine) mark(o *store.Operation, state, detail string) {
	o.State = state
	o.Log = append(o.Log, store.LogEntry{At: e.clk.Now(), State: state, Detail: detail})
	if len(o.Log) > 100 {
		o.Log = o.Log[len(o.Log)-100:]
	}
	switch state {
	case Succeeded, Failed, NeedsHuman, Declined:
		now := e.clk.Now()
		o.FinishedAt = &now
		o.Reason = detail
	default:
		o.FinishedAt, o.Reason = nil, ""
	}
}

// Confirm takes effect once. Every later call returns the current state.
func (e *Engine) Confirm(id string) (*store.Operation, error) {
	o, ok, err := e.decide(id, func(o *store.Operation) (bool, error) {
		if o.State != Proposed {
			return false, nil
		}
		now := e.clk.Now()
		o.ConfirmedAt = &now
		e.mark(o, Confirmed, "")
		return true, nil
	})
	if ok {
		e.drive(id)
	}
	return o, err
}

func (e *Engine) Decline(id string) (*store.Operation, error) {
	o, ok, err := e.decide(id, func(o *store.Operation) (bool, error) {
		if o.State != Proposed {
			return false, nil
		}
		e.mark(o, Declined, "")
		return true, nil
	})
	if ok {
		e.settled(o.RunID)
	}
	return o, err
}

// Retry repeats only what failed.
func (e *Engine) Retry(id string) (*store.Operation, error) {
	o, ok, err := e.decide(id, func(o *store.Operation) (bool, error) {
		if o.HandledAt != nil {
			return false, nil
		}
		fz, err := thaw(o)
		if err != nil || fz.changed {
			return false, err
		}
		switch o.State {
		case Failed, NeedsHuman:
			o.Round = 0
			switch {
			case fz.Action.Verify != nil && o.Attempts > 0:
				// A recheck must not forget a successful submission.
				if o.Outcome != string(accepted) {
					o.Outcome = string(unknown)
				}
				e.mark(o, Verifying, "")
			case o.Attempts == 0 || o.Outcome == string(rejected):
				e.mark(o, Confirmed, "") // it certainly did not go through
			default:
				return false, ErrCannotRetry
			}
			return true, nil
		case Succeeded:
			if followupsOpen(o) {
				return false, nil // still at it
			}
			any := false
			for i := range o.Followups {
				f := &o.Followups[i]
				if f.State == Failed || (f.State == NeedsHuman && fz.Action.Followups[i].Verify != nil) {
					f.State, f.Reason, any = Pending, "", true
				}
			}
			if !any && e.followupsStuck(o) {
				return false, ErrCannotRetry
			}
			return any, nil
		}
		return false, nil
	})
	if ok {
		e.drive(id)
	}
	return o, err
}

func (e *Engine) followupsStuck(o *store.Operation) bool {
	for _, f := range o.Followups {
		if f.State == NeedsHuman {
			return true
		}
	}
	return false
}

// Handled records that the user took care of it. It is never submitted again.
func (e *Engine) Handled(id string) (*store.Operation, error) {
	o, ok, err := e.decide(id, func(o *store.Operation) (bool, error) {
		if o.HandledAt != nil || !needsYou(o) || o.State == Proposed {
			return false, nil
		}
		now := e.clk.Now()
		o.HandledAt = &now
		o.Log = append(o.Log, store.LogEntry{At: now, State: o.State, Detail: lang.T("已手动处理")})
		return true, nil
	})
	if ok {
		e.settled(o.RunID)
	}
	return o, err
}

// Recover picks up after a restart. Nothing that was in flight is assumed to
// have failed: "submitting" goes to verify.
func (e *Engine) Recover() error {
	var ops []*store.Operation
	err := e.st.Do(func(tx *store.Tx) (err error) {
		if ops, err = tx.OperationsIn("", Confirmed, Submitting, Verifying, Succeeded); err != nil {
			return err
		}
		for _, o := range ops {
			if o.State == Submitting {
				e.mark(o, Verifying, lang.T("LivingRoom 曾中途退出，正在核实是否已提交"))
				if err := tx.SaveOperation(o); err != nil {
					return err
				}
				if err := mirror(tx, o); err != nil {
					return err
				}
			}
		}
		return nil
	})
	for _, o := range ops {
		if o.State != Succeeded || followupsOpen(o) {
			e.drive(o.ID)
		}
	}
	return err
}

// ---- the driver ----

func (e *Engine) drive(id string) {
	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		mu, _ := e.locks.LoadOrStore(id, &sync.Mutex{})
		mu.(*sync.Mutex).Lock()
		defer mu.(*sync.Mutex).Unlock()
		for e.ctx.Err() == nil {
			o, err := e.get(id)
			if errors.Is(err, store.ErrNotFound) {
				return
			}
			more := false
			if err == nil {
				more, err = e.advance(o)
			}
			if err != nil {
				if e.ctx.Err() == nil {
					log.Printf("operation %s: %v", id, err) // the state on disk is still true; a restart resumes it
				}
				return
			}
			if !more {
				return
			}
		}
	}()
}

func (e *Engine) save(o *store.Operation) error {
	if err := e.st.Do(func(tx *store.Tx) error {
		if err := tx.SaveOperation(o); err != nil {
			return err
		}
		return mirror(tx, o)
	}); err != nil {
		return err
	}
	e.changed(o.ID, o.ResidentID, o.MessageID)
	return nil
}

// advance does one step from the state on disk. It reports whether to go on.
func (e *Engine) advance(o *store.Operation) (bool, error) {
	fz, err := thaw(o)
	if err != nil {
		return false, err
	}
	// Verification and followups can send requests too, including on restart.
	if fz.changed {
		why := lang.T("内容与确认时不一致，已停止后续操作")
		if o.State == Succeeded {
			for i := range o.Followups {
				f := &o.Followups[i]
				if f.State == Running || f.State == Pending {
					f.State, f.Reason = NeedsHuman, why
				}
			}
			defer e.settled(o.RunID)
		} else {
			e.mark(o, NeedsHuman, why)
		}
		return false, e.save(o)
	}
	key := ""
	if name := fz.Action.Service; name != "" {
		now := ""
		if err := e.st.Do(func(tx *store.Tx) (err error) { now, err = tx.ServiceURL(o.ResidentID, name); return }); err != nil {
			return false, err
		}
		// The address is frozen in the proposal, the key is not. A key entered for
		// a new address must not be sent to the old one.
		if strings.TrimRight(now, "/") == fz.Vars["conn.base"] {
			key = e.secrets.Get(o.ResidentID, "service:"+name)
		}
	}
	v := fz.vars(key)
	switch o.State {
	case Confirmed:
		return true, e.submit(o, fz, v)
	case Submitting:
		// We hold the only driver, so nobody is sending. An earlier write of the
		// outcome failed; treat it like a crash.
		e.mark(o, Verifying, "")
		return true, e.save(o)
	case Verifying:
		return true, e.verify(o, fz, v)
	case Succeeded:
		if err := e.followups(o, fz, v); err != nil {
			return false, err
		}
		e.settled(o.RunID)
	}
	return false, nil
}

func (e *Engine) submit(o *store.Operation, fz *frozen, v vars) error {
	o.Attempts++
	o.Round++
	o.Outcome = string(unknown)
	e.mark(o, Submitting, "")
	if err := e.save(o); err != nil { // must be on disk before anything is sent
		return err
	}
	res, why := e.send(e.ctx, fz.Action.Submit.HTTP, fz.Action.Submit.Cmd, v)
	if e.ctx.Err() != nil {
		return e.ctx.Err() // shutting down: "submitting" stays, the next start verifies
	}
	o.Outcome = string(res)
	if res == rejected {
		e.mark(o, Failed, why)
	} else {
		e.mark(o, Verifying, why)
	}
	return e.save(o)
}

func (e *Engine) verify(o *store.Operation, fz *frozen, v vars) error {
	step := fz.Action.Verify
	if step == nil {
		if o.Outcome == string(accepted) {
			o.Result = &store.Result{} // it was taken, but there is no number we could vouch for
			e.mark(o, Succeeded, "")
		} else {
			e.mark(o, NeedsHuman, lang.T("无法确认提交状态，且此操作不支持核实，未重复提交"))
		}
		return e.save(o)
	}
	state, res, why := e.lookPatiently(step, v)
	if e.ctx.Err() != nil {
		return e.ctx.Err()
	}
	switch {
	case state == present:
		o.Result = res
		e.mark(o, Succeeded, "")
	case state == unclear:
		e.mark(o, NeedsHuman, lang.Sprintf("%s，未重复提交", why))
	case o.Outcome == string(accepted):
		e.mark(o, NeedsHuman, lang.T("对方系统返回成功，但核实时未查到记录，未重复提交"))
	case o.Round >= maxRounds:
		e.mark(o, Failed, lang.Sprintf("已提交 %d 次，核实时均未查到记录", o.Round))
	default:
		return e.submit(o, fz, v)
	}
	return e.save(o)
}

// lookPatiently looks until the record turns up or the waiting times run out.
// "Absent" needs every look to have said so.
func (e *Engine) lookPatiently(step *pack.Step, v vars) (found, *store.Result, string) {
	final, reason := absent, ""
	for _, d := range e.cfg.Settle {
		select {
		case <-time.After(d):
		case <-e.ctx.Done():
			return unclear, nil, ""
		}
		state, res, why := e.look(e.ctx, step, v)
		if state == present {
			return present, res, ""
		}
		if state == unclear {
			final, reason = unclear, why
		}
	}
	return final, nil, reason
}

func (e *Engine) followups(o *store.Operation, fz *frozen, v vars) error {
	v = v.with(o.Result)
	for i := range o.Followups {
		st, def := &o.Followups[i], &fz.Action.Followups[i]
		if st.State != Pending && st.State != Running {
			continue
		}
		if def.FileAppend != nil {
			st.State = Running
			if err := e.save(o); err != nil {
				return err
			}
			st.State, st.Reason = Succeeded, ""
			if err := runAppend(def.FileAppend, v); err != nil {
				st.State, st.Reason = Failed, err.Error()
			}
			if err := e.save(o); err != nil {
				return err
			}
			continue
		}
		if err := e.sendFollowup(o, st, def, v); err != nil {
			return err
		}
	}
	return nil
}

func runAppend(fa *pack.FileAppend, v vars) error {
	var s [3]string
	for i, t := range []string{fa.Root, fa.Path, fa.Text} {
		var err error
		if s[i], err = pack.Render(t, v.plain, nil); err != nil {
			return err
		}
	}
	root := filepath.Clean(s[0])
	if slices.Contains(pack.Placeholders(fa.Root), "delivery_dir") {
		// Without links when it was proposed; if that has changed, somebody
		// swapped the folder after the user looked at the proposal.
		if real, err := filepath.EvalSymlinks(root); err != nil || real != root {
			return lang.Errorf("无法打开文件夹：%s", root)
		}
	}
	return appendFile(root, s[1], s[2])
}

// sendFollowup is the submit rule again for a single step: once something has
// been sent with no clear answer, look before sending again.
func (e *Engine) sendFollowup(o *store.Operation, st *store.FollowupState, def *pack.Followup, v vars) error {
	finish := func(state, reason string) error {
		st.State, st.Reason = state, reason
		return e.save(o)
	}
	if st.Sent {
		if def.Verify == nil {
			return finish(NeedsHuman, lang.T("无法确定此步骤是否完成，也无法核实"))
		}
		state, _, why := e.lookPatiently(def.Verify, v)
		if e.ctx.Err() != nil {
			return e.ctx.Err()
		}
		switch state {
		case present:
			st.Sent = false
			return finish(Succeeded, "")
		case unclear:
			return finish(NeedsHuman, why)
		}
	}
	st.Sent = true
	if err := finish(Running, ""); err != nil {
		return err
	}
	res, why := e.send(e.ctx, def.HTTP, def.Cmd, v)
	if e.ctx.Err() != nil {
		return e.ctx.Err()
	}
	switch res {
	case accepted:
		st.Sent = false
		return finish(Succeeded, "")
	case rejected:
		st.Sent = false
		return finish(Failed, why)
	}
	if def.Verify == nil {
		return finish(NeedsHuman, why)
	}
	state, _, vwhy := e.lookPatiently(def.Verify, v)
	if e.ctx.Err() != nil {
		return e.ctx.Err()
	}
	switch state {
	case present:
		st.Sent = false
		return finish(Succeeded, "")
	case absent:
		st.Sent = false
		return finish(Failed, why)
	}
	return finish(NeedsHuman, vwhy)
}
