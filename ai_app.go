package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"cirssh/internal/ai"
)

// ───────────────────────────── AI assistant ─────────────────────────────

// AIConfig returns the AI settings (API keys are never sent to the UI).
func (a *App) AIConfig() ai.Config {
	a.aiMu.Lock()
	defer a.aiMu.Unlock()
	return a.aiCfg.Public()
}

// SaveAIConfig stores the AI settings. newKeys holds keys typed in the UI, by
// provider id ("" keeps the saved key, "-" removes it).
func (a *App) SaveAIConfig(cfg ai.Config, newKeys map[string]string) (ai.Config, error) {
	a.aiMu.Lock()
	defer a.aiMu.Unlock()
	merged, err := ai.Merge(a.aiCfg, cfg, newKeys)
	if err != nil {
		return a.aiCfg.Public(), err
	}
	if err := ai.SaveConfig(filepath.Join(a.dataDir, "ai.json"), merged); err != nil {
		return a.aiCfg.Public(), err
	}
	a.aiCfg = merged
	return merged.Public(), nil
}

// providerFor returns a provider as edited in the UI, with the typed key or
// else the saved one.
func (a *App) providerFor(p ai.ProviderConfig, key string) (ai.ProviderConfig, string, error) {
	key = strings.TrimSpace(key)
	if p.Kind == ai.KindClaudeCode { // logs in by itself: no key, no URL
		_, err := ai.FindClaudeCode(p.Program)
		return p, "", err
	}
	a.aiMu.Lock()
	cfg := a.aiCfg
	a.aiMu.Unlock()
	if key == "" && p.ID != "" {
		if _, saved, err := cfg.Provider(p.ID); err == nil {
			key = saved
		}
	}
	if p.Kind == ai.KindClaude && key == "" {
		return p, "", errors.New("enter the API key first")
	}
	if p.Kind == ai.KindOpenAI && p.BaseURL == "" {
		return p, "", errors.New("enter the server URL first (e.g. http://ollama-host:11434/v1)")
	}
	if p.Kind == ai.KindClaude && p.Model == "" {
		p.Model = ai.DefaultClaudeModel
	}
	return p, key, nil
}

// TestAIProvider sends a tiny request and returns the model's reply.
func (a *App) TestAIProvider(p ai.ProviderConfig, key string) (string, error) {
	p, key, err := a.providerFor(p, key)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	status := ""
	if p.Kind == ai.KindClaudeCode {
		prog, _ := ai.FindClaudeCode(p.Program)
		if status, err = ai.ClaudeCodeStatus(ctx, prog); err != nil {
			return "", err
		}
		status += "\n"
	} else if p.Model == "" {
		return "", errors.New("choose a model first")
	}
	conv, err := ai.NewConversation(p, key, "You are a connection test. Reply with one short sentence.", nil)
	if err != nil {
		return "", err
	}
	defer ai.CloseConv(conv)
	t, err := conv.Send(ctx, nil, "Say hello and name the model you are.", nil)
	if err != nil {
		return "", err
	}
	return status + strings.TrimSpace(t.Text), nil
}

// ListAIModels lists the models a provider offers.
func (a *App) ListAIModels(p ai.ProviderConfig, key string) ([]string, error) {
	p, key, err := a.providerFor(p, key)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(a.ctx, 30*time.Second)
	defer cancel()
	return ai.ListModels(ctx, p, key)
}

// agent returns the tab's AI assistant, creating it on first use.
func (a *App) agent(tabID string) (*ai.Agent, error) {
	c, err := a.get(tabID)
	if err != nil {
		return nil, err
	}
	c.aiMu.Lock()
	defer c.aiMu.Unlock()
	if c.ai != nil {
		return c.ai, nil
	}
	c.aiCh = &ai.Channel{Client: c.client, AskSudo: func(ctx context.Context) (string, bool) {
		ans := a.ask(ctx, Prompt{ConnID: tabID, Kind: "secret", Title: "sudo password",
			Message: fmt.Sprintf("The AI wants to run a command with sudo on %s. Enter your sudo password. "+
				"It is kept in memory for this connection only and is never sent to the AI.", c.title)})
		return ans.Value, ans.OK
	}}
	h := ai.Host{Ch: c.aiCh}
	if c.remote != nil {
		h.Files = &ai.Files{SFTP: c.remote.C, Ch: c.aiCh}
	} else {
		h.Files = &ai.Files{Ch: c.aiCh}
	}
	if c.shell != nil {
		h.Term = c.shell
	}
	a.aiMu.Lock()
	mode := a.aiCfg.Mode
	a.aiMu.Unlock()
	c.ai = ai.NewAgent(h, mode, func(e ai.Event) { a.emit("ai:event", tabID, e) })
	return c.ai, nil
}

// AIState is the tab's assistant state for the panel.
type AIState struct {
	Mode string `json:"mode"`
	Busy bool   `json:"busy"`
}

// AIGetState returns where commands run and whether the AI is working.
func (a *App) AIGetState(tabID string) (AIState, error) {
	ag, err := a.agent(tabID)
	if err != nil {
		return AIState{}, err
	}
	return AIState{Mode: ag.Mode(), Busy: ag.Busy()}, nil
}

// AIAsk sends a message to the tab's AI assistant. attach is optional
// terminal text the user chose to include.
func (a *App) AIAsk(tabID, providerID, text, attach string) error {
	text = strings.TrimSpace(text)
	if text == "" && attach == "" {
		return errors.New("type a message first")
	}
	ag, err := a.agent(tabID)
	if err != nil {
		return err
	}
	a.aiMu.Lock()
	cfg := a.aiCfg
	a.aiMu.Unlock()
	p, key, err := cfg.Provider(providerID)
	if err != nil {
		return err
	}
	if attach = strings.TrimSpace(attach); attach != "" {
		text += "\n\nWhat my terminal shows (last lines):\n```\n" + ai.StripANSI(attach) + "\n```"
	}
	opts := ai.Options{AutoReadOnly: cfg.AutoReadOnly, Timeout: time.Duration(cfg.TimeoutSec) * time.Second}
	return ag.Ask(p.ID, text, opts, func(system string, tools []ai.ToolSpec) (ai.Conversation, error) {
		return ai.NewConversation(p, key, system, tools)
	})
}

// AIAnswer approves (optionally edited) or declines a waiting step.
func (a *App) AIAnswer(tabID, stepID string, ans ai.Answer) error {
	ag, err := a.agent(tabID)
	if err != nil {
		return err
	}
	return ag.Answer(stepID, ans)
}

// AIStop stops the tab's AI request and any command it is running.
func (a *App) AIStop(tabID string) {
	if ag, err := a.agent(tabID); err == nil {
		ag.Stop()
	}
}

// AIReset starts a new conversation.
func (a *App) AIReset(tabID string) {
	if ag, err := a.agent(tabID); err == nil {
		ag.Reset()
	}
}

// AISetMode chooses where the tab's AI commands run: "channel" or "terminal".
func (a *App) AISetMode(tabID, mode string) error {
	ag, err := a.agent(tabID)
	if err != nil {
		return err
	}
	ag.SetMode(mode)
	return nil
}
