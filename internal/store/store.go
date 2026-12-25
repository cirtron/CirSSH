// Package store persists saved SSH sessions as JSON.
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// Forward is one port-forwarding rule.
//
//	Type "L": listen locally on BindAddr:BindPort, connect to DestHost:DestPort from the server.
//	Type "R": listen on the server at BindAddr:BindPort, connect to DestHost:DestPort from this PC.
type Forward struct {
	Type     string `json:"type"`
	BindAddr string `json:"bindAddr"`
	BindPort int    `json:"bindPort"`
	DestHost string `json:"destHost"`
	DestPort int    `json:"destPort"`
}

// Session is a saved connection profile.
type Session struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Folder   string `json:"folder"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	AuthType string `json:"authType"` // auto | password | key
	KeyPath  string `json:"keyPath"`
	// Encrypted secrets (see package secret). Never sent to the UI.
	PasswordEnc   string    `json:"passwordEnc,omitempty"`
	PassphraseEnc string    `json:"passphraseEnc,omitempty"`
	KeepAlive     int       `json:"keepAlive"` // seconds, 0 = off
	Forwards      []Forward `json:"forwards"`
	RemoteDir     string    `json:"remoteDir"` // initial remote folder for the file browser
	LocalDir      string    `json:"localDir"`  // initial local folder for the file browser
}

// Store is a thread-safe session list backed by a JSON file.
type Store struct {
	mu       sync.Mutex
	path     string
	sessions []Session
}

// Open loads the store at path, creating an empty one if it does not exist.
func Open(path string) (*Store, error) {
	s := &Store{path: path}
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(strings.TrimSpace(string(b))) > 0 {
		if err := json.Unmarshal(b, &s.sessions); err != nil {
			return nil, err
		}
	}
	return s, nil
}

// List returns a sorted copy of all sessions.
func (s *Store) List() []Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Session, len(s.sessions))
	copy(out, s.sessions)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Folder != out[j].Folder {
			return strings.ToLower(out[i].Folder) < strings.ToLower(out[j].Folder)
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// Get returns the session with the given id.
func (s *Store) Get(id string) (Session, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.sessions {
		if x.ID == id {
			return x, true
		}
	}
	return Session{}, false
}

// Put inserts or replaces a session (by ID; an empty ID creates a new one)
// and saves the file.
func (s *Store) Put(x Session) (Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if x.ID == "" {
		x.ID = NewID()
	}
	if x.Forwards == nil {
		x.Forwards = []Forward{}
	}
	replaced := false
	for i := range s.sessions {
		if s.sessions[i].ID == x.ID {
			s.sessions[i] = x
			replaced = true
			break
		}
	}
	if !replaced {
		s.sessions = append(s.sessions, x)
	}
	return x, s.saveLocked()
}

// Delete removes a session and saves the file.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.sessions[:0]
	for _, x := range s.sessions {
		if x.ID != id {
			out = append(out, x)
		}
	}
	s.sessions = out
	return s.saveLocked()
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s.sessions, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// NewID returns a random 16-hex-character identifier.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
