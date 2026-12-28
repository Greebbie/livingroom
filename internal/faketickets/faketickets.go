// Package faketickets is a ticket service that can be told to misbehave. It is
// for tests and offline demos only. On purpose it does not deduplicate: if the
// host submits twice, there are two tickets.
package faketickets

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"sync"
	"time"
)

type Fault string

const (
	None         Fault = ""
	CreateHang   Fault = "create-then-hang" // the ticket exists, the answer never comes
	LateCreate   Fault = "late-create"      // like CreateHang, but the ticket appears only after Delay
	Drop         Fault = "drop"             // no ticket, connection cut
	Forbidden    Fault = "forbidden"        // 403, no ticket
	LookupDown   Fault = "lookup-down"      // creation as CreateHang, lookups answer 500
	LookupLoose  Fault = "lookup-loose"     // creation dropped, lookups ignore the filter
	AcceptNoSave Fault = "accept-no-save"   // 201, but nothing is stored
)

type Ticket struct {
	ID       string `json:"id"`
	URL      string `json:"url"`
	Op       string `json:"op"`
	Customer string `json:"customer"`
	Device   string `json:"device"`
	Task     string `json:"task"`
	Owner    string `json:"owner"`
	Due      string `json:"due"`
}

type Service struct {
	Key   string        // required bearer token, if set
	Delay time.Duration // for LateCreate

	mu      sync.Mutex
	fault   Fault
	times   int // how many more creates the fault applies to; -1 is all
	tickets []Ticket
	posts   int
	created chan struct{}
}

func New() *Service { return &Service{created: make(chan struct{}, 1000)} }

// Inject applies a fault to the next n create requests (-1: until changed).
func (s *Service) Inject(f Fault, n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fault, s.times = f, n
}

func (s *Service) Tickets() []Ticket {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Ticket(nil), s.tickets...)
}

// Posts counts create requests received, whatever became of them.
func (s *Service) Posts() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.posts
}

// Created gets one token per stored ticket.
func (s *Service) Created() <-chan struct{} { return s.created }

func (s *Service) store(t Ticket, host string) Ticket {
	s.mu.Lock()
	defer s.mu.Unlock()
	t.ID = fmt.Sprintf("T-%d", 1042+len(s.tickets))
	t.URL = "http://" + host + "/tickets/" + t.ID
	s.tickets = append(s.tickets, t)
	select {
	case s.created <- struct{}{}:
	default:
	}
	return t
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	fault := s.fault
	if r.Method == "POST" {
		s.posts++
		if s.times == 0 {
			fault = None
		} else if s.times > 0 {
			s.times--
		}
	}
	s.mu.Unlock()
	if r.URL.Path == "/tickets" && s.Key != "" && r.Header.Get("Authorization") != "Bearer "+s.Key {
		answer(w, 401, map[string]string{"message": "bad key"})
		return
	}
	switch {
	case r.Method == "POST" && r.URL.Path == "/tickets":
		s.create(w, r, fault)
	case r.Method == "GET" && r.URL.Path == "/tickets":
		if fault == LookupDown {
			answer(w, 500, map[string]string{"message": "down"})
			return
		}
		op, out := r.URL.Query().Get("op"), []Ticket{}
		for _, t := range s.Tickets() {
			if t.Op == op || fault == LookupLoose {
				out = append(out, t)
			}
		}
		answer(w, 200, map[string]any{"tickets": out})
	case r.Method == "GET":
		for _, t := range s.Tickets() {
			if r.URL.Path == "/tickets/"+t.ID {
				w.Header().Set("Content-Type", "text/html; charset=utf-8")
				fmt.Fprintf(w, "<h1>%s</h1><p>%s · %s</p><p>%s</p><p>%s · %s</p>", t.ID, html.EscapeString(t.Customer),
					html.EscapeString(t.Device), html.EscapeString(t.Task), html.EscapeString(t.Owner), html.EscapeString(t.Due))
				return
			}
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (s *Service) create(w http.ResponseWriter, r *http.Request, fault Fault) {
	var t Ticket
	if err := json.NewDecoder(r.Body).Decode(&t); err != nil || t.Op == "" || t.Customer == "" {
		answer(w, 422, map[string]string{"message": "customer and op are required"})
		return
	}
	switch fault {
	case Forbidden:
		answer(w, 403, map[string]string{"message": "此账号无权创建工单"})
	case Drop, LookupLoose:
		panic(http.ErrAbortHandler)
	case AcceptNoSave:
		answer(w, 201, map[string]string{"id": "T-0"})
	case LateCreate:
		<-r.Context().Done() // the client gave up …
		time.Sleep(s.Delay)
		s.store(t, r.Host) // … and only now the ticket is written
	case CreateHang, LookupDown:
		s.store(t, r.Host)
		<-r.Context().Done()
	default:
		answer(w, 201, s.store(t, r.Host))
	}
}

func answer(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
