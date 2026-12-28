// Package clock lets the scheduler run on real or fake time.
package clock

import (
	"sync"
	"time"
)

type Clock interface{ Now() time.Time }

// Real is the wall clock. The monotonic reading is stripped because it stops
// while the machine sleeps, and sleeping past a slot is what we must notice.
type Real struct{}

func (Real) Now() time.Time { return time.Now().Round(0) }

// Fake is a settable clock for tests.
type Fake struct {
	mu sync.Mutex
	t  time.Time
}

func NewFake(t time.Time) *Fake { return &Fake{t: t} }

func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.t
}

func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.t = t
}
