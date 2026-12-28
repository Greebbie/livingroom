package executor

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/Greebbie/livingroom/internal/lang"
)

// What a resident may do without asking is one setting with four values, and it
// means the same whatever runs the resident. The names are Orca's.
//
//	ask          every change of a file and every command waits
//	accept-edits files in its own folder and in the results folder are changed
//	             without asking; commands and everything outside wait
//	auto         files are changed and commands run without asking; an engine
//	             that checks by itself what it does goes on checking
//	full-access  nothing is asked, and there is no sandbox
//
// The table says how an engine is started for each. Allowed is the only place
// that decides about a request; the host calls it for every one that arrives.
const (
	ModeAsk   = "ask"
	ModeEdits = "accept-edits"
	ModeAuto  = "auto"
	ModeFull  = "full-access"

	// ModeDefault is what a resident gets unless its owner chooses another one.
	ModeDefault = ModeEdits
)

// Who sees to it that a mode means what it says.
const (
	byHost   = iota // the engine asks about everything, and Allowed answers
	byReview        // the engine's own safety check runs; what it holds back waits for a person
	byEngine        // the engine asks about nothing
)

type launch struct {
	native string // what the engine itself is told
	by     int
}

// An engine's own mode is only used where it means exactly the same. Claude's
// acceptEdits also lets some commands through, and Antigravity's and opencode's
// know nothing of the results folder, so there the host answers.
var launches = map[string]map[string]launch{
	"claude": {ModeAsk: {"manual", byHost}, ModeEdits: {"manual", byHost}, ModeAuto: {"auto", byReview}, ModeFull: {"bypassPermissions", byEngine}},
	// approvalPolicy, sandbox, approvalsReviewer. Not on-request for the first two:
	// then the sandbox stops a command, and only a model that thinks of it asks.
	"codex": {ModeAsk: {"untrusted, read-only, user", byHost}, ModeEdits: {"untrusted, read-only, user", byHost},
		ModeAuto: {"on-request, workspace-write, auto_review", byReview}, ModeFull: {"never, danger-full-access, user", byEngine}},
	"antigravity": {ModeAsk: {"default", byHost}, ModeEdits: {"default", byHost}, ModeAuto: {"auto", byReview}, ModeFull: {"--dangerously-skip-permissions", byEngine}},
	"grok":        {ModeAsk: {"", byHost}, ModeEdits: {"", byHost}, ModeAuto: {"", byHost}, ModeFull: {"--always-approve", byEngine}},
	"opencode":    {ModeAsk: {"ask", byHost}, ModeEdits: {"ask", byHost}, ModeAuto: {"ask", byHost}, ModeFull: {"allow", byEngine}},
	"gemini":      {ModeAsk: {"default", byHost}, ModeEdits: {"default", byHost}, ModeAuto: {"default", byHost}, ModeFull: {"default", byHost}},
}

func launchOf(engine, mode string) launch { return launches[engine][orDefault(mode)] }

func orDefault(mode string) string {
	if mode == "" {
		return ModeDefault
	}
	return mode
}

// Mode is one value of the setting, in words.
type Mode struct {
	Name   string `json:"name"`
	Title  string `json:"title"`
	Detail string `json:"detail"` // what it means
}

var modeWords = [][3]string{
	{ModeAsk, "每次询问", "每次修改文件或运行命令前，都等待确认"},
	{ModeEdits, "自动改文件", "自动修改居民文件夹和成果位置，其他操作需等待确认"},
	{ModeAuto, "自动运行", "自动修改文件和运行命令，不逐次询问；运行引擎自带的安全检查仍然有效"},
	{ModeFull, "完全授权", "不询问，也没有沙箱限制，可操作整台电脑"},
}

// Modes are the four, in order.
func Modes() (out []Mode) {
	for _, m := range modeWords {
		out = append(out, Mode{m[0], lang.T(m[1]), lang.T(m[2])})
	}
	return out
}

// ModeOf is the one with this name. ok is false if there is none.
func ModeOf(name string) (m Mode, ok bool) {
	all := Modes()
	if i := slices.IndexFunc(all, func(m Mode) bool { return m.Name == name }); i >= 0 {
		return all[i], true
	}
	return Mode{Name: name, Title: name}, false
}

// Looser says whether mode allows more than the default. Only a person may choose
// such a mode.
func Looser(mode string) bool { return mode == ModeAuto || mode == ModeFull }

// Act is the kind of thing a request is about.
type Act string

const (
	Unclear Act = "" // always waits, except under full access
	Edit    Act = "edit"
	Command Act = "command"
	Read    Act = "read"
	Search  Act = "search" // for files or on the web; opens nothing
	Web     Act = "web"    // opens an address
	Use     Act = "tool"   // a tool the owner switched on
)

// Request is something an engine wants to do and has not done yet.
type Request struct {
	Tool   string   // the CLI's name for it
	Title  string   // in words
	Detail string   // exactly what would happen
	Key    string   // identifies the request: same key, same request
	Act    Act      // what kind of thing it is
	Paths  []string // every file it touches, for Edit and Read
	Held   bool     // the engine's own safety check would not let it pass
}

// Answer is what becomes of a request.
type Answer struct {
	Allow bool
	Note  string // told to the agent when not allowed, if it can be told
}

// Allowed decides whether a request goes through without asking. home is the
// resident's folder, results where copies of its work go, "" if nowhere. What is
// not clearly covered by the mode is not allowed.
func Allowed(mode string, q Request, home, results string) bool {
	if q.Act == Edit && inOutbox(home, q.Paths) {
		return true // how a resident speaks, not something to ask about
	}
	if mode == ModeFull {
		return true
	}
	if q.Held {
		return false
	}
	switch q.Act {
	case Edit, Read:
		if len(q.Paths) == 0 || slices.Contains(q.Paths, "") {
			return false
		}
	case Command, Search, Web, Use:
	default:
		return false
	}
	switch {
	case mode == ModeAuto, q.Act == Search:
		return true
	case q.Act == Read:
		return within(q.Paths, home, results)
	}
	return q.Act == Edit && mode == ModeEdits && within(q.Paths, home, results)
}

// Scope is what "for this run" covers when somebody says it about q: all
// commands, all web pages, all edits in its own folders, one tool, or one file
// elsewhere. Of anything else, just this request again.
func Scope(q Request, home, results string) string {
	switch {
	case q.Held:
	case q.Act == Command, q.Act == Web:
		return string(q.Act)
	case q.Act == Use:
		return string(q.Act) + " " + q.Tool
	case q.Act == Edit && within(q.Paths, home, results):
		return string(q.Act)
	case q.Act == Edit, q.Act == Read:
		to := []string{string(q.Act)}
		for _, p := range q.Paths {
			to = append(to, target(home, p))
		}
		if len(to) > 1 && !slices.Contains(to, "") {
			return strings.Join(to, "\n")
		}
	}
	return "= " + q.Tool + "\n" + q.Key
}

// within says whether every path is really inside the home or the results
// folder. The settings an engine reads there are not: writing them would be a way
// to run commands the next time.
func within(paths []string, home, results string) bool {
	for _, p := range paths {
		p = target(home, p)
		if !slices.ContainsFunc([]string{home, results}, func(dir string) bool {
			if dir == "" || p == "" {
				return false
			}
			rel, err := filepath.Rel(real(dir), p)
			return err == nil && rel != "." && filepath.IsLocal(rel) && !slices.ContainsFunc(strings.Split(rel, string(filepath.Separator)), settings)
		}) {
			return false
		}
	}
	return len(paths) > 0
}

func settings(name string) bool {
	name = strings.ToLower(name)
	return strings.HasPrefix(name, ".") || strings.HasPrefix(name, "opencode.json")
}
