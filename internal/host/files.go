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

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/store"
)

// The files are the truth, also for the schedule, the tools and the operations:
// automations.json, tools.json and actions/*.json can be changed here, in any
// editor, or by the resident itself. The database holds what was last read from
// them, because a schedule needs more than a file can say (what already ran).
//
// A file that cannot be read changes nothing. What was read before stays in
// force, the reason is shown next to it, and the file is left as it is.

const (
	automationsFile = "automations.json"
	toolsFile       = "tools.json"
	actionsDir      = "actions/"
)

// problems is what is wrong with a resident's files, by path. Guarded by homeMu.
type problems map[string]string

// onDisk writes the parts of a resident that are files, as the database has them.
func onDisk(r *store.Resident, as []*store.Automation, which ...string) map[string][]byte {
	out := map[string][]byte{}
	for _, w := range which {
		switch w {
		case automationsFile:
			out[w] = pack.JSON(portable(as))
		case toolsFile:
			out[w] = pack.ToolsJSON(r.Tools)
		case actionsDir:
			for _, a := range r.Actions {
				out[actionsDir+a.Name+".json"] = pack.JSON(a)
			}
		}
	}
	return out
}

// sync takes over what the owner changed in files. Call with homeMu held, files
// being the defs. It may add to files what was not there yet.
func (h *Host) sync(id string, root *os.Root, files map[string][]byte) error {
	r, as, err := h.stored(id)
	if err != nil {
		return err
	}
	h.stamps[id] = stamp(root)
	missing := map[string][]byte{}
	if !r.OnDisk { // a new resident, or one from before the files counted
		missing = onDisk(r, as, automationsFile, toolsFile, actionsDir)
		for n := range files {
			if strings.HasPrefix(n, actionsDir) {
				delete(files, n)
			}
		}
	} else {
		for _, n := range []string{automationsFile, toolsFile} {
			if files[n] == nil {
				missing[n] = onDisk(r, as, n)[n]
			}
		}
	}
	if len(missing) > 0 || !r.OnDisk {
		if err := supply(root, files, missing); err != nil {
			return err
		}
		if err := h.st.Do(func(tx *store.Tx) error {
			r, err := tx.Resident(id)
			if err != nil {
				return err
			}
			r.OnDisk = true
			return tx.SaveResident(r)
		}); err != nil {
			return err
		}
	}
	bad := problems{}
	fresh, err := h.syncAutomations(id, files[automationsFile], as)
	if err := note(bad, automationsFile, err); err != nil {
		return err
	}
	if fresh { // the entries that came without an id have one now
		if r, as, err = h.stored(id); err != nil {
			return err
		}
		if err := supply(root, files, onDisk(r, as, automationsFile)); err != nil {
			return err
		}
	}
	if err := note(bad, toolsFile, h.syncTools(id, files[toolsFile])); err != nil {
		return err
	}
	if err := h.syncActions(id, files, bad); err != nil {
		return err
	}
	h.problems[id] = bad
	h.stamps[id] = stamp(root)
	return nil
}

// wrong is a mistake in a file, as opposed to a failure of ours.
type wrong struct{ error }

// note writes a mistake down and passes on everything else.
func note(p problems, file string, err error) error {
	var w wrong
	if errors.As(err, &w) {
		p[file] = w.Error()
		return nil
	}
	return err
}

func (h *Host) stored(id string) (r *store.Resident, as []*store.Automation, err error) {
	err = h.st.Do(func(tx *store.Tx) error {
		if r, err = tx.Resident(id); err != nil {
			return or404(err, "这位居民")
		}
		as, err = tx.Automations(id)
		return err
	})
	return
}

// supply puts more into the defs.
func supply(root *os.Root, files, more map[string][]byte) error {
	for n, b := range more {
		files[n] = b
		if err := put(root, n, b); err != nil {
			return err
		}
	}
	return nil
}

func key(a *store.Automation) string {
	if a.Key != "" {
		return a.Key
	}
	return a.ID
}

// parseAutomations is pack's, with the limits of this host.
func parseAutomations(b []byte) ([]pack.Automation, error) {
	want, err := pack.ParseAutomations(b)
	if err == nil && len(want) > maxAutomations {
		err = lang.Errorf("日程过多，最多 %d 条", maxAutomations)
	}
	for i, a := range want {
		if err == nil && len([]rune(a.Name)) > 60 {
			err = lang.Errorf("第 %d 条：名称过长", i+1)
		}
	}
	return want, err
}

func (h *Host) syncAutomations(id string, b []byte, have []*store.Automation) (fresh bool, err error) {
	want, err := parseAutomations(b)
	if err != nil {
		return false, wrong{err}
	}
	now := map[string]pack.Automation{}
	for _, a := range portable(have) {
		now[a.ID] = a
	}
	same := len(want) == len(have)
	for _, a := range want {
		same = same && now[a.ID] == a
	}
	if same {
		return false, nil
	}
	if err := h.tick(); err != nil { // settle what is already due before changing the rules
		return false, err
	}
	h.tickMu.Lock()
	err = h.st.Do(func(tx *store.Tx) error {
		fresh = false
		as, err := tx.Automations(id)
		if err != nil {
			return err
		}
		t := h.clk.Now()
		for _, w := range want {
			i := slices.IndexFunc(as, func(a *store.Automation) bool { return key(a) == w.ID })
			if i >= 0 {
				if now[w.ID] == w {
					continue
				}
				in := AutomationInput{&w.Name, &w.Prompt, &w.Cron, &w.On, &w.Timezone, &w.Missed, &w.Enabled}
				if err := h.changeAutomation(tx, as[i], in, t); err != nil {
					return err
				}
				if err := tx.SaveAutomation(as[i]); err != nil {
					return err
				}
				continue
			}
			fresh = fresh || w.ID == ""
			a := &store.Automation{ID: store.NewID("s"), ResidentID: id, Key: w.ID, Name: w.Name, Prompt: w.Prompt,
				Cron: w.Cron, OnFolder: w.On.Folder, OnMatch: w.On.Match, Timezone: w.Timezone, Missed: w.Missed, Enabled: w.Enabled}
			if a.OnFolder == "" {
				a.Cursor = t
			}
			if err := tx.AddAutomation(a); err != nil {
				return err
			}
		}
		for _, a := range as {
			if !slices.ContainsFunc(want, func(w pack.Automation) bool { return w.ID == key(a) }) {
				if err := tx.DeleteAutomation(a.ID); err != nil {
					return err
				}
			}
		}
		return nil
	})
	h.tickMu.Unlock()
	if err == nil {
		h.changed("automation", "", id)
		err = h.watch() // from now on, not from the next look on
	}
	return fresh, err
}

func sameTool(a, b pack.Tool) bool {
	return a.URL == b.URL && a.Command == b.Command && slices.Equal(a.Args, b.Args)
}

func (h *Host) syncTools(id string, b []byte) error {
	want, err := pack.ParseTools(b)
	if err != nil {
		return wrong{err}
	}
	var gone []string // keys to forget
	changed := false
	if err := h.st.Do(func(tx *store.Tx) error {
		gone, changed = nil, false
		r, err := tx.Resident(id)
		if err != nil {
			return err
		}
		if string(pack.ToolsJSON(want)) == string(pack.ToolsJSON(r.Tools)) {
			return nil
		}
		for _, o := range r.Tools {
			i := slices.IndexFunc(want, func(t pack.Tool) bool { return t.Name == o.Name })
			for _, k := range o.Keys {
				// A key was entered for one address or program and must not reach another.
				if i < 0 || !sameTool(o, want[i]) || !slices.Contains(want[i].Keys, k) {
					gone = append(gone, toolSecret(o.Name, k))
				}
			}
		}
		// Before the change is kept: rather a key lost than one at a new address.
		for _, k := range gone {
			if err := h.secrets.Set(id, k, ""); err != nil {
				return err
			}
		}
		r.Tools, changed = want, true
		return tx.SaveResident(r)
	}); err != nil {
		return err
	}
	if changed {
		h.changed("resident", id, id)
	}
	return nil
}

func (h *Host) syncActions(id string, files map[string][]byte, bad problems) error {
	changed := false
	err := h.st.Do(func(tx *store.Tx) error {
		r, err := tx.Resident(id)
		if err != nil {
			return err
		}
		want := []pack.Action{}
		add := func(a *pack.Action) {
			if a != nil {
				want = append(want, *a)
			}
		}
		for _, n := range slices.Sorted(slices.Values(keys(files))) {
			name, ok := strings.CutSuffix(strings.TrimPrefix(n, actionsDir), ".json")
			if !ok || !strings.HasPrefix(n, actionsDir) || strings.Contains(name, "/") {
				continue
			}
			a, err := pack.ParseAction(name, files[n], r.Origin.Services)
			if err != nil {
				bad[n] = strings.TrimPrefix(err.Error(), n+lang.T("："))
				add(r.Action(name)) // as it was
				continue
			}
			add(a)
		}
		// The order in which they are listed stays.
		at := func(a pack.Action) int {
			if i := slices.IndexFunc(r.Actions, func(o pack.Action) bool { return o.Name == a.Name }); i >= 0 {
				return i
			}
			return len(r.Actions)
		}
		slices.SortStableFunc(want, func(a, b pack.Action) int { return at(a) - at(b) })
		if string(pack.JSON(want)) == string(pack.JSON(r.Actions)) {
			return nil
		}
		r.Actions, changed = want, true
		return tx.SaveResident(r)
	})
	if err == nil && changed {
		h.changed("resident", id, id)
	}
	return err
}

// writable refuses a change made with a form while the file behind it cannot be
// read: writing it would throw away what the owner is in the middle of.
func (h *Host) writable(id, file string) error {
	h.refresh(id)
	h.homeMu.Lock()
	defer h.homeMu.Unlock()
	if p := h.problems[id][file]; p != "" {
		return conflict("%s 格式有误：%s。请先修正这个文件。", file, p)
	}
	return nil
}

// rewrite brings a file in line after a change made with a form.
func (h *Host) rewrite(id, file string) {
	r, as, err := h.stored(id)
	if err == nil {
		err = h.editDefs(id, func(files map[string][]byte) error {
			for n, b := range onDisk(r, as, file) {
				files[n] = b
			}
			return nil
		})
	}
	if err != nil && h.ctx.Err() == nil {
		logf("write %s of %s: %v", file, id, err)
	}
}

// ---- noticing ----

// stamp changes whenever one of the files that are read into the database does.
func stamp(root *os.Root) string {
	var b strings.Builder
	add := func(p string) {
		if st, err := root.Lstat(filepath.FromSlash(p)); err == nil {
			fmt.Fprintln(&b, p, st.Size(), st.ModTime().UnixNano())
		}
	}
	add(automationsFile)
	add(toolsFile)
	es, _ := fs.ReadDir(root.FS(), strings.TrimSuffix(actionsDir, "/"))
	for _, e := range es {
		add(actionsDir + e.Name())
	}
	return b.String()
}

// reread looks at one home, or at all of them for "", and takes over what was
// changed there. It costs a few file stats if nothing was.
func (h *Host) reread(only string) {
	var ids []string
	h.dirs.Range(func(k, _ any) bool {
		if id := k.(string); only == "" || only == id {
			ids = append(ids, id)
		}
		return true
	})
	for _, id := range ids {
		root, err := os.OpenRoot(h.dir(id))
		if err != nil {
			continue
		}
		now := stamp(root)
		root.Close()
		h.homeMu.Lock()
		same := h.stamps[id] == now
		h.homeMu.Unlock()
		if !same {
			h.refresh(id)
		}
	}
}

// Reload is for when the window comes back to the front: the owner may have been
// in an editor meanwhile.
func (h *Host) Reload() time.Time {
	h.reread("")
	return h.clk.Now()
}
