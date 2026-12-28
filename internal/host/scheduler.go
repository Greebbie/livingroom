package host

import (
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/schedule"
	"github.com/Greebbie/livingroom/internal/store"
)

const (
	// grace separates "on time" from "missed". Ticks come every 15 s while awake.
	grace = 5 * time.Minute
	// keepSlots is how many missed slots get a row of their own.
	keepSlots      = 50
	maxAutomations = 30
	// A cursor further ahead than this means the clock was once set wrong. The
	// longest honest one is the end of today in another time zone.
	farAhead = 50 * time.Hour
)

const day = "2006-01-02"

// timing is an automation's cron expression and the zone it is read in.
type timing struct {
	schedule.Spec
	zone *time.Location
}

func timingOf(a *store.Automation, now time.Time) (timing, error) {
	spec, err := schedule.Parse(a.Cron)
	if err != nil {
		return timing{}, err
	}
	z, err := schedule.Zone(a.Timezone, now.Location())
	return timing{spec, z}, err
}

// Tick looks at the clock and deals with every slot that has come up since the
// last look. It is safe to call at any time and any number of times.
func (h *Host) Tick() error {
	h.reread("") // a time may have been changed in the file
	if err := h.tick(); err != nil {
		return err
	}
	return h.watch()
}

func (h *Host) tick() error {
	h.tickMu.Lock()
	defer h.tickMu.Unlock()
	now := h.clk.Now()
	var fired []*store.Run
	var notes []*store.Message
	var woke []string
	type settled struct {
		r     *store.Resident
		added *store.Message
		moved bool
		held  []string
	}
	var budgets []settled
	err := h.st.Do(func(tx *store.Tx) error {
		rs, err := tx.Residents()
		if err != nil {
			return err
		}
		for _, r := range rs {
			full := false
			if r.Budget > 0 { // a new month may have begun
				s := settled{r: r}
				if s.added, s.moved, s.held, err = h.settle(tx, r); err != nil {
					return err
				}
				budgets = append(budgets, s)
				if full, err = h.full(tx, r); err != nil {
					return err
				}
			}
			as, err := tx.Automations(r.ID)
			if err != nil {
				return err
			}
			for _, a := range as {
				if a.Enabled && a.OnFolder == "" {
					if err := h.tickAutomation(tx, r, a, now, full, &fired, &notes); err != nil {
						return err
					}
				}
			}
			// Only after its slots were judged against the rest that covered them.
			if r.Resting && !r.RestsAt(now) {
				r.Resting, r.RestUntil = false, nil
				if err := tx.SaveResident(r); err != nil {
					return err
				}
				woke = append(woke, r.ID)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for _, r := range fired {
		h.changed("run", r.ID, r.ResidentID)
	}
	for _, m := range notes {
		h.changed("message", m.ID, m.ResidentID)
	}
	for _, id := range woke {
		h.changed("resident", id, id)
	}
	free := false
	for _, s := range budgets {
		h.settled(s.r, s.added, s.moved, s.held)
		free = free || s.moved
	}
	if len(fired) > 0 || free {
		h.dispatch()
	}
	return nil
}

func (h *Host) tickAutomation(tx *store.Tx, r *store.Resident, a *store.Automation, now time.Time, full bool, fired *[]*store.Run, notes *[]*store.Message) error {
	tm, err := timingOf(a, now)
	if err != nil {
		return err
	}
	// fire runs one slot, late or not, at most once ever.
	fire := func(key string, due time.Time, others int) error {
		late := now.Sub(due) > grace
		state := store.SlotFired
		if late && a.Missed == "skip" {
			state = store.SlotMissed
		} else if full {
			state = store.SlotBudget
		}
		if ok, err := tx.ClaimSlot(a.ID, store.Slot{Key: key, State: state, Due: due}); err != nil || !ok {
			return err
		}
		if late && state != store.SlotBudget { // the budget's own message explains that
			m := &store.Message{ResidentID: r.ID, Kind: "note", CreatedAt: now,
				Title: lang.Sprintf("“%s”未能运行", a.Name), Body: missedText(a, tm, due, now, others)}
			if state == store.SlotFired {
				m.Title = lang.Sprintf("%s（补运行）", a.Name)
			}
			if _, err := tx.AddMessage(m); err != nil {
				return err
			}
			*notes = append(*notes, m)
		}
		if state != store.SlotFired {
			return nil
		}
		run := h.automationRun(r, a, "schedule")
		run.AutomationID, run.Slot = a.ID, key
		*fired = append(*fired, run)
		return tx.AddRun(run)
	}

	moved, err := tx.Postponed(a.ID)
	if err != nil {
		return err
	}
	for _, sl := range moved {
		if sl.Due.After(now) {
			continue
		}
		if r.RestsAt(sl.Due) {
			sl.State = store.SlotRested
			if _, err := tx.ClaimSlot(a.ID, sl); err != nil {
				return err
			}
		} else if err := fire(sl.Key, sl.Due, 0); err != nil {
			return err
		}
	}

	if a.Cursor.After(now.Add(farAhead)) {
		a.Cursor = now // slots stay unique regardless
		if err := tx.SaveAutomation(a); err != nil {
			return err
		}
	}
	slots, dropped := tm.Between(a.Cursor.In(tm.zone), now, keepSlots)
	if len(slots) == 0 {
		return nil // nothing came up, nothing to write
	}
	var due []schedule.Slot
	for _, sl := range slots {
		seen, err := tx.Slots(a.ID, sl.Key)
		if err != nil {
			return err
		}
		if len(seen) > 0 && seen[0].Key == sl.Key {
			continue // already run, skipped or moved
		}
		if r.RestsAt(sl.At) {
			if _, err := tx.ClaimSlot(a.ID, store.Slot{Key: sl.Key, State: store.SlotRested, Due: sl.At}); err != nil {
				return err
			}
			continue
		}
		due = append(due, sl)
	}
	// Several missed slots are made up for once, by the latest.
	for i, sl := range due {
		if i < len(due)-1 {
			_, err = tx.ClaimSlot(a.ID, store.Slot{Key: sl.Key, State: store.SlotMissed, Due: sl.At})
		} else {
			err = fire(sl.Key, sl.At, i+dropped)
		}
		if err != nil {
			return err
		}
	}
	a.Cursor = now
	return tx.SaveAutomation(a)
}

func missedText(a *store.Automation, tm timing, due, now time.Time, others int) string {
	due = due.In(now.Location())
	t := lang.Sprintf("%s %d:%02d 的“%s”未能运行，当时电脑处于睡眠或关机状态。", dayText(due, now), due.Hour(), due.Minute(), a.Name)
	if others > 0 {
		t += lang.Gap() + lang.Sprintf("此前另有 %d 次未运行。", others)
	}
	if a.Missed != "skip" {
		return t + lang.Gap() + lang.T("现在补运行一次。")
	}
	t += lang.Gap() + lang.T("已按设置跳过本次运行。")
	if sl, ok := tm.Next(now.In(tm.zone)); ok {
		n := sl.At.In(now.Location())
		t += lang.Gap() + lang.Sprintf("下次运行：%s %d:%02d。", dayText(n, now), n.Hour(), n.Minute())
	}
	return t
}

func daysAhead(t, now time.Time) int {
	d := func(x time.Time) time.Time {
		y, m, d := x.Date()
		return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return int(d(t).Sub(d(now)).Hours() / 24)
}

func dayText(t, now time.Time) string {
	switch daysAhead(t, now) {
	case 0:
		return lang.T("今天")
	case -1:
		return lang.T("昨天")
	case 1:
		return lang.T("明天")
	}
	return lang.Date(t)
}

// cursor is where the search for coming slots starts.
func cursor(a *store.Automation, now time.Time) time.Time {
	if a.Cursor.After(now) && a.Cursor.Before(now.Add(farAhead)) {
		return a.Cursor
	}
	return now
}

// taken returns the recorded slots from the day of t on.
func taken(tx *store.Tx, a *store.Automation, t time.Time) (list []store.Slot, used map[string]bool, err error) {
	list, err = tx.Slots(a.ID, t.Format(day))
	used = map[string]bool{}
	for _, s := range list {
		used[s.Key] = true
	}
	return
}

// next is when the automation will really fire next, or nil.
func (h *Host) next(tx *store.Tx, r *store.Resident, a *store.Automation, now time.Time) (*time.Time, error) {
	if !a.Enabled || a.OnFolder != "" || (r.Resting && r.RestUntil == nil) {
		return nil, nil
	}
	tm, err := timingOf(a, now)
	if err != nil {
		return nil, err
	}
	var best *time.Time
	moved, err := tx.Postponed(a.ID)
	if err != nil {
		return nil, err
	}
	for _, sl := range moved {
		if !r.RestsAt(sl.Due) {
			t := sl.Due.In(now.Location())
			best = &t
			break
		}
	}
	from := cursor(a, now)
	if r.RestsAt(from) {
		from = r.RestUntil.Add(-time.Millisecond)
	}
	from = from.In(tm.zone)
	_, used, err := taken(tx, a, from)
	if err != nil {
		return nil, err
	}
	sl, ok := tm.Next(from)
	for ok && used[sl.Key] {
		sl, ok = tm.Next(sl.At)
	}
	if t := sl.At.In(now.Location()); ok && (best == nil || t.Before(*best)) {
		best = &t
	}
	return best, nil
}

type Today struct {
	Status string     `json:"status"`
	At     *time.Time `json:"at"`
}

type AutomationView struct {
	ID         string     `json:"id"`
	ResidentID string     `json:"resident_id"`
	Name       string     `json:"name"`
	Prompt     string     `json:"prompt"`
	Cron       string     `json:"cron"`
	On         *pack.On   `json:"on"` // instead of cron
	Timezone   string     `json:"timezone"`
	WhenText   string     `json:"when_text"`
	Missed     string     `json:"missed"`
	Enabled    bool       `json:"enabled"`
	NextAt     *time.Time `json:"next_at"`
	Today      Today      `json:"today"`
}

func (h *Host) showAutomation(tx *store.Tx, r *store.Resident, a *store.Automation, now time.Time) (*AutomationView, error) {
	v := &AutomationView{ID: a.ID, ResidentID: a.ResidentID, Name: a.Name, Prompt: a.Prompt, Cron: a.Cron, Timezone: a.Timezone,
		Missed: a.Missed, Enabled: a.Enabled}
	if a.OnFolder != "" {
		on := trigger(a)
		v.On, v.WhenText, v.Today = &on, on.Text(), Today{Status: "watching"}
		v.On.Folder = h.folderOf(a)
		if _, gone := h.lost.Load(a.ID); !a.Enabled {
			v.Today.Status = "none"
		} else if gone {
			v.Today.Status = "no_folder"
		}
		return v, nil
	}
	tm, err := timingOf(a, now)
	if err != nil {
		return nil, err
	}
	v.WhenText = tm.Text()
	if v.NextAt, err = h.next(tx, r, a, now); err != nil {
		return nil, err
	}
	v.Today, _, err = h.today(tx, a, tm, now)
	return v, err
}

// today describes the round of today that matters most, and returns its key: a
// postponed one, else the next one to come, else the last one there was.
func (h *Host) today(tx *store.Tx, a *store.Automation, tm timing, now time.Time) (Today, string, error) {
	here := now.In(tm.zone)
	recorded, used, err := taken(tx, a, here)
	if err != nil {
		return Today{}, "", err
	}
	show := func(status string, at time.Time) Today { at = at.In(now.Location()); return Today{status, &at} }
	out, key := Today{Status: "none"}, ""
	for _, sl := range recorded {
		if !strings.HasPrefix(sl.Key, here.Format(day)) || sl.State == store.SlotReplaced {
			continue
		}
		if sl.State == store.SlotPostponed {
			return show(sl.State, sl.Due), sl.Key, nil
		}
		st := sl.State
		if st == store.SlotRested {
			st = store.SlotSkipped
		}
		out, key = show(st, sl.Due), sl.Key
	}
	if a.Enabled {
		from := cursor(a, now)
		for _, sl := range tm.On(here) {
			if sl.At.After(from) && !used[sl.Key] {
				return show("pending", sl.At), sl.Key, nil
			}
		}
	}
	return out, key, nil
}

// AutomationInput creates or changes an automation. Nil means unchanged.
type AutomationInput struct {
	Name     *string  `json:"name"`
	Prompt   *string  `json:"prompt"`
	Cron     *string  `json:"cron"`
	On       *pack.On `json:"on"`
	Timezone *string  `json:"timezone"`
	Missed   *string  `json:"missed"`
	Enabled  *bool    `json:"enabled"`
}

// apply checks the result as a whole and writes it back. Of the two triggers
// the one that is given takes the place of the other.
func (in AutomationInput) apply(a *store.Automation) error {
	p := pack.Automation{Name: a.Name, Prompt: a.Prompt, Cron: a.Cron, On: trigger(a), Timezone: a.Timezone, Missed: a.Missed}
	for _, f := range []struct {
		to   *string
		from *string
	}{{&p.Name, in.Name}, {&p.Prompt, in.Prompt}, {&p.Cron, in.Cron}, {&p.Timezone, in.Timezone}, {&p.Missed, in.Missed}} {
		if f.from != nil {
			*f.to = strings.TrimSpace(*f.from)
		}
	}
	if in.On != nil && in.On.Folder != "" {
		p.On = *in.On
		if in.Cron == nil {
			p.Cron = ""
		}
	} else if p.Cron != "" {
		p.On = pack.On{}
	}
	if err := p.Check(); err != nil {
		return bad("%s。", err)
	}
	if len([]rune(p.Name)) > 60 {
		return bad("日程名称过长。")
	}
	a.Name, a.Prompt, a.Cron, a.OnFolder, a.OnMatch, a.Timezone, a.Missed = p.Name, p.Prompt, p.Cron, p.On.Folder, p.On.Match, p.Timezone, p.Missed
	return nil
}

func (h *Host) AddAutomation(residentID string, in AutomationInput) (v *AutomationView, err error) {
	if err := h.writable(residentID, automationsFile); err != nil {
		return nil, err
	}
	now := h.clk.Now()
	a := &store.Automation{ID: store.NewID("s"), ResidentID: residentID, Enabled: in.Enabled == nil || *in.Enabled, Cursor: now}
	if err := in.apply(a); err != nil {
		return nil, err
	}
	if a.OnFolder != "" {
		a.Cursor = time.Time{}
		if err := h.makeFolder(a); err != nil {
			return nil, err
		}
	}
	err = h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(residentID)
		if err != nil {
			return or404(err, "这位居民")
		}
		all, err := tx.Automations(residentID)
		if err != nil {
			return err
		}
		if len(all) >= maxAutomations {
			return conflict("日程过多，最多 %d 条。", maxAutomations)
		}
		if err := tx.AddAutomation(a); err != nil {
			return err
		}
		v, err = h.showAutomation(tx, r, a, now)
		return err
	})
	if err == nil {
		h.changed("automation", a.ID, residentID)
		h.rewrite(residentID, automationsFile)
		err = h.watch()
	}
	return v, err
}

func (h *Host) onAutomation(id string, fn func(tx *store.Tx, a *store.Automation, now time.Time) error) (*AutomationView, error) {
	if err := h.Tick(); err != nil { // settle what is already due before changing the rules
		return nil, err
	}
	if err := h.automationWritable(id); err != nil {
		return nil, err
	}
	h.tickMu.Lock()
	now := h.clk.Now()
	var v *AutomationView
	err := h.st.Do(func(tx *store.Tx) error {
		a, err := tx.Automation(id)
		if err != nil {
			return or404(err, "这条日程")
		}
		r, err := tx.Resident(a.ResidentID)
		if err != nil {
			return err
		}
		if err := fn(tx, a, now); err != nil {
			return err
		}
		if err := tx.SaveAutomation(a); err != nil {
			return err
		}
		v, err = h.showAutomation(tx, r, a, now)
		return err
	})
	h.tickMu.Unlock()
	if err != nil {
		return nil, err
	}
	h.changed("automation", id, v.ResidentID)
	h.rewrite(v.ResidentID, automationsFile)
	return v, h.watch()
}

// automationWritable is writable for the resident that has this automation.
func (h *Host) automationWritable(id string) error {
	resident := ""
	if err := h.st.Do(func(tx *store.Tx) error {
		a, err := tx.Automation(id)
		if err != nil {
			return or404(err, "这条日程")
		}
		resident = a.ResidentID
		return nil
	}); err != nil {
		return err
	}
	return h.writable(resident, automationsFile)
}

func (h *Host) PatchAutomation(id string, in AutomationInput) (*AutomationView, error) {
	return h.onAutomation(id, func(tx *store.Tx, a *store.Automation, now time.Time) error {
		on := a.OnFolder
		if err := h.changeAutomation(tx, a, in, now); err != nil {
			return err
		}
		if a.Enabled || a.OnFolder != on {
			return h.makeFolder(a)
		}
		return nil
	})
}

func (h *Host) changeAutomation(tx *store.Tx, a *store.Automation, in AutomationInput, now time.Time) error {
	was := *a
	var old timing
	var t Today
	var key string
	var err error
	if a.OnFolder == "" {
		if old, err = timingOf(a, now); err != nil {
			return err
		}
		if t, key, err = h.today(tx, a, old, now); err != nil {
			return err
		}
	}
	cron, zone := a.Cron, a.Timezone
	if err := in.apply(a); err != nil {
		return err
	}
	if in.Enabled != nil && *in.Enabled != a.Enabled {
		a.Enabled = *in.Enabled
		if a.Enabled { // time spent switched off is not "missed"
			if a.Cursor.Before(now) {
				a.Cursor = now
			}
			if err := dropPostponed(tx, a, now); err != nil {
				return err
			}
		}
	}
	if a.OnFolder != "" {
		if trigger(a) != trigger(&was) || a.Enabled && !was.Enabled {
			a.Cursor = time.Time{} // what lies there now is not new
		}
		return nil
	}
	if a.Cron == cron && a.Timezone == zone {
		return nil
	}
	if was.OnFolder != "" {
		a.Cursor = now
		return dropPostponed(tx, a, now)
	}
	tm, err := timingOf(a, now)
	if err != nil {
		return err
	}
	a.Cursor = now
	switch t.Status {
	case store.SlotFired, store.SlotSkipped, store.SlotMissed, store.SlotBudget:
		// Once a day means once a day: a new time starts tomorrow if today was
		// dealt with. With several rounds a day the rest of them still come.
		if old.PerDay() <= 1 && tm.PerDay() <= 1 {
			y, m, d := now.In(tm.zone).Date()
			a.Cursor = time.Date(y, m, d+1, 0, 0, 0, 0, tm.zone).Add(-time.Millisecond)
		}
	case store.SlotPostponed:
		_, err = tx.ClaimSlot(a.ID, store.Slot{Key: key, State: store.SlotReplaced, Due: *t.At})
	}
	return err
}

// dropPostponed forgets postponed rounds whose time went by unattended.
func dropPostponed(tx *store.Tx, a *store.Automation, now time.Time) error {
	moved, err := tx.Postponed(a.ID)
	for _, sl := range moved {
		if err == nil && !sl.Due.After(now) {
			sl.State = store.SlotReplaced
			_, err = tx.ClaimSlot(a.ID, sl)
		}
	}
	return err
}

func (h *Host) DeleteAutomation(id string) error {
	if err := h.automationWritable(id); err != nil {
		return err
	}
	resident := ""
	h.tickMu.Lock()
	err := h.st.Do(func(tx *store.Tx) error {
		a, err := tx.Automation(id)
		if err != nil {
			return or404(err, "这条日程")
		}
		resident = a.ResidentID
		return tx.DeleteAutomation(id)
	})
	h.tickMu.Unlock()
	if err == nil {
		h.changed("automation", id, resident)
		h.rewrite(resident, automationsFile)
	}
	return err
}

// ChangeToday skips or postpones only today's round.
func (h *Host) ChangeToday(id, action, at string) (*AutomationView, error) {
	return h.onAutomation(id, func(tx *store.Tx, a *store.Automation, now time.Time) error {
		if a.OnFolder != "" {
			return conflict("此日程由新文件触发，没有可更改的今日运行。")
		}
		tm, err := timingOf(a, now)
		if err != nil {
			return err
		}
		t, key, err := h.today(tx, a, tm, now)
		if err != nil {
			return err
		}
		if t.Status != "pending" && t.Status != store.SlotPostponed {
			return conflict("今天没有可更改的运行。")
		}
		sl := store.Slot{Key: key, State: store.SlotSkipped, Due: *t.At}
		switch action {
		case "skip":
		case "postpone":
			hh, mm, err := schedule.ParseClock(at)
			if err != nil {
				return bad("%s", err)
			}
			y, mo, d := now.In(tm.zone).Date()
			sl.State, sl.Due = store.SlotPostponed, time.Date(y, mo, d, hh, mm, 0, 0, tm.zone)
			if !sl.Due.After(now) {
				return bad("请选择晚于当前的时间。")
			}
		default:
			return bad("action 只能为 skip 或 postpone。")
		}
		ok, err := tx.ClaimSlot(a.ID, sl)
		if err == nil && !ok {
			err = conflict("今天没有可更改的运行。")
		}
		return err
	})
}
