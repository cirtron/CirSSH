package ai

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

// ToolSpec describes a tool offered to the model. All properties are required.
type ToolSpec struct {
	Name        string
	Description string
	Properties  map[string]any
}

// ToolCall is one tool call from the model.
type ToolCall struct {
	ID    string
	Name  string
	Input json.RawMessage
}

// ToolResult answers one ToolCall.
type ToolResult struct {
	ID      string
	Content string
	IsError bool
}

// Stop reasons, normalised across providers.
const (
	StopEnd       = "end"
	StopTools     = "tool_use"
	StopMaxTokens = "max_tokens"
	StopRefusal   = "refusal"
)

// Turn is one reply of the model.
type Turn struct {
	Text         string
	Calls        []ToolCall
	Stop         string
	Note         string // e.g. a refusal explanation, or a fallback to another model
	InputTokens  int64
	OutputTokens int64
	CachedTokens int64
}

// Conversation is a chat with tools. Each implementation keeps the history in
// its own native format (Claude's thinking blocks must be sent back unchanged).
type Conversation interface {
	// Send answers the previous turn's tool calls (if any) and/or adds a user
	// message, then returns the model's reply. onText receives text as it is
	// written (non-streaming providers do not call it).
	Send(ctx context.Context, results []ToolResult, text string, onText func(string)) (Turn, error)
}

// CloseConv ends a conversation that holds resources (a Claude Code process).
func CloseConv(c Conversation) {
	if cl, ok := c.(interface{ Close() }); ok {
		cl.Close()
	}
}

// NewConversation starts a conversation with the given provider.
func NewConversation(p ProviderConfig, key, system string, tools []ToolSpec) (Conversation, error) {
	switch p.Kind {
	case KindClaude:
		return newClaude(p, key, system, tools), nil
	case KindOpenAI:
		return newOpenAI(p, key, system, tools), nil
	case KindClaudeCode:
		return newClaudeCode(p, system, tools)
	}
	return nil, errors.New("unknown AI provider type " + p.Kind)
}

var httpClient = &http.Client{Timeout: 15 * time.Minute}

func schema(props map[string]any) map[string]any {
	req := make([]string, 0, len(props))
	for k := range props {
		req = append(req, k)
	}
	sortStrings(req)
	return map[string]any{"type": "object", "properties": props, "required": req, "additionalProperties": false}
}

func sortStrings(a []string) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}
