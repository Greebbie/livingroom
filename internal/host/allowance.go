package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/store"
)

// How much of a subscription is left. It belongs to the login of a CLI, so all
// residents that work with that login show the same. It is asked for when
// somebody opens the settings and after a run, never on a timer.

// AllowanceView is what the CLI said last, less what has started over since.
type AllowanceView struct {
	Title   string            `json:"title"` // of the executor
	AsOf    time.Time         `json:"as_of"`
	Windows []executor.Window `json:"windows"`
}

// nearlyUsed is the percentage from which on it is worth a sentence.
const nearlyUsed = 90

// readAgain is how long an answer to the settings page is good for.
const readAgain = 20 * time.Second

// allowance is nil if nothing is known, or the resident pays with a key.
func (h *Host) allowance(tx *store.Tx, r *store.Resident) (*AllowanceView, error) {
	e := h.executor(r.Agent)
	if r.ConnectionID != "" || e == nil {
		return nil, nil
	}
	b, err := tx.Allowance(r.Agent)
	if b == "" || err != nil {
		return nil, err
	}
	v := &AllowanceView{}
	if err := json.Unmarshal([]byte(b), v); err != nil {
		return nil, err
	}
	v.Title = e.Title()
	now := h.clk.Now()
	v.AsOf = v.AsOf.In(now.Location())
	v.Windows = slices.DeleteFunc(v.Windows, func(w executor.Window) bool {
		return w.ResetsAt != nil && !w.ResetsAt.After(now) // what was used then says nothing about now
	})
	if len(v.Windows) == 0 {
		return nil, nil
	}
	return v, nil
}

// sentence says what the owner should know without looking for it, "" if there
// is enough left.
func (v *AllowanceView) sentence(now time.Time) string {
	if v == nil {
		return ""
	}
	var worst *executor.Window
	for i, w := range v.Windows {
		if !w.Reached && (w.Used == nil || *w.Used < nearlyUsed) {
			continue
		}
		switch {
		case worst == nil, w.Reached && !worst.Reached:
			worst = &v.Windows[i]
		case w.Reached != worst.Reached:
		case w.Reached && later(w.ResetsAt, worst.ResetsAt), !w.Reached && *w.Used > *worst.Used:
			worst = &v.Windows[i]
		}
	}
	if worst == nil {
		return ""
	}
	when, span := "", ""
	if worst.ResetsAt != nil {
		t := worst.ResetsAt.In(now.Location())
		at := " "
		if lang.En() {
			at = " at "
		}
		when = fmt.Sprintf("%s%s%d:%02d", comingDay(t, now), at, t.Hour(), t.Minute())
	}
	switch m := worst.Minutes; {
	case m == 7*24*60:
		span = lang.T(" 本周")
	case m > 0 && m%(24*60) == 0:
		span = lang.Sprintf(" %d 天", m/(24*60))
	case m > 0 && m%60 == 0:
		span = lang.Sprintf(" %d 小时", m/60)
	case !worst.Reached:
		span = lang.T(" 订阅")
	}
	switch {
	case !worst.Reached && when == "":
		return lang.Sprintf("%s%s额度已使用 %d%%。", v.Title, span, *worst.Used)
	case !worst.Reached:
		return lang.Sprintf("%s%s额度已使用 %d%%，%s 重置。", v.Title, span, *worst.Used, when)
	case span == "" && when == "":
		return lang.Sprintf("%s 有一项额度已达上限。", v.Title)
	case span == "":
		return lang.Sprintf("%s 有一项额度已达上限，%s 重置。", v.Title, when)
	case when == "":
		return lang.Sprintf("%s%s额度已达上限。", v.Title, span)
	}
	return lang.Sprintf("%s%s额度已达上限，%s 重置。", v.Title, span, when)
}

func later(a, b *time.Time) bool { return a != nil && (b == nil || a.After(*b)) }

// comingDay is dayText with the days of the coming week by their names.
func comingDay(t, now time.Time) string {
	if n := daysAhead(t, now); n > 1 && n < 7 {
		return lang.InWeek(t.Weekday())
	}
	return dayText(t, now)
}

// heard keeps what a CLI said about its login.
func (h *Host) heard(login string, a executor.Allowance) {
	if err := h.st.Do(func(tx *store.Tx) error {
		v := AllowanceView{AsOf: h.clk.Now(), Windows: a.Windows}
		if a.Partial {
			var old AllowanceView
			if b, err := tx.Allowance(login); err != nil {
				return err
			} else if b != "" {
				if err := json.Unmarshal([]byte(b), &old); err != nil {
					return err
				}
			}
			for _, w := range old.Windows {
				if !slices.ContainsFunc(v.Windows, func(n executor.Window) bool { return n.Minutes == w.Minutes }) {
					v.Windows = append(v.Windows, w)
				}
			}
		}
		slices.SortStableFunc(v.Windows, func(a, b executor.Window) int { return a.Minutes - b.Minutes })
		if len(v.Windows) == 0 {
			return tx.SetAllowance(login, "")
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return tx.SetAllowance(login, string(b))
	}); err != nil {
		if h.ctx.Err() == nil {
			logf("allowance %s: %v", login, err)
		}
		return
	}
	h.changed("allowance", login, "")
}

// readAllowance asks the CLI, one question at a time. Without an answer what
// was known stays, with the time it is from.
func (h *Host) readAllowance(e executor.Executor, goodFor time.Duration) {
	m := &h.meter
	m.Lock()
	defer m.Unlock()
	if time.Since(m.at[e.Name()]) < goodFor || h.ctx.Err() != nil {
		return
	}
	a, err := h.cfg.Meter(h.ctx, e)
	if m.at[e.Name()] = time.Now(); err != nil {
		if h.ctx.Err() == nil {
			logf("allowance %s: %v", e.Name(), err)
		}
		return
	}
	h.heard(e.Name(), a)
}

// Allowance looks again, because somebody wants to see it.
func (h *Host) Allowance(id string) (v *AllowanceView, err error) {
	var r *store.Resident
	if err := h.st.Do(func(tx *store.Tx) (err error) { r, err = tx.Resident(id); return or404(err, "这位居民") }); err != nil {
		return nil, err
	}
	if e := h.executor(r.Agent); r.ConnectionID == "" && e != nil && h.cfg.Metered(e) {
		h.readAllowance(e, readAgain)
	}
	err = h.st.Do(func(tx *store.Tx) (err error) { v, err = h.allowance(tx, r); return })
	return
}

// spentRun is called after a run with the login of e. It returns what to tell
// the owner in place of the CLI's own words, if the subscription ended the run.
func (h *Host) spentRun(r *store.Resident, e executor.Executor, err error) error {
	var l *executor.Limited
	limited := errors.As(err, &l)
	if h.cfg.Metered(e) {
		if !limited {
			h.background(func() { h.readAllowance(e, 0) })
			return err
		}
		h.readAllowance(e, 0)
	}
	if !limited {
		return err
	}
	var v *AllowanceView
	if h.st.Do(func(tx *store.Tx) (err error) { v, err = h.allowance(tx, r); return }) == nil && v != nil &&
		slices.ContainsFunc(v.Windows, func(w executor.Window) bool { return w.Reached }) {
		return errors.New(v.sentence(h.clk.Now()))
	}
	return err // it did not say which limit; its own words are all there is
}

// background does something nobody waits for, unless the host is stopping.
func (h *Host) background(fn func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() == nil {
		h.wg.Go(fn)
	}
}

// signedOut forgets what belonged to a login that is gone.
func (h *Host) signedOut(all []ExecutorView) {
	for _, v := range all {
		if v.SignedIn != executor.SignedOut {
			continue
		}
		had := false
		if err := h.st.Do(func(tx *store.Tx) error {
			b, err := tx.Allowance(v.Name)
			if had = b != ""; err != nil || !had {
				return err
			}
			return tx.SetAllowance(v.Name, "")
		}); err != nil {
			logf("allowance %s: %v", v.Name, err)
		} else if had {
			h.changed("allowance", v.Name, "")
		}
	}
}
