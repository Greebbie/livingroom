package host

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

// The second trigger: a new file in a folder. Looking every few seconds works
// the same on every system and on network drives, and costs next to nothing.
//
// A file is one thing to do: its path, size and time make a slot like those of
// the schedule, so it has its run once, whatever restarts in between. Files that
// lay there before the automation was switched on are known and left alone.

const (
	watchEvery = 5 * time.Second
	// A file is complete once it has not changed for this long.
	settledFor = 10 * time.Second
	// One that already had its run is probably open in an editor that saves by itself.
	settledAgain = 2 * time.Minute
	// More new files than this at once are an archive being unpacked, not work arriving.
	maxAtOnce = 10
)

// sighting is a file as it was last seen, and since when it looks like that.
type sighting struct {
	size  int64
	mod   time.Time
	since time.Time
	done  bool // has its slot
}

type found struct {
	path string
	size int64
	mod  time.Time
}

func (f found) key() string { return fmt.Sprintf("%s|%d|%d", f.path, f.size, f.mod.UnixNano()) }

func expand(p string) string {
	p = strings.TrimSpace(p)
	if rest, ok := strings.CutPrefix(p, "~"); ok && (rest == "" || rest[0] == '/' || rest[0] == '\\') {
		if home, err := os.UserHomeDir(); err == nil {
			return home + rest
		}
	}
	return p
}

// folderOf is where an automation looks.
func (h *Host) folderOf(a *store.Automation) string {
	p := filepath.FromSlash(expand(a.OnFolder))
	if !filepath.IsAbs(p) {
		p = h.dir(a.ResidentID, p)
	}
	return filepath.Clean(p)
}

// makeFolder is for when the owner names a folder that is not there yet.
func (h *Host) makeFolder(a *store.Automation) error {
	if a.OnFolder == "" {
		return nil
	}
	p := h.folderOf(a)
	if err := os.MkdirAll(p, 0o755); err != nil {
		return bad("无法创建这个文件夹：%s。", p)
	}
	return nil
}

var unfinished = []string{".tmp", ".part", ".partial", ".crdownload", ".download", ".swp", ".lock"}

// filesIn lists the files that count, the oldest first.
func filesIn(dir string, on pack.On) ([]found, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []found
	for _, e := range es {
		n := e.Name()
		if !e.Type().IsRegular() || strings.HasPrefix(n, ".") || strings.HasPrefix(n, "~") || n == "desktop.ini" || n == "Thumbs.db" ||
			slices.Contains(unfinished, strings.ToLower(filepath.Ext(n))) || strings.ContainsFunc(n, unicode.IsControl) || !on.Matches(n) {
			continue
		}
		st, err := e.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if st.Size() > 0 { // an empty one is still to be written
			out = append(out, found{filepath.Join(dir, n), st.Size(), st.ModTime()})
		}
	}
	slices.SortStableFunc(out, func(a, b found) int { return a.mod.Compare(b.mod) })
	return out, nil
}

func trigger(a *store.Automation) pack.On { return pack.On{Folder: a.OnFolder, Match: a.OnMatch} }

// watch looks into every folder once.
func (h *Host) watch() error {
	h.tickMu.Lock()
	defer h.tickMu.Unlock()
	var as []*store.Automation
	if err := h.st.Do(func(tx *store.Tx) (err error) { as, err = tx.Watching(); return }); err != nil {
		return err
	}
	for id := range h.seen {
		if !slices.ContainsFunc(as, func(a *store.Automation) bool { return a.ID == id }) {
			delete(h.seen, id)
		}
	}
	started := false
	for _, a := range as {
		files, err := filesIn(h.folderOf(a), trigger(a))
		_, was := h.lost.Load(a.ID)
		if err != nil { // a drive that is not there may come back
			h.lost.Store(a.ID, true)
		} else {
			h.lost.Delete(a.ID)
		}
		if was != (err != nil) {
			h.changed("automation", a.ID, a.ResidentID)
		}
		if err != nil {
			continue
		}
		n, err := h.look(a, files)
		if err != nil {
			return err
		}
		started = started || n
	}
	if started {
		h.dispatch()
	}
	return nil
}

func (h *Host) look(a *store.Automation, files []found) (bool, error) {
	now := h.clk.Now()
	seen := h.seen[a.ID]
	if seen == nil || a.Cursor.IsZero() {
		seen = map[string]*sighting{}
		h.seen[a.ID] = seen
	}
	var fresh []found
	here := map[string]bool{}
	for _, f := range files {
		here[f.path] = true
		s := seen[f.path]
		if s == nil || s.size != f.size || !s.mod.Equal(f.mod) {
			seen[f.path] = &sighting{size: f.size, mod: f.mod, since: now}
			s = seen[f.path]
		}
		if !s.done {
			fresh = append(fresh, f)
		}
	}
	for p := range seen {
		if !here[p] {
			delete(seen, p)
		}
	}
	if len(fresh) == 0 && !a.Cursor.IsZero() {
		return false, nil
	}
	var fired []*store.Run
	var note *store.Message
	var done []string
	err := h.st.Do(func(tx *store.Tx) error {
		fired, note, done = nil, nil, nil
		r, err := tx.Resident(a.ResidentID)
		if err != nil {
			return err
		}
		claim := func(f found, state string) (bool, error) {
			done = append(done, f.path)
			return tx.ClaimSlot(a.ID, store.Slot{Key: f.key(), State: state, Due: now})
		}
		if a.Cursor.IsZero() { // just switched on
			for _, f := range fresh {
				if _, err := claim(f, store.SlotKnown); err != nil {
					return err
				}
			}
			a.Cursor = now
			return tx.SaveAutomation(a)
		}
		var ready []found
		for _, f := range fresh {
			if _, ok, err := tx.SlotOf(a.ID, f.key()); err != nil {
				return err
			} else if ok {
				done = append(done, f.path)
				continue
			}
			if own, err := tx.DeliveredTo(r.ID, f.path); err != nil {
				return err
			} else if own { // what it hands over is not work for itself
				if _, err := claim(f, store.SlotKnown); err != nil {
					return err
				}
				continue
			}
			wait := settledFor
			if again, err := tx.FiredBefore(a.ID, f.path+"|"); err != nil {
				return err
			} else if again {
				wait = settledAgain
			}
			if now.Sub(seen[f.path].since) >= wait {
				ready = append(ready, f)
			}
		}
		if len(ready) == 0 {
			return nil
		}
		full, err := h.full(tx, r)
		if err != nil {
			return err
		}
		state := store.SlotFired
		switch {
		case r.RestsAt(now):
			state = store.SlotRested
		case full:
			state = store.SlotBudget
		case len(ready) > maxAtOnce:
			state = store.SlotMissed
			note = &store.Message{ResidentID: r.ID, Kind: "note", CreatedAt: now, Title: lang.Sprintf("同时收到 %d 个新文件", len(ready)),
				Body: lang.Sprintf("“%s”中同时出现了 %d 个新文件。考虑到可能是批量移入的旧文件，我没有逐个处理。请告诉我需要处理哪些文件。", filepath.Base(h.folderOf(a)), len(ready))}
			if _, err := tx.AddMessage(note); err != nil {
				return err
			}
		}
		for _, f := range ready {
			ok, err := claim(f, state)
			if err != nil {
				return err
			}
			if !ok || state != store.SlotFired {
				continue
			}
			run := h.fileRun(r, a, "schedule", f.path)
			run.AutomationID, run.Slot = a.ID, f.key()
			if err := tx.AddRun(run); err != nil {
				return err
			}
			fired = append(fired, run)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	for _, p := range done {
		seen[p].done = true
	}
	for _, r := range fired {
		h.changed("run", r.ID, r.ResidentID)
	}
	if note != nil {
		h.changed("message", note.ID, note.ResidentID)
	}
	return len(fired) > 0, nil
}

// fileRun is a run about one file. Without one, which only a trial can be, the
// resident shows its work on the example it brought along.
func (h *Host) fileRun(r *store.Resident, a *store.Automation, kind, file string) *store.Run {
	name, brief := a.Name, a.Prompt
	if file != "" {
		name += " · " + filepath.Base(file)
		brief += lang.T("\n\n这次来的新文件：") + file
	} else {
		brief += lang.T("\n\n文件夹里还没有文件。用你技能里带的示例材料走一遍，标题里写明“样例”。样例只交付成果，不提问，也不提议对外操作。")
	}
	if kind == "trial" {
		brief = lang.T(trialNote) + brief
	}
	return h.newRun(r, kind, name, brief, SafeName(a.Key))
}
