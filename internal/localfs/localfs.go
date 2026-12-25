// Package localfs lists and edits files on this PC for the file browser.
package localfs

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Entry is one file or folder.
type Entry struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"modTime"` // unix seconds
	Mode    string `json:"mode"`
	IsDir   bool   `json:"isDir"`
	IsLink  bool   `json:"isLink"`
}

// Listing is the content of one folder.
type Listing struct {
	Path    string  `json:"path"`
	Parent  string  `json:"parent"` // "" when at the top
	Entries []Entry `json:"entries"`
}

// Home returns the user's home folder.
func Home() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	if runtime.GOOS == "windows" {
		return "C:\\"
	}
	return "/"
}

// List lists dir. On Windows an empty dir lists the drives.
func List(dir string) (*Listing, error) {
	if dir == "" {
		if runtime.GOOS == "windows" {
			return &Listing{Path: "", Parent: "", Entries: drives()}, nil
		}
		dir = "/"
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	des, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	l := &Listing{Path: dir, Parent: parent(dir), Entries: make([]Entry, 0, len(des))}
	for _, de := range des {
		p := filepath.Join(dir, de.Name())
		e := Entry{Name: de.Name(), Path: p, IsLink: de.Type()&os.ModeSymlink != 0}
		fi, err := os.Stat(p) // follow links
		if err != nil {
			fi, err = de.Info()
			if err != nil {
				continue
			}
		}
		e.IsDir = fi.IsDir()
		e.Size = fi.Size()
		e.ModTime = fi.ModTime().Unix()
		e.Mode = fi.Mode().String()
		if e.IsDir {
			e.Size = 0
		}
		l.Entries = append(l.Entries, e)
	}
	Sort(l.Entries)
	return l, nil
}

// Sort orders folders first, then by case-insensitive name.
func Sort(es []Entry) {
	sort.SliceStable(es, func(i, j int) bool {
		if es[i].IsDir != es[j].IsDir {
			return es[i].IsDir
		}
		return strings.ToLower(es[i].Name) < strings.ToLower(es[j].Name)
	})
}

// parent returns the folder above dir, or "" at a root (on Windows, ""
// lists the drives).
func parent(dir string) string {
	if p := filepath.Dir(dir); p != dir {
		return p
	}
	return ""
}

// Join joins a folder and a name using this OS's separator.
func Join(dir, name string) string { return filepath.Join(dir, name) }

// Mkdir creates a folder.
func Mkdir(p string) error { return os.MkdirAll(p, 0o755) }

// Rename renames or moves a file or folder.
func Rename(from, to string) error { return os.Rename(from, to) }

// Remove deletes files or folders (recursively).
func Remove(paths []string) error {
	for _, p := range paths {
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}
