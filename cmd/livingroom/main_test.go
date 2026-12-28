package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/executor"
	"github.com/Greebbie/livingroom/internal/faketickets"
)

// The test binary doubles as livingroom itself, so that a real process can be
// killed.
func TestMain(m *testing.M) {
	if os.Getenv("LR_TEST_MAIN") == "1" {
		executor.ForTests = []executor.Executor{executor.Mock{}}
		if err := run(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
			os.Stderr.WriteString(err.Error())
			os.Exit(1)
		}
		os.Exit(0)
	}
	// The default place for what residents deliver is below this.
	home, err := os.MkdirTemp("", "livingroom-test")
	if err != nil {
		panic(err)
	}
	os.Setenv("HOME", home)
	os.Setenv("USERPROFILE", home)
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func command(home string, args ...string) *exec.Cmd {
	c := exec.Command(os.Args[0], args...)
	c.Env = append(os.Environ(), "LR_TEST_MAIN=1", "LIVINGROOM_HOME="+home, "PATH=") // whatever this machine has is not asked
	return c
}

// window does what the page does with the address from the terminal.
func window(t *testing.T, r io.Reader) string {
	t.Helper()
	for sc := bufio.NewScanner(r); sc.Scan(); {
		if base, code, ok := strings.Cut(sc.Text(), "/#k="); ok {
			go io.Copy(io.Discard, r)
			base = base[strings.Index(base, "http"):]
			body, _ := json.Marshal(map[string]string{"code": code})
			res, err := http.Post(base+"/api/session", "application/json", bytes.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			var v struct{ Token string }
			if json.NewDecoder(res.Body).Decode(&v) != nil || v.Token == "" {
				t.Fatal("no token for the printed address")
			}
			return v.Token
		}
	}
	t.Fatal("no address printed")
	return ""
}

func serveProcess(t *testing.T, home string) (string, string, *exec.Cmd) {
	t.Helper()
	os.Remove(filepath.Join(home, "serve.json"))
	c := command(home, "serve", "-addr", "127.0.0.1:0")
	var log bytes.Buffer
	c.Stderr = &log
	said, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Process.Kill(); c.Wait() })
	for range 1000 {
		if base, ok := reach(home); ok {
			return base, window(t, said), c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("did not start: ", log.String())
	return "", "", nil
}

func call(t *testing.T, method, url string, token ...string) map[string]any {
	t.Helper()
	req, _ := http.NewRequest(method, url, nil)
	for _, k := range token {
		req.Header.Set(api.TokenHeader, k)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	var m map[string]any
	if json.Unmarshal(b, &m); res.StatusCode > 299 {
		t.Fatal(url, string(b))
	}
	return m
}

// A real kill -9 while the ticket request is in flight, then a new process.
func TestKilledWhileSubmitting(t *testing.T) {
	tickets := faketickets.New()
	ts := httptest.NewServer(tickets)
	defer ts.Close()
	home, out := t.TempDir(), t.TempDir()
	base, token, proc := serveProcess(t, home)

	who := t.TempDir()
	for from, to := range map[string]string{"packs/zh/penny": "", "internal/host/testdata/mock/penny": "mock"} {
		if err := os.CopyFS(filepath.Join(who, to), os.DirFS(filepath.Join("..", "..", filepath.FromSlash(from)))); err != nil {
			t.Fatal(err)
		}
	}
	cli := command(home, "movein", who, "-executor", "mock", "-dir", out, "-service", "tickets="+ts.URL, "-trial")
	if b, err := cli.CombinedOutput(); err != nil || !strings.Contains(string(b), "[propose] 创建工单") {
		t.Fatal(err, string(b))
	}
	if b, err := command(home, "serve", "-addr", "127.0.0.1:0").CombinedOutput(); err == nil {
		t.Fatal("two services on one data directory", string(b))
	}
	msgs := call(t, "GET", base+"/api/messages?status=waiting")["messages"].([]any)
	op := msgs[0].(map[string]any)["operation"].(map[string]any)["id"].(string)
	tickets.Inject(faketickets.CreateHang, 1)
	call(t, "POST", base+"/api/operations/"+op+"/confirm", token)
	<-tickets.Created()
	proc.Process.Kill()
	proc.Wait()

	base, _, _ = serveProcess(t, home)
	for range 1000 {
		o := call(t, "GET", base+"/api/operations/"+op)["operation"].(map[string]any)
		if o["state"] == "succeeded" {
			if n := len(tickets.Tickets()); n != 1 || tickets.Posts() != 1 {
				t.Fatal(n, tickets.Posts())
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("never recovered")
}

func TestServeOnlyOnLoopback(t *testing.T) {
	for _, a := range []string{"0.0.0.0:0", ":0", "192.168.1.2:0"} {
		if err := serve(context.Background(), t.TempDir(), a, io.Discard, nil); err == nil {
			t.Error(a)
		}
	}
}
