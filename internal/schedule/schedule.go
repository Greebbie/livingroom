// Package schedule parses five-field cron expressions and enumerates slots.
package schedule

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no zone database of its own

	"github.com/Greebbie/livingroom/internal/lang"
)

// Spec is a parsed cron expression. The lists are sorted and never empty.
type Spec struct {
	min, hour, dom, month, dow []int
	domAny, dowAny             bool
	text                       string
}

// Slot is one nominal moment of an automation. Key is the wall time in the
// automation's zone, so it stays the same across daylight saving changes.
type Slot struct {
	Key string
	At  time.Time
}

var (
	dowWords   = map[string]int{"sun": 0, "mon": 1, "tue": 2, "wed": 3, "thu": 4, "fri": 5, "sat": 6}
	monthWords = map[string]int{"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8, "sep": 9, "oct": 10, "nov": 11, "dec": 12}
)

func ParseClock(s string) (h, m int, err error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, 0, lang.Errorf("时间格式应为 08:00：%q", s)
	}
	return t.Hour(), t.Minute(), nil
}

// Zone resolves an automation's time zone; "" follows the machine.
func Zone(name string, local *time.Location) (*time.Location, error) {
	if name == "" {
		return local, nil
	}
	l, err := time.LoadLocation(name)
	if err != nil || name == "Local" {
		return nil, lang.Errorf("未知的时区：%q", name)
	}
	return l, nil
}

func field(s string, lo, hi int, words map[string]int) ([]int, error) {
	bad := lang.Errorf("无法识别 %q", s)
	num := func(x string) (int, bool) {
		if n, ok := words[x]; ok {
			return n, true
		}
		n, err := strconv.Atoi(x)
		return n, err == nil && x[0] != '+' && x[0] != '-' && n >= lo && n <= hi
	}
	var out []int
	for _, part := range strings.Split(s, ",") {
		rng, stepText, stepped := strings.Cut(part, "/")
		step := 1
		if stepped {
			n, err := strconv.Atoi(stepText)
			if err != nil || n < 1 {
				return nil, bad
			}
			step = n
		}
		a, b := lo, hi
		if rng != "*" {
			from, to, isRange := strings.Cut(rng, "-")
			var ok bool
			if a, ok = num(from); !ok {
				return nil, bad
			}
			if isRange {
				if b, ok = num(to); !ok || b < a {
					return nil, bad
				}
			} else if !stepped {
				b = a
			}
		}
		for n := a; n <= b; n += step {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

func Parse(s string) (Spec, error) {
	f := strings.Fields(strings.ToLower(s))
	wrong := func(why any) (Spec, error) {
		return Spec{}, lang.Errorf("无法识别的时间：%q。应为五段：分 时 日 月 周，例如 0 8 * * * 表示每天 8:00（%v）", s, why)
	}
	if len(f) != 5 {
		return wrong(lang.T("应为五段"))
	}
	p := Spec{text: strings.Join(f, " "), domAny: strings.HasPrefix(f[2], "*"), dowAny: strings.HasPrefix(f[4], "*")}
	for i, x := range []struct {
		to     *[]int
		lo, hi int
		words  map[string]int
	}{{&p.min, 0, 59, nil}, {&p.hour, 0, 23, nil}, {&p.dom, 1, 31, nil}, {&p.month, 1, 12, monthWords}, {&p.dow, 0, 7, dowWords}} {
		v, err := field(f[i], x.lo, x.hi, x.words)
		if err != nil {
			return wrong(err)
		}
		*x.to = v
	}
	if p.dow[len(p.dow)-1] == 7 { // 7 is Sunday as well
		p.dow = p.dow[:len(p.dow)-1]
		if len(p.dow) == 0 || p.dow[0] != 0 {
			p.dow = append([]int{0}, p.dow...)
		}
	}
	if _, ok := p.Next(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)); !ok {
		return wrong(lang.T("此日期不存在"))
	}
	return p, nil
}

func (s Spec) String() string { return s.text }

func clock(h, m int) string { return fmt.Sprintf("%d:%02d", h, m) }

// Text is the time in words for the common shapes, and otherwise the five fields as they were written.
func (s Spec) Text() string {
	f := strings.Fields(s.text)
	every := f[2] == "*" && f[3] == "*"
	if every && f[1] == "*" && f[4] == "*" && len(s.min) <= 4 {
		var ms []string
		for _, m := range s.min {
			ms = append(ms, strconv.Itoa(m))
		}
		return lang.Sprintf("每小时第 %s 分", lang.Comma(ms))
	}
	if len(s.min) != 1 || len(s.hour) > 3 || f[3] != "*" {
		return s.own()
	}
	var at []string
	for _, h := range s.hour {
		at = append(at, clock(h, s.min[0]))
	}
	t := lang.Comma(at)
	switch {
	case every && f[4] == "*":
		return lang.Sprintf("每天 %s", t)
	case every && slices.Equal(s.dow, []int{1, 2, 3, 4, 5}):
		return lang.Sprintf("工作日 %s", t)
	case every:
		var ds []string
		for _, d := range s.dow {
			ds = append(ds, lang.Day(time.Weekday(d)))
		}
		return lang.Sprintf("每周%s %s", lang.Comma(ds), t)
	case f[4] == "*" && len(s.dom) == 1:
		return lang.Sprintf("每月 %d 日 %s", s.dom[0], t)
	}
	return s.own()
}

func (s Spec) own() string { return lang.Sprintf("自定义时间 %s", s.text) }

// PerDay is how many rounds a day with a round has.
func (s Spec) PerDay() int { return len(s.min) * len(s.hour) }

func (s Spec) onDay(d time.Time) bool {
	if !slices.Contains(s.month, int(d.Month())) {
		return false
	}
	dom, dow := slices.Contains(s.dom, d.Day()), slices.Contains(s.dow, int(d.Weekday()))
	if s.domAny || s.dowAny {
		return dom && dow
	}
	return dom || dow // as every cron does when both are restricted
}

// at is a moment by the clock on the wall. A time that the clock skips is the
// first minute after the gap; one that comes twice is the first of the two.
func at(y int, mo time.Month, d, h, m int, loc *time.Location) time.Time {
	t := time.Date(y, mo, d, h, m, 0, 0, loc)
	wall := func(t time.Time) time.Time {
		y, mo, d := t.Date()
		return time.Date(y, mo, d, t.Hour(), t.Minute(), 0, 0, time.UTC)
	}
	want := time.Date(y, mo, d, h, m, 0, 0, time.UTC)
	start, end := t.ZoneBounds()
	switch got := wall(t); {
	case got.After(want):
		return start
	case got.Before(want):
		return end
	}
	if !start.IsZero() { // still the hour before it was set back?
		_, now := t.Zone()
		_, was := start.Add(-time.Second).Zone()
		if first := t.Add(time.Duration(now-was) * time.Second); first.Before(start) && wall(first).Equal(want) {
			return first
		}
	}
	return t
}

// On returns the slots of t's calendar day in t's zone.
func (s Spec) On(t time.Time) (out []Slot) {
	y, mo, d := t.Date()
	if !s.onDay(time.Date(y, mo, d, 12, 0, 0, 0, t.Location())) {
		return nil
	}
	for _, h := range s.hour {
		for _, m := range s.min {
			sl := Slot{fmt.Sprintf("%04d-%02d-%02d %02d:%02d", y, mo, d, h, m), at(y, mo, d, h, m, t.Location())}
			if n := len(out); n > 0 && !out[n-1].At.Before(sl.At) {
				out = out[:n-1] // several times the clock skips are one round
			}
			out = append(out, sl)
		}
	}
	return out
}

// Next is the first slot strictly after t.
func (s Spec) Next(t time.Time) (Slot, bool) {
	y, mo, d := t.Date()
	for i := range 366 * 9 { // far enough for 29 February
		for _, sl := range s.On(time.Date(y, mo, d+i, 12, 0, 0, 0, t.Location())) {
			if sl.At.After(t) {
				return sl, true
			}
		}
	}
	return Slot{}, false
}

// Between lists the slots in (from, to]: the last keep of them, and how many
// came before those. Very old starting points are cut to the last 400 days.
func (s Spec) Between(from, to time.Time, keep int) (out []Slot, dropped int) {
	if lim := to.AddDate(0, 0, -400); from.Before(lim) {
		from = lim
	}
	// Midnight can fall in a clock change and normalize to the previous day.
	y, mo, d := from.Date()
	for day := time.Date(y, mo, d, 12, 0, 0, 0, from.Location()); ; day = day.AddDate(0, 0, 1) {
		y, mo, d := day.Date()
		if time.Date(y, mo, d, 0, 0, 0, 0, day.Location()).After(to) {
			if extra := len(out) - keep; extra > 0 {
				dropped += extra
				out = out[extra:]
			}
			return out, dropped
		}
		for _, sl := range s.On(day) {
			if sl.At.After(from) && !sl.At.After(to) {
				if out = append(out, sl); len(out) > 2*keep {
					dropped += len(out) - keep
					out = append([]Slot(nil), out[len(out)-keep:]...)
				}
			}
		}
	}
}
