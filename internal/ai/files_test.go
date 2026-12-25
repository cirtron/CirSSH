package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"

	"cirssh/internal/testsrv"
)

func TestFiles(t *testing.T) {
	srv := testsrv.Start(t)
	ch := dial(t, srv)
	sc, err := sftp.NewClient(ch.Client)
	if err != nil {
		t.Fatal(err)
	}
	defer sc.Close()
	f := &Files{SFTP: sc, Ch: ch}
	ctx := context.Background()
	dir := t.TempDir()
	p := filepath.Join(dir, "app.conf")
	os.WriteFile(p, []byte("a=1\nb=2\n"), 0o640)

	if s, err := f.Read(p, 0); err != nil || s != "a=1\nb=2\n" {
		t.Fatalf("read: %q %v", s, err)
	}
	if s, _ := f.Read(p, 3); !strings.HasPrefix(s, "a=1\n…") {
		t.Fatalf("read limit: %q", s)
	}
	os.WriteFile(filepath.Join(dir, "bin"), []byte{1, 0, 2}, 0o644)
	if _, err := f.Read(filepath.Join(dir, "bin"), 0); err == nil {
		t.Fatal("binary read accepted")
	}

	bak, err := f.Write(ctx, p, "a=1\nb=3\n")
	if err != nil || !strings.Contains(bak, ".cirssh-bak-") {
		t.Fatalf("write: %q %v", bak, err)
	}
	if b, _ := os.ReadFile(p); string(b) != "a=1\nb=3\n" {
		t.Fatalf("content: %q", b)
	}
	if b, _ := os.ReadFile(bak); string(b) != "a=1\nb=2\n" {
		t.Fatalf("backup: %q", b)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o640 {
		t.Fatalf("mode changed: %v", st.Mode())
	}

	// New file: no backup.
	np := filepath.Join(dir, "new.txt")
	if bak, err := f.Write(ctx, np, "x"); err != nil || bak != "" {
		t.Fatalf("new file: %q %v", bak, err)
	}

	// A file the login user may not write → the sudo path is used. The fake sudo
	// runs as the same user, so the copy into place still fails, but only there.
	if os.Getuid() == 0 {
		t.Skip("running as root: permissions are not enforced")
	}
	srv.Env = fakeSudo(t, true)
	ro := filepath.Join(dir, "ro.conf")
	os.WriteFile(ro, []byte("old\n"), 0o444)
	_, err = f.Write(ctx, ro, "new\n")
	if err == nil || !strings.Contains(err.Error(), "write with sudo failed") {
		t.Fatalf("sudo path not used: %v", err)
	}
	if m, _ := filepath.Glob(ro + ".cirssh-bak-*"); len(m) != 1 { // made by "cp -p" in the sudo script
		t.Fatalf("backups: %v", m)
	}
	if m, _ := filepath.Glob("/tmp/cirssh-*"); len(m) != 0 {
		t.Logf("note: temp files present: %v", m)
	}
}

func TestDiff(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n"
	b := "1\n2\n3\n4\n5\nsix\n7\n8\n9\n10\n"
	d := Diff(a, b)
	if !strings.Contains(d, "- 6\n+ six\n") || strings.Contains(d, "  1\n") || !strings.Contains(d, "  3\n") {
		t.Fatalf("diff:\n%s", d)
	}
	if Diff(a, a) != "" {
		t.Fatal("equal files must give no diff")
	}
	if d := Diff("", "new\n"); !strings.HasPrefix(d, "+ new") {
		t.Fatalf("new file diff: %q", d)
	}
}
