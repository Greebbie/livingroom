package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/Greebbie/livingroom/internal/host"
)

func TestPlace(t *testing.T) {
	work := rect{0, 33, 1512, 890} // ends at 923
	for _, c := range []struct{ roomY, h, y, lift int }{
		{100, roomHeight, 100, 0},
		{700, roomHeight, 700, 0},
		{500, roomHeight + sheetHeight, 319, 181},
		{100, 760, 100, 0},
		{500, 760, 163, 337},
		{300, 1200, 33, 267}, // never above the top of the work area
	} {
		y, lift := place(work, c.roomY, c.h)
		if y != c.y || lift != c.lift {
			t.Errorf("%+v: got %d, %d", c, y, lift)
		}
		if back, l := place(work, y+lift, roomHeight); c.roomY < 600 && (back != c.roomY || l != 0) {
			t.Errorf("%+v: the room does not come back: %d", c, back)
		}
	}
}

func TestVisible(t *testing.T) {
	two := []rect{{0, 33, 1512, 890}, {-1920, 0, 1920, 1080}}
	for _, c := range []struct {
		x, y int
		want bool
	}{{468, 100, true}, {-1000, 500, true}, {2000, 100, false}, {468, 2000, false}, {468, -200, false}} {
		if visible(two, c.x, c.y) != c.want {
			t.Errorf("%+v", c)
		}
	}
}

func TestTheSavedPlaceSurvivesAnUnknownScreen(t *testing.T) {
	one := []rect{{0, 33, 1512, 890}}
	for _, c := range []struct {
		screens []rect
		x, y    int
		want    bool
	}{{nil, 468, 100, false}, {nil, 5000, 100, false}, {one, 468, 100, false}, {one, 5000, 100, true}} {
		if gone(c.screens, c.x, c.y) != c.want {
			t.Errorf("%+v", c)
		}
	}
	// As at every start: the screens are not listed yet, and the place is not lost.
	s := &shell{app: &application.App{Screen: &application.ScreenManager{}}, prefs: loadPrefs(t.TempDir())}
	s.prefs.update(func(p *prefValues) { p.Placed, p.X, p.Y = true, 300, 200 })
	s.backOnScreen()
	if x, y := s.firstPlace(roomHeight); !s.prefs.get().Placed || x != 300 || y != 200 {
		t.Error("lost:", x, y, s.prefs.get())
	}
}

func TestOnlyOurPageMayAsk(t *testing.T) {
	const base = "http://127.0.0.1:4317"
	for from, want := range map[string]bool{
		base: true, base + "/": true, base + "/index.html": true,
		"": false, "https://127.0.0.1:4317": false, "http://127.0.0.1:43170": false,
		"http://127.0.0.1:4317.evil.test": false, "http://evil.test/127.0.0.1:4317": false,
	} {
		if sameOrigin(from, base) != want {
			t.Errorf("%q: want %v", from, want)
		}
	}
}

func TestExisting(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "file"), nil, 0o600)
	for in, want := range map[string]string{
		dir: dir, filepath.Join(dir, "a", "b"): dir, filepath.Join(dir, "file"): dir, "": "", "relative": "",
	} {
		if got := existing(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestOnlyResidentsFilesOpen(t *testing.T) {
	base := t.TempDir()
	homes := filepath.Join(base, "residents")
	home := filepath.Join(homes, "小研")
	os.MkdirAll(filepath.Join(home, "memory", "Bad.app"), 0o700)
	for _, p := range []string{filepath.Join(home, "SOUL.md"), filepath.Join(home, "run.command"), filepath.Join(base, "secrets.json")} {
		os.WriteFile(p, nil, 0o600)
	}
	if err := os.Symlink(filepath.Join(base, "secrets.json"), filepath.Join(home, "link.json")); err != nil {
		t.Skip(err)
	}
	os.Symlink(base, filepath.Join(homes, "out"))
	for p, want := range map[string]bool{
		filepath.Join(home, "SOUL.md"):              true,
		home:                                        true,
		filepath.Join(home, "run.command"):          true, // may be shown, see below
		homes:                                       false,
		filepath.Join(home, "none.md"):              false,
		filepath.Join(home, "memory", "Bad.app"):    false,
		filepath.Join(home, "link.json"):            false,
		filepath.Join(homes, "out", "secrets.json"): false,
		home + "/../../secrets.json":                false,
		filepath.Join(base, "secrets.json"):         false,
		"SOUL.md":                                   false,
		"":                                          false,
	} {
		if _, _, err := ownFile(homes, p); (err == nil) != want {
			t.Errorf("%q: %v", p, err)
		}
	}
	s := &shell{core: &core{home: base}}
	if s.openText(filepath.Join(home, "run.command")) == nil || s.openText(home) == nil {
		t.Error("only text is opened, never a program")
	}
}

func TestPauseAndBack(t *testing.T) {
	now := time.Now()
	later := now.Add(time.Hour)
	st := host.State{Residents: []*host.ResidentView{
		{ID: "works"}, {ID: "naps", Resting: true, RestUntil: &later}, {ID: "rests", Resting: true},
	}}
	calls, paused := pausePlan(st, nil, now)
	if len(calls) != 2 || calls[0].path != "/api/residents/works/rest" || calls[1].path != "/api/residents/naps/rest" || len(paused) != 1 {
		t.Fatal(calls, paused)
	}
	st.Residents[0].Resting, st.Residents[1].RestUntil = true, nil
	calls, after := pausePlan(st, paused, now)
	if len(calls) != 3 || calls[0].path != "/api/residents/works/resume" || calls[1].path != "/api/residents/naps/rest" || after != nil {
		t.Fatal(calls, after)
	}
	// The nap was over long before everybody was called back.
	if calls, _ = pausePlan(st, paused, later.Add(time.Hour)); calls[1].path != "/api/residents/naps/resume" {
		t.Fatal(calls)
	}
}

func TestWaitingIsTheRedDot(t *testing.T) {
	st := host.State{Residents: []*host.ResidentView{{ID: "a"}, {ID: "b"}}}
	if waiting(st) != 0 {
		t.Fatal("nothing waits")
	}
	st.Residents[1].Pending = 1 // read, but still undecided
	if waiting(st) != 1 {
		t.Fatal("a hollow ring counts too")
	}
}

func TestPrefsSurvive(t *testing.T) {
	dir := t.TempDir()
	loadPrefs(dir).update(func(p *prefValues) { p.Placed, p.X, p.OnTop, p.Tall = true, -40, true, true })
	if v := loadPrefs(dir).get(); !v.Placed || v.X != -40 || !v.OnTop || v.room() != tallHeight {
		t.Fatal(v)
	}
	os.WriteFile(filepath.Join(dir, "shell.json"), []byte("{broken"), 0o600)
	if v := loadPrefs(dir).get(); v.Placed {
		t.Fatal("a broken file means defaults")
	}
}
