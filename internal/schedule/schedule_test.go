package schedule

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseAndNext(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	at := time.Date(2026, 12, 25, 8, 0, 0, 0, loc) // a Friday
	for _, c := range []struct{ cron, text, next string }{
		{"0 8 * * *", "每天 8:00", "2026-12-26 08:00"},
		{"0 17 * * fri", "每周五 17:00", "2026-12-25 17:00"},
		{"0 7 * * 1-5", "工作日 7:00", "2026-12-28 07:00"},
		{"0 14 * * 0", "每周日 14:00", "2026-12-27 14:00"},
		{"0 14 * * 7", "每周日 14:00", "2026-12-27 14:00"},
		{"5 7-23/2 * * *", "自定义时间 5 7-23/2 * * *", "2026-12-25 09:05"},
		{"7,37 * * * *", "每小时第 7、37 分", "2026-12-25 08:07"},
		{"*/15 9 * jan *", "自定义时间 */15 9 * jan *", "2027-01-01 09:00"},
		{"0 9 1 * *", "每月 1 日 9:00", "2027-01-01 09:00"},
		{"0 9 1 * mon", "自定义时间 0 9 1 * mon", "2026-12-28 09:00"}, // either one, as in cron
		{"0 0 29 2 *", "自定义时间 0 0 29 2 *", "2028-02-29 00:00"},
	} {
		s, err := Parse(c.cron)
		if err != nil {
			t.Error(c.cron, err)
			continue
		}
		if n, ok := s.Next(at); !ok || n.Key != c.next || s.Text() != c.text {
			t.Errorf("%s: %q, next %q, want %q, %q", c.cron, s.Text(), n.Key, c.text, c.next)
		}
	}
	for _, bad := range []string{"", "daily 08:00", "0 8 * *", "60 8 * * *", "0 24 * * *", "0 8 0 * *", "0 8 * * 8", "0 8 31 2 *", "*/0 * * * *", "5-1 * * * *", "-1 * * * *", "a * * * *"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestBetweenKeepsTheLast(t *testing.T) {
	s, _ := Parse("* * * * *")
	to := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	got, dropped := s.Between(to.Add(-48*time.Hour), to, 10)
	if len(got)+dropped != 48*60 || len(got) > 20 || got[len(got)-1].Key != "2026-12-26 08:00" {
		t.Fatal(len(got), dropped, got[len(got)-1])
	}
}

func TestDaylightSaving(t *testing.T) {
	loc, err := Zone("America/New_York", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := Parse("30 2 * * *") // does not exist on 2026-03-08, twice on 2026-11-01
	for _, from := range []time.Time{time.Date(2026, 3, 6, 12, 0, 0, 0, loc), time.Date(2026, 10, 30, 12, 0, 0, 0, loc)} {
		seen := map[string]bool{}
		got, _ := s.Between(from, from.AddDate(0, 0, 4), 100)
		for _, sl := range got {
			if seen[sl.Key] {
				t.Fatal("slot twice:", sl.Key)
			}
			seen[sl.Key] = true
		}
		if len(seen) != 4 {
			t.Fatal(seen)
		}
	}
	if _, err := Zone("Mars/Base", loc); err == nil {
		t.Fatal("unknown zone accepted")
	}
}

func TestBetweenAcrossMidnightTransition(t *testing.T) {
	loc, err := Zone("America/Santiago", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 9, 5, 0, 0, 0, 0, loc)
	s, _ := Parse("0 9 * * *")
	got, _ := s.Between(from, from.AddDate(0, 0, 3), 10)
	if len(got) != 3 {
		t.Fatal(got)
	}
}

func TestTheClockIsChanged(t *testing.T) {
	loc, err := Zone("America/New_York", time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		cron     string
		mo, d    int
		want     []string // in UTC
		firstKey string
	}{
		{"30 2 * * *", 3, 8, []string{"07:00"}, "02:30"},  // skipped: at 3:00, the next minute there is
		{"0 2,3 * * *", 3, 8, []string{"07:00"}, "03:00"}, // both at 3:00: one round
		{"*/30 1-3 * * *", 3, 8, []string{"06:00", "06:30", "07:00", "07:30"}, "01:00"},
		{"30 1 * * *", 11, 1, []string{"05:30"}, "01:30"}, // twice: the first
		{"0 3 * * *", 11, 1, []string{"08:00"}, "03:00"},
	} {
		s, _ := Parse(c.cron)
		day := time.Date(2026, time.Month(c.mo), c.d, 12, 0, 0, 0, loc)
		var got []string
		all := s.On(day)
		for _, sl := range all {
			got = append(got, sl.At.UTC().Format("15:04"))
		}
		if !slices.Equal(got, c.want) || !strings.HasSuffix(all[0].Key, c.firstKey) {
			t.Errorf("%s: %v %v, want %v", c.cron, got, all, c.want)
		}
		// Every round comes once, also when they are taken one by one.
		n, from := 0, time.Date(2026, time.Month(c.mo), c.d, 0, 0, 0, 0, loc)
		for x, ok := s.Next(from); ok && x.At.Before(from.AddDate(0, 0, 1)); x, ok = s.Next(x.At) {
			n++
		}
		if n != len(c.want) {
			t.Errorf("%s: %d rounds one by one", c.cron, n)
		}
	}
}

func TestBetweenKeepsExactCount(t *testing.T) {
	s, _ := Parse("* * * * *")
	from := time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC)
	got, dropped := s.Between(from, from.Add(11*time.Minute), 10)
	if len(got) != 10 || dropped != 1 || got[0].Key != "2026-12-26 08:02" {
		t.Fatal(got, dropped)
	}
}
