package host

import (
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/schedule"
	"github.com/Greebbie/livingroom/internal/store"
)

// A budget is a cap on what a resident's runs cost in a calendar month. Amounts
// are kept in millionths of a dollar. A run counts for the month it ended in.

// month is the current month of a resident: when it began, when the next one
// begins. The zone is that of its schedule.
func (h *Host) month(tx *store.Tx, r *store.Resident, now time.Time) (from, next time.Time, err error) {
	zone := now.Location()
	as, err := tx.Automations(r.ID)
	if err != nil {
		return from, next, err
	}
	for _, a := range as {
		if a.Timezone != "" {
			if zone, err = schedule.Zone(a.Timezone, zone); err != nil {
				return from, next, err
			}
			break
		}
	}
	y, m, _ := now.In(zone).Date()
	return time.Date(y, m, 1, 0, 0, 0, 0, zone), time.Date(y, m+1, 1, 0, 0, 0, 0, zone), nil
}

type BudgetView struct {
	Cap       *float64  `json:"cap"` // nil is no cap
	Used      float64   `json:"used"`
	Estimated bool      `json:"estimated"`
	TokensIn  int64     `json:"tokens_in"`
	TokensOut int64     `json:"tokens_out"`
	ResetsAt  time.Time `json:"resets_at"`
	Timezone  string    `json:"timezone"`
	Full      bool      `json:"full"`
	Cached    int64     `json:"tokens_cached"`
	Unpriced  int       `json:"unpriced"` // runs of a model whose price nobody knows
}

func (h *Host) budget(tx *store.Tx, r *store.Resident) (*BudgetView, error) {
	from, next, err := h.month(tx, r, h.clk.Now())
	if err != nil {
		return nil, err
	}
	s, err := tx.SpentSince(r.ID, from)
	v := &BudgetView{Used: float64(s.Cost) / 1e6, Estimated: s.Estimated, TokensIn: s.In, TokensOut: s.Out, ResetsAt: next,
		Timezone: next.Location().String(), Full: r.Budget > 0 && s.Cost >= r.Budget, Cached: s.Cached, Unpriced: s.Unpriced}
	if r.Budget > 0 {
		c := float64(r.Budget) / 1e6
		v.Cap = &c
	}
	return v, err
}

func (h *Host) full(tx *store.Tx, r *store.Resident) (bool, error) {
	if r.Budget == 0 {
		return false, nil
	}
	v, err := h.budget(tx, r)
	return err == nil && v.Full, err
}

// afford refuses new work once the month's budget is used up.
func (h *Host) afford(tx *store.Tx, r *store.Resident) error {
	full, err := h.full(tx, r)
	if err == nil && full {
		return conflict("%s 已达本月预算上限。请提高上限，或等待下月重置。", r.Name)
	}
	return err
}

// settle brings the messages about a budget in line with it. Runs it returns
// were held back and may go on.
func (h *Host) settle(tx *store.Tx, r *store.Resident) (added *store.Message, moved bool, held []string, err error) {
	now := h.clk.Now()
	from, next, err := h.month(tx, r, now)
	if err != nil {
		return
	}
	s, err := tx.SpentSince(r.ID, from)
	if err != nil {
		return
	}
	about := ""
	if s.Estimated {
		about = lang.T("约 ")
	}
	state := from.Format("2006-01") + ":" + strconv.FormatInt(r.Budget, 10)
	m := &store.Message{ResidentID: r.ID, CreatedAt: now}
	full := r.Budget > 0 && s.Cost >= r.Budget
	keep := ""
	switch {
	case full:
		keep = "budget:full:" + state
		m.Kind, m.SourceKey, m.NeedsYou, m.Title = "budget", keep, true, lang.T("本月预算已达上限")
		m.Body = lang.Sprintf("本月已使用 %s%s，上限为 %s。我已暂停新的任务，日程也不会运行。%s重置。", about, usd(s.Cost), usd(r.Budget), lang.Date(next))
		m.Actions = []store.MessageAction{{Key: "raise", Label: lang.T("提高上限"), Style: "primary", Input: true}, {Key: "wait", Label: lang.T("等待下月"), Style: "secondary"}}
	case r.Budget > 0 && s.Cost*5 >= r.Budget*4:
		m.Kind, m.SourceKey, m.Title = "note", "budget:80:"+state, lang.T("本月预算已使用 80%")
		m.Body = lang.Sprintf("本月已使用 %s%s，上限为 %s。达到上限后，我将暂停工作，直到你提高上限或下月重置。", about, usd(s.Cost), usd(r.Budget))
	}
	open, err := tx.OpenOf(r.ID, "budget", keep)
	if err != nil {
		return
	}
	for _, id := range open {
		if _, err = tx.Resolve(id, lang.T("情况已变化"), now); err != nil {
			return
		}
		moved = true
	}
	if m.Kind != "" {
		var ok bool
		if ok, err = tx.AddMessage(m); err != nil {
			return
		} else if ok {
			added = m
		}
	}
	if !full {
		held, err = tx.ReleaseRuns(r.ID)
	}
	return
}

// settleNow is settle on its own, with everything that follows from it.
func (h *Host) settleNow(id string) {
	var r *store.Resident
	var added *store.Message
	var moved bool
	var held []string
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		if r, err = tx.Resident(id); err == nil {
			added, moved, held, err = h.settle(tx, r)
		}
		return
	}); err != nil {
		if h.ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) {
			logf("budget %s: %v", id, err)
		}
	} else {
		h.settled(r, added, moved, held)
	}
	h.dispatch()
}

func (h *Host) settled(r *store.Resident, added *store.Message, moved bool, held []string) {
	if added != nil || moved {
		h.changed("message", "", r.ID)
	}
	if added != nil && added.Kind == "budget" {
		h.notify(r, "needs_permission", r.Name+lang.T(" 已达本月预算上限"), added.Body, added.ID)
	}
	for _, run := range held {
		h.maybeContinue(run)
	}
}

// parseUSD reads an amount the owner typed, "" being none.
func parseUSD(s string) (int64, error) {
	s = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(s), "$＄"))
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, bad("请输入以美元为单位的数字，例如 20。")
	}
	return micros(v)
}

func micros(v float64) (int64, error) {
	if math.IsNaN(v) || v < 0 || v > 1e6 || (v > 0 && v < 0.01) {
		return 0, bad("上限须在 $0.01 到 $1000000 之间。")
	}
	return int64(math.Round(v * 1e6)), nil
}

// actBudget answers the message that a budget is used up.
func (h *Host) actBudget(m *store.Message, key, text string) error {
	switch key {
	case "wait":
		err := h.st.Do(func(tx *store.Tx) error { _, err := tx.Resolve(m.ID, lang.T("等待下月"), h.clk.Now()); return err })
		h.changed("message", m.ID, m.ResidentID)
		return err
	case "raise":
		to, err := parseUSD(text)
		if err != nil {
			return err
		}
		if err := h.st.Do(func(tx *store.Tx) error {
			r, err := tx.Resident(m.ResidentID)
			if err != nil {
				return err
			}
			v, err := h.budget(tx, r)
			if err != nil {
				return err
			}
			if float64(to)/1e6 <= v.Used {
				return bad("本月已使用 %s，新上限必须高于此金额。", usd(int64(math.Round(v.Used*1e6))))
			}
			r.Budget = to
			if err := tx.SaveResident(r); err != nil {
				return err
			}
			_, err = tx.Resolve(m.ID, lang.T("上限已改为 ")+usd(to), h.clk.Now())
			return err
		}); err != nil {
			return err
		}
		h.changed("resident", m.ResidentID, m.ResidentID)
		h.settleNow(m.ResidentID)
		return nil
	}
	return notFound("这个按钮")
}

func (h *Host) charge(run *store.Run, c *store.Connection, u executor.Usage) {
	cost, kind := price(u, c)
	if kind == "" && u.In+u.Out == 0 {
		return
	}
	if err := h.st.Do(func(tx *store.Tx) error { return tx.SetCost(run.ID, cost, kind, u.In, u.Out, u.Cached) }); err != nil {
		logf("cost %s: %v", run.ID, err)
	}
}
