package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/internal/service"
)

// core is the service this window belongs to: normally one inside this
// process, or one that `livingroom serve` already runs on the same data.
type core struct {
	home string

	ctx    context.Context
	cancel context.CancelFunc
	done   sync.WaitGroup

	mu   sync.Mutex
	base string
	gate *api.Gate // nil if the service is somebody else's
}

func newCore(home string) *core {
	c := &core{home: home}
	c.ctx, c.cancel = context.WithCancel(context.Background())
	return c
}

func (c *core) url() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.base
}

// connect attaches to a running service or starts one here.
func (c *core) connect() error {
	if base, ok := service.Reach(c.home); ok {
		c.set(base, nil)
		return nil
	}
	ln, err := net.Listen("tcp", service.DefaultAddr)
	if err != nil { // the port belongs to some other program; any free one will do
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return err
		}
	}
	type opened struct {
		base string
		gate *api.Gate
	}
	up, failed := make(chan opened, 1), make(chan error, 1)
	c.done.Add(1)
	go func() {
		defer c.done.Done()
		err := service.ServeOn(c.ctx, c.home, ln, func(base string, gate *api.Gate) { up <- opened{base, gate} })
		if err == nil && c.ctx.Err() == nil {
			err = errors.New("the core stopped")
		}
		if err != nil {
			log.Print("core: ", err)
		}
		failed <- err
	}()
	select {
	case o := <-up:
		c.set(o.base, o.gate)
		return nil
	case err := <-failed:
		return err
	}
}

func (c *core) set(base string, gate *api.Gate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.base, c.gate = base, gate
}

// token is what our page needs to decide things. There is none for a service
// started elsewhere: that one gives it only to the address in its terminal.
func (c *core) token() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gate == nil {
		return ""
	}
	return c.gate.Token()
}

// close stops the core if it is ours and waits for it, so that no agent CLI
// and no half-written file is left behind.
func (c *core) close() {
	c.cancel()
	c.done.Wait()
}

// watch calls fn with every state the core pushes, the same stream the page
// listens to. If a service we only attached to goes away, we become the
// service; moved is called when that changes the address.
func (c *core) watch(fn func(host.State), notice func(host.Notice), moved func()) {
	misses := 0
	for c.ctx.Err() == nil {
		if c.stream(fn, notice) {
			misses = 0
		} else {
			misses++
		}
		select {
		case <-c.ctx.Done():
			return
		case <-time.After(time.Second):
		}
		if misses < 2 {
			continue
		}
		before := c.url()
		if err := c.connect(); err != nil {
			log.Print("reconnect: ", err)
		} else if c.url() != before {
			moved()
		}
	}
}

// stream reports whether at least one state arrived before the line dropped.
func (c *core) stream(fn func(host.State), notice func(host.Notice)) bool {
	req, err := http.NewRequestWithContext(c.ctx, "GET", c.url()+"/api/events", nil)
	if err != nil {
		return false
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer res.Body.Close()
	got, event := false, ""
	r := bufio.NewReader(res.Body)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return got
		}
		line = strings.TrimRight(line, "\r\n")
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			event = v
		} else if v, ok := strings.CutPrefix(line, "data: "); ok && event == "state" {
			var st host.State
			if json.Unmarshal([]byte(v), &st) == nil {
				got = true
				fn(st)
			}
		} else if ok && event == "notice" {
			var n host.Notice
			if json.Unmarshal([]byte(v), &n) == nil {
				notice(n)
			}
		}
	}
}

// call returns the body of a 2xx answer, or the core's own sentence as error.
func (c *core) call(method, path, ctype string, body []byte) ([]byte, http.Header, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.url()+path, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("Content-Type", ctype)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, nil, lang.Errorf("无法连接后台服务。")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode > 299 {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			return nil, nil, errors.New(e.Error.Message)
		}
		return nil, nil, lang.Errorf("后台服务返回 %d，未提供详情。", res.StatusCode)
	}
	return b, res.Header, nil
}
