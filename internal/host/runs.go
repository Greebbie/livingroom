package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/outbox"
	"github.com/Greebbie/livingroom/internal/store"
)

const maxDelivery = 20 << 20

// ---- creating runs ----

func (h *Host) newRun(r *store.Resident, kind, name, brief, scene string) *store.Run {
	return &store.Run{ID: store.NewID("u"), ResidentID: r.ID, Kind: kind, Name: name, Brief: brief, Scene: scene, CreatedAt: h.clk.Now()}
}

func weekday(t time.Time) string {
	return lang.Weekday(t.Weekday())
}

// vars are what an operation's templates can use besides the proposed fields.
func (h *Host) vars(r *store.Resident) map[string]string {
	now := h.clk.Now()
	return map[string]string{"resident": r.Name, "today": now.Format("2006-01-02") + " " + weekday(now)}
}

const trialNote = "这是试跑，请照平时的标准做一份给用户看。\n\n"

// automationRun builds a run of one automation. The caller stores it.
func (h *Host) automationRun(r *store.Resident, a *store.Automation, kind string) *store.Run {
	if a.OnFolder != "" { // a trial; the real ones come from watch
		newest := ""
		if fs, _ := filesIn(h.folderOf(a), trigger(a)); len(fs) > 0 {
			newest = fs[len(fs)-1].path
		}
		return h.fileRun(r, a, kind, newest)
	}
	brief := a.Prompt
	if kind == "trial" {
		brief = lang.T(trialNote) + brief
	}
	return h.newRun(r, kind, a.Name, brief, SafeName(a.Key))
}

// ---- running ----

// dispatch starts queued runs: one at a time per resident, maxRuns in total.
func (h *Host) dispatch() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.ctx.Err() != nil {
		return
	}
	var start []*store.Run
	working := 0
	for _, a := range h.running {
		if a.asking == 0 {
			working++
		}
	}
	err := h.st.Do(func(tx *store.Tx) error {
		start = nil
		queued, err := tx.RunsWith(store.RunQueued)
		if err != nil {
			return err
		}
		busy := map[string]bool{}
		for _, r := range queued {
			if working+len(start) >= maxRuns {
				break
			}
			if h.running[r.ResidentID] != nil || busy[r.ResidentID] || h.leaving[r.ResidentID] {
				continue
			}
			who, err := tx.Resident(r.ResidentID)
			if err != nil {
				return err
			}
			if full, err := h.full(tx, who); err != nil {
				return err
			} else if full {
				continue // stays queued until the cap is raised or the month is over
			}
			ok, err := tx.SetRun(r.ID, store.RunQueued, store.RunRunning, "", h.clk.Now())
			if err != nil {
				return err
			}
			if ok {
				busy[r.ResidentID] = true
				start = append(start, r)
			}
		}
		return nil
	})
	if err != nil {
		logf("dispatch: %v", err)
		return
	}
	for _, r := range start {
		ctx, stop := context.WithCancelCause(h.ctx)
		cancel := func() { stop(nil) }
		a := &active{runID: r.ID, step: executor.Working, cancel: cancel, done: make(chan struct{})}
		a.limit = limit{left: h.cfg.RunTimeout, since: time.Now(), timer: time.AfterFunc(h.cfg.RunTimeout, func() { stop(errTooLong) })}
		h.running[r.ResidentID] = a
		h.wg.Add(1)
		go func() {
			defer h.wg.Done()
			h.execute(ctx, r, a)
			h.mu.Lock()
			a.limit.timer.Stop()
			h.mu.Unlock()
			cancel()
			h.mu.Lock()
			delete(h.running, r.ResidentID)
			h.mu.Unlock()
			close(a.done)
			h.changed("run", r.ID, r.ResidentID)
			if h.ctx.Err() == nil {
				h.settleNow(r.ResidentID) // also starts what is next
			}
		}()
		h.changed("run", r.ID, r.ResidentID)
	}
}

var errTooLong = errors.New("time limit")

// stopped is true when the host is stopping or the resident moves out, but not
// when the run took too long.
func (h *Host) stopped(ctx context.Context) bool {
	return h.ctx.Err() != nil || (ctx.Err() != nil && context.Cause(ctx) != errTooLong)
}

func (h *Host) execute(ctx context.Context, run *store.Run, a *active) {
	res, err := h.perform(ctx, run, a)
	if h.stopped(ctx) {
		return // the row stays "running" and Start explains it
	}
	if ctx.Err() != nil {
		err = lang.Errorf("运行超过 %d 分钟仍未完成，已停止", int(h.cfg.RunTimeout.Minutes()))
	}
	if ferr := h.finish(run, res, err); ferr != nil {
		logf("run %s: %v", run.ID, ferr)
	}
}

func (h *Host) perform(ctx context.Context, run *store.Run, a *active) (executor.Result, error) {
	var res executor.Result
	ws, err := h.begin(run.ResidentID)
	if err != nil {
		return res, err
	}
	defer ws.Close()
	defer func() {
		if h.ctx.Err() == nil { // otherwise Start does it
			if err := h.end(run.ResidentID); err != nil {
				logf("run %s: %v", run.ID, err)
			}
		}
	}()
	var r *store.Resident
	var conn *store.Connection
	job := executor.Job{Dir: h.dir(run.ResidentID), Prompt: h.prompt(run), Scenario: h.dir(run.ResidentID, "mock", run.Scene+".json")}
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		if r, err = tx.Resident(run.ResidentID); err != nil {
			return err
		}
		job.Conn, job.Mode = executor.Conn{Model: r.Model, Effort: r.Effort}, r.Permission
		if run.FromRun != "" {
			old, err := tx.Run(run.FromRun)
			if err != nil {
				return err
			}
			job.Session = old.Session
		}
		if r.ConnectionID != "" {
			c, err := tx.Connection(r.ConnectionID)
			if err != nil {
				return err
			}
			conn = c
			job.Conn.BaseURL, job.Conn.Key = c.BaseURL, h.secrets.Get(store.Connections, c.ID)
		}
		return nil
	}); err != nil {
		return res, err
	}
	for _, t := range h.enabledTools(r) {
		x := executor.Tool{Tool: t}
		for _, k := range t.Keys {
			x.Values = append(x.Values, h.secrets.Get(r.ID, toolSecret(t.Name, k)))
		}
		job.Tools = append(job.Tools, x)
	}
	ex := h.executor(r.Agent)
	if r.Agent == executor.Legacy && ex != nil && !ex.Available() {
		if to := h.executor(executor.Successor); to != nil && to.Available() {
			return res, lang.Errorf("本机未找到 Gemini CLI，Google 已将其替换为 Antigravity。请在“设置”的“模型”中切换至 Antigravity")
		}
	}
	if ex == nil {
		return res, lang.Errorf("未知的运行引擎：%s", r.Agent)
	}

	// Collect the outbox while the agent works, so a question shows up at once.
	stop, polled := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(polled)
		t := time.NewTicker(h.cfg.PollOutbox)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if _, err := h.collect(ws, r, run, false); err != nil && ctx.Err() == nil {
					logf("outbox: %v", err)
				}
			case <-stop:
				return
			}
		}
	}()
	job.Step = func(s string) {
		h.mu.Lock()
		same := a.step == s
		a.step = s
		h.mu.Unlock()
		if !same {
			h.changed("run", run.ID, r.ID)
		}
	}
	job.Ask = func(ctx context.Context, q executor.Request) (executor.Answer, error) {
		return h.ask(ctx, r, run, a, q)
	}
	talk := ""
	job.Started = func(session string) {
		if session == "" {
			return
		}
		talk = session
		if err := h.st.Do(func(tx *store.Tx) error { return tx.SetSession(run.ID, session) }); err != nil && h.ctx.Err() == nil {
			logf("run %s: %v", run.ID, err)
		}
	}
	own := r.ConnectionID == "" // it works with the login of the CLI
	if own {
		job.Allowance = func(a executor.Allowance) { h.heard(ex.Name(), a) }
	}
	res, err = ex.Run(ctx, job)
	if errors.Is(err, executor.ErrNoSession) && ctx.Err() == nil {
		job.Session = "" // the job says what happened before, so a new one will do
		res, err = ex.Run(ctx, job)
	}
	close(stop)
	<-polled
	refused, cerr := h.collect(ws, r, run, true)
	if err == nil && cerr == nil && len(refused) > 0 && talk != "" && ctx.Err() == nil {
		// Told what was wrong with it, in the same conversation, once. The owner
		// need not hear about a missing comma.
		job.Session, job.Prompt = talk, mendPrompt(refused)
		again, merr := ex.Run(ctx, job)
		res.Usage = plus(res.Usage, again.Usage)
		if merr != nil {
			logf("run %s: mending: %v", run.ID, merr)
		} else if again.Text != "" {
			res.Text = again.Text
		}
		var still []rejected
		if still, cerr = h.collect(ws, r, run, true); merr == nil {
			refused = still
		}
	}
	if h.ctx.Err() == nil {
		h.charge(run, conn, res.Usage)
	}
	if h.stopped(ctx) {
		return res, ctx.Err()
	}
	if own && ctx.Err() == nil {
		err = h.spentRun(r, ex, err)
	}
	if cerr == nil {
		cerr = h.report(r, run, refused)
	}
	if err == nil {
		err = cerr
	}
	return res, err
}

func plus(a, b executor.Usage) executor.Usage {
	a.Cost, a.In, a.Out, a.Cached = a.Cost+b.Cost, a.In+b.In, a.Out+b.Out, a.Cached+b.Cached
	a.Priced = a.Priced || b.Priced
	return a
}

// rejected is a file the host could not take.
type rejected struct{ name, key, why string }

func mendPrompt(rs []rejected) string {
	var b strings.Builder
	b.WriteString(lang.T("你刚才写进 outbox/ 的东西，宿主没有收下，用户还没看到：\n\n"))
	for _, r := range rs {
		fmt.Fprintf(&b, lang.T("- %s：%s。\n"), r.name, lang.Bare(r.why))
	}
	b.WriteString(lang.T("\n照 AGENTS.md 里“怎么把东西交给用户”的例子，只把这几件改对，重新写进 outbox/，文件名换一个新的。已经收下的不要再交，也不要重做前面的工作。"))
	return b.String()
}

// report tells the owner what stayed undelivered after all.
func (h *Host) report(r *store.Resident, run *store.Run, rs []rejected) error {
	for _, x := range rs {
		if err := h.addMessage(&store.Message{ResidentID: r.ID, RunID: run.ID, Kind: "note", SourceKey: x.key,
			Title: lang.T("有一项内容未能交付"), Body: lang.Sprintf("我未能交付 %s。%s。", x.name, lang.Bare(x.why))}); err != nil {
			return err
		}
	}
	return nil
}

// prompt is only the job. Who the resident is and how it works is in its home,
// where the CLI reads it.
func (h *Host) prompt(run *store.Run) string {
	now := h.clk.Now()
	return lang.Sprintf("现在是 %s %s %s。\n\n%s\n", now.Format("2006-01-02"), weekday(now), now.Format("15:04"), run.Brief)
}

// collect takes in what is in the outbox. While the run goes on, a file that
// does not parse or whose delivery is not there yet may still be being written,
// so it is left alone until the end. Then it is taken away and returned.
//
// What was taken in stays there until the end as well. A resident looks whether
// its file is there, and hands the same thing over again if it is not. A delivery
// is taken in only at the end: until then the resident may still be improving it.
func (h *Host) collect(ws *os.Root, r *store.Resident, run *store.Run, final bool) (bad []rejected, err error) {
	files, err := outbox.Scan(ws)
	if err != nil {
		return nil, err
	}
	// A proposal may refer to a file delivered in the same breath.
	slices.SortStableFunc(files, func(a, b outbox.File) int {
		rank := func(f outbox.File) int {
			if f.Item.Type == "propose" {
				return 1
			}
			return 0
		}
		return rank(a) - rank(b)
	})
	left := map[string]int{} // a file may hold several things
	for _, f := range files {
		left[f.Name]++
	}
	for _, f := range files {
		if !final && f.Err == nil && f.Item.Type == "delivery" {
			continue
		}
		f.Key = run.ID + "|" + f.Key
		err := f.Err
		if err == nil {
			err = h.ingest(ws, r, run, f)
		}
		var re *refusal
		if errors.As(err, &re) || f.Err != nil {
			if !final {
				continue
			}
			bad = append(bad, rejected{f.Name, f.Key, err.Error()})
		} else if err != nil {
			return bad, err
		}
		if left[f.Name]--; left[f.Name] > 0 || !final {
			continue
		}
		// Its key is stored with the message, so failing to remove it, or dying
		// right here, does not deliver it twice.
		if err := ws.Remove("outbox/" + f.Name); err != nil && !errors.Is(err, os.ErrNotExist) {
			logf("outbox: %v", err)
		}
	}
	return bad, nil
}

// refusal is something wrong with what the resident wrote, not with us.
type refusal struct{ msg string }

func (r *refusal) Error() string { return r.msg }

func (h *Host) addMessage(m *store.Message) error {
	m.CreatedAt = h.clk.Now()
	added := false
	err := h.st.Do(func(tx *store.Tx) (err error) { added, err = tx.AddMessage(m); return })
	if added {
		h.changed("message", m.ID, m.ResidentID)
	}
	if added && m.Kind == "ask" {
		h.asked(m)
	}
	return err
}

// asked tells the owner that something under "waiting for you" is new.
func (h *Host) asked(m *store.Message) {
	var r *store.Resident
	if h.st.Do(func(tx *store.Tx) (err error) { r, err = tx.Resident(m.ResidentID); return }) == nil {
		title := lang.T(" 有问题待回复")
		if m.Kind == "propose" {
			title = lang.T(" 请求批准")
		}
		h.notify(r, "needs_permission", r.Name+title, m.Title, m.ID)
	}
}

func (h *Host) ingest(ws *os.Root, r *store.Resident, run *store.Run, f outbox.File) error {
	it := f.Item
	m := &store.Message{ID: store.NewID("m"), ResidentID: r.ID, RunID: run.ID, Kind: it.Type, Title: it.Title, Body: it.Text, SourceKey: f.Key}
	switch it.Type {
	case "note":
		err := h.addMessage(m)
		run.Spoke = run.Spoke || err == nil // the host writes notes too, and those are no result
		return err
	case "ask":
		m.Title, m.NeedsYou = it.Question, true
		for i, o := range it.Options {
			m.Actions = append(m.Actions, store.MessageAction{Key: fmt.Sprintf("opt%d", i+1), Label: o, Style: style(i)})
		}
		if it.AllowText {
			m.Actions = append(m.Actions, store.MessageAction{Key: "answer", Label: lang.T("填写回复"), Style: style(len(m.Actions)), Input: true})
		}
		return h.addMessage(m)
	case "propose":
		return h.propose(r, it, m)
	case "delivery":
		return h.deliver(ws, r, run, it, m)
	}
	return nil
}

func style(i int) string { return []string{"primary", "secondary", "text"}[min(i, 2)] }

func (h *Host) propose(r *store.Resident, it outbox.Item, m *store.Message) error {
	a := r.Action(it.Action)
	if a == nil {
		return &refusal{lang.Sprintf("没有名为 %s 的外部操作", it.Action)}
	}
	env := h.vars(r)
	added := false
	err := h.st.Do(func(tx *store.Tx) error {
		if seen, err := tx.HasSource(r.ID, m.SourceKey); err != nil || seen {
			return err
		}
		if a.Service != "" {
			u, err := tx.ServiceURL(r.ID, a.Service)
			if err != nil {
				return err
			}
			if u == "" {
				return &refusal{lang.Sprintf("“%s”所需的外部系统尚未填写地址，暂时无法提议", a.Title)}
			}
			env["conn.base"] = strings.TrimRight(u, "/")
		}
		for k, def := range a.Fields {
			if def.Type == "delivery_file" {
				if err := h.resolveFile(tx, r, it.Content, k, env); err != nil {
					return err
				}
			}
		}
		o, err := operation.Build(a, it.Content, env, h.clk.Now())
		if err != nil {
			return &refusal{err.Error()}
		}
		o.ResidentID, o.RunID, o.MessageID = r.ID, m.RunID, m.ID
		m.Title, m.OperationID, m.NeedsYou, m.CreatedAt = a.Title, o.ID, true, h.clk.Now()
		if added, err = tx.AddMessage(m); err != nil {
			return err
		}
		return operation.Propose(tx, o)
	})
	if err == nil && added {
		h.changed("message", m.ID, r.ID)
		h.changed("operation", m.OperationID, r.ID)
		h.asked(m)
	}
	return err
}

// resolveFile turns the name the resident gave a delivered file into the name
// it really got in the user's folder, and says which folder that is.
func (h *Host) resolveFile(tx *store.Tx, r *store.Resident, content map[string]json.RawMessage, key string, env map[string]string) error {
	var name string
	if json.Unmarshal(content[key], &name) != nil || name == "" {
		return nil // Build decides whether it was required
	}
	name = SafeName(filepath.Base(filepath.FromSlash(strings.ReplaceAll(name, `\`, "/"))))
	ds, err := tx.Deliveries(r.ID, 50)
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.FileName != name {
			continue
		}
		p := d.SavedTo
		if p == "" {
			p = h.dir(r.ID, "deliveries", d.ID, d.FileName)
		}
		dir, err := filepath.EvalSymlinks(filepath.Dir(p))
		if err != nil {
			return &refusal{lang.T("成果所在的文件夹已不存在")}
		}
		content[key], _ = json.Marshal(filepath.Base(p))
		env["delivery_dir"] = dir // resolved now, and checked again before writing
		return nil
	}
	return &refusal{lang.T("提议中引用的文件尚未交付：") + name}
}

func (h *Host) deliver(ws *os.Root, r *store.Resident, run *store.Run, it outbox.Item, m *store.Message) error {
	seen := false
	if err := h.st.Do(func(tx *store.Tx) (err error) { seen, err = tx.HasSource(r.ID, m.SourceKey); return }); err != nil || seen {
		return err
	}
	name := filepath.FromSlash(strings.TrimPrefix(strings.ReplaceAll(it.File, `\`, "/"), "./"))
	if filepath.IsAbs(name) { // agents like absolute paths; accept those that point inside
		if rel, err := filepath.Rel(h.dir(r.ID), name); err == nil {
			name = rel
		}
	}
	if !filepath.IsLocal(name) {
		return &refusal{lang.T("成果文件不在居民文件夹中")}
	}
	src, err := ws.Open(name) // os.Root refuses links that lead outside
	if err != nil {
		return &refusal{lang.T("找不到成果文件 ") + it.File}
	}
	defer src.Close()
	st, err := src.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return &refusal{lang.T("成果必须为文件")}
	}
	if st.Size() > maxDelivery {
		return &refusal{lang.T("成果超过 20 MB")}
	}
	d := &store.Delivery{ID: store.NewID("d"), ResidentID: r.ID, RunID: run.ID, MessageID: m.ID, Title: it.Title, Summary: it.Summary,
		FileName: SafeName(filepath.Base(name)), Trial: run.Kind == "trial", CreatedAt: h.clk.Now()}
	d.Mime = mimeOf(d.FileName)
	dst := deliveryFile(d)
	if err := ws.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	if d.Size, err = copyTo(ws.OpenFile, dst, io.LimitReader(src, maxDelivery)); err != nil {
		return err
	}
	if r.DeliveryDir != "" {
		// The user's folder may be unplugged or full; the result is safe here anyway.
		if p, err := copyUnique(ws, dst, r.DeliveryDir, d.FileName); err != nil {
			it.Summary = strings.TrimSpace(it.Summary + lang.T("\n\n未能保存到成果位置：") + r.DeliveryDir)
		} else {
			d.SavedTo = p
		}
	}
	m.Body, m.DeliveryID, m.CreatedAt = it.Summary, d.ID, d.CreatedAt
	for i, b := range it.Buttons {
		m.Actions = append(m.Actions, store.MessageAction{Key: b.Key, Label: b.Label, Style: style(i), Open: b.Open})
	}
	if err := h.st.Do(func(tx *store.Tx) error {
		if err := tx.AddDelivery(d); err != nil {
			return err
		}
		_, err := tx.AddMessage(m)
		return err
	}); err != nil {
		return err
	}
	h.changed("message", m.ID, r.ID)
	h.changed("delivery", d.ID, r.ID)
	return nil
}

// deliveryFile is where a delivery is kept, relative to the home.
func deliveryFile(d *store.Delivery) string { return filepath.Join("deliveries", d.ID, d.FileName) }

func copyTo(open func(string, int, os.FileMode) (*os.File, error), dst string, r io.Reader) (int64, error) {
	f, err := open(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return n, err
}

// copyUnique never overwrites: brief.md, brief (2).md, …
func copyUnique(ws *os.Root, src, dir, name string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	in, err := ws.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 1; i < 10000; i++ {
		p := filepath.Join(dir, name)
		if i > 1 {
			p = filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		}
		_, err := copyTo(os.OpenFile, p, in)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			os.Remove(p)
		}
		return p, err
	}
	return "", lang.Errorf("同名文件过多")
}

// SafeName makes a file name valid on Windows as well.
func SafeName(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) || r == utf8.RuneError {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimRight(strings.TrimSpace(s), ". ")
	stem, _, _ := strings.Cut(strings.ToUpper(s), ".")
	switch stem {
	case "", "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
		s = "_" + s
	}
	return s
}

func mimeOf(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	// Fixed answers first: Windows reads the rest from the registry.
	switch ext {
	case ".md", ".markdown":
		return "text/markdown"
	case ".txt", ".log":
		return "text/plain"
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	case ".html", ".htm":
		return "text/html"
	}
	if t, _, err := mime.ParseMediaType(mime.TypeByExtension(ext)); err == nil {
		return t
	}
	return "application/octet-stream"
}

func isText(m string) bool { return strings.HasPrefix(m, "text/") || m == "application/json" }

// ---- ending ----

func title(run *store.Run) string {
	if run.Name != "" {
		return run.Name
	}
	return lang.T("你的请求")
}

// owesResult says whether somebody expects a result from the run: it was started by
// the schedule, by a new file or to try it out. A chat is answered in words.
func owesResult(run *store.Run) bool {
	return run.Kind == "schedule" || run.Kind == "trial" || run.Kind == "rerun" && run.Name != ""
}

func (h *Host) finish(run *store.Run, res executor.Result, runErr error) error {
	text, trouble := res.Text, res.Trouble
	for _, k := range h.secrets.All() {
		text, trouble = strings.ReplaceAll(text, k, "…"), strings.ReplaceAll(trouble, k, "…")
		if runErr != nil {
			runErr = errors.New(strings.ReplaceAll(runErr.Error(), k, "…"))
		}
	}
	open, empty, line := false, false, ""
	var r *store.Resident
	err := h.st.Do(func(tx *store.Tx) (err error) {
		open, empty, line = false, false, lang.Sprintf("%s：已完成", title(run))
		if r, err = tx.Resident(run.ResidentID); err != nil {
			return err
		}
		ms, err := tx.RunMessages(run.ID)
		if err != nil {
			return err
		}
		ms = slices.DeleteFunc(ms, func(m *store.Message) bool { return m.Kind == "permission" }) // asked for, not handed over
		now := h.clk.Now()
		status, reason := store.RunDone, ""
		if !slices.ContainsFunc(ms, func(m *store.Message) bool { return m.Kind != "note" }) {
			reason, empty = trouble, runErr == nil && !run.Spoke && owesResult(run)
		}
		if empty {
			status, line = store.RunEmpty, lang.Sprintf("%s：已结束，未交付成果", title(run))
			if text = strings.TrimSpace(text + "\n\n" + trouble); text == "" {
				text = lang.T("运行已结束，但没有交付任何内容") + lang.T("。")
			}
			if _, err := tx.AddMessage(failure(run, lang.T("已结束，未交付成果"), text, now)); err != nil {
				return err
			}
		} else if runErr == nil && len(ms) == 0 {
			if text == "" {
				runErr = lang.Errorf("运行已结束，但没有交付任何内容")
				if trouble != "" {
					runErr = errors.New(trouble)
				}
			} else if _, err := tx.AddMessage(&store.Message{ResidentID: run.ResidentID, RunID: run.ID, Kind: "note", Body: text, CreatedAt: now}); err != nil {
				return err
			}
		}
		for _, m := range ms {
			open = open || m.Kind == "ask" || m.Kind == "propose"
			switch m.Kind {
			case "delivery":
				line += lang.Sprintf("，交付《%s》", m.Title)
			case "propose":
				line += lang.Sprintf("，提议%s", m.Title)
			case "ask":
				line += lang.Sprintf("，问：%s", m.Title)
			}
		}
		if open {
			status = store.RunWaiting // answered or not; maybeContinue moves it on
		}
		if runErr != nil {
			status, reason = store.RunFailed, runErr.Error()
			line = lang.Sprintf("%s：失败，%s", title(run), reason)
			if _, err := tx.AddMessage(failure(run, lang.T("运行失败"), lang.Sprintf("“%s”未能完成。%s。", title(run), lang.Bare(reason)), now)); err != nil {
				return err
			}
		}
		_, err = tx.SetRun(run.ID, store.RunRunning, status, reason, now)
		return err
	})
	if err != nil {
		return err
	}
	h.journal(run, line)
	h.changed("message", "", run.ResidentID)
	if runErr != nil {
		h.notify(r, "could_not_finish", r.Name+lang.T(" 运行失败"), line, "")
	} else if empty {
		h.notify(r, "could_not_finish", r.Name+lang.T(" 已结束运行，未交付成果"), line, "")
	} else if !open { // what it asked was announced when it asked
		h.notify(r, "task_complete", r.Name+lang.T(" 已完成运行"), line, "")
	}
	if open {
		h.maybeContinue(run.ID)
	}
	return nil
}

func failure(run *store.Run, title, body string, now time.Time) *store.Message {
	return &store.Message{ResidentID: run.ResidentID, RunID: run.ID, Kind: "failure", Title: title, Body: body, NeedsYou: true, CreatedAt: now,
		Actions: []store.MessageAction{{Key: "rerun", Label: lang.T("重新运行"), Style: "primary"}, {Key: "dismiss", Label: lang.T("忽略"), Style: "secondary"}}}
}

// recoverRuns explains runs that were cut off. They are never repeated silently.
func (h *Host) recoverRuns() error {
	var runs []*store.Run
	if err := h.st.Do(func(tx *store.Tx) (err error) { runs, err = tx.RunsWith(store.RunRunning); return }); err != nil {
		return err
	}
	for _, run := range runs {
		// What it had already handed over still counts.
		var r *store.Resident
		if err := h.st.Do(func(tx *store.Tx) (err error) { r, err = tx.Resident(run.ResidentID); return }); err != nil {
			return err
		}
		if ws, err := h.openHome(r.ID); err != nil {
			logf("recover %s: %v", run.ID, err)
		} else {
			bad, err := h.collect(ws, r, run, true)
			if err == nil {
				err = h.report(r, run, bad)
			}
			if err != nil {
				logf("recover %s: %v", run.ID, err)
			}
			ws.Close()
		}
		if err := h.st.Do(func(tx *store.Tx) error {
			now := h.clk.Now()
			waits, err := h.orphan(tx, run)
			if err != nil {
				return err
			}
			if waits {
				_, err := tx.SetRun(run.ID, store.RunRunning, store.RunInterrupted, lang.T("LivingRoom 在等待批准时退出"), now)
				return err
			}
			if _, err := tx.AddMessage(failure(run, lang.T("运行中断"),
				lang.Sprintf("“%s”运行途中 LivingRoom 退出。我没有自动重新运行，请决定是否重新运行。", title(run)), now)); err != nil {
				return err
			}
			_, err = tx.SetRun(run.ID, store.RunRunning, store.RunInterrupted, lang.T("LivingRoom 在运行途中退出"), now)
			return err
		}); err != nil {
			return err
		}
	}
	return nil
}

// recoverContinuations covers a stop between the last answer and the next run.
func (h *Host) recoverContinuations() error {
	var runs []*store.Run
	var orphans []string
	if err := h.st.Do(func(tx *store.Tx) (err error) {
		if runs, err = tx.RunsWith(store.RunWaiting); err == nil {
			orphans, err = tx.OrphanRuns()
		}
		return
	}); err != nil {
		return err
	}
	for _, id := range orphans {
		h.maybeContinue(id)
	}
	for _, r := range runs {
		h.maybeContinue(r.ID)
	}
	return nil
}

// maybeContinue opens the continuation run once everything this run asked has
// an answer and everything it proposed has an outcome.
func (h *Host) maybeContinue(runID string) {
	var next *store.Run
	err := h.st.Do(func(tx *store.Tx) error {
		run, err := tx.Run(runID)
		if err != nil {
			return err
		}
		if run.ContinuedBy != "" || run.Status == store.RunQueued || run.Status == store.RunRunning {
			return nil
		}
		ms, err := tx.RunMessages(runID)
		if err != nil {
			return err
		}
		ops, err := tx.RunOperations(runID)
		if err != nil {
			return err
		}
		var b strings.Builder
		fmt.Fprintf(&b, lang.T("接着上一次的工作。上一次要做的事是：\n\n%s\n\n上一次之后：\n"), quote(run.Brief))
		n, session := 0, false
		for _, m := range ms {
			switch m.Kind {
			case "permission":
				ap, err := tx.Approval(m.ID)
				if err != nil {
					return err
				}
				if !ap.Orphan {
					continue // answered while the CLI was there; part of what it did
				}
				if m.ResolvedAt == nil {
					return nil
				}
				n++
				session = true
				fmt.Fprintf(&b, lang.T("\n- 你要%s，等用户批准时 LivingRoom 停了。用户的答复：%s\n%s\n"), m.Title, m.Resolution, quote(m.Body))
				if !ap.Yes() {
					b.WriteString(lang.T("  没有批准的不要做，也不要绕过去。\n"))
				}
			case "ask":
				if m.ResolvedAt == nil {
					return nil
				}
				n++
				fmt.Fprintf(&b, lang.T("\n- 你问：%s\n  用户答：%s\n"), m.Title, m.Resolution)
			case "delivery":
				fmt.Fprintf(&b, lang.T("\n- 你交付了《%s》。\n"), m.Title)
				if d, err := tx.Delivery(m.DeliveryID); err == nil && d.SavedTo != "" {
					fmt.Fprintf(&b, lang.T("  用户手里的那一份是 %s。要补几个字就直接改这一份，不要重新交付。\n"), d.SavedTo)
				}
			}
		}
		for _, o := range ops {
			if !operation.Settled(o) {
				return nil
			}
			n++
			fmt.Fprintf(&b, lang.T("\n- 你提议“%s”。结果：%s\n"), o.Title, operation.Outcome(o))
			w, err := operation.Show(o)
			if err != nil {
				return err
			}
			for _, row := range w.Preview {
				fmt.Fprintf(&b, lang.T("  %s：%s\n"), row.Label, row.Value)
			}
		}
		if n == 0 {
			return nil
		}
		b.WriteString(lang.T("\n请接着把剩下的做完。已经办好的不要重复提议。没有剩下的就用一条 note 简短告诉用户结果。"))
		r, err := tx.Resident(run.ResidentID)
		if err != nil {
			return err
		}
		if full, err := h.full(tx, r); err != nil {
			return err
		} else if full {
			return tx.HoldRun(run.ID)
		}
		scene := strings.TrimSuffix(run.Scene, ".continue") + ".continue"
		c := h.newRun(r, "continuation", run.Name, b.String(), scene)
		if session {
			c.FromRun = run.ID
		}
		ok, err := tx.ContinueRun(run.ID, c.ID)
		if err != nil || !ok {
			return err
		}
		next = c
		return tx.AddRun(c)
	})
	if err != nil {
		if h.ctx.Err() == nil && !errors.Is(err, store.ErrNotFound) {
			logf("continue %s: %v", runID, err)
		}
		return
	}
	if next != nil {
		h.changed("run", next.ID, next.ResidentID)
		h.dispatch()
	}
}

func quote(s string) string { return "> " + strings.ReplaceAll(strings.TrimSpace(s), "\n", "\n> ") }
