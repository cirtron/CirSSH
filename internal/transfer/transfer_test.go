package transfer_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"cirssh/internal/sshconn"
	"cirssh/internal/testsrv"
	"cirssh/internal/transfer"
)

func connect(t *testing.T) *transfer.Remote {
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
	t.Cleanup(func() { r.Close(); res.Client.Close() })
	return r
}

func write(t *testing.T, p string, n int) {
	t.Helper()
	os.MkdirAll(filepath.Dir(p), 0o755)
	b := make([]byte, n)
	rand.Read(b)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func sameTree(t *testing.T, a, b string) {
	t.Helper()
	n := 0
	filepath.Walk(a, func(p string, fi os.FileInfo, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		rel, _ := filepath.Rel(a, p)
		q := filepath.Join(b, rel)
		gi, err := os.Stat(q)
		if err != nil {
			t.Fatalf("missing %s", q)
		}
		if fi.IsDir() != gi.IsDir() {
			t.Fatalf("type mismatch %s", rel)
		}
		if !fi.IsDir() {
			x, _ := os.ReadFile(p)
			y, _ := os.ReadFile(q)
			if !bytes.Equal(x, y) {
				t.Fatalf("content differs: %s", rel)
			}
			if fi.ModTime().Unix() != gi.ModTime().Unix() { // SFTP keeps whole seconds
				t.Fatalf("mtime not preserved: %s", rel)
			}
			n++
		}
		return nil
	})
	if n == 0 {
		t.Fatal("no files compared")
	}
}

func TestUploadDownloadTree(t *testing.T) {
	r := connect(t)
	src := filepath.Join(t.TempDir(), "proj")
	write(t, filepath.Join(src, "a.bin"), 3<<20)
	write(t, filepath.Join(src, "empty.txt"), 0)
	write(t, filepath.Join(src, "sub", "deep", "b.bin"), 70000)
	os.MkdirAll(filepath.Join(src, "emptydir"), 0o755)

	remoteDir := t.TempDir() // served by the in-process SFTP server
	var updates atomic.Int64
	m := transfer.NewManager(r.C, 2, func(transfer.Job) { updates.Add(1) }, nil)
	ids := m.Upload([]string{src}, remoteDir)
	j := m.Wait(ids[0])
	if j.State != "done" || j.Files != 3 || j.FilesDone != 3 || j.Done != j.Total {
		t.Fatalf("upload: %+v", j)
	}
	sameTree(t, src, filepath.Join(remoteDir, "proj"))

	// Listing through SFTP.
	l, err := r.List(filepath.Join(remoteDir, "proj"))
	if err != nil {
		t.Fatal(err)
	}
	if len(l.Entries) != 4 || !l.Entries[0].IsDir || l.Parent != remoteDir {
		t.Fatalf("listing %+v", l)
	}

	back := t.TempDir()
	ids = m.Download([]string{filepath.Join(remoteDir, "proj")}, back)
	if j := m.Wait(ids[0]); j.State != "done" {
		t.Fatalf("download: %+v", j)
	}
	sameTree(t, src, filepath.Join(back, "proj"))
	if updates.Load() < 4 {
		t.Fatalf("too few progress updates: %d", updates.Load())
	}
}

func TestConflictSkipAndOverwrite(t *testing.T) {
	r := connect(t)
	src := t.TempDir()
	write(t, filepath.Join(src, "f.txt"), 100)
	dst := t.TempDir()
	os.WriteFile(filepath.Join(dst, "f.txt"), []byte("old"), 0o644)

	answer := transfer.Skip
	asked := 0
	m := transfer.NewManager(r.C, 1, nil, func(j transfer.Job, d string, s, ds int64) transfer.Decision {
		asked++
		if ds != 3 || s != 100 {
			t.Errorf("sizes %d %d", s, ds)
		}
		return answer
	})
	j := m.Wait(m.Upload([]string{filepath.Join(src, "f.txt")}, dst)[0])
	if b, _ := os.ReadFile(filepath.Join(dst, "f.txt")); string(b) != "old" || j.Skipped != 1 || j.State != "done" {
		t.Fatalf("skip failed: %+v", j)
	}
	answer = transfer.Overwrite
	m.Wait(m.Upload([]string{filepath.Join(src, "f.txt")}, dst)[0])
	if fi, _ := os.Stat(filepath.Join(dst, "f.txt")); fi.Size() != 100 || asked != 2 {
		t.Fatalf("overwrite failed (asked %d)", asked)
	}
}

func TestCancel(t *testing.T) {
	r := connect(t)
	src := t.TempDir()
	write(t, filepath.Join(src, "big.bin"), 64<<20)
	dst := t.TempDir()
	var m *transfer.Manager
	m = transfer.NewManager(r.C, 1, func(j transfer.Job) {
		if j.State == "running" && j.Done > 0 {
			m.Cancel(j.ID) // mid-copy
		}
	}, nil)
	m.ProgressInterval = 0
	j := m.Wait(m.Upload([]string{filepath.Join(src, "big.bin")}, dst)[0])
	if j.State != "canceled" {
		t.Fatalf("state %s err %s", j.State, j.Error)
	}
	if _, err := os.Stat(filepath.Join(dst, "big.bin")); err == nil {
		t.Fatal("partial file left behind")
	}
}

func TestRemoteOps(t *testing.T) {
	r := connect(t)
	d := t.TempDir()
	if err := r.Mkdir(filepath.Join(d, "x", "y")); err != nil {
		t.Fatal(err)
	}
	if err := r.Rename(filepath.Join(d, "x"), filepath.Join(d, "z")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d, "z", "y", "f"), 10)
	if err := r.Chmod(filepath.Join(d, "z", "y", "f"), "600"); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Join(d, "z", "y", "f")); fi.Mode().Perm() != 0o600 {
		t.Fatalf("chmod: %v", fi.Mode())
	}
	if err := r.Remove([]string{filepath.Join(d, "z")}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d, "z")); err == nil {
		t.Fatal("not removed")
	}
	if h, err := r.Home(); err != nil || !strings.HasPrefix(h, "/") {
		t.Fatalf("home %q %v", h, err)
	}
}
