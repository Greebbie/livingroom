package executor

import (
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
	"time"

	"github.com/Greebbie/livingroom/internal/quiet"
)

// Finding out what is on this machine. Everything here is asked of the CLI
// itself, with the commands it has for that. Its files are none of our business.

const (
	SignedIn  = "yes"
	SignedOut = "no"
	// "" is: the CLI has no command that tells.
)

// Status is what a CLI says about itself.
type Status struct {
	Found   bool
	Path    string // which file it is
	Version string
	Private bool   // it is the copy in LivingRoom's own folder
	Problem string // why it cannot be used although it is there
	Login   string
	Models  []string // what it offers right now, nil if it does not say
	Free    string   // a model that works without a login
}

// Checker is an executor that can say more about itself than whether it is there.
type Checker interface {
	Check(context.Context) Status
}

// Check asks e, whatever it is.
func Check(ctx context.Context, e Executor) Status {
	if c, ok := e.(Checker); ok {
		return c.Check(ctx)
	}
	return Status{Found: e.Available(), Login: SignedIn}
}

const askTime = 8 * time.Second

func (c *cli) Check(ctx context.Context) Status {
	ctx, cancel := context.WithTimeout(ctx, askTime)
	defer cancel()
	bin, err := c.find(ctx)
	if bin == "" {
		return Status{}
	}
	s := Status{Found: true, Path: bin, Private: bin == c.private}
	if err != nil {
		s.Problem = err.Error()
	}
	v, verr := c.version(ctx, bin)
	if verr != nil {
		s.Problem = verr.Error()
		return s
	}
	for i, n := range version(v) {
		if i > 0 {
			s.Version += "."
		}
		s.Version += fmt.Sprint(n)
	}
	if c.about != nil && s.Problem == "" {
		c.about(ctx, func(stdin string, args ...string) (string, error) { return c.ask(ctx, bin, stdin, args...) }, &s)
	}
	return s
}

// ask runs one of the CLI's own commands that need nobody and returns what it
// prints on standard output. With stdin it is kept open until every request in it
// has its answer, whatever the order. The first is only a greeting.
func (c *cli) ask(ctx context.Context, bin, stdin string, args ...string) (string, error) {
	cmd, err := quiet.Command(ctx, bin, args...)
	if err != nil {
		return "", err
	}
	quiet.Group(cmd)
	cmd.Cancel = func() error { return quiet.KillTree(cmd) }
	cmd.Dir = os.TempDir() // a project's settings are not wanted here
	cmd.Env = environ(os.Environ(), nil, nil)
	cmd.WaitDelay = time.Second
	if stdin == "" {
		b, err := cmd.Output()
		return string(b), err
	}
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	out := &until{done: func() { in.Close() }}
	for id := 2; strings.Contains(stdin, fmt.Sprintf(`"id":%d,`, id)); id++ {
		out.marks = append(out.marks, fmt.Appendf(nil, `"id":%d,`, id))
	}
	cmd.Stdout = out
	if err := cmd.Start(); err != nil {
		return "", err
	}
	io.WriteString(in, stdin)
	err = cmd.Wait()
	if out.done == nil { // it answered; how it left does not matter
		err = nil
	}
	return out.got.String(), err
}

// until collects output and says when there is a whole line with each mark. Buffer is
// not embedded: io.Copy would go straight to its ReadFrom.
type until struct {
	got   bytes.Buffer
	marks [][]byte
	done  func()
}

func (u *until) Write(b []byte) (int, error) {
	n, err := u.got.Write(b)
	if u.done != nil {
		u.marks = slices.DeleteFunc(u.marks, func(mark []byte) bool {
			at := bytes.Index(u.got.Bytes(), mark)
			return at >= 0 && bytes.IndexByte(u.got.Bytes()[at:], '\n') >= 0
		})
		if len(u.marks) == 0 {
			u.done()
			u.done = nil
		}
	}
	return n, err
}

type asker func(stdin string, args ...string) (string, error)

// refused says whether the command ran and answered no, rather than not running.
func refused(err error) bool {
	var e *exec.ExitError
	return errors.As(err, &e) && e.ExitCode() == 1
}

func aboutClaude(_ context.Context, ask asker, s *Status) {
	out, err := ask("", "auth", "status")
	var v struct {
		In *bool `json:"loggedIn"`
	}
	if json.Unmarshal([]byte(out), &v) != nil || v.In == nil {
		if refused(err) {
			s.Login = SignedOut
		}
		return
	}
	s.Login = map[bool]string{true: SignedIn, false: SignedOut}[*v.In]
}

func aboutCodex(_ context.Context, ask asker, s *Status) {
	if _, err := ask("", "login", "status"); err == nil {
		s.Login = SignedIn
	} else if refused(err) {
		s.Login = SignedOut
	}
	if s.Login != SignedIn {
		return
	}
	out, err := ask(`{"id":1,"method":"initialize","params":{"clientInfo":{"name":"livingroom","version":"1"}}}
{"method":"initialized"}
{"id":2,"method":"model/list","params":{}}
`, "app-server")
	if err != nil {
		return
	}
	for l := range strings.Lines(out) {
		var v struct {
			ID     int `json:"id"`
			Result struct {
				Data []struct {
					ID     string `json:"id"`
					Hidden bool   `json:"hidden"`
				} `json:"data"`
			} `json:"result"`
		}
		if json.Unmarshal([]byte(l), &v) != nil || v.ID != 2 {
			continue
		}
		for _, m := range v.Result.Data {
			if m.ID != "" && !m.Hidden {
				s.Models = append(s.Models, m.ID)
			}
		}
	}
}

// aboutAntigravity: the list of models comes from the account, so having one
// means being signed in. Every model is listed once per level of effort.
func aboutAntigravity(_ context.Context, ask asker, s *Status) {
	out, err := ask("", "models")
	if err != nil {
		if refused(err) {
			s.Login = SignedOut
		}
		return
	}
	for l := range strings.Lines(out) {
		id, _, ok := strings.Cut(l, "\t")
		if !ok {
			continue
		}
		for _, level := range []string{"-low", "-medium", "-high", "-xhigh"} {
			id = strings.TrimSuffix(id, level)
		}
		if id != "" && !slices.Contains(s.Models, id) {
			s.Models = append(s.Models, id)
		}
	}
	if s.Models != nil {
		s.Login = SignedIn
	}
}

func aboutGrok(_ context.Context, ask asker, s *Status) {
	out, err := ask("", "models")
	switch low := strings.ToLower(out); {
	case strings.Contains(low, "not logged in"), refused(err):
		s.Login = SignedOut
	case strings.Contains(low, "logged in"):
		s.Login = SignedIn
	}
	for l := range strings.Lines(out) {
		if f := strings.Fields(l); len(f) > 1 && (f[0] == "*" || f[0] == "-") {
			s.Models = append(s.Models, f[1])
		}
	}
}

// aboutOpenCode never uses the background service: asking would start one, and
// it would stay.
func aboutOpenCode(_ context.Context, ask asker, s *Status) {
	out, err := ask("", "auth", "list", "--standalone")
	if err != nil {
		return
	}
	s.Login = SignedIn
	if strings.TrimSpace(out) == "" || strings.Contains(out, "No authenticated") {
		s.Login = SignedOut
	}
	if out, err = ask("", "models", "--standalone"); err != nil {
		return
	}
	for l := range strings.Lines(out) {
		if l = strings.TrimSpace(l); strings.Contains(l, "/") && !strings.ContainsAny(l, " \t") {
			s.Models = append(s.Models, l)
		}
	}
	if s.Login == SignedOut {
		// Without a login it lists what is free. The makers of most of those keep
		// what they are sent; DeepSeek's is documented not to be.
		if i := slices.IndexFunc(s.Models, func(m string) bool { return strings.Contains(m, "deepseek") }); i >= 0 {
			s.Free = s.Models[i]
		} else if len(s.Models) > 0 {
			s.Free = s.Models[0]
		}
	}
	if len(s.Models) > 60 {
		s.Models = s.Models[:60]
	}
}
