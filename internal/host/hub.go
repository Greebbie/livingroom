package host

import (
	"log"
	"sync"
)

func logf(f string, a ...any) { log.Printf(f, a...) }

// Change tells clients what to refetch.
type Change struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	ResidentID string `json:"resident_id"`
}

// Sub is one listener. Dirty gets a token whenever the state may have changed
// and never loses the last one; Changes may drop entries for a slow client.
type Sub struct {
	Dirty   chan struct{}
	Changes chan Change
	Notices chan Notice
}

type hub struct {
	mu     sync.Mutex
	subs   map[*Sub]bool
	closed bool
}

func newHub() *hub { return &hub{subs: map[*Sub]bool{}} }

func (h *hub) publish(c Change) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.Changes <- c:
		default:
		}
		select {
		case s.Dirty <- struct{}{}:
		default:
		}
	}
}

func (h *hub) notify(n Notice) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for s := range h.subs {
		select {
		case s.Notices <- n:
		default:
		}
	}
}

func (h *hub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for s := range h.subs {
		close(s.Changes)
		delete(h.subs, s)
	}
}

// Subscribe registers a listener. Changes is closed when the host stops.
func (h *Host) Subscribe() (*Sub, func()) {
	s := &Sub{make(chan struct{}, 1), make(chan Change, 64), make(chan Notice, 16)}
	h.hub.mu.Lock()
	defer h.hub.mu.Unlock()
	if h.hub.closed {
		close(s.Changes)
		return s, func() {}
	}
	h.hub.subs[s] = true
	return s, func() {
		h.hub.mu.Lock()
		defer h.hub.mu.Unlock()
		delete(h.hub.subs, s)
	}
}
