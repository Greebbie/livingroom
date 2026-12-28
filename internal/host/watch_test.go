package host_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
)

// watching is a resident that waits for notes in a folder, with one already there.
func watching(t *testing.T) (w *world, c *clock.Fake, r, id, dir string) {
	c = clock.NewFake(at(21, 10, 0))
	w = newWorld(t, c)
	r = w.moveIn(packOf(t, "scout", nil), nil)
	dir = filepath.Join(t.TempDir(), "会议记录")
	os.MkdirAll(dir, 0o755)
	drop(t, dir, "旧的.md", "以前的")
	a := w.do("POST", "/api/residents/"+r+"/automations", M{"name": "收记录", "prompt": "整理它。", "on": M{"folder": dir, "match": "*.md"}, "enabled": true})["automation"]
	if str(a, "when_text") != "“会议记录”有新的 *.md 时" || str(a, "on", "folder") != dir || str(a, "cron") != "" || get(a, "next_at") != nil || str(a, "today", "status") != "watching" {
		t.Fatal(a)
	}
	return w, c, r, str(a, "id"), dir
}

var written time.Time

func drop(t *testing.T, dir, name, text string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	written = written.Add(time.Second) // file systems with coarse times
	when := time.Now().Add(written.Sub(time.Time{}))
	if err := os.Chtimes(p, when, when); err != nil {
		t.Fatal(err)
	}
	return p
}

// pass lets time go by the way the host sees it, look by look.
func (w *world) pass(c *clock.Fake, d time.Duration) {
	w.t.Helper()
	for end := c.Now().Add(d); c.Now().Before(end); {
		w.tick(c, c.Now().Add(5*time.Second))
	}
}

func TestNewFileRunsOnce(t *testing.T) {
	w, c, r, id, dir := watching(t)
	w.pass(c, time.Minute)
	if n := len(w.scheduled(r, id)); n != 0 {
		t.Fatal("ran for a file that was there before")
	}
	p := drop(t, dir, "周会.md", "一")
	drop(t, dir, "图.png", "x")
	drop(t, dir, "~$周会.md", "x")
	drop(t, dir, ".周会.md", "x")
	drop(t, dir, "空.md", "")
	w.pass(c, 5*time.Second)
	drop(t, dir, "周会.md", "一二三") // still being written
	w.pass(c, 10*time.Second)
	if n := len(w.scheduled(r, id)); n != 0 {
		t.Fatal("started on half a file")
	}
	w.pass(c, 30*time.Second)
	w.restart()
	w.pass(c, 30*time.Second)
	runs := w.scheduled(r, id)
	if len(runs) != 1 || str(runs[0], "name") != "收记录 · 周会.md" || str(runs[0], "kind") != "schedule" {
		t.Fatal(runs)
	}
	w.idle(r)
	// What came while LivingRoom was closed is found when it opens.
	w.stop()
	drop(t, dir, "b.md", "b")
	w.open()
	w.pass(c, 30*time.Second)
	if n := len(w.scheduled(r, id)); n != 2 {
		t.Fatal(n)
	}
	// Written on after its run: a new piece of work, but not after every save.
	drop(t, dir, "周会.md", "一二三四")
	w.pass(c, time.Minute)
	if n := len(w.scheduled(r, id)); n != 2 {
		t.Fatal(n)
	}
	w.pass(c, 2*time.Minute)
	if n := len(w.scheduled(r, id)); n != 3 {
		t.Fatal(n)
	}
	// Off and on again: what lies there is known.
	w.do("PATCH", "/api/automations/"+id, M{"enabled": false})
	drop(t, dir, "c.md", "c")
	w.do("PATCH", "/api/automations/"+id, M{"enabled": true})
	w.pass(c, 3*time.Minute)
	if n := len(w.scheduled(r, id)); n != 3 {
		t.Fatal(n)
	}
	// Gone, said so, and back.
	os.Rename(dir, dir+"x")
	w.pass(c, 5*time.Second)
	if s := str(w.automations(r)[2], "today", "status"); s != "no_folder" {
		t.Fatal(s)
	}
	os.Rename(dir+"x", dir)
	w.pass(c, 3*time.Minute)
	if s := str(w.automations(r)[2], "today", "status"); s != "watching" || len(w.scheduled(r, id)) != 3 {
		t.Fatal(s, "a folder that came back counts as new")
	}
	if code, _ := w.try("POST", "/api/automations/"+id+"/today", M{"action": "skip"}); code != 409 {
		t.Fatal(code)
	}
	_ = p
}

func TestNewFilesObeyRestAndBudget(t *testing.T) {
	w, c, r, id, dir := watching(t)
	w.do("POST", "/api/residents/"+r+"/rest", M{})
	drop(t, dir, "a.md", "a")
	w.pass(c, time.Minute)
	w.do("POST", "/api/residents/"+r+"/resume", nil)
	w.pass(c, time.Minute)
	if n := len(w.scheduled(r, id)); n != 0 {
		t.Fatal("worked for a file that came during the rest")
	}
	for i := range 12 {
		drop(t, dir, string(rune('b'+i))+".md", "x")
	}
	w.pass(c, time.Minute)
	if n, body := w.notes(r, "同时收到 12 个新文件"); n != 1 || len(w.scheduled(r, id)) != 0 || !strings.Contains(body, "会议记录") {
		t.Fatal(n, body)
	}
}

// The trigger is edited like the time: in the form, in the file, either way round.
func TestFolderIsEdited(t *testing.T) {
	w, c, r, id, dir := watching(t)
	if s := w.read(r, "automations.json"); !strings.Contains(s, `"on": {`) || strings.Contains(s, `"cron": ""`) {
		t.Fatal(s)
	}
	other := filepath.Join(filepath.Dir(dir), "别处")
	w.edit(r, "automations.json", swap(dir, other))
	w.do("POST", "/api/reload", nil)
	drop(t, dir, "a.md", "a")
	w.pass(c, time.Minute)
	os.MkdirAll(other, 0o755)
	w.pass(c, 5*time.Second)
	drop(t, other, "b.md", "b")
	w.pass(c, time.Minute)
	if rs := w.scheduled(r, id); len(rs) != 1 || str(rs[0], "name") != "收记录 · b.md" {
		t.Fatal(rs)
	}
	a := w.do("PATCH", "/api/automations/"+id, M{"cron": "0 8 * * *"})["automation"]
	if get(a, "on") != nil || str(a, "when_text") != "每天 8:00" || get(a, "next_at") == nil {
		t.Fatal(a)
	}
	a = w.do("PATCH", "/api/automations/"+id, M{"on": M{"folder": dir, "match": ""}})["automation"]
	if str(a, "when_text") != "“会议记录”有新文件时" || get(a, "next_at") != nil {
		t.Fatal(a)
	}
	for _, bad := range []M{{"on": M{"folder": dir, "match": "["}}, {"on": M{"folder": dir, "match": "a/*.md"}}} {
		if code, _ := w.try("PATCH", "/api/automations/"+id, bad); code != 400 {
			t.Error(bad, code)
		}
	}
}
