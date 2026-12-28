// Package host ties the pieces together: residents, runs, the mailbox and the
// scheduler. The HTTP layer only translates to and from it.
package host

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/getcli"
	"github.com/Greebbie/livingroom/internal/importer"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/operation"
	"github.com/Greebbie/livingroom/internal/store"
)

const (
	Version      = "0.2.0"
	MaxResidents = 24
	maxRuns      = 2 // agent CLIs at the same time; each can take hundreds of MB
)

// Error is a refusal with a sentence for the user.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Message }

func bad(format string, a ...any) error { return &Error{"bad_request", lang.Sprintf(format, a...)} }
func conflict(format string, a ...any) error {
	return &Error{"conflict", lang.Sprintf(format, a...)}
}
func notFound(what string) error {
	return &Error{"not_found", lang.Sprintf("未找到%s。", lang.T(what))}
}

type Config struct {
	Home       string
	Clock      clock.Clock
	Executors  []executor.Executor
	Operations operation.Config
	RunTimeout time.Duration
	PollOutbox time.Duration
	Orca       func() importer.Orca // finds the Orca on this machine
	CopySkills bool                 // tests: behave as if links cannot be made
	Detect     func(context.Context, executor.Executor) executor.Status
	Metered    func(executor.Executor) bool // these two are the executor package's, except in tests
	Meter      func(context.Context, executor.Executor) (executor.Allowance, error)
	System     string         // the language of the computer, see lang.System
	Release    getcli.Release // the opencode to fetch when asked to
}

type Host struct {
	cfg     Config
	home    string
	clk     clock.Clock
	st      *store.Store
	secrets *store.Secrets
	ops     *operation.Engine
	hub     *hub

	detector detector
	getter   *getcli.Getter
	meter    struct {
		sync.Mutex
		at map[string]time.Time // when each was asked last
	}

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu       sync.Mutex
	running  map[string]*active // by resident id
	asks     map[string]*asking // permission requests somebody waits for, by message id
	leaving  map[string]bool
	previews map[string]*preview
	tickMu   sync.Mutex
	homeMu   sync.Mutex // see home.go
	dirs     sync.Map   // resident id -> folder name
	problems map[string]problems
	stamps   map[string]string               // see reread
	seen     map[string]map[string]*sighting // see watch.go; guarded by tickMu
	lost     sync.Map                        // automations whose folder is not there
}

type active struct {
	runID, step string
	asking      int // requests waiting for the owner
	limit       limit
	cancel      context.CancelFunc
	done        chan struct{}

	grants  sync.Mutex // not Host.mu: it is taken inside transactions
	granted []string   // what the owner allowed for this run, see executor.Scope
	refused []string   // requests the owner said no to; asking again changes nothing
}

func (a *active) allow(scope string) {
	a.grants.Lock()
	defer a.grants.Unlock()
	a.granted = append(a.granted, scope)
}

func (a *active) refuse(key string) {
	a.grants.Lock()
	defer a.grants.Unlock()
	a.refused = append(a.refused, key)
}

func (a *active) refuses(key string) bool {
	a.grants.Lock()
	defer a.grants.Unlock()
	return slices.Contains(a.refused, key)
}

func (a *active) allows(scope string) bool {
	a.grants.Lock()
	defer a.grants.Unlock()
	return slices.Contains(a.granted, scope)
}

// DefaultHome is the data directory, LIVINGROOM_HOME first.
func DefaultHome() (string, error) {
	if h := os.Getenv("LIVINGROOM_HOME"); h != "" {
		return filepath.Abs(h)
	}
	d, err := os.UserConfigDir() // %AppData%, ~/Library/Application Support, ~/.config
	return filepath.Join(d, "LivingRoom"), err
}

// Open opens the data directory. Nothing runs until Start.
func Open(cfg Config) (*Host, error) {
	cfg.System = cmp.Or(cfg.System, lang.Chinese)
	lang.Use(cfg.Home, cfg.System)
	if cfg.Clock == nil {
		cfg.Clock = clock.Real{}
	}
	if cfg.Executors == nil {
		cfg.Executors = executor.All(getcli.Path(cfg.Home))
	}
	if cfg.Detect == nil {
		cfg.Detect = executor.Check
	}
	if cfg.Meter == nil {
		cfg.Metered, cfg.Meter = executor.Metered, executor.ReadAllowance
	}
	if cfg.Release.Version == "" {
		cfg.Release = getcli.Here()
	}
	if cfg.Operations.RequestTimeout == 0 {
		cfg.Operations = operation.DefaultConfig()
	}
	if cfg.RunTimeout == 0 {
		cfg.RunTimeout = 45 * time.Minute
	}
	if cfg.PollOutbox == 0 {
		cfg.PollOutbox = 700 * time.Millisecond
	}
	if cfg.Orca == nil {
		cfg.Orca = importer.FindOrca
	}
	if err := os.MkdirAll(cfg.Home, 0o700); err != nil {
		return nil, err
	}
	st, err := store.Open(cfg.Home)
	if err != nil {
		return nil, err
	}
	var rs []*store.Resident
	sec, err := store.OpenSecrets(cfg.Home)
	if err == nil {
		err = os.MkdirAll(filepath.Join(cfg.Home, "residents"), 0o700)
	}
	if err == nil {
		err = st.Do(func(tx *store.Tx) (err error) { rs, err = tx.Residents(); return })
	}
	if err != nil {
		st.Close()
		return nil, err
	}
	h := &Host{cfg: cfg, home: cfg.Home, clk: cfg.Clock, st: st, secrets: sec, hub: newHub(),
		running: map[string]*active{}, asks: map[string]*asking{}, leaving: map[string]bool{}, previews: map[string]*preview{}, problems: map[string]problems{}, stamps: map[string]string{}, seen: map[string]map[string]*sighting{}}
	for _, r := range rs {
		h.dirs.Store(r.ID, r.Dir)
	}
	h.ctx, h.cancel = context.WithCancel(context.Background())
	h.getter = h.newGetter()
	h.meter.at = map[string]time.Time{}
	h.ops = operation.New(h.ctx, cfg.Operations, st, sec, cfg.Clock, func(op, res, msg string) {
		h.hub.publish(Change{"operation", op, res})
		h.hub.publish(Change{"message", msg, res})
	}, h.maybeContinue)
	return h, nil
}

// Start deals with whatever the last process left behind, then keeps time.
func (h *Host) Start() error {
	h.reread("")
	if err := h.recoverRuns(); err != nil {
		return err
	}
	if err := h.ops.Recover(); err != nil {
		return err
	}
	if err := h.recoverContinuations(); err != nil {
		return err
	}
	if err := h.Tick(); err != nil {
		return err
	}
	h.dispatch()
	h.wg.Add(1)
	go func() {
		defer h.wg.Done()
		t := time.NewTicker(15 * time.Second)
		defer t.Stop()
		w := time.NewTicker(watchEvery)
		defer w.Stop()
		for {
			select {
			case <-w.C:
				if err := h.watch(); err != nil && h.ctx.Err() == nil {
					logf("watch: %v", err)
				}
			case <-t.C:
				if err := h.Tick(); err != nil && h.ctx.Err() == nil {
					logf("tick: %v", err)
				}
			case <-h.ctx.Done():
				return
			}
		}
	}()
	return nil
}

// Close stops at once and writes nothing on the way out, exactly as if the
// process had been killed. There is only one recovery path, and it is Start.
func (h *Host) Close() error {
	h.mu.Lock() // no goroutine may be added after this
	h.cancel()
	h.mu.Unlock()
	h.getter.Stop()
	h.wg.Wait()
	h.ops.Wait()
	h.hub.close()
	return h.st.Close()
}

func (h *Host) executor(name string) executor.Executor {
	for _, e := range h.cfg.Executors {
		if e.Name() == name {
			return e
		}
	}
	return nil
}

func (h *Host) changed(kind, id, residentID string) { h.hub.publish(Change{kind, id, residentID}) }

func or404(err error, what string) error {
	if errors.Is(err, store.ErrNotFound) {
		return notFound(what)
	}
	return err
}

func documents() string {
	d, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if p := filepath.Join(d, "Documents"); runtime.GOOS != "linux" || isDir(p) {
		return p
	}
	return d
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}
