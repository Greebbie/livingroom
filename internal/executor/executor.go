// Package executor hands a piece of work to an agent CLI on this machine.
//
// The host never touches any login state. It starts the official CLI inside the
// resident's home, where the CLI loads the instructions, the skills and the
// tools natively, next to whatever the owner has set up for that CLI. What the
// resident may do is one setting for all of them, see policy.go. The
// prompt is only the job at hand; it goes in on stdin (or in a file), and the
// CLI's event stream says which tool is in use and what a person must approve.
package executor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/pack"
	"github.com/Greebbie/livingroom/internal/quiet"
)

// Working is the only step text allowed when the real step is unknown.
const Working = "工作中"

// Conn is an optional model connection. Everything empty means: use whatever
// the CLI is already logged in to.
type Conn struct{ Model, Effort, BaseURL, Key string }

// Tool is an MCP server that is switched on, with the values of its keys.
type Tool struct {
	pack.Tool
	Values []string // by index of Keys
}

// Files the host puts into a home for the CLIs to find.
const (
	Instructions = "AGENTS.md"
	ToolsFile    = "tools.json"
)

// Usage is what a run consumed, as far as the CLI says.
type Usage struct {
	Cost    float64 // US dollars, the CLI's own figure; 0 if it gave none
	Priced  bool    // Cost is really charged, not just worked out by the CLI
	In, Out int64   // tokens; In includes cached ones
	Cached  int64   // the part of In that was read from a cache
	Model   string  // which model it was, if the CLI said
}

type Result struct {
	Text    string // closing words
	Trouble string // why the last command could not even be started, if so
	Usage   Usage
}

// ErrNoSession means the conversation to go on with is not there any more.
var ErrNoSession error = lang.Error("找不到上一次的会话")

// KeyVar is the environment variable that carries a tool's key to the CLI.
// tools.json refers to it by this name.
func KeyVar(tool, key int) string { return fmt.Sprintf("LIVINGROOM_TOOL_%d_%d", tool, key) }

type Job struct {
	Dir      string // the resident's home, also the CLI's working directory
	Prompt   string
	Conn     Conn
	Tools    []Tool
	Mode     string // permission mode, "" is ModeDefault
	Session  string // go on with this conversation of the CLI, "" for a new one
	Scenario string // Mock only: scenario file

	Step func(string)
	// Ask is told of every request and says what becomes of it. That can take as
	// long as a person takes. An error means there will be no answer: the run is being stopped, and nothing was decided.
	Ask func(context.Context, Request) (Answer, error)
	// Started is told the id of the conversation as soon as it is known.
	Started func(session string)
	// Allowance is told what the CLI says about its subscription. It may be nil.
	Allowance func(Allowance)
}

type Executor interface {
	Name() string
	Title() string
	Available() bool
	Models() []string  // suggestions, any name can be typed
	Efforts() []string // empty when there is no such setting
	// Run blocks until the work ends. Usage is set even when it fails, if known.
	Run(ctx context.Context, job Job) (Result, error)
}

// ForTests is where a test puts a Mock. Nothing else writes to it.
var ForTests []Executor

// All returns the executors in the order they are offered. private is where our
// own copy of opencode is, if there is one.
func All(private string) []Executor {
	oc := OpenCode().(*cli)
	oc.private = private
	return append([]Executor{Claude(), Codex(), Antigravity(), Grok(), oc, Gemini()}, ForTests...)
}

// command is what an adapter wants started.
type command struct {
	args    []string
	stdin   string
	talk    bool // stdin stays open for answers until the adapter hangs up
	set     map[string]string
	drop    []string              // environment prefixes that must not be inherited
	line    func([]byte, *stream) // overrides cli.line
	stop    func(*stream)         // asks the CLI to stop before it is killed
	cleanup func()
}

// stream collects what an adapter learns from the CLI's output.
type stream struct {
	step    func(string)
	started func(string)
	allow   func(Allowance)
	text    string // closing words
	trouble string // see Result
	err     string // error reported inside the stream
	limited bool   // the subscription is used up, and that is what err is about
	lost    bool   // the session to resume is gone
	done    bool   // the CLI said it finished its turn
	usage   Usage
	kill    func() // ends a CLI that does not leave after its turn
	forced  atomic.Bool

	// Only with command.talk.
	ctx     context.Context // ends when the CLI does
	ask     func(context.Context, Request) (Answer, error)
	mu      sync.Mutex
	session string // ACP: what to cancel
	in      io.WriteCloser
	asking  sync.WaitGroup
	open    map[string]context.CancelFunc // by request id
}

func (s *stream) allowance(a Allowance) {
	if s.allow != nil && len(a.Windows) > 0 {
		s.allow(a)
	}
}

// send writes one JSON line to the CLI.
func (s *stream) send(v any) {
	b, _ := json.Marshal(v)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.in != nil {
		s.in.Write(append(b, '\n')) // a CLI that is gone is noticed elsewhere
	}
}

func (s *stream) hangUp() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.in == nil {
		return
	}
	s.in.Close()
	s.in = nil
	if s.kill != nil {
		time.AfterFunc(leaveTime, s.kill)
	}
}

// How long a CLI may take to leave by itself: after its turn, and when told to stop.
var leaveTime, stopTime = 10 * time.Second, 3 * time.Second

// request puts q to a person without holding up the stream. reply gets an error
// if there will be no answer: nobody decided anything then.
func (s *stream) request(id string, q Request, reply func(Answer, error)) {
	ctx, cancel := context.WithCancel(s.ctx)
	s.mu.Lock()
	s.open[id] = cancel
	s.mu.Unlock()
	s.asking.Add(1)
	go func() {
		defer s.asking.Done()
		defer s.withdraw(id)
		reply(s.ask(ctx, q))
	}()
}

// withdraw ends a request the CLI no longer waits for.
func (s *stream) withdraw(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel := s.open[id]; cancel != nil {
		cancel()
		delete(s.open, id)
	}
}

type cli struct {
	name, title string
	bin         string // if it is not called name
	min         string // oldest version that will do, "" for any
	build       func(Job) (command, error)
	line        func([]byte, *stream)
	needsDone   bool // a clean exit without a final event is a failure
	models      []string
	efforts     []string
	private     string // a copy of our own, used when the machine has none that will do
	about       func(context.Context, asker, *Status)
	meter       func(asker) (Allowance, error) // nil if it cannot be asked
}

func (c *cli) Name() string      { return c.name }
func (c *cli) Title() string     { return lang.T(c.title) }
func (c *cli) Models() []string  { return c.models }
func (c *cli) Efforts() []string { return c.efforts }
func (c *cli) Available() bool   { return len(c.paths()) > 0 }

// Program is what is looked for on PATH.
func (c *cli) Program() string {
	if c.bin != "" {
		return c.bin
	}
	return c.name
}

// paths are where the CLI is, best first: the machine's own, then our copy.
func (c *cli) paths() (out []string) {
	if p, err := exec.LookPath(c.Program()); err == nil {
		out = append(out, p)
	}
	if c.private != "" {
		if st, err := os.Stat(c.private); err == nil && st.Mode().IsRegular() {
			out = append(out, c.private)
		}
	}
	return
}

// find is the first that is recent enough. If none is, the error says why and
// the path is that of the first.
func (c *cli) find(ctx context.Context) (string, error) {
	all := c.paths()
	if len(all) == 0 {
		return "", lang.Errorf("本机未找到 %s", c.Title())
	}
	var first error
	for _, p := range all {
		err := c.recent(ctx, p)
		if err == nil {
			return p, nil
		}
		if first == nil {
			first = err
		}
	}
	return all[0], first
}

// enclosing are the variables with which an agent marks what it starts. If one of
// them started LivingRoom, they must not reach a resident's CLI: with the last two,
// Codex on Windows believes it runs inside its desktop app and starts no command.
var enclosing = []string{"CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT=", "CODEX_WINDOWS_REGISTERED_CORE=", "CODEX_WINDOWS_SANDBOX_PACKAGE_FAMILY="}

// environ is the inherited environment minus our own variables, minus markers
// of an enclosing agent session, minus what the adapter drops, plus its own.
func environ(base []string, set map[string]string, drop []string) []string {
	drop = slices.Concat([]string{"LIVINGROOM_"}, enclosing, drop)
	var out []string
next:
	for _, kv := range base {
		up := strings.ToUpper(kv) // Windows names are case-insensitive
		for _, d := range drop {
			if strings.HasPrefix(up, d) {
				continue next
			}
		}
		for k := range set {
			if strings.HasPrefix(up, strings.ToUpper(k)+"=") {
				continue next
			}
		}
		out = append(out, kv)
	}
	for k, v := range set {
		out = append(out, k+"="+v)
	}
	return out
}

func (c *cli) Run(ctx context.Context, job Job) (Result, error) {
	bin, err := c.find(ctx)
	if err != nil {
		return Result{}, err
	}
	job.Mode = orDefault(job.Mode)
	spec, err := c.build(job)
	if err != nil {
		return Result{}, err
	}
	if spec.cleanup != nil {
		defer spec.cleanup()
	}
	if spec.line == nil {
		spec.line = c.line
	}
	cmd, err := quiet.Command(ctx, bin, spec.args...)
	if err != nil {
		return Result{}, lang.Errorf("%s 无法启动：%w", c.Title(), err)
	}
	cmd.Dir = job.Dir
	cmd.Env = environ(os.Environ(), spec.set, spec.drop)
	cmd.WaitDelay = 5 * time.Second
	quiet.Group(cmd)
	life, end := context.WithCancel(ctx)
	defer end()
	st := &stream{step: job.Step, started: job.Started, allow: job.Allowance, ctx: life, ask: job.Ask, open: map[string]context.CancelFunc{}}
	drained := make(chan struct{})
	cmd.Cancel = func() error {
		if spec.stop != nil {
			spec.stop(st)
			select {
			case <-drained:
			case <-time.After(stopTime):
			}
		}
		return quiet.KillTree(cmd) // it may have a shell running
	}
	if spec.talk {
		st.kill = func() {
			select {
			case <-drained:
			default:
				st.forced.Store(true)
				quiet.KillTree(cmd)
			}
		}
	}
	if spec.talk {
		if st.in, err = cmd.StdinPipe(); err != nil {
			return Result{}, err
		}
	} else {
		cmd.Stdin = strings.NewReader(spec.stdin)
	}
	var tail tailWriter
	cmd.Stderr = &tail
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, err
	}
	if err := cmd.Start(); err != nil {
		return Result{}, lang.Errorf("%s 无法启动：%w", c.Title(), err)
	}
	if spec.talk {
		go func() { // a long prompt can fill the pipe before the CLI reads it
			st.mu.Lock()
			defer st.mu.Unlock()
			if st.in != nil {
				io.WriteString(st.in, spec.stdin)
			}
		}()
	}
	readErr := readLines(out, func(b []byte) { spec.line(b, st) })
	if readErr != nil {
		io.Copy(io.Discard, out)
	}
	close(drained)
	end() // whoever still asks for something asks in vain
	st.hangUp()
	st.asking.Wait()
	err = cmd.Wait()
	res := Result{Text: strings.TrimSpace(st.text), Trouble: st.trouble, Usage: st.usage}
	switch {
	case ctx.Err() != nil:
		return res, ctx.Err()
	case st.lost:
		return res, ErrNoSession
	case st.err != "" && st.limited:
		return res, &Limited{st.err}
	case st.err != "":
		return res, errors.New(st.err)
	case err != nil && !(st.done && st.forced.Load()):
		return res, lang.Errorf("%s 意外退出（%v）%s", c.Title(), err, tail.String())
	case c.needsDone && !st.done:
		return res, lang.Errorf("%s 在完成前停止%s", c.Title(), tail.String())
	}
	return res, nil
}

// toolEnv sets the variables tools.json refers to.
func toolEnv(j Job, set map[string]string) {
	for i, t := range j.Tools {
		for k := range t.Keys {
			set[KeyVar(i, k)] = t.value(k)
		}
	}
}

// value is what is sent. A bare key typed for an Authorization header becomes
// a bearer token, which is what every server means by it.
func (t Tool) value(key int) string {
	v := t.Values[key]
	if t.URL != "" && strings.EqualFold(t.Keys[key], "Authorization") && v != "" && !strings.Contains(v, " ") {
		return "Bearer " + v
	}
	return v
}

// readLines calls fn per line and skips lines beyond 8 MB instead of failing.
func readLines(r io.Reader, fn func([]byte)) error {
	br := bufio.NewReaderSize(r, 32<<10)
	var buf []byte
	skip := false
	for {
		part, err := br.ReadSlice('\n')
		if !skip {
			buf = append(buf, part...)
			skip = len(buf) > 8<<20
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if line := bytes.TrimSpace(buf); len(line) > 0 && !skip {
			fn(line)
		}
		if buf = buf[:0]; cap(buf) > 1<<20 {
			buf = nil
		}
		skip = false
		if err == io.EOF || errors.Is(err, os.ErrClosed) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// tailWriter keeps the last bit of stderr for the error message.
type tailWriter struct{ b []byte }

func (t *tailWriter) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 2000 {
		t.b = append([]byte(nil), t.b[len(t.b)-1000:]...)
	}
	return len(p), nil
}

func (t *tailWriter) String() string {
	s := strings.TrimSpace(strings.ToValidUTF8(string(t.b), ""))
	if s == "" {
		return ""
	}
	if r := []rune(s); len(r) > 400 {
		s = string(r[len(r)-400:])
	}
	return lang.T("：") + s
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

// excerpt keeps line breaks, unlike clip.
func excerpt(s string, n int) string {
	s = strings.TrimSpace(strings.ToValidUTF8(s, "\uFFFD"))
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + lang.T("\n…（内容未完整显示）")
	}
	return s
}
