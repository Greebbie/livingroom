package main

import (
	"encoding/json"
	"log"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/userpath"
)

type shell struct {
	home  string
	app   *application.App
	win   *application.WebviewWindow
	core  *core
	prefs *prefs
	tray  tray
	said  atomic.Value // language and choice the menus show

	mu    sync.Mutex
	ready bool     // the page has asked to be told things
	queue []string // scripts for when it has
	state host.State

	geo    sync.Mutex
	placed bool // the page has asked for its first height
	height int
	heard  int // number of the last height message; they can overtake each other
	lift   int // how far the room was moved up to make space for the sheet
	at     application.Point
}

func (s *shell) run() {
	userpath.Fix()
	lang.Use(s.home, lang.System())
	s.prefs = loadPrefs(s.home)
	s.core = newCore(s.home)
	if err := s.core.connect(); err != nil {
		log.Print("start: ", err)
		s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			d := s.app.Dialog.Error().SetTitle(appName).SetMessage(lang.T("LivingRoom 无法启动：") + err.Error())
			d.AddButton(lang.T("退出")).OnClick(s.app.Quit)
			d.Show()
		})
		s.app.Run()
		return
	}

	s.makeWindow()
	s.makeTray()
	if runtime.GOOS == "darwin" {
		s.makeAppMenu()
	}
	s.app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) {
		s.openPack(e.Context().Filename())
	})
	s.app.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) { s.show() })
	s.app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go s.onceScreensAreKnown(s.backOnScreen)
		if runtime.GOOS != "darwin" { // there the system sends an event instead
			s.openArgs(os.Args[1:], "")
		}
		s.tray.started()
		s.startBell()
		go s.core.watch(s.gotState, s.ring, func() {
			s.mu.Lock()
			s.ready = false
			s.mu.Unlock()
			s.geo.Lock()
			s.heard = 0 // the new page counts from one again
			s.geo.Unlock()
			s.win.SetURL(s.page())
		})
	})
	if err := s.app.Run(); err != nil {
		log.Print(err)
	}
	s.shutdown()
}

func (s *shell) shutdown() {
	if s.core != nil {
		s.core.close()
	}
}

// ---- the window ----

func (s *shell) makeWindow() {
	// Visible from the start: WebKit does not run a page nobody can see, so it
	// would never tell its height. Until it does, there is a sheet of paper.
	p := s.prefs.get()
	at := application.WindowCentered
	if p.Placed {
		at = application.WindowXY
	}
	s.win = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "room", Title: appName, URL: s.page(),
		Width: width, Height: p.room(),
		Frameless: true, DisableResize: true,
		InitialPosition: at, X: p.X, Y: p.Y,
		AlwaysOnTop:      p.OnTop,
		BackgroundColour: application.NewRGB(paper[0], paper[1], paper[2]),
		// The page draws hard corners, so the window has them too.
		Mac: application.MacWindow{
			CornerType:         application.MacWindowCornerTypeSquare,
			TabbingMode:        application.MacWindowTabbingModeDisallowed,
			CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenNone,
		},
	})
	s.win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		e.Cancel()
		s.hide()
	})
	s.win.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { s.moved() })
	// A WebView does not always tell its page.
	s.win.OnWindowEvent(events.Common.WindowFocus, func(*application.WindowEvent) { s.exec("focus") })
}

// page is the address of the room, in the size the user likes.
func (s *shell) page() string {
	if s.prefs.get().Tall {
		return s.core.url() + "/?room=tall"
	}
	return s.core.url() + "/"
}

func (s *shell) setTall(on bool) {
	s.prefs.update(func(p *prefValues) { p.Tall = on })
	s.exec("room", on) // the page then asks for its new height
}

func (s *shell) show() {
	s.backOnScreen()
	s.win.Show()
	if s.win.IsMinimised() {
		s.win.UnMinimise()
	}
	s.win.Focus()
}

func (s *shell) hide() { s.win.Hide() }

func (s *shell) workArea() rect {
	sc, err := s.win.GetScreen()
	if err != nil || sc == nil {
		return rect{0, 0, 1 << 20, 1 << 20}
	}
	return rect{sc.WorkArea.X, sc.WorkArea.Y, sc.WorkArea.Width, sc.WorkArea.Height}
}

func (s *shell) screens() (all []rect) {
	for _, sc := range s.app.Screen.GetAll() {
		all = append(all, rect{sc.WorkArea.X, sc.WorkArea.Y, sc.WorkArea.Width, sc.WorkArea.Height})
	}
	return all
}

// onceScreensAreKnown waits for Wails, which lists the screens in another
// goroutine while the app starts.
func (s *shell) onceScreensAreKnown(do func()) {
	for range 100 {
		if len(s.screens()) > 0 {
			do()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// backOnScreen fetches the room when the screen it stood on is gone.
func (s *shell) backOnScreen() {
	if p := s.prefs.get(); p.Placed && gone(s.screens(), p.X, p.Y) {
		s.prefs.update(func(p *prefValues) { p.Placed = false })
		s.win.Center()
	}
}

// firstPlace is where the room was last time, or the middle of the screen.
func (s *shell) firstPlace(h int) (x, y int) {
	if p := s.prefs.get(); p.Placed && !gone(s.screens(), p.X, p.Y) {
		return p.X, p.Y
	}
	w := s.workArea()
	return w.x + (w.w-width)/2, w.y + (w.h-h)/3
}

// resize gives the window the height the page asks for. n is the number of
// the request.
func (s *shell) resize(n, h int) {
	s.geo.Lock()
	first := !s.placed
	defer s.geo.Unlock()
	if n < s.heard {
		return
	}
	s.heard = n
	h = min(max(h, roomHeight), maxHeight)
	if h != s.height {
		var x, y int
		if first {
			x, y = s.firstPlace(h)
		} else {
			x, y = s.win.Position()
			y += s.lift
		}
		top, lift := place(s.workArea(), y, h)
		s.height, s.lift, s.at = h, lift, application.Point{X: x, Y: top}
		s.win.SetBounds(application.Rect{X: x, Y: top, Width: width, Height: h})
	}
	s.placed = true
	if first {
		fixFrame(s.win)
	}
}

// moved also hears about our own moves; those end where s.at says.
func (s *shell) moved() {
	s.geo.Lock()
	defer s.geo.Unlock()
	if !s.placed {
		return
	}
	x, y := s.win.Position()
	if (application.Point{X: x, Y: y}) == s.at {
		return
	}
	s.at, s.lift = application.Point{X: x, Y: y}, 0
	s.prefs.update(func(p *prefValues) { p.Placed, p.X, p.Y = true, x, y })
}

// ---- the page ----

type request struct {
	Op     string `json:"op"`
	N      int    `json:"n"`
	Height int    `json:"height"`
	Path   string `json:"path"`
	Name   string `json:"name"`
	Title  string `json:"title"`
	Kind   string `json:"kind"` // of file: "archive", or "" for a resident
}

// message handles what ui/js/shell.js sends. Only our own page may ask.
func (s *shell) message(_ application.Window, text string, from *application.OriginInfo) {
	var r request
	if s.core == nil || from == nil || !sameOrigin(from.Origin, s.core.url()) || json.Unmarshal([]byte(text), &r) != nil {
		return
	}
	switch r.Op {
	case "ready":
		s.mu.Lock()
		q := s.queue
		s.ready, s.queue = true, nil
		s.mu.Unlock()
		for _, js := range q {
			s.win.ExecJS(js)
		}
	case "height":
		s.resize(r.N, r.Height)
	case "hide":
		s.hide()
	case "token":
		s.exec("answer", r.N, s.core.token())
	case "file":
		what, files := lang.T("居民或技能"), "*.resident;*.zip"
		if r.Kind == "archive" {
			what, files = lang.T("压缩包"), "*.zip;*.tgz"
		}
		p, err := s.app.Dialog.OpenFile().CanChooseFiles(true).SetTitle(titled(r.Title, lang.T("选择文件"))).
			AddFilter(what, files).AttachToWindow(s.win).PromptForSingleSelection()
		if err != nil {
			p = ""
		}
		s.exec("answer", r.N, p)
	case "folder":
		d := s.app.Dialog.OpenFile().CanChooseFiles(false).CanChooseDirectories(true).CanCreateDirectories(true).
			SetTitle(titled(r.Title, lang.T("选择文件夹"))).AttachToWindow(s.win)
		if dir := existing(r.Path); dir != "" {
			d.SetDirectory(dir)
		}
		p, err := d.PromptForSingleSelection()
		if err != nil {
			p = ""
		}
		s.exec("answer", r.N, p)
	case "open":
		if u, err := url.Parse(r.Path); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
			s.app.Browser.OpenURL(u.String())
		}
	case "sign-in":
		answer := ""
		if err := s.signIn(r.Name); err != nil {
			answer = err.Error()
		}
		s.exec("answer", r.N, answer)
	case "file-open", "file-show":
		do := s.openText
		if r.Op == "file-show" {
			do = s.reveal
		}
		answer := ""
		if err := do(r.Path); err != nil {
			answer = err.Error()
		}
		s.exec("answer", r.N, answer)
	case "save":
		if err := s.save(r.Path, r.Name); err != nil {
			s.exec("pack", map[string]string{"error": err.Error()})
		}
	}
}

func titled(s, otherwise string) string {
	if s == "" {
		return otherwise
	}
	return s
}

func sameOrigin(from, base string) bool {
	a, err := url.Parse(from)
	b, err2 := url.Parse(base)
	return err == nil && err2 == nil && a.Scheme == b.Scheme && a.Host == b.Host
}

// existing is the nearest folder on the way to p that is really there.
func existing(p string) string {
	if !filepath.IsAbs(p) {
		return ""
	}
	for {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		up := filepath.Dir(p)
		if up == p {
			return ""
		}
		p = up
	}
}

// exec calls livingroomShell.<fn>(args...) in the page, once it listens.
func (s *shell) exec(fn string, args ...any) {
	parts := make([]string, len(args))
	for i, a := range args {
		b, err := json.Marshal(a) // escapes <, > and U+2028 as well
		if err != nil {
			log.Print(err)
			return
		}
		parts[i] = string(b)
	}
	js := "livingroomShell." + fn + "(" + strings.Join(parts, ",") + ")"
	s.mu.Lock()
	if !s.ready {
		s.queue = append(s.queue, js)
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.win.ExecJS(js)
}

func (s *shell) save(path, name string) error {
	if !strings.HasPrefix(path, "/api/") {
		return lang.Errorf("只能保存成果和导出的居民。")
	}
	b, head, err := s.core.call("GET", path, "application/json", nil)
	if err != nil {
		return err
	}
	if name == "" {
		if _, p, err := mime.ParseMediaType(head.Get("Content-Disposition")); err == nil {
			name = p["filename"]
		}
	}
	d := s.app.Dialog.SaveFile().CanCreateDirectories(true).AttachToWindow(s.win)
	if name != "" {
		d.SetFilename(filepath.Base(name))
	}
	to, err := d.PromptForSingleSelection()
	if err != nil || to == "" {
		return nil // changed their mind
	}
	return os.WriteFile(to, b, 0o644)
}

// ---- residents from outside ----

func (s *shell) secondLaunch(d application.SecondInstanceData) {
	args := d.Args
	if len(args) > 0 {
		args = args[1:]
	}
	for _, a := range args {
		if a == quitArg {
			s.app.Quit()
			return
		}
	}
	if s.win == nil {
		return
	}
	s.show()
	s.openArgs(args, d.WorkingDir)
}

func (s *shell) openArgs(args []string, dir string) {
	for _, a := range args {
		if ext := strings.ToLower(filepath.Ext(a)); ext != ".resident" && ext != ".zip" {
			continue
		}
		if !filepath.IsAbs(a) && dir != "" {
			a = filepath.Join(dir, a)
		}
		s.openPack(a)
		return // one at the door at a time
	}
}

// openPack shows the move-in screen for the file. The core does the reading, so
// a double-clicked file passes exactly the checks a dropped one does.
func (s *shell) openPack(path string) {
	s.show()
	go func() {
		preview, err := s.preview(path)
		if err != nil {
			s.exec("pack", map[string]string{"error": err.Error()})
			return
		}
		s.exec("pack", map[string]json.RawMessage{"preview": preview})
	}()
}

func (s *shell) preview(path string) (json.RawMessage, error) {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil, lang.Errorf("无法读取 %s。", filepath.Base(path))
	}
	if st.Size() > pack.MaxZip {
		return nil, lang.Errorf("这个文件超过 20 MB。")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, lang.Errorf("无法读取 %s。", filepath.Base(path))
	}
	b, _, err = s.core.call("POST", "/api/previews", "application/octet-stream", b)
	return b, err
}

// ---- state ----

func (s *shell) gotState(st host.State) {
	s.mu.Lock()
	s.state = st
	s.mu.Unlock()
	s.speak(st.Language)
	s.tray.refresh()
}

func (s *shell) current() host.State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

// waiting counts what stands behind the red dots and rings in the room.
func waiting(st host.State) (n int) {
	for _, r := range st.Residents {
		n += r.Unread + r.Pending
	}
	return n
}

func allResting(st host.State) bool {
	for _, r := range st.Residents {
		if !r.Resting {
			return false
		}
	}
	return len(st.Residents) > 0
}

// pauseAll sends everybody to rest with no end, or calls everybody back.
// Whoever was already resting until some time goes back to that.
func (s *shell) pauseAll() {
	st := s.current()
	calls, paused := pausePlan(st, s.prefs.get().Paused, time.Now())
	s.prefs.update(func(p *prefValues) { p.Paused = paused })
	for _, c := range calls {
		if _, _, err := s.core.call("POST", c.path, "application/json", c.body); err != nil {
			log.Print(c.path, ": ", err)
		}
	}
}

type apiCall struct {
	path string
	body []byte
}

func pausePlan(st host.State, was map[string]time.Time, now time.Time) (calls []apiCall, paused map[string]time.Time) {
	if !allResting(st) || anyTimed(st) {
		paused = map[string]time.Time{}
		for _, r := range st.Residents {
			if r.Resting && r.RestUntil == nil {
				continue
			}
			if r.Resting {
				paused[r.ID] = *r.RestUntil
			}
			calls = append(calls, apiCall{"/api/residents/" + url.PathEscape(r.ID) + "/rest", []byte("{}")})
		}
		return calls, paused
	}
	for _, r := range st.Residents {
		p := "/api/residents/" + url.PathEscape(r.ID)
		if t, ok := was[r.ID]; ok && t.After(now) {
			b, _ := json.Marshal(map[string]time.Time{"until": t})
			calls = append(calls, apiCall{p + "/rest", b})
		} else {
			calls = append(calls, apiCall{p + "/resume", nil})
		}
	}
	return calls, nil
}

func anyTimed(st host.State) bool {
	for _, r := range st.Residents {
		if r.Resting && r.RestUntil != nil {
			return true
		}
	}
	return false
}
