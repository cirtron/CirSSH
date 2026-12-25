package ai

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"cirssh/internal/secret"
	"cirssh/internal/store"
)

// Provider kinds.
const (
	KindClaude = "claude" // Anthropic Claude API
	KindOpenAI = "openai" // any OpenAI-compatible chat/completions API (Ollama, DeepSeek, OpenAI, vLLM…)
	// KindClaudeCode runs the user's installed Claude Code (logged in with a
	// Claude subscription) in the background: no API key.
	KindClaudeCode = "claude-code"
)

// Where AI commands run.
const (
	ModeChannel  = "channel"  // a separate SSH channel; output shown in the AI panel
	ModeTerminal = "terminal" // typed into the visible terminal
)

// ProviderConfig is one AI server. KeyEnc never leaves the Go side.
type ProviderConfig struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	BaseURL string `json:"baseUrl"` // "" = https://api.anthropic.com for Claude
	Model   string `json:"model"`
	Program string `json:"program,omitempty"` // Claude Code: path to claude.exe ("" = find it)
	KeyEnc  string `json:"keyEnc,omitempty"`
	HasKey  bool   `json:"hasKey"` // for the UI
}

// Config is stored in ai.json.
type Config struct {
	Providers    []ProviderConfig `json:"providers"`
	Default      string           `json:"default"`      // provider id
	AutoReadOnly bool             `json:"autoReadOnly"` // run read-only commands without asking
	TimeoutSec   int              `json:"timeoutSec"`   // default command timeout
	Mode         string           `json:"mode"`         // ModeChannel | ModeTerminal (default for new tabs)
}

// DefaultConfig is used when ai.json does not exist.
func DefaultConfig() Config {
	return Config{Providers: []ProviderConfig{}, AutoReadOnly: true, TimeoutSec: 120, Mode: ModeChannel}
}

func (c Config) normalize() Config {
	if c.Providers == nil {
		c.Providers = []ProviderConfig{}
	}
	if c.TimeoutSec <= 0 {
		c.TimeoutSec = 120
	}
	c.TimeoutSec = min(c.TimeoutSec, int(MaxTimout.Seconds()))
	if c.Mode != ModeTerminal {
		c.Mode = ModeChannel
	}
	found := false
	for i := range c.Providers {
		p := &c.Providers[i]
		p.Name = strings.TrimSpace(p.Name)
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.Model = strings.TrimSpace(p.Model)
		p.Program = strings.Trim(strings.TrimSpace(p.Program), `"`)
		switch p.Kind {
		case KindOpenAI:
		case KindClaudeCode:
			p.BaseURL, p.KeyEnc = "", "" // logs in by itself
		default:
			p.Kind = KindClaude
		}
		if p.Kind != KindClaudeCode {
			p.Program = ""
		}
		if p.Kind == KindClaude && p.Model == "" {
			p.Model = DefaultClaudeModel
		}
		p.HasKey = p.KeyEnc != ""
		found = found || p.ID == c.Default
	}
	if !found {
		c.Default = ""
		if len(c.Providers) > 0 {
			c.Default = c.Providers[0].ID
		}
	}
	return c
}

// LoadConfig reads ai.json (defaults if missing).
func LoadConfig(path string) (Config, error) {
	c := DefaultConfig()
	b, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return DefaultConfig(), err
	}
	return c.normalize(), nil
}

// Public returns the config without encrypted keys, for the UI.
func (c Config) Public() Config {
	out := c
	out.Providers = make([]ProviderConfig, len(c.Providers))
	for i, p := range c.Providers {
		p.HasKey = p.KeyEnc != ""
		p.KeyEnc = ""
		out.Providers[i] = p
	}
	return out
}

// Merge applies a config edited in the UI to the stored one. Encrypted keys
// are kept unless newKeys (by the provider's id as sent from the UI) gives a
// new key ("" keeps it, "-" removes it). Providers new in the UI carry a
// temporary id starting with "new" (or none) and get a real one; Default may
// name such a temporary id.
func Merge(old, edited Config, newKeys map[string]string) (Config, error) {
	byID := map[string]ProviderConfig{}
	for _, p := range old.Providers {
		byID[p.ID] = p
	}
	out := edited
	out.Providers = make([]ProviderConfig, 0, len(edited.Providers))
	for _, p := range edited.Providers {
		uiID := p.ID
		if _, known := byID[p.ID]; !known || p.ID == "" || strings.HasPrefix(p.ID, "new") {
			p.ID = store.NewID()
			if edited.Default == uiID {
				out.Default = p.ID
			}
		}
		p.KeyEnc = byID[p.ID].KeyEnc
		switch k := strings.TrimSpace(newKeys[uiID]); k {
		case "":
		case "-":
			p.KeyEnc = ""
		default:
			enc, err := secret.Encrypt(k)
			if err != nil {
				return old, err
			}
			p.KeyEnc = enc
		}
		out.Providers = append(out.Providers, p)
	}
	return out.normalize(), nil
}

// SaveConfig writes ai.json atomically.
func SaveConfig(path string, c Config) error {
	b, err := json.MarshalIndent(c.normalize(), "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Provider returns the provider with the given id ("" = default) and its key.
func (c Config) Provider(id string) (ProviderConfig, string, error) {
	if id == "" {
		id = c.Default
	}
	for _, p := range c.Providers {
		if p.ID == id {
			key, err := secret.Decrypt(p.KeyEnc)
			if err != nil {
				return p, "", errors.New("the saved API key cannot be read on this PC; enter it again in Settings → AI")
			}
			if key == "" && p.Kind == KindClaude {
				return p, "", errors.New("no API key for " + p.Name + ": add it in Settings → AI")
			}
			return p, key, nil
		}
	}
	return ProviderConfig{}, "", errors.New("no AI server set up yet: add one in Settings → AI")
}
