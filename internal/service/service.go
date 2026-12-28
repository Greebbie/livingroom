// Package service runs the core on a loopback port. The command line program
// and the desktop app both start it from here, so there is one way to do it.
package service

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/Greebbie/livingroom/internal/api"
	"github.com/Greebbie/livingroom/internal/host"
	"github.com/Greebbie/livingroom/internal/lang"
	"github.com/Greebbie/livingroom/ui"
)

// DefaultAddr is where the core listens unless told otherwise.
const DefaultAddr = "127.0.0.1:4317"

// Ready is called once the port is open. gate is what lets a page decide things.
type Ready func(base string, gate *api.Gate)

// Serve runs until ctx ends.
func Serve(ctx context.Context, home, addr string, ready Ready) error {
	hostname, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(hostname); hostname != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return lang.Errorf("只能监听本机地址，%s 不是本机地址", addr) // there is no login on this API
	}
	// The port first: if it is taken, nothing in the data directory is touched.
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return ServeOn(ctx, home, ln, ready)
}

// ServeOn is Serve on a listener that is already open. It closes ln.
func ServeOn(ctx context.Context, home string, ln net.Listener, ready Ready) error {
	defer ln.Close()
	h, err := host.Open(host.Config{Home: home, System: lang.System()})
	if err != nil {
		return err
	}
	defer h.Close()
	if err := h.Start(); err != nil {
		return err
	}
	base := "http://" + ln.Addr().String()
	b, _ := json.Marshal(map[string]string{"url": base})
	if err := os.WriteFile(filepath.Join(home, "serve.json"), b, 0o600); err != nil {
		return err
	}
	gate := api.NewGate()
	srv := NewServer(h, gate)
	failed := make(chan error, 1)
	go func() { failed <- srv.Serve(ln) }()
	if ready != nil {
		ready(base, gate)
	}
	select {
	case err = <-failed:
	case <-ctx.Done():
		c, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		srv.Shutdown(c) // open event streams will not end by themselves
		cancel()
		srv.Close()
		err = nil
	}
	return err
}

// NewServer wraps an open host in its HTTP server.
func NewServer(h *host.Host, gate *api.Gate) *http.Server {
	return &http.Server{Handler: api.New(h, ui.Files, gate), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: time.Minute, MaxHeaderBytes: 64 << 10}
}

// Reach finds a service already running on this data directory.
func Reach(home string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(home, "serve.json"))
	if err != nil {
		return "", false
	}
	var v struct {
		URL string `json:"url"`
	}
	if json.Unmarshal(b, &v) != nil || v.URL == "" {
		return "", false
	}
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(v.URL + "/api/state")
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	var st struct {
		Version string `json:"version"`
	}
	return v.URL, json.NewDecoder(r.Body).Decode(&st) == nil && st.Version != ""
}
