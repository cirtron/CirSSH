package store

import (
	"path/filepath"
	"testing"
)

func TestStoreRoundTrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "sessions.json")
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	a, err := s.Put(Session{Name: "b-srv", Host: "h1", Port: 22, User: "u",
		Forwards: []Forward{{Type: "L", BindAddr: "127.0.0.1", BindPort: 8080, DestHost: "localhost", DestPort: 80}}})
	if err != nil || a.ID == "" {
		t.Fatalf("put: %v %q", err, a.ID)
	}
	if _, err := s.Put(Session{Name: "a-srv", Host: "h2"}); err != nil {
		t.Fatal(err)
	}
	a.Host = "h1-changed"
	if _, err := s.Put(a); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	l := s2.List()
	if len(l) != 2 || l[0].Name != "a-srv" || l[1].Host != "h1-changed" || len(l[1].Forwards) != 1 {
		t.Fatalf("unexpected list %+v", l)
	}
	if err := s2.Delete(a.ID); err != nil {
		t.Fatal(err)
	}
	s3, _ := Open(p)
	if len(s3.List()) != 1 {
		t.Fatalf("delete not persisted")
	}
	if _, ok := s3.Get(a.ID); ok {
		t.Fatal("deleted session still found")
	}
}
