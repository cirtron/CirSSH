package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Snippet is a saved command that can be sent to a terminal.
type Snippet struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	Run       bool   `json:"run"`       // press Enter after sending
	SessionID string `json:"sessionId"` // "" = shown for all sessions
}

// Snippets is a thread-safe snippet list backed by a JSON file.
type Snippets struct {
	mu   sync.Mutex
	path string
	list []Snippet
}

// OpenSnippets loads the snippets at path; a missing file gives an empty list.
func OpenSnippets(path string) (*Snippets, error) {
	s := &Snippets{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &s.list); err != nil {
			return &Snippets{path: path}, err
		}
	}
	return s, nil
}

// List returns a copy of all snippets sorted by name.
func (s *Snippets) List() []Snippet {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Snippet, len(s.list))
	copy(out, s.list)
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out
}

// Put inserts or replaces a snippet (an empty ID creates a new one) and saves.
func (s *Snippets) Put(x Snippet) (Snippet, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x.ID == "" {
		x.ID = NewID()
	}
	replaced := false
	for i := range s.list {
		if s.list[i].ID == x.ID {
			s.list[i] = x
			replaced = true
			break
		}
	}
	if !replaced {
		s.list = append(s.list, x)
	}
	return x, s.saveLocked()
}

// Delete removes a snippet and saves.
func (s *Snippets) Delete(id string) error {
	_, err := s.remove(func(x Snippet) bool { return x.ID == id })
	return err
}

// DeleteForSession removes the snippets bound to a session and returns how many.
func (s *Snippets) DeleteForSession(sessionID string) (int, error) {
	if sessionID == "" {
		return 0, nil
	}
	return s.remove(func(x Snippet) bool { return x.SessionID == sessionID })
}

func (s *Snippets) remove(match func(Snippet) bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Snippet, 0, len(s.list))
	for _, x := range s.list {
		if !match(x) {
			out = append(out, x)
		}
	}
	n := len(s.list) - len(out)
	if n == 0 {
		return 0, nil
	}
	s.list = out
	return n, s.saveLocked()
}

func (s *Snippets) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	list := s.list
	if list == nil {
		list = []Snippet{}
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
