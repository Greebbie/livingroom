package schedule

import (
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
