package store

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

// Connections is where the keys of the shared model connections are kept.
const Connections = "connections"

// Secrets is secrets.json: owner -> name -> key. An owner is a resident id
// (names "service:<name>" and "tool:<name>:<key>") or Connections. Its content
// never reaches the database, a home, an export, or an API response.
type Secrets struct {
	mu   sync.Mutex
	path string
	m    map[string]map[string]string
}

func OpenSecrets(home string) (*Secrets, error) {
	s := &Secrets{path: filepath.Join(home, "secrets.json"), m: map[string]map[string]string{}}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, &s.m)
}

func (s *Secrets) Get(residentID, name string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.m[residentID][name]
}

// All returns every key there is, for keeping them out of texts and exports.
func (s *Secrets) All() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, m := range s.m {
		for _, v := range m {
			out = append(out, v)
		}
	}
	return out
}

// Set stores a key; an empty key removes it.
func (s *Secrets) Set(residentID, name, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.m[residentID][name] == key {
		return nil
	}
	if key == "" {
		delete(s.m[residentID], name)
	} else {
		if s.m[residentID] == nil {
			s.m[residentID] = map[string]string{}
		}
		s.m[residentID][name] = key
	}
	return s.save()
}

func (s *Secrets) Forget(residentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[residentID]; !ok {
		return nil
	}
	delete(s.m, residentID)
	return s.save()
}

func (s *Secrets) save() error {
	b, err := json.MarshalIndent(s.m, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	os.Remove(tmp) // so that the mode below always applies
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
