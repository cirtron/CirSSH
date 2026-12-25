// Package settings stores the app-wide preferences in settings.json.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Settings are the user's preferences. Missing fields in the file keep their defaults.
type Settings struct {
	FontSize     int     `json:"fontSize"`     // terminal font size in px
	FontFamily   string  `json:"fontFamily"`   // "" = built-in list (Cascadia Mono, Consolas, …)
	Theme        string  `json:"theme"`        // dark | light | solarized | custom
	Scrollback   int     `json:"scrollback"`   // lines kept per terminal
	CursorBlink  bool    `json:"cursorBlink"`  // blinking cursor
	CopyOnSelect bool    `json:"copyOnSelect"` // copy to clipboard when selecting with the mouse
	Editor       string  `json:"editor"`       // program used to edit server files; "" = Notepad
	DblClickEdit bool    `json:"dblClickEdit"` // double-click a server file edits it (else downloads)
	Colors       Palette `json:"colors"`       // used when Theme is "custom"; "" = the dark theme's colour
	ColorLs      bool    `json:"colorLs"`      // turn on `ls --color` after login on Unix shells
}

// Palette holds terminal colours as "#rrggbb" (names as in xterm.js ITheme).
// The 16 basic colours are what programs such as ls use for folders, programs,
// archives, links, and for coloured text backgrounds.
type Palette struct {
	Foreground          string `json:"foreground"`
	Background          string `json:"background"`
	Cursor              string `json:"cursor"`
	SelectionBackground string `json:"selectionBackground"`
	Black               string `json:"black"`
	Red                 string `json:"red"`
	Green               string `json:"green"`
	Yellow              string `json:"yellow"`
	Blue                string `json:"blue"`
	Magenta             string `json:"magenta"`
	Cyan                string `json:"cyan"`
	White               string `json:"white"`
	BrightBlack         string `json:"brightBlack"`
	BrightRed           string `json:"brightRed"`
	BrightGreen         string `json:"brightGreen"`
	BrightYellow        string `json:"brightYellow"`
	BrightBlue          string `json:"brightBlue"`
	BrightMagenta       string `json:"brightMagenta"`
	BrightCyan          string `json:"brightCyan"`
	BrightWhite         string `json:"brightWhite"`
}

func (p *Palette) fields() []*string {
	return []*string{&p.Foreground, &p.Background, &p.Cursor, &p.SelectionBackground,
		&p.Black, &p.Red, &p.Green, &p.Yellow, &p.Blue, &p.Magenta, &p.Cyan, &p.White,
		&p.BrightBlack, &p.BrightRed, &p.BrightGreen, &p.BrightYellow, &p.BrightBlue, &p.BrightMagenta, &p.BrightCyan, &p.BrightWhite}
}

// normalize lower-cases valid "#rrggbb" values and clears anything else.
func (p Palette) normalize() Palette {
	for _, f := range p.fields() {
		v := strings.ToLower(strings.TrimSpace(*f))
		if !isHexColor(v) {
			v = ""
		}
		*f = v
	}
	return p
}

func isHexColor(v string) bool {
	if len(v) != 7 || v[0] != '#' {
		return false
	}
	for _, c := range v[1:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// Limits.
const (
	MinFont, MaxFont             = 8, 32
	MinScrollback, MaxScrollback = 500, 100000
)

// Themes lists the accepted theme names.
var Themes = []string{"dark", "light", "solarized", "custom"}

// Defaults returns the settings used when nothing is saved.
func Defaults() Settings {
	return Settings{FontSize: 14, Theme: "dark", Scrollback: 10000, CursorBlink: true, CopyOnSelect: true, DblClickEdit: true, ColorLs: true}
}

// Normalize clamps values into range and replaces unknown ones with defaults.
func (s Settings) Normalize() Settings {
	d := Defaults()
	if s.FontSize == 0 {
		s.FontSize = d.FontSize
	}
	s.FontSize = clamp(s.FontSize, MinFont, MaxFont)
	if s.Scrollback == 0 {
		s.Scrollback = d.Scrollback
	}
	s.Scrollback = clamp(s.Scrollback, MinScrollback, MaxScrollback)
	known := false
	for _, t := range Themes {
		known = known || t == s.Theme
	}
	if !known {
		s.Theme = d.Theme
	}
	s.Colors = s.Colors.normalize()
	s.FontFamily = strings.TrimSpace(s.FontFamily)
	s.Editor = strings.TrimSpace(strings.Trim(strings.TrimSpace(s.Editor), `"`))
	return s
}

func clamp(v, lo, hi int) int {
	return max(lo, min(hi, v))
}

// Load reads path. A missing file gives the defaults; an unreadable one gives
// the defaults and the error.
func Load(path string) (Settings, error) {
	s := Defaults()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return Defaults(), err
	}
	return s.Normalize(), nil
}

// Save writes s to path atomically and returns the normalized value.
func Save(path string, s Settings) (Settings, error) {
	s = s.Normalize()
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return s, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return s, err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return s, err
	}
	return s, os.Rename(tmp, path)
}
