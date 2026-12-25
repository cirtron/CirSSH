package settings

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadSave(t *testing.T) {
	p := filepath.Join(t.TempDir(), "settings.json")
	s, err := Load(p)
	if err != nil || s != Defaults() {
		t.Fatalf("missing file: %+v %v", s, err)
	}
	s.FontSize, s.Theme, s.Editor, s.DblClickEdit = 99, "nope", ` "C:\Program Files\x.exe" `, false
	got, err := Save(p, s)
	if err != nil {
		t.Fatal(err)
	}
	if got.FontSize != MaxFont || got.Theme != "dark" || got.Editor != `C:\Program Files\x.exe` || got.DblClickEdit {
		t.Fatalf("normalize: %+v", got)
	}
	back, err := Load(p)
	if err != nil || back != got {
		t.Fatalf("round trip: %+v %v", back, err)
	}

	// Fields missing from the file keep their defaults.
	if err := os.WriteFile(p, []byte(`{"fontSize": 18}`), 0o600); err != nil {
		t.Fatal(err)
	}
	back, _ = Load(p)
	want := Defaults()
	want.FontSize = 18
	if back != want {
		t.Fatalf("partial file: %+v", back)
	}

	if err := os.WriteFile(p, []byte(`{bad`), 0o600); err != nil {
		t.Fatal(err)
	}
	if back, err = Load(p); err == nil || back != Defaults() {
		t.Fatalf("bad file: %+v %v", back, err)
	}
}

func TestPalette(t *testing.T) {
	s := Defaults()
	s.Theme = "custom"
	s.Colors.Background = " #1A2B3C "
	s.Colors.Blue = "blue"
	s.Colors.Red = "#12345"
	s.Colors.Green = "#00ff00"
	got := s.Normalize()
	if got.Theme != "custom" || got.Colors.Background != "#1a2b3c" || got.Colors.Blue != "" || got.Colors.Red != "" || got.Colors.Green != "#00ff00" {
		t.Fatalf("palette: %+v", got.Colors)
	}
	if !Defaults().ColorLs {
		t.Fatal("ColorLs should default to on")
	}
	// Older settings files have no colorLs: the default applies.
	p := filepath.Join(t.TempDir(), "settings.json")
	os.WriteFile(p, []byte(`{"theme":"light"}`), 0o600)
	if back, _ := Load(p); !back.ColorLs || back.Theme != "light" {
		t.Fatalf("old file: %+v", back)
	}
}
