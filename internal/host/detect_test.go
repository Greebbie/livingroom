package host_test

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/Greebbie/livingroom/internal/acptest"
	"github.com/Greebbie/livingroom/internal/clock"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/getcli"
)

func TestReadiestExecutorIsChosen(t *testing.T) {
	w := newWorld(t, clock.Real{})
	have := map[string]executor.Status{}
	w.detect = func(_ context.Context, e executor.Executor) executor.Status { return have[e.Name()] }
	choice := func() string {
		w.restart()
		pv := w.do("POST", "/api/previews", M{"source": "new", "name": "小记", "purpose": "记账。"})
		return str(pv, "model", "executor") + " " + str(pv, "model", "model")
	}
	have["claude"] = executor.Status{Found: true, Login: executor.SignedOut}
	have["gemini"] = executor.Status{Found: true}
	if c := choice(); c != "gemini " {
		t.Fatal(c)
	}
	delete(have, "gemini")
	have["antigravity"] = executor.Status{Found: true}
	if c := choice(); c != "antigravity " {
		t.Fatal(c)
	}
	delete(have, "antigravity")
	have["opencode"] = executor.Status{Found: true, Login: executor.SignedOut, Free: "x/free", Models: []string{"x/free"}}
	if c := choice(); c != "opencode x/free" {
		t.Fatal(c)
	}
	have["codex"] = executor.Status{Found: true, Version: "1.2.3", Login: executor.SignedIn}
	if c := choice(); c != "codex " {
		t.Fatal(c)
	}
	have["codex"] = executor.Status{Found: true, Problem: "Codex 太旧了"}
	if c := choice(); c != "opencode x/free" {
		t.Fatal(c)
	}
	es := get(w.do("GET", "/api/options", nil), "executors")
	if get(es, 0, "sign_in") != "claude auth login" || get(es, 1, "available") != false || get(es, 1, "note") != "Codex 太旧了" || get(executorNamed(es, "opencode"), "models", 0) != "x/free" {
		t.Fatal(es)
	}
}

// Antigravity took the place of the Gemini CLI: one entry for the two, and the
// old one only where it still is.
func TestGeminiIsOneEntry(t *testing.T) {
	w := newWorld(t, clock.Real{})
	have := map[string]executor.Status{"antigravity": {Found: true, Login: executor.SignedIn}}
	w.detect = func(_ context.Context, e executor.Executor) executor.Status { return have[e.Name()] }
	w.exec = executor.All("")
	list := func() any { w.restart(); return get(w.do("GET", "/api/options", nil), "executors") }
	es := list()
	if a := executorNamed(es, "antigravity"); get(a, "title") != "Antigravity（原 Gemini CLI）" || get(a, "program") != "agy" || executorNamed(es, "gemini") != nil {
		t.Fatal(es)
	}
	delete(have, "antigravity")
	if es = list(); executorNamed(es, "gemini") != nil || executorNamed(es, "antigravity") == nil {
		t.Fatal(es)
	}
	have["gemini"] = executor.Status{Found: true}
	if g := executorNamed(list(), "gemini"); get(g, "title") != "Gemini CLI（旧版）" || get(g, "available") != true {
		t.Fatal(g)
	}
}

// Who ran on the Gemini CLI is told, and stays as they are until the owner says otherwise.
func TestGeminiIsGone(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	w := newWorld(t, clock.Real{})
	w.exec = executor.All("")
	w.restart()
	r := w.moveIn(M{"source": "new", "name": "小记", "purpose": "记账。"}, M{"model": M{"executor": "gemini"}})
	fails := func(want string) {
		t.Helper()
		n := len(w.messages("resident=" + r))
		w.do("POST", "/api/residents/"+r+"/chat", M{"text": "在吗"})
		eventually(t, "said", func() bool {
			ms := w.messages("resident=" + r)
			return len(ms) > n+1 && strings.Contains(fmt.Sprint(ms), want)
		})
		if e := get(w.do("GET", "/api/residents/"+r, nil), "resident", "model", "executor"); e != "gemini" {
			t.Fatal("switched silently to ", e)
		}
	}
	fails("未找到 Gemini CLI（旧版）")
	acptest.Install(t, "agy")
	fails("Google 已用 Antigravity 取代它")
}

// A machine with nothing gets opencode with one press, into our own folder.
func TestInstallOnePress(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in is a shell script")
	}
	t.Setenv("PATH", "/usr/bin:/bin")
	var zipped bytes.Buffer
	z := zip.NewWriter(&zipped)
	f, _ := z.Create("opencode")
	f.Write([]byte("#!/bin/sh\ncase $1 in --version) echo opencode v9.9.9;; auth) echo No authenticated integrations;; models) echo a/deepseek-free;; esac\n"))
	z.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write(zipped.Bytes()) }))
	defer srv.Close()
	sum := sha256.Sum256(zipped.Bytes())
	w := newWorld(t, clock.Real{})
	w.detect, w.release = executor.Check, getcli.Release{Version: "9.9.9", Sources: []getcli.Source{{Name: "github.com", URL: srv.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(zipped.Len()), Program: "opencode"}}}
	w.exec = slices.DeleteFunc(executor.All(getcli.Path(w.home)), func(e executor.Executor) bool { return e.Name() == "mock" })
	w.restart()
	oc := func() any { return executorNamed(get(w.do("GET", "/api/options", nil), "executors"), "opencode") }
	if get(oc(), "available") != false || get(w.do("GET", "/api/options", nil), "install", "offered") != true {
		t.Fatal(oc())
	}
	w.bare = true
	if code, _ := w.try("POST", "/api/install", nil); code != 403 {
		t.Fatal("anybody may have programs fetched", code)
	}
	if code, _ := w.try("POST", "/api/install", zipped.Bytes()); code != 403 {
		t.Fatal("not from a file either", code)
	}
	w.bare = false
	// From a file: only from the right one, by its path or as it is.
	good, wrong := filepath.Join(w.out, "opencode.zip"), filepath.Join(w.out, "other.zip")
	os.WriteFile(good, zipped.Bytes(), 0o600)
	os.WriteFile(wrong, append(zipped.Bytes(), 'x'), 0o600)
	for _, body := range []any{append(zipped.Bytes(), 'x'), M{"path": wrong}, M{"path": w.out}, M{"path": "opencode.zip"}, M{"path": good + ".none"}} {
		if code, _ := w.try("POST", "/api/install", body); code != 400 || get(oc(), "available") != false {
			t.Fatal(code)
		}
	}
	for _, body := range []any{zipped.Bytes(), M{"path": good}} {
		if i := w.do("POST", "/api/install", body); str(i, "install", "state") != "ready" || get(oc(), "available") != true {
			t.Fatal(i)
		}
		os.Remove(getcli.Path(w.home))
		w.do("GET", "/api/options?fresh=1", nil)
	}
	w.do("POST", "/api/install", nil)
	eventually(t, "installed", func() bool {
		s := str(w.do("GET", "/api/install", nil), "install", "state")
		return s == "ready" || s == "failed"
	})
	if o := oc(); get(o, "available") != true || get(o, "private") != true || str(o, "version") != "9.9.9" || str(o, "free") != "a/deepseek-free" {
		t.Fatal(o, w.do("GET", "/api/install", nil))
	}
	if _, err := os.Stat(filepath.Join(w.home, "tools", "opencode", "opencode")); err != nil {
		t.Fatal(err)
	}
	if pv := w.do("POST", "/api/previews", M{"source": "new", "name": "小记", "purpose": "记账。"}); !strings.Contains(str(pv, "model", "model"), "deepseek") {
		t.Fatal(pv["model"])
	}
}

// 小秘 is of use before there is a ticket system: the operation shows up with its address.
func TestSampleWithoutItsService(t *testing.T) {
	w := newWorld(t, clock.Real{})
	if get(w.do("GET", "/api/options", nil), "samples", 1, "name") != "小秘" {
		t.Fatal("not offered")
	}
	pv := w.do("POST", "/api/previews", M{"source": "sample", "id": "penny"})
	r := str(w.do("POST", "/api/residents", M{"token": pv["token"], "model": M{"executor": "mock"}, "delivery_dir": w.out}), "resident", "id")
	if a := w.automations(r)[0]; str(a, "on", "folder") != filepath.Join(w.out, "会议记录") {
		t.Fatal(a)
	}
	if s := w.read(r, "AGENTS.md"); strings.Contains(s, `"action":"create_ticket"`) || !strings.Contains(s, "不要写 propose") {
		t.Fatal(s)
	}
	w.do("PATCH", "/api/residents/"+r, M{"services": M{"tickets": M{"base_url": w.tsrv.URL}}})
	if s := w.read(r, "AGENTS.md"); !strings.Contains(s, `"action":"create_ticket"`) {
		t.Fatal(s)
	}
	w.do("PATCH", "/api/automations/"+str(w.automations(r)[0], "id"), M{"enabled": true})
	if st, err := os.Stat(filepath.Join(w.out, "会议记录")); err != nil || !st.IsDir() || str(w.do("GET", "/api/state", nil), "residents", 0, "watching") != "会议记录" {
		t.Fatal(err, "the folder is not there to put anything in")
	}
}

func executorNamed(list any, name string) any {
	for _, e := range list.([]any) {
		if get(e, "name") == name {
			return e
		}
	}
	return nil
}
