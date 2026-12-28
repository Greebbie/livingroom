package host

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/getcli"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/userpath"
)

// What there is on this machine to work with, and how to get something if there
// is nothing.

// ExecutorView is an executor with what its CLI says about itself.
type ExecutorView struct {
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Program   string   `json:"program"`   // what was looked for
	Path      string   `json:"path"`      // the file that was found, "" if none
	Available bool     `json:"available"` // found, and recent enough
	Version   string   `json:"version"`
	SignedIn  string   `json:"signed_in"` // yes, no, or "" if the CLI does not tell
	Private   bool     `json:"private"`
	Note      string   `json:"note"` // one sentence on where things stand
	SignIn    string   `json:"sign_in"`
	Free      string   `json:"free"`
	Models    []string `json:"models"`
	Efforts   []string `json:"efforts"`
}

// InstallView is the copy of opencode LivingRoom can fetch for itself.
type InstallView struct {
	Offered bool   `json:"offered"` // there is one for this kind of machine
	Title   string `json:"title"`
	Version string `json:"version"`
	Size    int64  `json:"size"`
	Page    string `json:"page"`
	Folder  string `json:"folder"`
	State   string `json:"state"`  // "", downloading, checking, ready, failed, stopped
	Source  string `json:"source"` // the site it comes from, "" before there is one
	Done    int64  `json:"done"`
	Message string `json:"message"`
}

type detector struct {
	mu    sync.Mutex
	at    time.Time
	found map[string]executor.Status
}

const detectedFor = time.Minute

// status asks all CLIs, all at once. The answers are good for a minute.
func (h *Host) status(fresh bool) map[string]executor.Status {
	d := &h.detector
	d.mu.Lock()
	defer d.mu.Unlock()
	if !fresh && d.found != nil && time.Since(d.at) < detectedFor {
		return d.found
	}
	if fresh {
		userpath.Refresh()
	}
	found := map[string]executor.Status{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, e := range h.cfg.Executors {
		wg.Go(func() {
			s := h.cfg.Detect(h.ctx, e)
			mu.Lock()
			found[e.Name()] = s
			mu.Unlock()
		})
	}
	wg.Wait()
	d.found, d.at = found, time.Now()
	return found
}

// The command each CLI has for signing in.
var signIn = map[string]string{"claude": "claude auth login", "codex": "codex login", "opencode": "opencode auth login", "gemini": "gemini", "antigravity": "agy login", "grok": "grok login"}

// SignIn is the program and the arguments with which an executor asks its owner
// to sign in, empty if there is no such executor.
func SignIn(executor string) []string { return strings.Fields(signIn[executor]) }

func (h *Host) showExecutor(e executor.Executor, s executor.Status) ExecutorView {
	program := e.Name()
	if p, ok := e.(interface{ Program() string }); ok {
		program = p.Program()
	}
	v := ExecutorView{Program: program, Path: s.Path, Name: e.Name(), Title: e.Title(), Available: s.Found && s.Problem == "", Version: s.Version, SignedIn: s.Login, Private: s.Private,
		Free: s.Free, Models: e.Models(), Efforts: e.Efforts()}
	if len(s.Models) > 0 {
		v.Models = s.Models
	}
	switch {
	case !s.Found:
		v.Note = lang.Sprintf("未找到 %s", program)
	case s.Problem != "":
		v.Note = s.Problem
	case s.Login == executor.SignedIn:
		v.Note = lang.T("已登录")
	case s.Login == executor.SignedOut && s.Free != "":
		v.Note = lang.T("未登录，可使用其免费模型，或填写自己的密钥")
	case s.Login == executor.SignedOut:
		v.Note = lang.T("尚未登录")
	default:
		v.Note = lang.T("登录状态未知")
	}
	if v.Name == "antigravity" { // in a list, where people look for the old name
		v.Title = lang.T("Antigravity（原 Gemini CLI）")
	}
	if v.Available && s.Login != executor.SignedIn && !s.Private {
		v.SignIn = signIn[v.Name]
	}
	return v
}

func (h *Host) executors(fresh bool) (out []ExecutorView) {
	found := h.status(fresh)
	for _, e := range h.cfg.Executors {
		if e.Name() == executor.Legacy && !found[e.Name()].Found {
			continue // nobody should go and look for it
		}
		out = append(out, h.showExecutor(e, found[e.Name()]))
	}
	return
}

// readiness orders executors by how likely they work without any more ado.
func readiness(v ExecutorView) int {
	switch {
	case !v.Available:
		return 4
	case v.SignedIn == executor.SignedIn:
		return 0
	case v.Free != "":
		return 1
	case v.SignedIn == "":
		return 2
	}
	return 3
}

// modelFor is what the source asks for if this machine has it, and otherwise
// the executor that is ready to work.
func (h *Host) modelFor(m pack.Manifest) ModelBrief {
	all := h.executors(false)
	if i := slices.IndexFunc(all, func(v ExecutorView) bool { return v.Name == m.Agent }); i >= 0 && all[i].Available {
		b := ModelBrief{m.Agent, m.Model, m.Effort}
		if !slices.Contains(all[i].Efforts, b.Effort) {
			b.Effort = ""
		}
		return b
	}
	best := slices.MinFunc(all, func(a, b ExecutorView) int { return readiness(a) - readiness(b) })
	b := ModelBrief{Executor: best.Name}
	if best.Available && best.SignedIn != executor.SignedIn {
		b.Model = best.Free
	}
	return b
}

// Install is where the download stands.
func (h *Host) Install() InstallView {
	r, p := h.getter.Release, h.getter.Progress()
	if p.Size == 0 && len(r.Sources) > 0 {
		p.Size = r.Sources[0].Size
	}
	return InstallView{Offered: r.Version != "", Title: "opencode", Version: r.Version, Size: p.Size, Page: getcli.Page,
		Folder: filepath.Dir(getcli.Path(h.home)), State: p.State, Source: p.Source, Done: p.Done, Message: lang.Bare(p.Message)}
}

func (h *Host) StartInstall() (InstallView, error) {
	if h.getter.Release.Version == "" {
		return h.Install(), bad("没有适用于本机的 opencode 版本，请自行安装一款列出的运行引擎。")
	}
	h.getter.Start(h.ctx)
	return h.Install(), nil
}

// InstallFrom installs from an archive the owner already has.
func (h *Host) InstallFrom(r io.Reader) (InstallView, error) {
	if err := h.getter.Take(r); errors.Is(err, getcli.ErrBusy) {
		return h.Install(), conflict("%s。", err)
	} else if err != nil {
		return h.Install(), bad("%s。", err)
	}
	return h.Install(), nil
}

// InstallFile is InstallFrom for a file on this computer.
func (h *Host) InstallFile(path string) (InstallView, error) {
	if !filepath.IsAbs(path) {
		return h.Install(), bad("请填写完整的文件路径。")
	}
	if st, err := os.Stat(path); err != nil || !st.Mode().IsRegular() {
		return h.Install(), bad("无法读取 %s。", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return h.Install(), bad("无法读取 %s。", filepath.Base(path))
	}
	defer f.Close()
	return h.InstallFrom(f)
}

func (h *Host) StopInstall() InstallView {
	h.getter.Stop()
	return h.Install()
}

func (h *Host) newGetter() *getcli.Getter {
	g := &getcli.Getter{Dir: h.home, Release: h.cfg.Release}
	g.Changed = func() {
		if g.Progress().State == getcli.Ready {
			h.detector.mu.Lock()
			h.detector.found = nil
			h.detector.mu.Unlock()
		}
		h.changed("install", "opencode", "")
	}
	return g
}
