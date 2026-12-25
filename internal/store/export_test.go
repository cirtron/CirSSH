package store

import (
	"strings"
	"testing"
	"time"
)

func TestExportRoundTrip(t *testing.T) {
	in := []Session{
		{ID: "a", Name: "web1", Folder: "Prod", Host: "10.0.0.11", Port: 22, User: "deploy", AuthType: "key",
			KeyPath: `C:\keys\id.ppk`, PasswordEnc: "dpapi:secret", PassphraseEnc: "dpapi:secret2", KeepAlive: 30,
			Forwards: []Forward{{Type: "L", BindAddr: "127.0.0.1", BindPort: 8080, DestHost: "localhost", DestPort: 80}}},
		{ID: "b", Name: "db1", Host: "10.0.0.12", Port: 2222, AuthType: "password"},
	}
	b, err := Export(in, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"secret", "dpapi", `"id"`, "passwordEnc"} {
		if strings.Contains(string(b), leak) {
			t.Fatalf("export contains %q:\n%s", leak, b)
		}
	}
	out, skipped, err := ParseExport(b)
	if err != nil || len(skipped) != 0 || len(out) != 2 {
		t.Fatalf("%v %v %v", out, skipped, err)
	}
	want := in[0]
	want.ID, want.PasswordEnc, want.PassphraseEnc = "", "", ""
	got := out[0]
	if got.Name != want.Name || got.Folder != want.Folder || got.Host != want.Host || got.Port != want.Port ||
		got.User != want.User || got.AuthType != want.AuthType || got.KeyPath != want.KeyPath ||
		got.KeepAlive != want.KeepAlive || len(got.Forwards) != 1 || got.Forwards[0] != want.Forwards[0] {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if out[1].Port != 2222 || out[1].ID != "" {
		t.Fatalf("second %+v", out[1])
	}
}

func TestParseExportTidiesAndRejects(t *testing.T) {
	out, skipped, err := ParseExport([]byte(`{"format":"cirssh-sessions","version":1,"sessions":[
		{"name":"","host":" h1 ","user":"bob","port":0,"authType":"weird","keepAlive":-5,
		 "forwards":[{"type":"X","bindPort":1,"destHost":"a","destPort":1},{"type":"R","bindPort":9000,"destHost":"b","destPort":22}]},
		{"name":"nohost","host":""}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || len(skipped) != 1 || !strings.Contains(skipped[0], "nohost") {
		t.Fatalf("%+v %v", out, skipped)
	}
	s := out[0]
	if s.Name != "bob@h1" || s.Host != "h1" || s.Port != 22 || s.AuthType != "auto" || s.KeepAlive != 0 ||
		len(s.Forwards) != 1 || s.Forwards[0].Type != "R" {
		t.Fatalf("tidy %+v", s)
	}

	for _, bad := range []string{`{bad`, `{"format":"other","sessions":[]}`, `[]`} {
		if _, _, err := ParseExport([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	if _, _, err := ParseExport([]byte(`{"format":"cirssh-sessions","version":2,"sessions":[]}`)); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Fatalf("newer version: %v", err)
	}
}

func TestSameTarget(t *testing.T) {
	a := Session{Name: "Web", Host: "Example.com", Port: 22, User: "u"}
	b := Session{Name: "web", Host: "example.com", Port: 22, User: "u", Folder: "other"}
	if !SameTarget(a, b) {
		t.Fatal("case-insensitive name/host should match")
	}
	b.Port = 2222
	if SameTarget(a, b) {
		t.Fatal("different port matched")
	}
}
