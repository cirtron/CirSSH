package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ExportFormat identifies a CirSSH session export file.
const ExportFormat = "cirssh-sessions"

// ExportFile is the JSON written by Export. It never contains passwords or
// passphrases: those are DPAPI-encrypted for one Windows account and could
// not be read on another PC anyway.
type ExportFile struct {
	Format   string          `json:"format"`
	Version  int             `json:"version"`
	Exported time.Time       `json:"exported"`
	Sessions []ExportSession `json:"sessions"`
}

// ExportSession is a session without its ID and secrets.
type ExportSession struct {
	Name      string    `json:"name"`
	Folder    string    `json:"folder,omitempty"`
	Host      string    `json:"host"`
	Port      int       `json:"port"`
	User      string    `json:"user,omitempty"`
	AuthType  string    `json:"authType"`
	KeyPath   string    `json:"keyPath,omitempty"`
	KeepAlive int       `json:"keepAlive"`
	Forwards  []Forward `json:"forwards,omitempty"`
	RemoteDir string    `json:"remoteDir,omitempty"`
	LocalDir  string    `json:"localDir,omitempty"`
}

// Export encodes sessions for another PC, without IDs or secrets.
func Export(sessions []Session, now time.Time) ([]byte, error) {
	f := ExportFile{Format: ExportFormat, Version: 1, Exported: now.UTC().Truncate(time.Second), Sessions: []ExportSession{}}
	for _, s := range sessions {
		f.Sessions = append(f.Sessions, ExportSession{
			Name: s.Name, Folder: s.Folder, Host: s.Host, Port: s.Port, User: s.User,
			AuthType: s.AuthType, KeyPath: s.KeyPath, KeepAlive: s.KeepAlive,
			Forwards: s.Forwards, RemoteDir: s.RemoteDir, LocalDir: s.LocalDir,
		})
	}
	return json.MarshalIndent(f, "", "  ")
}

// ParseExport reads an export file. Each session is checked and tidied:
// sessions without a host are reported in skipped and left out.
func ParseExport(b []byte) (sessions []Session, skipped []string, err error) {
	var f ExportFile
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, nil, fmt.Errorf("not a CirSSH session file: %w", err)
	}
	if f.Format != ExportFormat {
		return nil, nil, errors.New("not a CirSSH session file")
	}
	if f.Version > 1 {
		return nil, nil, fmt.Errorf("this file was made by a newer CirSSH (format version %d)", f.Version)
	}
	for i, e := range f.Sessions {
		s := Session{
			Name: strings.TrimSpace(e.Name), Folder: strings.TrimSpace(e.Folder), Host: strings.TrimSpace(e.Host),
			Port: e.Port, User: strings.TrimSpace(e.User), AuthType: e.AuthType, KeyPath: strings.TrimSpace(e.KeyPath),
			KeepAlive: e.KeepAlive, Forwards: e.Forwards, RemoteDir: e.RemoteDir, LocalDir: e.LocalDir,
		}
		if s.Host == "" {
			skipped = append(skipped, fmt.Sprintf("entry %d (%q): no host", i+1, s.Name))
			continue
		}
		if s.Port < 1 || s.Port > 65535 {
			s.Port = 22
		}
		if s.AuthType != "password" && s.AuthType != "key" {
			s.AuthType = "auto"
		}
		if s.KeepAlive < 0 {
			s.KeepAlive = 0
		}
		if s.Name == "" {
			s.Name = s.Host
			if s.User != "" {
				s.Name = s.User + "@" + s.Host
			}
		}
		fw := s.Forwards[:0:0]
		for _, x := range s.Forwards {
			if (x.Type == "L" || x.Type == "R") && x.BindPort > 0 && x.BindPort <= 65535 && x.DestPort > 0 && x.DestPort <= 65535 && x.DestHost != "" {
				fw = append(fw, x)
			}
		}
		s.Forwards = fw
		sessions = append(sessions, s)
	}
	return sessions, skipped, nil
}

// SameTarget reports whether a and b would be duplicates: same name, host, port and user.
func SameTarget(a, b Session) bool {
	return strings.EqualFold(a.Name, b.Name) && strings.EqualFold(a.Host, b.Host) && a.Port == b.Port && a.User == b.User
}
