package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/store"
)

// How a permission request travels: the CLI asks, the adapter calls ask, a
// message appears if the setting does not answer it (executor.Allowed), and the
// CLI process stays where it is until somebody does.
// Its time limit stands still meanwhile and it does not count as a running one.
//
// If LivingRoom stops in between, the CLI is gone but the question is not: the
// message stays, and the answer opens a run that takes up the same conversation
// of the CLI. What was approved is then allowed once without asking again.

const waitingStep = "等待批准"

// limit is the time limit of a run, which can stand still.
type limit struct {
	left  time.Duration
	since time.Time
	timer *time.Timer
}

// pause and resume are called with h.mu held.
func (l *limit) pause() {
	if l.timer.Stop() {
		l.left -= time.Since(l.since)
	}
}

func (l *limit) resume() { l.since = time.Now(); l.timer.Reset(max(l.left, time.Second)) }

// asking is a request that waits for a person.
type asking struct {
	r      *store.Resident
	run    *active
	q      executor.Request
	answer chan bool
}

// lets says whether q goes through without asking: because of the setting as it
// is now, or because of what was allowed for this run.
func (h *Host) lets(tx *store.Tx, id string, a *active, q executor.Request) (bool, *store.Resident, error) {
	r, err := tx.Resident(id)
	if err != nil {
		return false, nil, err
	}
	home := h.dir(id)
	// A later grant for the kind does not undo a specific refusal.
	allowed := executor.Allowed(r.Permission, q, home, r.DeliveryDir)
	return allowed || !a.refuses(q.Tool+"\n"+q.Key) && a.allows(executor.Scope(q, home, r.DeliveryDir)), r, nil
}

// ask is told of every request of a running CLI. Most are answered by the
// setting; the others are put to the owner, and it waits.
func (h *Host) ask(ctx context.Context, r *store.Resident, run *store.Run, a *active, q executor.Request) (executor.Answer, error) {
	key := q.Tool + "\n" + q.Key
	m := &store.Message{ID: store.NewID("m"), ResidentID: r.ID, RunID: run.ID, Kind: "permission", NeedsYou: true,
		// A path without a folder in front is one in its own home.
		Title: q.Title, Body: strings.ReplaceAll(q.Detail, h.dir(r.ID)+string(filepath.Separator), ""), CreatedAt: h.clk.Now()}
	no := executor.Answer{Note: lang.T("用户没有批准。停在这一步，不要换个办法绕过去。用一条 note 说清楚做到哪里、缺的是什么。")}
	w := &asking{r, a, q, make(chan bool, 1)}
	h.mu.Lock()
	h.asks[m.ID] = w
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.asks, m.ID); h.mu.Unlock() }()

	passes, again := false, false
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		var now *store.Resident
		if passes, now, err = h.lets(tx, r.ID, a, q); err != nil || passes {
			return err
		}
		if again = a.refuses(key); again { // unless the setting has changed since
			return nil
		}
		if run.FromRun != "" {
			was, err := tx.UseGrant(run.FromRun, key)
			if err != nil {
				return err
			}
			if passes = was != ""; strings.HasPrefix(was, "always") {
				a.allow(executor.Scope(q, h.dir(r.ID), now.DeliveryDir))
			}
			if passes {
				return nil
			}
		}
		m.Actions = buttons(now.Permission, executor.Scope(q, h.dir(r.ID), now.DeliveryDir))
		if _, err := tx.AddMessage(m); err != nil {
			return err
		}
		return tx.AddApproval(&store.Approval{MessageID: m.ID, ResidentID: r.ID, RunID: run.ID, Request: key})
	}); err != nil {
		return executor.Answer{}, err
	}
	if passes {
		return executor.Answer{Allow: true}, nil
	}
	if again {
		return no, nil
	}
	h.mu.Lock()
	if a.asking++; a.asking == 1 {
		a.limit.pause()
	}
	a.step = waitingStep // put into words by steps
	h.mu.Unlock()
	h.changed("message", m.ID, r.ID)
	h.changed("run", run.ID, r.ID)
	h.notify(r, "needs_permission", r.Name+lang.T(" 请求批准"), q.Title, m.ID)
	h.dispatch() // somebody else can work meanwhile
	defer func() {
		h.mu.Lock()
		if a.asking--; a.asking == 0 {
			a.step = executor.Working
			a.limit.resume()
		}
		h.mu.Unlock()
		h.changed("run", run.ID, r.ID)
	}()

	select {
	case yes := <-w.answer:
		if yes {
			return executor.Answer{Allow: true}, nil
		}
		a.refuse(key)
		return no, nil
	case <-ctx.Done():
	}
	if h.ctx.Err() != nil {
		return executor.Answer{}, ctx.Err() // stopping: the question stays open, see recoverRuns
	}
	// The CLI does not wait for it any more.
	if err := h.st.Do(func(tx *store.Tx) error {
		_, err := tx.Resolve(m.ID, lang.T("已不再需要"), h.clk.Now())
		return err
	}); err != nil && h.ctx.Err() == nil {
		logf("permission %s: %v", m.ID, err)
	}
	h.changed("message", m.ID, r.ID)
	return executor.Answer{}, ctx.Err()
}

// buttons are the same for every engine. The second says what it covers, see
// executor.Scope. The last one changes the setting, which is why it is not
// offered to a resident that has it already.
func buttons(mode, scope string) []store.MessageAction {
	kind, _, more := strings.Cut(scope, "\n")
	tool, _, _ := strings.Cut(kind, " ")
	always := "本次运行允许此请求"
	switch executor.Act(tool) {
	case executor.Command:
		always = "本次运行允许所有命令"
	case executor.Web:
		always = "本次运行允许所有网页"
	case executor.Use:
		always = "本次运行允许此工具"
	case executor.Edit, executor.Read:
		if always = "本次运行允许此文件"; !more {
			always = "本次运行允许修改文件"
		}
	}
	out := []store.MessageAction{{Key: "allow", Label: lang.T("允许一次"), Style: "primary"},
		{Key: "always", Label: lang.T(always), Style: "secondary"}, {Key: "deny", Label: lang.T("拒绝"), Style: "secondary"}}
	if !executor.Looser(mode) {
		out = append(out, store.MessageAction{Key: "auto", Label: lang.T("改为自动运行"), Style: "text"})
	}
	return out
}

// settleAsks lets those requests of a resident pass that no longer have to wait.
func (h *Host) settleAsks(id string) {
	h.mu.Lock()
	open := map[string]*asking{}
	for m, w := range h.asks {
		if w.r.ID == id {
			open[m] = w
		}
	}
	h.mu.Unlock()
	for m, w := range open {
		first := false
		if err := h.st.Do(func(tx *store.Tx) error {
			first = false
			yes, _, err := h.lets(tx, id, w.run, w.q)
			if err != nil || !yes {
				return err
			}
			if first, err = tx.Resolve(m, lang.T("已允许"), h.clk.Now()); err != nil || !first {
				return err
			}
			return tx.AnswerApproval(m, "allow")
		}); err != nil {
			logf("permission %s: %v", m, err)
			continue
		}
		if first {
			w.answer <- true
			h.changed("message", m, id)
		}
	}
}

// actPermission answers a permission request, once.
func (h *Host) actPermission(m *store.Message, key string) error {
	i := slices.IndexFunc(m.Actions, func(a store.MessageAction) bool { return a.Key == key })
	if i < 0 {
		return notFound("这个按钮")
	}
	var ap *store.Approval
	first := false
	h.mu.Lock()
	waiting := h.asks[m.ID]
	h.mu.Unlock()
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		if ap, err = tx.Approval(m.ID); err != nil {
			return err
		}
		label, answer := m.Actions[i].Label, key
		switch key { // the record says what was done, not what the button said
		case "allow":
			label = lang.T("已允许一次")
		case "always":
			label = lang.T("已允许本次运行")
		case "deny":
			label = lang.T("已拒绝")
		case "auto":
			label, answer = lang.T("已允许，权限改为自动运行"), "allow"
		}
		if first, err = tx.Resolve(m.ID, label, h.clk.Now()); err != nil || !first {
			return err
		}
		if key == "auto" || key == "always" {
			r, err := tx.Resident(m.ResidentID)
			if err != nil {
				return err
			}
			if key == "auto" {
				r.Permission = executor.ModeAuto
				if err := tx.SaveResident(r); err != nil {
					return err
				}
			} else if waiting != nil {
				waiting.run.allow(executor.Scope(waiting.q, h.dir(r.ID), r.DeliveryDir))
			}
		}
		return tx.AnswerApproval(m.ID, answer)
	}); err != nil || !first {
		return err
	}
	h.changed("message", m.ID, m.ResidentID)
	if key == "auto" {
		h.changed("resident", m.ResidentID, m.ResidentID)
		h.refresh(m.ResidentID)
	}
	if key == "auto" || key == "always" {
		h.settleAsks(m.ResidentID)
	}
	if waiting != nil {
		waiting.answer <- strings.HasPrefix(key, "a") // allow, always, auto
	} else if ap.Orphan {
		h.maybeContinue(ap.RunID)
	}
	return nil
}

// orphan keeps the questions of a run that was cut off. It reports whether
// there were any: then an answer takes the work up again, and there is nothing
// to explain as a failure.
func (h *Host) orphan(tx *store.Tx, run *store.Run) (bool, error) {
	ids, err := tx.Orphans(run.ID)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		m, err := tx.Message(id)
		if err != nil {
			return false, err
		}
		if m.ResolvedAt == nil {
			if err := tx.SetBody(id, m.Body+lang.T("\n\nLivingRoom 曾重新启动。你答复后将继续运行。")); err != nil {
				return false, err
			}
		}
	}
	return len(ids) > 0, nil
}

// permitted is the mode a resident gets when mode is asked for.
func permitted(mode string) (string, error) {
	if mode == "" {
		return executor.ModeDefault, nil
	}
	if _, ok := executor.ModeOf(mode); !ok {
		return "", bad("未知的权限模式：%q。", mode)
	}
	return mode, nil
}

// ---- notices ----

// Notice is something the desktop app shows as a system notification.
type Notice struct {
	Kind       string `json:"kind"` // needs_permission, task_complete or could_not_finish
	ResidentID string `json:"resident_id"`
	MessageID  string `json:"message_id"`
	Title      string `json:"title"`
	Body       string `json:"body"`
}

func (h *Host) notify(r *store.Resident, kind, title, body, messageID string) {
	// The owner may have switched it while the run went on.
	var now *store.Resident
	if h.st.Do(func(tx *store.Tx) (err error) { now, err = tx.Resident(r.ID); return }) != nil {
		return
	}
	on := map[string]bool{"needs_permission": now.Notify.NeedsPermission, "task_complete": now.Notify.TaskComplete, "could_not_finish": now.Notify.CouldNotFinish}
	if on[kind] {
		body = strings.Join(strings.Fields(body), " ")
		if t := []rune(body); len(t) > 120 {
			body = string(t[:120]) + "…"
		}
		h.hub.notify(Notice{kind, r.ID, messageID, title, body})
	}
}

// NeedsPerson says whether a button on this message is a decision only the
// owner may take.
func (h *Host) NeedsPerson(messageID string) (bool, error) {
	var kind string
	err := h.st.Do(func(tx *store.Tx) error {
		m, err := tx.Message(messageID)
		if err == nil {
			kind = m.Kind
		}
		return err
	})
	if errors.Is(err, store.ErrNotFound) {
		return false, notFound("这条消息")
	}
	return kind == "propose" || kind == "permission" || kind == "budget", err
}

func usd(micros int64) string {
	s := fmt.Sprintf("%.2f", float64(micros)/1e6)
	return "$" + strings.TrimSuffix(s, ".00")
}
