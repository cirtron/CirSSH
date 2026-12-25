package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		var m map[string]any
		json.Unmarshal([]byte(e), &m)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m["type"], e)
	}
}

const msgStart = `{"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":100,"output_tokens":1,"cache_read_input_tokens":40,"cache_creation_input_tokens":0}}}`

func TestClaudeConversation(t *testing.T) {
	var (
		mu     sync.Mutex
		bodies []map[string]any
		heads  []http.Header
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var body map[string]any
		json.Unmarshal(b, &body)
		mu.Lock()
		bodies = append(bodies, body)
		heads = append(heads, r.Header.Clone())
		n := len(bodies)
		mu.Unlock()
		switch n {
		case 1:
			sse(w, msgStart,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me "}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"check."}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"tu_1","name":"run_command","input":{}}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"command\":\"df -h\","}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"\"reason\":\"disk\",\"timeout_sec\":0}"}}`,
				`{"type":"content_block_stop","index":1}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use","stop_sequence":null},"usage":{"output_tokens":30}}`,
				`{"type":"message_stop"}`)
		case 2:
			sse(w, msgStart,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`,
				`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Disk is fine."}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":5}}`,
				`{"type":"message_stop"}`)
		case 3:
			sse(w, msgStart,
				`{"type":"message_delta","delta":{"stop_reason":"refusal","stop_sequence":null,"stop_details":{"type":"refusal","category":"cyber","explanation":"Not allowed."}},"usage":{"output_tokens":1}}`,
				`{"type":"message_stop"}`)
		default:
			w.WriteHeader(500)
			io.WriteString(w, `{"type":"error","error":{"type":"api_error","message":"boom"}}`)
		}
	}))
	defer srv.Close()

	p := ProviderConfig{Kind: KindClaude, BaseURL: srv.URL, Model: "claude-opus-5-5"}
	conv, _ := NewConversation(p, "sk-test", "SYSTEM", Tools)
	ctx := context.Background()
	var streamed strings.Builder
	turn, err := conv.Send(ctx, nil, "how is the disk?", func(s string) { streamed.WriteString(s) })
	if err != nil {
		t.Fatal(err)
	}
	if turn.Stop != StopTools || turn.Text != "Let me check." || streamed.String() != "Let me check." || len(turn.Calls) != 1 {
		t.Fatalf("turn 1: %+v", turn)
	}
	var in cmdInput
	if err := json.Unmarshal(turn.Calls[0].Input, &in); err != nil || in.Command != "df -h" || turn.Calls[0].ID != "tu_1" {
		t.Fatalf("tool input: %s %v", turn.Calls[0].Input, err)
	}
	if turn.InputTokens != 140 || turn.CachedTokens != 40 || turn.OutputTokens != 30 {
		t.Fatalf("usage: %+v", turn)
	}

	// The request: model, tools, effort, fallbacks, caching, key.
	b := bodies[0]
	if b["model"] != "claude-opus-5-5" || b["max_tokens"].(float64) != 64000 {
		t.Fatalf("request: %v", b)
	}
	if oc, _ := b["output_config"].(map[string]any); oc["effort"] != "high" {
		t.Fatalf("effort: %v", b["output_config"])
	}
	if b["fallbacks"] != "default" || !strings.Contains(heads[0].Get("anthropic-beta"), "server-side-fallback-2026-07-01") {
		t.Fatalf("fallbacks: %v %q", b["fallbacks"], heads[0].Get("anthropic-beta"))
	}
	if cc, _ := b["cache_control"].(map[string]any); cc["type"] != "ephemeral" {
		t.Fatalf("cache_control: %v", b["cache_control"])
	}
	if heads[0].Get("Authorization") != "Bearer sk-test" && heads[0].Get("x-api-key") != "sk-test" {
		t.Fatal("api key header missing")
	}
	tools := b["tools"].([]any)
	t0 := tools[0].(map[string]any)
	if len(tools) != 3 || t0["strict"] != true || t0["eager_input_streaming"] != true {
		t.Fatalf("tools: %v", t0)
	}
	if sch := t0["input_schema"].(map[string]any); sch["additionalProperties"] != false || len(sch["required"].([]any)) != 3 {
		t.Fatalf("schema: %v", sch)
	}

	// Tool results go back in one user message, after the full assistant turn.
	turn, err = conv.Send(ctx, []ToolResult{{ID: "tu_1", Content: "Exit status: 0"}}, "", nil)
	if err != nil || turn.Stop != StopEnd || turn.Text != "Disk is fine." {
		t.Fatalf("turn 2: %+v %v", turn, err)
	}
	msgs := bodies[1]["messages"].([]any)
	if len(msgs) != 3 {
		t.Fatalf("history: %v", msgs)
	}
	asst := msgs[1].(map[string]any)["content"].([]any)
	if len(asst) != 2 || asst[1].(map[string]any)["type"] != "tool_use" {
		t.Fatalf("assistant turn not kept whole: %v", asst)
	}
	tr := msgs[2].(map[string]any)["content"].([]any)[0].(map[string]any)
	if tr["type"] != "tool_result" || tr["tool_use_id"] != "tu_1" {
		t.Fatalf("tool result: %v", tr)
	}

	turn, err = conv.Send(ctx, nil, "hack something", nil)
	if err != nil || turn.Stop != StopRefusal || !strings.Contains(turn.Note, "Not allowed.") {
		t.Fatalf("refusal: %+v %v", turn, err)
	}

	// An API error leaves the history as it was.
	n := len(bodies)
	if _, err := conv.Send(ctx, nil, "again", nil); err == nil {
		t.Fatal("expected an error")
	}
	conv.(*claudeConv).client = claudeClient(p, "sk-test")
	if got := len(conv.(*claudeConv).messages); got != 6 {
		t.Fatalf("history after error: %d messages", got)
	}
	_ = n

	// Older models get no effort / fallbacks.
	old := newClaude(ProviderConfig{Kind: KindClaude, Model: "claude-haiku-4-5"}, "k", "s", Tools).params()
	if old.Fallbacks.OfDefault != "" || old.OutputConfig.Effort != "" {
		t.Fatalf("haiku 4.5 params: %+v", old.OutputConfig)
	}
}

func TestOpenAIConversation(t *testing.T) {
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			io.WriteString(w, `{"data":[{"id":"qwen3:32b"},{"id":"llama3.1"}]}`)
			return
		}
		if r.Header.Get("Authorization") != "Bearer k1" {
			w.WriteHeader(401)
			io.WriteString(w, `{"error":{"message":"bad key"}}`)
			return
		}
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		bodies = append(bodies, body)
		switch len(bodies) {
		case 1: // arguments as a JSON string, no id (old Ollama)
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"","tool_calls":[{"type":"function","function":{"name":"run_command","arguments":"{\"command\":\"uptime\",\"reason\":\"load\",\"timeout_sec\":0}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":50,"completion_tokens":9}}`)
		case 2: // arguments as an object
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"x2","type":"function","function":{"name":"read_file","arguments":{"path":"/etc/hosts","max_bytes":0}}}]},"finish_reason":"tool_calls"}]}`)
		default:
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"All good."},"finish_reason":"stop"}]}`)
		}
	}))
	defer srv.Close()

	p := ProviderConfig{Kind: KindOpenAI, BaseURL: srv.URL + "/v1", Model: "qwen3:32b", Name: "ollama"}
	conv, _ := NewConversation(p, "k1", "SYSTEM", Tools)
	ctx := context.Background()
	turn, err := conv.Send(ctx, nil, "load?", nil)
	if err != nil || turn.Stop != StopTools || len(turn.Calls) != 1 || turn.Calls[0].ID == "" || turn.InputTokens != 50 {
		t.Fatalf("turn 1: %+v %v", turn, err)
	}
	var in cmdInput
	json.Unmarshal(turn.Calls[0].Input, &in)
	if in.Command != "uptime" {
		t.Fatalf("args: %s", turn.Calls[0].Input)
	}
	id1 := turn.Calls[0].ID
	turn, err = conv.Send(ctx, []ToolResult{{ID: id1, Content: "up 3 days"}}, "", nil)
	if err != nil || len(turn.Calls) != 1 {
		t.Fatalf("turn 2: %+v %v", turn, err)
	}
	json.Unmarshal(turn.Calls[0].Input, &in)
	if in.Path != "/etc/hosts" {
		t.Fatalf("object args: %s", turn.Calls[0].Input)
	}
	turn, err = conv.Send(ctx, []ToolResult{{ID: "x2", Content: "boom", IsError: true}}, "", nil)
	if err != nil || turn.Stop != StopEnd || turn.Text != "All good." {
		t.Fatalf("turn 3: %+v %v", turn, err)
	}
	msgs := bodies[2]["messages"].([]any)
	// system, user, assistant(tool_calls), tool, assistant(tool_calls), tool
	if len(msgs) != 6 {
		t.Fatalf("history: %d", len(msgs))
	}
	tc := msgs[2].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)
	if tc["id"] != id1 || tc["function"].(map[string]any)["arguments"] == nil {
		t.Fatalf("assistant tool call: %v", tc)
	}
	if _, isStr := msgs[4].(map[string]any)["tool_calls"].([]any)[0].(map[string]any)["function"].(map[string]any)["arguments"].(string); !isStr {
		t.Fatal("object arguments must be sent back as a string")
	}
	if last := msgs[5].(map[string]any); last["role"] != "tool" || last["tool_call_id"] != "x2" || !strings.HasPrefix(last["content"].(string), "ERROR:") {
		t.Fatalf("tool message: %v", last)
	}
	if fn := bodies[0]["tools"].([]any)[0].(map[string]any)["function"].(map[string]any); fn["name"] != "run_command" {
		t.Fatalf("tools: %v", fn)
	}

	// Errors and model list.
	bad, _ := NewConversation(p, "wrong", "S", Tools)
	if _, err := bad.Send(ctx, nil, "x", nil); err == nil || !strings.Contains(err.Error(), "bad key") {
		t.Fatalf("auth error: %v", err)
	}
	if m, err := ListModels(ctx, p, "k1"); err != nil || len(m) != 2 || m[0] != "llama3.1" {
		t.Fatalf("models: %v %v", m, err)
	}
}

func TestConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ai.json")
	c, err := LoadConfig(path)
	if err != nil || !c.AutoReadOnly || c.TimeoutSec != 120 || c.Mode != ModeChannel {
		t.Fatalf("defaults: %+v %v", c, err)
	}
	edited := Config{AutoReadOnly: true, TimeoutSec: 9999, Mode: "terminal", Default: "new1", Providers: []ProviderConfig{
		{ID: "new1", Name: "Claude", Kind: KindClaude},
		{ID: "new2", Name: "Ollama", Kind: KindOpenAI, BaseURL: "http://h:11434/v1/", Model: "qwen3"},
	}}
	merged, err := Merge(c, edited, map[string]string{"new1": "sk-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if merged.Providers[0].Model != DefaultClaudeModel || merged.Providers[1].BaseURL != "http://h:11434/v1" || merged.TimeoutSec != 600 {
		t.Fatalf("normalize: %+v", merged)
	}
	if merged.Default != merged.Providers[0].ID || merged.Providers[0].ID == "" || merged.Providers[1].HasKey || merged.Providers[0].ID == merged.Providers[1].ID {
		t.Fatalf("ids/default: %+v", merged)
	}
	SaveConfig(path, merged)
	b, _ := LoadConfig(path)
	pub := b.Public()
	if pub.Providers[0].KeyEnc != "" || !pub.Providers[0].HasKey {
		t.Fatalf("public: %+v", pub.Providers[0])
	}
	raw, _ := json.Marshal(b)
	if strings.Contains(string(raw), "sk-secret") {
		t.Fatal("key stored in clear text")
	}
	if _, key, err := b.Provider(""); err != nil || key != "sk-secret" {
		t.Fatalf("provider key: %q %v", key, err)
	}
	// Saving the public form keeps the key; "-" removes it.
	again, _ := Merge(b, pub, nil)
	if _, key, _ := again.Provider(""); key != "sk-secret" {
		t.Fatal("key lost when saving without a new key")
	}
	cleared, _ := Merge(b, pub, map[string]string{pub.Providers[0].ID: "-"})
	if _, _, err := cleared.Provider(""); err == nil {
		t.Fatal("Claude provider without a key accepted")
	}
	if _, _, err := (Config{}).Provider(""); err == nil {
		t.Fatal("no provider accepted")
	}
}
