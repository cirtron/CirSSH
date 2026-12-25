package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSnippets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snippets.json")
	s, err := OpenSnippets(path)
	if err != nil || len(s.List()) != 0 {
		t.Fatalf("open empty: %v %v", s.List(), err)
	}
	b, _ := s.Put(Snippet{Name: "beta", Command: "df -h", Run: true})
	a, _ := s.Put(Snippet{Name: "Alpha", Command: "uptime", SessionID: "s1"})
	s.Put(Snippet{Name: "gamma", Command: "ls", SessionID: "s1"})
	if b.ID == "" || a.ID == b.ID {
		t.Fatalf("ids: %q %q", a.ID, b.ID)
	}
	l := s.List()
	if len(l) != 3 || l[0].Name != "Alpha" || l[1].Name != "beta" || l[2].Name != "gamma" {
		t.Fatalf("sorted list: %+v", l)
	}

	b.Command = "df -hT"
	if _, err := s.Put(b); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(a.ID); err != nil {
		t.Fatal(err)
	}

	// Reload from disk.
	s2, err := OpenSnippets(path)
	if err != nil {
		t.Fatal(err)
	}
	l = s2.List()
	if len(l) != 2 || l[0].Command != "df -hT" || !l[0].Run || l[1].SessionID != "s1" {
		t.Fatalf("reloaded: %+v", l)
	}

	if n, err := s2.DeleteForSession("s1"); n != 1 || err != nil {
		t.Fatalf("DeleteForSession = %d, %v", n, err)
	}
	if n, _ := s2.DeleteForSession(""); n != 0 {
		t.Fatal("empty session id must not delete global snippets")
	}
	if l = s2.List(); len(l) != 1 || l[0].Name != "beta" {
		t.Fatalf("after DeleteForSession: %+v", l)
	}
}

func TestSnippetsBadFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "snippets.json")
	os.WriteFile(path, []byte("{nope"), 0o600)
	s, err := OpenSnippets(path)
	if err == nil || s == nil || len(s.List()) != 0 {
		t.Fatalf("bad file: %v", err)
	}
}
