package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"cirssh/internal/store"
)

// OpenAI-compatible chat/completions (Ollama, DeepSeek, OpenAI, vLLM, LM Studio…).

type oaMessage struct {
	Role       string       `json:"role"`
	Content    *string      `json:"content"`
	ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
	ToolCallID string       `json:"tool_call_id,omitempty"`
}

type oaToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"` // a JSON string; some servers send an object
	} `json:"function"`
}

type oaConv struct {
	p        ProviderConfig
	key      string
	tools    []map[string]any
	messages []oaMessage
}

func strp(s string) *string { return &s }

func newOpenAI(p ProviderConfig, key, system string, specs []ToolSpec) *oaConv {
	c := &oaConv{p: p, key: key, messages: []oaMessage{{Role: "system", Content: strp(system)}}}
	for _, s := range specs {
		c.tools = append(c.tools, map[string]any{
			"type":     "function",
			"function": map[string]any{"name": s.Name, "description": s.Description, "parameters": schema(s.Properties)},
		})
	}
	return c
}

func (c *oaConv) Send(ctx context.Context, results []ToolResult, text string, onText func(string)) (Turn, error) {
	n := len(c.messages)
	for _, r := range results {
		content := r.Content
		if r.IsError {
			content = "ERROR: " + content
		}
		c.messages = append(c.messages, oaMessage{Role: "tool", ToolCallID: r.ID, Content: strp(content)})
	}
	if text != "" {
		c.messages = append(c.messages, oaMessage{Role: "user", Content: strp(text)})
	}
	t, err := c.turn(ctx)
	if err != nil {
		c.messages = c.messages[:n] // failed: the caller may send the same again
	}
	return t, err
}

func (c *oaConv) post(ctx context.Context, path string, body any, out any) error {
	var rd io.Reader
	method := http.MethodGet
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(c.p.BaseURL, "/")+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(string(b))
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
			msg = e.Error.Message
		}
		return fmt.Errorf("%s: %s", resp.Status, truncate(msg, 400))
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("unexpected reply from %s: %w", c.p.BaseURL, err)
	}
	return nil
}

func (c *oaConv) turn(ctx context.Context) (Turn, error) {
	if c.p.BaseURL == "" {
		return Turn{}, fmt.Errorf("no base URL for %s (e.g. http://ollama-host:11434/v1)", c.p.Name)
	}
	req := map[string]any{"model": c.p.Model, "messages": c.messages, "tools": c.tools}
	var resp struct {
		Choices []struct {
			Message      oaMessage `json:"message"`
			FinishReason string    `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.post(ctx, "/chat/completions", req, &resp); err != nil {
		return Turn{}, err
	}
	if len(resp.Choices) == 0 {
		return Turn{}, fmt.Errorf("empty reply from %s", c.p.BaseURL)
	}
	m := resp.Choices[0].Message
	m.Role = "assistant"
	t := Turn{InputTokens: resp.Usage.PromptTokens, OutputTokens: resp.Usage.CompletionTokens}
	if m.Content != nil {
		t.Text = *m.Content
	}
	for i := range m.ToolCalls {
		tc := &m.ToolCalls[i]
		if tc.ID == "" { // some servers (older Ollama) send no ids
			tc.ID = "call_" + store.NewID()
		}
		tc.Type = "function"
		args := tc.Function.Arguments
		var s string
		if json.Unmarshal(args, &s) == nil { // normal: arguments is a JSON string
			args = json.RawMessage(s)
		} else {
			// An object: send it back as a string, as the API expects.
			b, _ := json.Marshal(string(args))
			tc.Function.Arguments = b
		}
		t.Calls = append(t.Calls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Input: args})
	}
	c.messages = append(c.messages, m)
	switch {
	case len(t.Calls) > 0:
		t.Stop = StopTools
	case resp.Choices[0].FinishReason == "length":
		t.Stop = StopMaxTokens
	default:
		t.Stop = StopEnd
	}
	return t, nil
}

// openAIModels lists the models of an OpenAI-compatible server.
func openAIModels(ctx context.Context, p ProviderConfig, key string) ([]string, error) {
	c := &oaConv{p: p, key: key}
	var resp struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.post(ctx, "/models", nil, &resp); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(resp.Data))
	for _, d := range resp.Data {
		out = append(out, d.ID)
	}
	sortStrings(out)
	return out, nil
}

// ListModels returns the model names the provider offers.
func ListModels(ctx context.Context, p ProviderConfig, key string) ([]string, error) {
	switch p.Kind {
	case KindClaude:
		return claudeModels(ctx, p, key)
	case KindClaudeCode:
		return append([]string(nil), ClaudeCodeModels...), nil
	}
	return openAIModels(ctx, p, key)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
