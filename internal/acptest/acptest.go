// Package acptest is an agent that speaks the Agent Client Protocol and does
// what the prompt says, for tests. A test binary becomes one: call Main first
// thing in TestMain, and Install to put it on PATH under the name of a real CLI.
package acptest

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	envDir     = "ACPTEST_DIR"     // where it keeps its sessions and its log
	envVersion = "ACPTEST_VERSION" // what --version says
	envCaps    = "ACPTEST_CAPS"    // JSON of agentCapabilities
)

// Install makes name a command that runs this agent, until the test ends. dir
// holds what the agent writes down.
func Install(t *testing.T, name string) (dir string) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	at := filepath.Join(bin, name)
	if runtime.GOOS == "windows" {
		at += ".exe"
	}
	if os.Symlink(self, at) != nil {
		b, err := os.ReadFile(self)
		if err == nil {
			err = os.WriteFile(at, b, 0o755)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	dir = t.TempDir()
	t.Setenv(envDir, dir)
	t.Setenv(envVersion, "99.0.0")
	t.Setenv(envCaps, `{"loadSession":true,"mcpCapabilities":{"http":true},"sessionCapabilities":{"resume":{}}}`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

func Version(t *testing.T, v string) { t.Setenv(envVersion, v) }
func Caps(t *testing.T, v string)    { t.Setenv(envCaps, v) }

// Log is every line the agent was sent, and how it was started.
func Log(dir string) string { b, _ := os.ReadFile(filepath.Join(dir, "log")); return string(b) }

type message struct {
	V      string           `json:"jsonrpc"`
	ID     *json.RawMessage `json:"id,omitempty"`
	Method string           `json:"method,omitempty"`
	Params json.RawMessage  `json:"params,omitempty"`
	Result json.RawMessage  `json:"result,omitempty"`
	Error  json.RawMessage  `json:"error,omitempty"`
}

type agent struct {
	dir     string
	in      chan message
	log     *os.File
	session string
	asked   int
}

// Main does not return if this process is meant to be the agent.
func Main() {
	dir := os.Getenv(envDir)
	if name := filepath.Base(os.Args[0]); dir == "" || strings.Contains(name, ".test") {
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		fmt.Println("v" + os.Getenv(envVersion))
		os.Exit(0)
	}
	a := &agent{dir: dir, in: make(chan message)}
	a.log, _ = os.OpenFile(filepath.Join(dir, "log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	fmt.Fprintf(a.log, "start %s\n", strings.Join(os.Args[1:], " "))
	go func() {
		r := bufio.NewReader(os.Stdin)
		for {
			line, err := r.ReadString('\n')
			if line != "" {
				a.log.WriteString(line)
				var m message
				if json.Unmarshal([]byte(line), &m) == nil {
					a.in <- m
				}
			}
			if err != nil {
				if err == io.EOF {
					a.log.WriteString("stdin closed\n")
				}
				close(a.in)
				return
			}
		}
	}()
	for m := range a.in {
		a.handle(m)
	}
	os.Exit(0)
}

func (a *agent) send(v map[string]any) {
	v["jsonrpc"] = "2.0"
	b, _ := json.Marshal(v)
	os.Stdout.Write(append(b, '\n'))
}

func (a *agent) reply(m message, result any) { a.send(map[string]any{"id": m.ID, "result": result}) }
func (a *agent) refuse(m message, code int, text string) {
	a.send(map[string]any{"id": m.ID, "error": map[string]any{"code": code, "message": text}})
}

func (a *agent) update(u map[string]any) {
	a.send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": a.session, "update": u}})
}

func (a *agent) say(id, text string) {
	u := map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]string{"type": "text", "text": text}}
	if id != "" {
		u["messageId"] = id
	}
	a.update(u)
}

func options(model, effort string) any {
	choice := func(vs ...string) (out []map[string]any) {
		for _, v := range vs {
			out = append(out, map[string]any{"value": v, "name": v})
		}
		return
	}
	o := []any{map[string]any{"id": "model", "name": "Model", "category": "model", "type": "select", "currentValue": model,
		"options": []any{map[string]any{"group": "g", "name": "G", "options": choice("maker/plain", "maker/clever")}}}}
	if os.Getenv("ACPTEST_MODES") != "" {
		o = append(o, map[string]any{"id": "mode", "name": "Mode", "category": "mode", "type": "select", "currentValue": "default", "options": choice("default", "accept-edits", "auto")})
	}
	if model == "maker/clever" {
		o = append(o, map[string]any{"id": "effort", "name": "Effort", "category": "thought_level", "type": "select", "currentValue": effort, "options": choice("default", "low", "high")})
	}
	return o
}

func (a *agent) handle(m message) {
	var p struct {
		Session string `json:"sessionId"`
		ID      string `json:"configId"`
		Value   string `json:"value"`
		Prompt  []struct {
			Text string `json:"text"`
		} `json:"prompt"`
	}
	json.Unmarshal(m.Params, &p)
	known := filepath.Join(a.dir, "session-"+p.Session)
	switch m.Method {
	case "initialize":
		v := 1
		if os.Getenv("ACPTEST_PROTOCOL") != "" {
			v = 7
		}
		a.reply(m, map[string]any{"protocolVersion": v, "agentCapabilities": json.RawMessage(os.Getenv(envCaps)), "authMethods": []any{}})
	case "session/new":
		if os.Getenv("ACPTEST_LOGIN") != "" {
			a.refuse(m, -32000, "Authentication required")
			return
		}
		a.session = fmt.Sprintf("ses-%d", time.Now().UnixNano())
		os.WriteFile(filepath.Join(a.dir, "session-"+a.session), nil, 0o600)
		a.reply(m, map[string]any{"sessionId": a.session, "configOptions": options("maker/plain", "")})
	case "session/resume", "session/load":
		if _, err := os.Stat(known); err != nil {
			a.refuse(m, -32602, "Invalid params: session not found: "+p.Session)
			return
		}
		a.session = p.Session
		if m.Method == "session/load" {
			a.say("old", "这是上一次说的话")
		}
		a.reply(m, map[string]any{"configOptions": options("maker/plain", "")})
	case "session/set_config_option":
		if p.ID == "mode" {
			a.reply(m, map[string]any{"configOptions": options("maker/plain", "")})
		} else if p.ID == "model" {
			a.reply(m, map[string]any{"configOptions": options(p.Value, "default")})
		} else {
			a.reply(m, map[string]any{"configOptions": options("maker/clever", p.Value)})
		}
	case "session/prompt":
		a.turn(m, p.Prompt[0].Text)
	default:
		if m.Method != "" && m.ID != nil {
			a.refuse(m, -32601, "no such method")
		}
	}
}

// ask puts a permission request to the client and waits, however long. It
// returns the chosen option, or "cancelled".
func (a *agent) ask(call map[string]any, options ...map[string]string) string {
	a.asked++
	id := json.RawMessage(fmt.Sprint(a.asked)) // the same numbers as the client's own requests
	a.send(map[string]any{"id": id, "method": "session/request_permission", "params": map[string]any{"sessionId": a.session, "toolCall": call, "options": options}})
	for m := range a.in {
		if m.Method != "" || m.ID == nil || string(*m.ID) != string(id) {
			continue
		}
		var r struct {
			Outcome struct {
				Outcome string `json:"outcome"`
				Option  string `json:"optionId"`
			} `json:"outcome"`
		}
		json.Unmarshal(m.Result, &r)
		if r.Outcome.Outcome == "selected" {
			return r.Outcome.Option
		}
		return r.Outcome.Outcome
	}
	os.Exit(0) // the client is gone
	return ""
}

func option(id, name, kind string) map[string]string {
	return map[string]string{"optionId": id, "name": name, "kind": kind}
}

// Usual are the options most requests come with.
func usual() []map[string]string {
	return []map[string]string{option("once", "Allow once", "allow_once"), option("always", "Always allow", "allow_always"), option("no", "Reject", "reject_once")}
}

// turn does what the last [word] of the prompt says.
func (a *agent) turn(m message, prompt string) {
	stop := "end_turn"
	word := prompt
	if i, j := strings.LastIndex(prompt, "["), strings.LastIndex(prompt, "]"); i >= 0 && j > i {
		word = prompt[i+1 : j]
	}
	run := func(cmd string) string { // asks the way opencode does: details first, then only the id
		id := fmt.Sprintf("call-%d", a.asked)
		a.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": id, "title": "shell", "kind": "execute", "status": "pending", "rawInput": map[string]any{}})
		a.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "title": cmd, "rawInput": map[string]any{"command": cmd, "description": time.Now().String()}})
		return a.ask(map[string]any{"toolCallId": id}, usual()...)
	}
	switch word {
	case "shell":
		if got := run("echo hi > shell.txt"); got == "once" || got == "always" {
			os.WriteFile("shell.txt", []byte("hi\n"), 0o600)
			a.say("m2", "跑完了，"+got)
		} else {
			stop = "cancelled"
		}
	case "twice": // two different requests, the second after the first
		one, two := run("echo one"), run("echo two")
		a.say("m2", one+" "+two)
	case "write", "outbox", "escape":
		to, _ := filepath.Abs(map[string]string{"write": "note.txt", "outbox": "outbox/note.json", "escape": "outbox/../SOUL.md"}[word])
		if word == "escape" {
			to = strings.TrimSuffix(to, "SOUL.md") + "outbox/../SOUL.md"
		}
		text := `{"type":"note","title":"写好了","body":"放进信箱"}`
		got := a.ask(map[string]any{"toolCallId": "w1", "title": filepath.Base(to), "kind": "edit", "locations": []any{map[string]string{"path": to}},
			"content": []any{map[string]any{"type": "diff", "path": to, "newText": text}}}, usual()...)
		if got == "once" {
			os.WriteFile(to, []byte(text), 0o600)
		}
		a.say("m2", got)
	case "own words": // options of the agent's own making
		got := a.ask(map[string]any{"toolCallId": "x1", "title": "Deploy", "kind": "other", "rawInput": map[string]any{"target": "prod"}},
			option("a", "Proceed with care", "allow_once"), option("b", "Proceed for this folder", "allow_always"), option("c", "Proceed everywhere", "allow_always"), option("d", "Stop", "reject_once"), option("e", "Never", "reject_always"))
		a.say("m2", got)
	case "hang":
		a.say("m1", "开始了")
		for x := range a.in {
			if x.Method == "session/cancel" {
				a.reply(m, map[string]any{"stopReason": "cancelled"})
				return
			}
		}
		return
	case "deaf": // does not react to anything
		a.say("m1", "开始了")
		time.Sleep(time.Hour)
	case "stay": // finishes, but does not leave
		a.say("m1", "好了")
		a.reply(m, map[string]any{"stopReason": "end_turn"})
		time.Sleep(time.Hour)
	case "die":
		a.say("m1", "做到一半")
		fmt.Fprintln(os.Stderr, "panic: out of luck")
		os.Exit(3)
	case "vanish": // leaves in the middle without saying anything is wrong
		os.Exit(0)
	case "garbage":
		os.Stdout.WriteString("Update available! 1.2.3\n{\"jsonrpc\":\"2.0\",\"id\":\n{\"jsonrpc\":\"2.0\",\"method\":\"session/update\",\"params\":[1,2]}\n[]\nnull\n")
		os.Stdout.WriteString(`{"jsonrpc":"2.0","id":4040,"result":{}}` + "\n")
		os.Stdout.WriteString(`{"jsonrpc":"2.0","id":"q-1","method":"terminal/create","params":{}}` + "\n")
		os.Stdout.WriteString(`{"jsonrpc":"2.0","id":"q-2","method":"session/request_permission","params":{"sessionId":"x"}}` + "\n")
		for seen := 0; seen < 2; {
			if x := <-a.in; x.Method == "" && x.Error != nil {
				seen++
			}
		}
		a.say("m2", "都没有吓到它")
	case "length":
		stop = "max_tokens"
	default:
		a.update(map[string]any{"sessionUpdate": "agent_thought_chunk", "content": map[string]string{"type": "text", "text": "想一想"}})
		a.say("m1", "我先看一眼。")
		a.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "r1", "title": "Read", "kind": "read", "locations": []any{map[string]string{"path": "/w/MEMORY.md"}}})
		a.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "r2", "title": "search", "kind": "fetch", "rawInput": map[string]any{"url": "https://news.example.com/a?b=1"}})
		a.update(map[string]any{"sessionUpdate": "something_new", "x": 1})
		a.say("m2", "写")
		a.say("m2", "好了。")
		a.update(map[string]any{"sessionUpdate": "usage_update", "used": 10, "size": 100, "cost": map[string]any{"amount": 0.5, "currency": "USD"}})
	}
	a.reply(m, map[string]any{"stopReason": stop, "usage": map[string]int{"inputTokens": 800, "outputTokens": 100, "cachedReadTokens": 1200, "totalTokens": 2100}})
}
