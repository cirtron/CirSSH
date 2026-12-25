// Package edit opens server files in a local editor and uploads them back
// every time they are saved (like WinSCP's "Edit").
//
// A server file is downloaded to a private temp folder and handed to the
// editor. The local copy is polled; once a change has been stable for one
// poll interval it is written back over the server file in place, so the
// file keeps its owner and permissions. If the server copy changed since it
// was opened, the user is asked before it is overwritten.
package edit

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

// Event reports what happened to an edited file.
type Event struct {
	Remote string `json:"remote"`
	Local  string `json:"local"`
	State  string `json:"state"` // opened | uploaded | skipped | error
	Error  string `json:"error"`
}

// DefaultMaxSize is the largest file that can be edited.
const DefaultMaxSize = 50 << 20

// Manager tracks the files being edited over one SFTP connection.
type Manager struct {
	c       *sftp.Client
	dir     string
	open    func(local string) error
	onEvent func(Event)
	confirm func(remote string) bool

	// Interval is how often local copies are checked (default 1s).
	Interval time.Duration
	// MaxSize is the largest file that can be edited (default DefaultMaxSize).
	MaxSize int64

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	watches map[string]*watch
}

type stamp struct {
	mod  time.Time
	size int64
}

type watch struct {
	remote, local string
	localSt       stamp // local copy as last downloaded or uploaded
	remoteSt      stamp // server copy as last downloaded or uploaded
}

// NewManager edits files of c, keeping local copies under dir.
// open starts the editor; onEvent reports progress; confirm is asked whether
// to overwrite a server file that changed since it was opened.
func NewManager(c *sftp.Client, dir string, open func(string) error, onEvent func(Event), confirm func(string) bool) *Manager {
	ctx, cancel := context.WithCancel(context.Background())
	return &Manager{c: c, dir: dir, open: open, onEvent: onEvent, confirm: confirm,
		Interval: time.Second, MaxSize: DefaultMaxSize, ctx: ctx, cancel: cancel, watches: map[string]*watch{}}
}

// Edit downloads remote (unless it is already being edited), opens it in the
// editor and starts uploading it on every save.
func (m *Manager) Edit(remote string) error {
	if m.ctx.Err() != nil {
		return errors.New("connection closed")
	}
	m.mu.Lock()
	w := m.watches[remote]
	m.mu.Unlock()
	if w != nil {
		return m.open(w.local) // already open: just bring the editor back
	}

	fi, err := m.c.Stat(remote)
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("%s is a folder", remote)
	}
	if fi.Size() > m.MaxSize {
		return fmt.Errorf("%s is too large to edit (%d MB, limit %d MB); download it instead",
			path.Base(remote), fi.Size()>>20, m.MaxSize>>20)
	}
	sum := sha256.Sum256([]byte(path.Dir(remote)))
	dir := filepath.Join(m.dir, hex.EncodeToString(sum[:])[:12])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	w = &watch{remote: remote, local: filepath.Join(dir, SafeName(path.Base(remote)))}
	if err := m.download(w); err != nil {
		return err
	}

	m.mu.Lock()
	if other := m.watches[remote]; other != nil { // opened twice at once
		m.mu.Unlock()
		return m.open(other.local)
	}
	m.watches[remote] = w
	m.mu.Unlock()

	m.wg.Add(1)
	go m.poll(w)
	m.emit(w, "opened", nil)
	if err := m.open(w.local); err != nil {
		return fmt.Errorf("open editor: %w", err)
	}
	return nil
}

// Editing lists the server paths currently being edited.
func (m *Manager) Editing() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, 0, len(m.watches))
	for r := range m.watches {
		out = append(out, r)
	}
	return out
}

// Close stops watching. Local copies are left for the editor; old ones are
// removed later by CleanOld. It does not wait for an upload in progress.
func (m *Manager) Close() { m.cancel() }

// Wait waits until every watcher has stopped (after Close).
func (m *Manager) Wait() { m.wg.Wait() }

func (m *Manager) download(w *watch) error {
	src, err := m.c.Open(w.remote)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(w.local, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := src.WriteTo(dst); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	rfi, err := src.Stat()
	if err != nil {
		return err
	}
	lfi, err := os.Stat(w.local)
	if err != nil {
		return err
	}
	w.remoteSt = stamp{rfi.ModTime(), rfi.Size()}
	w.localSt = stamp{lfi.ModTime(), lfi.Size()}
	return nil
}

func (m *Manager) poll(w *watch) {
	defer m.wg.Done()
	t := time.NewTicker(m.Interval)
	defer t.Stop()
	var pending *stamp
	for {
		select {
		case <-m.ctx.Done():
			return
		case <-t.C:
		}
		fi, err := os.Stat(w.local)
		if err != nil {
			continue // editors may delete and rename while saving
		}
		cur := stamp{fi.ModTime(), fi.Size()}
		if cur == w.localSt {
			pending = nil
			continue
		}
		if pending == nil || *pending != cur {
			pending = &cur // wait until the save has finished
			continue
		}
		pending = nil
		m.upload(w, cur)
	}
}

func (m *Manager) upload(w *watch, cur stamp) {
	w.localSt = cur // whatever happens, don't retry until the next save
	rfi, err := m.c.Stat(w.remote)
	switch {
	case err == nil:
		if rfi.Size() != w.remoteSt.size || !rfi.ModTime().Equal(w.remoteSt.mod) {
			if !m.confirm(w.remote) {
				m.emit(w, "skipped", nil)
				return
			}
		}
	case errors.Is(err, os.ErrNotExist):
		// deleted on the server: create it again
	default:
		m.emit(w, "error", err)
		return
	}
	if m.ctx.Err() != nil {
		return
	}
	if err := m.write(w); err != nil {
		m.emit(w, "error", err)
		return
	}
	m.emit(w, "uploaded", nil)
}

func (m *Manager) write(w *watch) error {
	src, err := os.Open(w.local)
	if err != nil {
		return err
	}
	defer src.Close()
	// Overwrite in place so the server file keeps its owner and permissions.
	dst, err := m.c.OpenFile(w.remote, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	rfi, err := m.c.Stat(w.remote)
	if err != nil {
		return err
	}
	w.remoteSt = stamp{rfi.ModTime(), rfi.Size()}
	return nil
}

func (m *Manager) emit(w *watch, state string, err error) {
	if m.onEvent == nil {
		return
	}
	e := Event{Remote: w.remote, Local: w.local, State: state}
	if err != nil {
		e.Error = err.Error()
	}
	m.onEvent(e)
}

// SafeName makes a server file name usable as a Windows file name.
func SafeName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, ". ")
	base := strings.ToUpper(strings.SplitN(name, ".", 2)[0])
	switch base {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "LPT1", "LPT2", "LPT3":
		name = "_" + name
	}
	if name == "" {
		name = "file"
	}
	return name
}

// CleanOld removes folders under root that have not changed for longer than age.
func CleanOld(root string, age time.Duration) {
	ents, err := os.ReadDir(root)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-age)
	for _, e := range ents {
		p := filepath.Join(root, e.Name())
		newest := time.Time{}
		filepath.Walk(p, func(_ string, fi os.FileInfo, err error) error {
			if err == nil && fi.ModTime().After(newest) {
				newest = fi.ModTime()
			}
			return nil
		})
		if newest.Before(cutoff) {
			os.RemoveAll(p)
		}
	}
}
