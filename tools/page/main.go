// Command page looks at the interface in a headless Chrome, against the made-up
// residents in ui/fixtures. Run it from the root of the repository.
//
//	go run ./tools/page serve          serve ui/, to look at it yourself
//	go run ./tools/page test [words]   click through every screen, or only the tests with these words in
//	                                   their name; fails if anything is off
//	go run ./tools/page look <url> <png> [js]  a picture of a running LivingRoom, or of a path below ui/,
//	                                   after the script has pressed what should be open
//	go run ./tools/page shots <dir>    the pictures of the READMEs
//	go run ./tools/page clip <lang> <dir>    the frames of the clip at the top of the READMEs
//
// It needs Chrome or another Chromium: $CHROME, or one in the usual places.
package main

import (
	"bufio"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Greebbie/livingroom/internal/host"
)

// clock.js replaces the timers of a page, so that a picture taken twice is the
// same picture and a frame of the clip is exactly as long as it should be.
//
//go:embed clock.js
var clock string

func main() {
	log.SetFlags(0)
	if _, err := os.Stat("ui/fixtures/shot.html"); err != nil {
		log.Fatal("run this from the root of the repository")
	}
	args := append(os.Args[1:], "", "", "", "")
	var err error
	switch args[0] {
	case "serve":
		log.Println("http://127.0.0.1:4318/?fixture=five&lang=en")
		err = http.ListenAndServe("127.0.0.1:4318", http.FileServer(http.Dir("ui")))
	case "test":
		err = with(func(p *page) error { return p.clickThrough(args[1]) })
	case "look":
		err = with(func(p *page) error { return p.look(args[1], args[2], args[3]) })
	case "shots":
		err = with(func(p *page) error { return p.shots(args[1]) })
	case "clip":
		err = with(func(p *page) error { return p.clip(args[1], args[2]) })
	default:
		log.Fatal("page serve | test [words] | look <url> <png> [js] | shots <dir> | clip <lang> <dir>")
	}
	if err != nil {
		log.Fatal(err)
	}
}

// asApp gives a page opened with &shell=1 what the desktop app's WebView has, so
// that the click-through can see what the page asks the app for.
const asApp = `if (new URLSearchParams(location.search).has('shell')) { globalThis.asked = []; globalThis.webkit = { messageHandlers: { external: { postMessage: m => { if (m[0] === '{') asked.push(JSON.parse(m)); } } } }; }`

func (p *page) clickThrough(only string) error {
	if err := p.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": asApp}, nil); err != nil {
		return err
	}
	if err := p.open("/fixtures/clickthrough.html?only="+url.QueryEscape(only), 1200, 900, 1); err != nil {
		return err
	}
	for range 600 {
		time.Sleep(500 * time.Millisecond)
		var title string
		if err := p.eval(`document.title`, &title); err != nil {
			return err
		}
		if title != "finished" {
			continue
		}
		var out string
		if err := p.eval(`document.getElementById('out').textContent`, &out); err != nil {
			return err
		}
		fmt.Print(out)
		if n := strings.Count(out, "FAIL"); n > 0 {
			return fmt.Errorf("%d failed", n)
		}
		fmt.Println(strings.Count(out, "\nok "), "checks, all ok")
		return nil
	}
	return errors.New("the click-through did not finish")
}

func (p *page) look(at, file, js string) error {
	if err := p.open(at, 576, 604, 2); err != nil {
		return err
	}
	time.Sleep(2 * time.Second)
	if js != "" {
		if err := p.eval(js, nil); err != nil {
			return err
		}
		time.Sleep(1500 * time.Millisecond)
	}
	return p.picture(file, 576, 604)
}

func (p *page) shots(dir string) error {
	if err := p.stopClock(); err != nil {
		return err
	}
	for _, lang := range []string{"en", "zh"} {
		for _, name := range []string{"banner", "mark", "result", "settings", "social"} {
			if (name == "mark" || name == "social") && lang != "en" {
				continue // the one has no words, the other is for GitHub's link previews
			}
			if err := p.open("/fixtures/shot.html?shot="+name+"&lang="+lang, 1000, 900, 2); err != nil {
				return err
			}
			var size struct{ W, H float64 }
			if err := p.eval(`shot.ready()`, &size); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			file := name + ".png"
			if lang == "zh" {
				file = name + ".zh.png"
			}
			if err := p.picture(filepath.Join(dir, file), size.W, size.H); err != nil {
				return err
			}
			log.Println(file, size.W*2, "x", size.H*2)
		}
	}
	return badges(dir)
}

// badges draws the ones at the top of the READMEs. They are ours, so that they
// also show while the repository is private or has no release to ask about.
func badges(dir string) error {
	for _, b := range []struct {
		name, label, value string
		left, right        int
	}{
		{"version", "version", host.Version, 54, 44},
		{"platforms", "runs on", "macOS · Windows (preview)", 54, 170},
		{"license", "license", "MIT", 52, 36},
	} {
		w := b.left + b.right
		svg := fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="22" role="img" aria-label="%s: %s"><rect width="%d" height="22" fill="#6f7689"/><rect x="%d" width="%d" height="22" fill="#e8dcc4"/><g font-family="-apple-system,Segoe UI,Helvetica,Arial,sans-serif" font-size="12" text-anchor="middle"><text x="%g" y="15" fill="#fff">%s</text><text x="%g" y="15" fill="#221c2b">%s</text></g></svg>`+"\n",
			w, b.label, b.value, w, b.left, b.right, float64(b.left)/2, b.label, float64(b.left)+float64(b.right)/2, b.value)
		if err := os.WriteFile(filepath.Join(dir, "badge-"+b.name+".svg"), []byte(svg), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// clip plays the handover one frame at a time. The pointer is a real one, so
// whatever the page does when it is hovered over or pressed is in the picture.
func (p *page) clip(lang, dir string) error {
	if err := p.stopClock(); err != nil {
		return err
	}
	// 1440 wide, twice the size at which the READMEs show it.
	if err := p.open("/fixtures/shot.html?shot=handover&lang="+lang, 1000, 900, 2.25); err != nil {
		return err
	}
	var size struct{ W, H float64 }
	if err := p.eval(`shot.ready()`, &size); err != nil {
		return err
	}
	for i := 0; ; i++ {
		var f struct {
			X, Y float64
			Do   string
			End  bool
		}
		if err := p.eval(`shot.frame()`, &f); err != nil {
			return err
		}
		if f.End {
			log.Println(lang, i, "frames")
			return nil
		}
		at := map[string]any{"type": "mouseMoved", "x": f.X, "y": f.Y}
		if err := p.call("Input.dispatchMouseEvent", at, nil); err != nil {
			return err
		}
		if f.Do != "" {
			at["type"], at["button"], at["clickCount"] = f.Do, "left", 1
			if err := p.call("Input.dispatchMouseEvent", at, nil); err != nil {
				return err
			}
		}
		if err := p.eval(`shot.settle()`, nil); err != nil {
			return err
		}
		if err := p.picture(filepath.Join(dir, fmt.Sprintf("%04d.png", i)), size.W, size.H); err != nil {
			return err
		}
	}
}

// ---- Chrome ----

type page struct {
	base    string
	in      *os.File
	out     *bufio.Reader
	session string
	n       int
}

func chrome() string {
	if c := os.Getenv("CHROME"); c != "" {
		return c
	}
	for _, c := range []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Chromium.app/Contents/MacOS/Chromium", "google-chrome", "chromium", "chromium-browser"} {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	return "google-chrome"
}

// with starts a server for ui/ and a browser, and stops both.
func with(do func(*page) error) error {
	web := httptest.NewServer(http.FileServer(http.Dir("ui")))
	defer web.Close()
	profile, err := os.MkdirTemp("", "livingroom-page-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(profile)
	fromUs, toChrome, err := os.Pipe()
	if err != nil {
		return err
	}
	fromChrome, toUs, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(chrome(), "--headless=new", "--remote-debugging-pipe", "--user-data-dir="+profile, "--no-first-run", "--hide-scrollbars",
		"--force-color-profile=srgb", "--disable-background-timer-throttling", "--disable-renderer-backgrounding", "about:blank")
	cmd.ExtraFiles = []*os.File{fromUs, toUs}          // 3 and 4, where the pipe is expected
	cmd.Env = append(os.Environ(), "TZ=Asia/Shanghai") // where the fixtures are
	if err := cmd.Start(); err != nil {
		return err
	}
	fromUs.Close()
	toUs.Close()
	p := &page{base: web.URL, in: toChrome, out: bufio.NewReaderSize(fromChrome, 1<<20)}
	defer func() {
		p.session = ""
		if p.call("Browser.close", nil, nil) != nil {
			cmd.Process.Kill()
		}
		cmd.Wait()
	}()
	var target struct{ TargetID string }
	if err := p.call("Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return err
	}
	var s struct{ SessionID string }
	if err := p.call("Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &s); err != nil {
		return err
	}
	p.session = s.SessionID
	if err := p.call("Page.enable", nil, nil); err != nil {
		return err
	}
	return do(p)
}

func (p *page) call(method string, params, result any) error {
	p.n++
	if params == nil {
		params = struct{}{}
	}
	m := map[string]any{"id": p.n, "method": method, "params": params}
	if p.session != "" {
		m["sessionId"] = p.session
	}
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := p.in.Write(append(b, 0)); err != nil {
		return err
	}
	for {
		b, err := p.out.ReadBytes(0)
		if err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		var r struct {
			ID     int
			Result json.RawMessage
			Error  *struct{ Message string }
		}
		if err := json.Unmarshal(b[:len(b)-1], &r); err != nil {
			return err
		}
		if r.ID != p.n {
			continue // an event
		}
		if r.Error != nil {
			return fmt.Errorf("%s: %s", method, r.Error.Message)
		}
		if result == nil {
			return nil
		}
		return json.Unmarshal(r.Result, result)
	}
}

func (p *page) eval(js string, result any) error {
	var r struct {
		Result           struct{ Value json.RawMessage }
		ExceptionDetails *struct {
			Text      string
			Exception struct{ Description string }
		}
	}
	if err := p.call("Runtime.evaluate", map[string]any{"expression": js, "awaitPromise": true, "returnByValue": true}, &r); err != nil {
		return err
	}
	if x := r.ExceptionDetails; x != nil {
		return errors.New(x.Text + " " + x.Exception.Description)
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(r.Result.Value, result)
}

func (p *page) stopClock() error {
	return p.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": clock}, nil)
}

func (p *page) open(path string, w, h, scale float64) error {
	if err := p.call("Emulation.setDeviceMetricsOverride", map[string]any{"width": w, "height": h, "deviceScaleFactor": scale, "mobile": false}, nil); err != nil {
		return err
	}
	if err := p.call("Emulation.setDefaultBackgroundColorOverride", map[string]any{"color": map[string]any{"r": 0, "g": 0, "b": 0, "a": 0}}, nil); err != nil {
		return err
	}
	if strings.HasPrefix(path, "/") {
		path = p.base + path
	}
	if err := p.call("Page.navigate", map[string]any{"url": path}, nil); err != nil {
		return err
	}
	for range 100 {
		var state string
		if err := p.eval(`location.href === 'about:blank' ? '' : document.readyState`, &state); err == nil && state == "complete" {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("the page did not load")
}

func (p *page) picture(file string, w, h float64) error {
	var shot struct{ Data string }
	if err := p.call("Page.captureScreenshot", map[string]any{"format": "png", "clip": map[string]any{"x": 0, "y": 0, "width": w, "height": h, "scale": 1}}, &shot); err != nil {
		return err
	}
	b, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o644)
}
