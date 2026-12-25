package ai

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

// DefaultClaudeModel is offered for new Claude providers.
const DefaultClaudeModel = "claude-opus-5-5"

type claudeConv struct {
	client   anthropic.Client
	model    string
	system   string
	tools    []anthropic.BetaToolUnionParam
	messages []anthropic.BetaMessageParam
}

func claudeClient(p ProviderConfig, key string) anthropic.Client {
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithHTTPClient(httpClient)}
	if p.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(p.BaseURL))
	}
	return anthropic.NewClient(opts...)
}

func newClaude(p ProviderConfig, key, system string, specs []ToolSpec) *claudeConv {
	c := &claudeConv{client: claudeClient(p, key), model: p.Model, system: system}
	if c.model == "" {
		c.model = DefaultClaudeModel
	}
	for _, s := range specs {
		sc := schema(s.Properties)
		t := anthropic.BetaToolParam{
			Name:        s.Name,
			Description: anthropic.String(s.Description),
			InputSchema: anthropic.BetaToolInputSchemaParam{
				Properties:  sc["properties"],
				Required:    sc["required"].([]string),
				ExtraFields: map[string]any{"additionalProperties": false},
			},
			Strict:              anthropic.Bool(true),
			EagerInputStreaming: anthropic.Bool(true), // inputs are validated in the agent before anything runs
		}
		c.tools = append(c.tools, anthropic.BetaToolUnionParam{OfTool: &t})
	}
	return c
}

// Models with server-side refusal fallbacks and effort levels.
func claudeHasFallbacks(m string) bool {
	for _, p := range []string{"claude-fable-5-2", "claude-fable-5-1", "claude-opus-5-5", "claude-opus-5", "claude-sonnet-5-5", "claude-mythos-5"} {
		if strings.HasPrefix(m, p) {
			return true
		}
	}
	return false
}

func claudeHasEffort(m string) bool {
	return !strings.Contains(m, "haiku-4") && !strings.Contains(m, "-3-") && !strings.Contains(m, "sonnet-4-5") && !strings.Contains(m, "claude-3")
}

func (c *claudeConv) Send(ctx context.Context, results []ToolResult, text string, onText func(string)) (Turn, error) {
	// Tool results come first in the user turn, all in one message, then any text.
	blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(results)+1)
	for _, r := range results {
		blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.ID, r.Content, r.IsError))
	}
	if text != "" {
		blocks = append(blocks, anthropic.NewBetaTextBlock(text))
	}
	c.messages = append(c.messages, anthropic.NewBetaUserMessage(blocks...))
	return c.turn(ctx, onText)
}

func (c *claudeConv) params() anthropic.BetaMessageNewParams {
	p := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(c.model),
		MaxTokens: 64000,
		System:    []anthropic.BetaTextBlockParam{{Text: c.system}},
		Messages:  c.messages,
		Tools:     c.tools,
		// Cache the stable prefix (tools, system prompt, history) automatically.
		CacheControl: anthropic.NewBetaCacheControlEphemeralParam(),
	}
	if claudeHasEffort(c.model) {
		p.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortHigh}
	}
	if claudeHasFallbacks(c.model) {
		// If a safety classifier declines, retry on another model chosen by the server.
		p.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		p.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
	}
	return p
}

func (c *claudeConv) turn(ctx context.Context, onText func(string)) (Turn, error) {
	stream := c.client.Beta.Messages.NewStreaming(ctx, c.params())
	defer stream.Close()
	var msg anthropic.BetaMessage
	for stream.Next() {
		ev := stream.Current()
		if err := msg.Accumulate(ev); err != nil {
			return Turn{}, err
		}
		if ev.Type == "content_block_delta" && ev.Delta.Type == "text_delta" && onText != nil {
			onText(ev.Delta.Text)
		}
	}
	if err := stream.Err(); err != nil {
		c.messages = c.messages[:len(c.messages)-1] // the request failed: it can be sent again
		return Turn{}, err
	}
	// Keep the whole reply (thinking and fallback blocks included) in the history.
	c.messages = append(c.messages, msg.ToParam())

	t := Turn{
		InputTokens:  msg.Usage.InputTokens + msg.Usage.CacheCreationInputTokens + msg.Usage.CacheReadInputTokens,
		OutputTokens: msg.Usage.OutputTokens,
		CachedTokens: msg.Usage.CacheReadInputTokens,
	}
	var text strings.Builder
	for _, b := range msg.Content {
		switch b.Type {
		case "text":
			text.WriteString(b.Text)
		case "tool_use":
			t.Calls = append(t.Calls, ToolCall{ID: b.ID, Name: b.Name, Input: []byte(b.Input)})
		case "fallback":
			t.Note = fmt.Sprintf("Answered by %s after %s declined.", b.To.Model, b.From.Model)
		}
	}
	t.Text = text.String()
	switch msg.StopReason {
	case anthropic.BetaStopReasonToolUse:
		t.Stop = StopTools
	case anthropic.BetaStopReasonMaxTokens:
		t.Stop = StopMaxTokens
	case anthropic.BetaStopReasonRefusal:
		t.Stop = StopRefusal
		t.Note = strings.TrimSpace("The model declined to continue. " + msg.StopDetails.Explanation)
	default:
		t.Stop = StopEnd
	}
	return t, nil
}

// claudeModels lists the models the key can use.
func claudeModels(ctx context.Context, p ProviderConfig, key string) ([]string, error) {
	c := claudeClient(p, key)
	page := c.Models.ListAutoPaging(ctx, anthropic.ModelListParams{})
	var out []string
	for page.Next() {
		out = append(out, page.Current().ID)
	}
	return out, page.Err()
}
