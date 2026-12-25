package edit_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"cirssh/internal/edit"
	"cirssh/internal/sshconn"
	"cirssh/internal/testsrv"
	"cirssh/internal/transfer"
)

type rec struct {
	mu      sync.Mutex
	events  []edit.Event
	opened  []string
	confirm atomic.Bool
	asked   atomic.Int32
}

func (r *rec) last() edit.Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.events) == 0 {
		return edit.Event{}
	}
	return r.events[len(r.events)-1]
}

func (r *rec) count(state string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, e := range r.events {
		if e.State == state {
			n++
		}
	}
	return n
}

func setup(t *testing.T) (*edit.Manager, *rec) {
	t.Helper()
	s := testsrv.Start(t)
	res, err := sshconn.Dial(context.Background(), sshconn.Config{
		Host: s.Host, Port: s.Port, User: "u", Password: "secret",
		KnownHostsPath: filepath.Join(t.TempDir(), "kh"),
	}, &testsrv.Prompter{TrustHost: true})
	if err != nil {
		t.Fatal(err)
	}
	r, err := transfer.NewRemote(res.Client)
	if err != nil {
		t.Fatal(err)
	}
	rc := &rec{}
	m := edit.NewManager(r.C, t.TempDir(),
		func(local string) error {
			rc.mu.Lock()
			rc.opened = append(rc.opened, local)
			rc.mu.Unlock()
			return nil
		},
		func(e edit.Event) {
			rc.mu.Lock()
			rc.events = append(rc.events, e)
			rc.mu.Unlock()
		},
		func(string) bool { rc.asked.Add(1); return rc.confirm.Load() })
	m.Interval = 20 * time.Millisecond
	t.Cleanup(func() { m.Close(); m.Wait(); r.Close(); res.Client.Close() })
	return m, rc
}

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 250; i++ {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// save writes like an editor and moves the mtime on, as a later save would.
func save(t *testing.T, p, s string, age time.Duration) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
	mt := time.Now().Add(age)
	os.Chtimes(p, mt, mt)
}

func TestEditUploadsOnSave(t *testing.T) {
	m, rc := setup(t)
	remote := filepath.Join(t.TempDir(), "app.conf")
	if err := os.WriteFile(remote, []byte("port=80\n"), 0o640); err != nil {
		t.Fatal(err)
	}

	if err := m.Edit(remote); err != nil {
		t.Fatal(err)
	}
	local := rc.opened[0]
	if filepath.Base(local) != "app.conf" || read(t, local) != "port=80\n" {
		t.Fatalf("local copy %s = %q", local, read(t, local))
	}

	save(t, local, "port=8080\n", time.Second)
	waitFor(t, "upload", func() bool { return rc.count("uploaded") == 1 })
	if got := read(t, remote); got != "port=8080\n" {
		t.Fatalf("server file = %q", got)
	}
	if fi, _ := os.Stat(remote); fi.Mode().Perm() != 0o640 {
		t.Fatalf("permissions changed to %v", fi.Mode().Perm())
	}

	// A second save uploads again; editing again reuses the same copy.
	save(t, local, "port=9090\n", 2*time.Second)
	waitFor(t, "second upload", func() bool { return rc.count("uploaded") == 2 })
	if got := read(t, remote); got != "port=9090\n" {
		t.Fatalf("server file = %q", got)
	}
	if err := m.Edit(remote); err != nil {
		t.Fatal(err)
	}
	if len(rc.opened) != 2 || rc.opened[1] != local || rc.count("opened") != 1 {
		t.Fatalf("reopen: %v, %d opened events", rc.opened, rc.count("opened"))
	}
	if rc.asked.Load() != 0 {
		t.Fatal("asked to confirm although the server file did not change")
	}
	if ed := m.Editing(); len(ed) != 1 || ed[0] != remote {
		t.Fatalf("editing = %v", ed)
	}
}

func TestEditServerChanged(t *testing.T) {
	m, rc := setup(t)
	remote := filepath.Join(t.TempDir(), "notes.txt")
	os.WriteFile(remote, []byte("v1"), 0o644)
	if err := m.Edit(remote); err != nil {
		t.Fatal(err)
	}
	local := rc.opened[0]

	// Someone else changes the server file, then the user saves: declined.
	save(t, remote, "theirs", 5*time.Second)
	save(t, local, "mine", time.Second)
	waitFor(t, "skip", func() bool { return rc.count("skipped") == 1 })
	if read(t, remote) != "theirs" || rc.asked.Load() != 1 {
		t.Fatalf("server = %q, asked %d", read(t, remote), rc.asked.Load())
	}

	// Saving again and accepting overwrites it.
	rc.confirm.Store(true)
	save(t, local, "mine again", 2*time.Second)
	waitFor(t, "upload", func() bool { return rc.count("uploaded") == 1 })
	if read(t, remote) != "mine again" || rc.asked.Load() != 2 {
		t.Fatalf("server = %q, asked %d", read(t, remote), rc.asked.Load())
	}
}

func TestEditRefusals(t *testing.T) {
	m, rc := setup(t)
	dir := t.TempDir()
	if err := m.Edit(dir); err == nil || !strings.Contains(err.Error(), "folder") {
		t.Fatalf("folder: %v", err)
	}
	if err := m.Edit(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("missing file accepted")
	}
	big := filepath.Join(dir, "big.bin")
	os.WriteFile(big, make([]byte, 2048), 0o644)
	m.MaxSize = 1024
	if err := m.Edit(big); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("big: %v", err)
	}
	if len(rc.opened) != 0 {
		t.Fatal("editor opened for a refused file")
	}
	m.Close()
	if err := m.Edit(big); err == nil {
		t.Fatal("edit after close accepted")
	}
}

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"nginx.conf": "nginx.conf", `a:b*c?.txt`: "a_b_c_.txt", "con.txt": "_con.txt",
		"trailing. ": "trailing", "": "file",
	} {
		if got := edit.SafeName(in); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanOld(t *testing.T) {
	root := t.TempDir()
	old, fresh := filepath.Join(root, "old"), filepath.Join(root, "fresh")
	os.MkdirAll(old, 0o700)
	os.MkdirAll(fresh, 0o700)
	os.WriteFile(filepath.Join(old, "f"), nil, 0o600)
	os.WriteFile(filepath.Join(fresh, "f"), nil, 0o600)
	past := time.Now().Add(-10 * 24 * time.Hour)
	os.Chtimes(filepath.Join(old, "f"), past, past)
	os.Chtimes(old, past, past)
	edit.CleanOld(root, 7*24*time.Hour)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("old folder kept")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("fresh folder removed")
	}
}
