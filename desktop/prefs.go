package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// prefs is what the shell itself remembers, in shell.json in the data
// directory. Nothing in it concerns the core.
type prefs struct {
	path string
	mu   sync.Mutex
	v    prefValues
}

type prefValues struct {
	Placed bool `json:"placed"` // X and Y mean something
	X      int  `json:"x"`      // top left corner of the room
	Y      int  `json:"y"`
	OnTop  bool `json:"on_top"`
	Tall   bool `json:"tall"` // the higher room
	// Paused holds who had an end to their rest when everybody was paused.
	Paused map[string]time.Time `json:"paused,omitempty"`
}

func (p prefValues) room() int {
	if p.Tall {
		return tallHeight
	}
	return roomHeight
}

func loadPrefs(home string) *prefs {
	p := &prefs{path: filepath.Join(home, "shell.json")}
	if b, err := os.ReadFile(p.path); err == nil {
		if json.Unmarshal(b, &p.v) != nil {
			p.v = prefValues{}
		}
	}
	return p
}

func (p *prefs) get() prefValues {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.v
}

func (p *prefs) update(fn func(*prefValues)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	fn(&p.v)
	b, _ := json.MarshalIndent(p.v, "", "  ")
	tmp := p.path + ".tmp"
	err := os.WriteFile(tmp, b, 0o600)
	if err == nil {
		err = os.Rename(tmp, p.path)
	}
	if err != nil {
		log.Print("shell.json: ", err)
	}
}
