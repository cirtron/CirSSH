package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"cirssh/internal/testsrv"
)

// The test binary doubles as a fake `claude`: with CIRSSH_FAKE_CLAUDE=1 it
// speaks Claude Code's stream-json on stdin/stdout and calls CirSSH's tools
// over MCP, like the real program does.
func TestMain(m *testing.M) {
	if os.Getenv("CIRSSH_FAKE_CLAUDE") == "1" {
		os.Exit(fakeClaude(os.Args[1:]))
	}
	os.Exit(m.Run())
}

func fakeClaude(args []string) int {
	if f := os.Getenv("CIRSSH_FAKE_LOG"); f != "" {
		b, _ := json.Marshal(args)
		lf, _ := os.OpenFile(f, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		lf.Write(append(b, '\n'))
		lf.Close()
	}
	if len(args) >= 2 && args[0] == "auth" && args[1] == "status" {
		fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai", "email": "me@example.com", "subscriptionType": "max"}`)
		return 0
	}
	if os.Getenv("CIRSSH_FAKE_OLD") == "1" {
		fmt.Fprintln(os.Stderr, "error: unknown option '--tools'")
		return 1
	}
	opt := func(name string) string {
		for i, a := range args {
			if a == name && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	var cfg struct {
		MCPServers map[string]struct {
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	b, err := os.ReadFile(opt("--mcp-config"))
	if err != nil || json.Unmarshal(b, &cfg) != nil {
		fmt.Fprintln(os.Stderr, "bad --mcp-config")
		return 2
	}
	srv := cfg.MCPServers["cirssh"]
	var outMu sync.Mutex
	out := func(v any) {
		b, _ := json.Marshal(v)
		outMu.Lock()
		os.Stdout.Write(append(b, '\n'))
		outMu.Unlock()
	}
	rpcN := 0
	var rpcMu sync.Mutex
	rpc := func(method string, params any) (json.RawMessage, error) {
		rpcMu.Lock()
		rpcN++
		id := rpcN
		rpcMu.Unlock()
		body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		req, _ := http.NewRequest("POST", srv.URL, bytes.NewReader(body))
		for k, v := range srv.Headers {
			req.Header.Set(k, v)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		var r struct {
			Result json.RawMessage `json:"result"`
			Error  *rpcErr         `json:"error"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&r); err != nil {
			return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
		}
		if r.Error != nil {
			return nil, fmt.Errorf("rpc error %s", r.Error.Message)
		}
		return r.Result, nil
	}
	if _, err := rpc("initialize", map[string]any{"protocolVersion": "2025-06-18"}); err != nil {
		fmt.Fprintln(os.Stderr, "initialize:", err)
		return 3
	}
	lr, _ := rpc("tools/list", map[string]any{})
	var list struct {
		Tools []struct{ Name string } `json:"tools"`
	}
	json.Unmarshal(lr, &list)
	callTool := func(name string, in map[string]any) string {
		r, err := rpc("tools/call", map[string]any{"name": name, "arguments": in})
		if err != nil {
			return "ERR " + err.Error()
		}
		var cr struct {
			Content []struct{ Text string } `json:"content"`
			IsError bool                    `json:"isError"`
		}
		json.Unmarshal(r, &cr)
		s := ""
		if cr.IsError {
			s = "[error] "
		}
		for _, c := range cr.Content {
			s += c.Text
		}
		return s
	}
	session := opt("--resume")
	if session == "" {
		session = "sess-1"
	}
	out(map[string]any{"type": "system", "subtype": "init", "session_id": session, "tools": len(list.Tools)})
	delta := func(s string) {
		out(map[string]any{"type": "stream_event", "event": map[string]any{"type": "content_block_delta", "delta": map[string]any{"type": "text_delta", "text": s}}})
	}
	start := func() { out(map[string]any{"type": "stream_event", "event": map[string]any{"type": "message_start"}}) }
	result := func() {
		out(map[string]any{"type": "result", "subtype": "success", "is_error": false, "session_id": session,
			"usage": map[string]any{"input_tokens": 10, "output_tokens": 5, "cache_read_input_tokens": 100}})
	}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		var m struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		}
		json.Unmarshal(sc.Bytes(), &m)
		text := m.Message.Content
		switch {
		case strings.Contains(text, "please login"):
			out(map[string]any{"type": "result", "subtype": "success", "is_error": true, "result": "Invalid API key · Please run /login"})
		case strings.Contains(text, "no partial"):
			out(map[string]any{"type": "assistant", "message": map[string]any{"content": []map[string]any{{"type": "text", "text": "Whole message."}}}})
			result()
		case strings.HasPrefix(text, "change ") || strings.Contains(text, "\n\nchange "):
			path := strings.TrimSpace(text[strings.LastIndex(text, "change ")+7:])
			start()
			delta(fmt.Sprintf("Tools: %d. Changing.", len(list.Tools)))
			r := callTool("run_command", map[string]any{"command": "touch " + path, "reason": "make it", "timeout_sec": 0})
			start()
			delta("Got: " + r)
			result()
		case strings.Contains(text, "parallel"):
			start()
			delta("Two at once.")
			var wg sync.WaitGroup
			res := make([]string, 2)
			for i := range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					res[i] = callTool("run_command", map[string]any{"command": fmt.Sprintf("echo par-%d", i), "reason": "x", "timeout_sec": 0})
				}()
			}
			wg.Wait()
			start()
			delta("Got: " + res[0] + " | " + res[1])
			result()
		default:
			start()
			delta("Checking ")
			delta("the server.")
			r := callTool("run_command", map[string]any{"command": "echo hello-from-fake", "reason": "look", "timeout_sec": 0})
			start()
			delta("Got: " + r)
			result()
		}
	}
	return 0
}

type ccFixture struct {
	t   *testing.T
	ag  *Agent
	r   *rec
	log string
	dir string
}

func newCCFixture(t *testing.T) *ccFixture {
	t.Helper()
	srv := testsrv.Start(t)
	ch := dial(t, srv)
	sc, _ := sftp.NewClient(ch.Client)
	t.Cleanup(func() { sc.Close() })
	work := t.TempDir()
	old := ClaudeCodeWorkDir
	ClaudeCodeWorkDir = func() string { return work }
	t.Cleanup(func() { ClaudeCodeWorkDir = old })
	f := &ccFixture{t: t, r: newRec(), log: filepath.Join(t.TempDir(), "args.log"), dir: t.TempDir()}
	t.Setenv("CIRSSH_FAKE_CLAUDE", "1")
	t.Setenv("CIRSSH_FAKE_LOG", f.log)
	f.ag = NewAgent(Host{Ch: ch, Files: &Files{SFTP: sc, Ch: ch}}, ModeChannel, f.r.emit)
	t.Cleanup(f.ag.Close)
	return f
}

func (f *ccFixture) ask(text string) {
	f.t.Helper()
	p := ProviderConfig{ID: "cc", Kind: KindClaudeCode, Program: os.Args[0], Model: "sonnet"}
	err := f.ag.Ask("cc", text, Options{AutoReadOnly: true, Timeout: 10 * time.Second}, func(system string, tools []ToolSpec) (Conversation, error) {
		return NewConversation(p, "", system, tools)
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

// texts returns the final text of each AI message, and the errors.
func (f *ccFixture) texts() (texts, errs []string) {
	f.r.mu.Lock()
	defer f.r.mu.Unlock()
	for _, e := range f.r.events {
		switch e.Type {
		case "text":
			if e.Text != "" {
				texts = append(texts, e.Text)
			}
		case "error":
			errs = append(errs, e.Text)
		}
	}
	return
}

func (f *ccFixture) starts() [][]string {
	b, _ := os.ReadFile(f.log)
	var out [][]string
	for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		var a []string
		if json.Unmarshal([]byte(l), &a) == nil && (len(a) == 0 || a[0] != "auth") {
			out = append(out, a)
		}
	}
	return out
}

func hasArgs(args []string, want ...string) bool {
	for i := range args {
		if i+len(want) <= len(args) && strings.Join(args[i:i+len(want)], "\x00") == strings.Join(want, "\x00") {
			return true
		}
	}
	return false
}

func TestClaudeCode(t *testing.T) {
	f := newCCFixture(t)

	// 1. Streamed text and an automatic read-only command on the SSH server.
	f.ask("why is the site down?")
	waitIdle(t, f.r)
	texts, errs := f.texts()
	if len(errs) > 0 {
		t.Fatalf("errors: %v", errs)
	}
	all := strings.Join(texts, "\n")
	if !strings.Contains(all, "Checking the server.") || !strings.Contains(all, "hello-from-fake") || !strings.Contains(all, "Exit status: 0") {
		t.Fatalf("texts: %q", texts)
	}
	st := f.r.steps()
	if len(st) != 1 || !st[0].Auto || st[0].Status != "done" || st[0].Command != "echo hello-from-fake" {
		t.Fatalf("steps: %+v", st)
	}
	starts := f.starts()
	if len(starts) != 1 {
		t.Fatalf("started %d times", len(starts))
	}
	a := starts[0]
	for _, w := range [][]string{
		{"--tools", ""}, {"--strict-mcp-config"}, {"--permission-mode", "dontAsk"}, {"--model", "sonnet"},
		{"--allowedTools", "mcp__cirssh__run_command,mcp__cirssh__read_file,mcp__cirssh__write_file"},
		{"--input-format", "stream-json"}, {"--output-format", "stream-json"},
	} {
		if !hasArgs(a, w...) {
			t.Errorf("args lack %q: %q", w, a)
		}
	}
	if hasArgs(a, "--resume") || hasArgs(a, "--bare") {
		t.Errorf("unexpected args: %q", a)
	}
	sys, err := os.ReadFile(a[argIndex(a, "--system-prompt-file")+1])
	if err != nil || !strings.Contains(string(sys), "assistant inside CirSSH") {
		t.Errorf("system prompt file: %v %q", err, sys)
	}
	if usage := lastUsage(f.r); usage.InputTokens != 110 || usage.CachedTokens != 100 || usage.OutputTokens != 5 {
		t.Errorf("usage %+v", usage)
	}

	// 2. A change waits for approval; Run runs it. The same process continues.
	target := filepath.Join(f.dir, "a")
	f.ask("change " + target)
	s := nextWait(t, f.r)
	if s.Command != "touch "+target {
		t.Fatalf("waiting step %+v", s)
	}
	f.ag.Answer(s.ID, Answer{Run: true})
	waitIdle(t, f.r)
	if _, err := os.Stat(target); err != nil {
		t.Fatal("not created:", err)
	}
	texts, _ = f.texts()
	if !strings.Contains(texts[len(texts)-1], "Got: Exit status: 0") {
		t.Fatalf("texts: %q", texts)
	}

	// 3. Skip with a note: the note reaches Claude Code as an error result.
	f.ask("change " + filepath.Join(f.dir, "b"))
	s = nextWait(t, f.r)
	f.ag.Answer(s.ID, Answer{Run: false, Note: "not today"})
	waitIdle(t, f.r)
	texts, _ = f.texts()
	if last := texts[len(texts)-1]; !strings.Contains(last, "[error]") || !strings.Contains(last, "not today") {
		t.Fatalf("skip: %q", last)
	}

	// 4. Two tool calls at once both run.
	f.ask("parallel please")
	waitIdle(t, f.r)
	texts, _ = f.texts()
	if last := texts[len(texts)-1]; !strings.Contains(last, "par-0") || !strings.Contains(last, "par-1") {
		t.Fatalf("parallel: %q", last)
	}
	if n := len(f.starts()); n != 1 {
		t.Fatalf("process restarted (%d starts)", n)
	}

	// 5. Stop while a step waits: the process is stopped, nothing is created,
	// and the next message resumes the session in a new process.
	c := filepath.Join(f.dir, "c")
	f.ask("change " + c)
	nextWait(t, f.r)
	f.ag.Stop()
	waitIdle(t, f.r)
	if _, err := os.Stat(c); err == nil {
		t.Fatal("created after Stop")
	}
	f.ask("still there?")
	waitIdle(t, f.r)
	starts = f.starts()
	if len(starts) != 2 || !hasArgs(starts[1], "--resume", "sess-1") {
		t.Fatalf("starts after Stop: %q", starts)
	}
	texts, errs = f.texts()
	if len(errs) > 0 || !strings.Contains(texts[len(texts)-1], "hello-from-fake") {
		t.Fatalf("after resume: %q %v", texts, errs)
	}

	// 6. Text without partial messages still arrives.
	f.ask("no partial")
	waitIdle(t, f.r)
	texts, _ = f.texts()
	if texts[len(texts)-1] != "Whole message." {
		t.Fatalf("no partial: %q", texts)
	}

	// 7. Not logged in: a readable error.
	f.ask("please login")
	waitIdle(t, f.r)
	_, errs = f.texts()
	if len(errs) != 1 || !strings.Contains(errs[0], "Please run /login") || !strings.Contains(errs[0], "log in with your Claude account") {
		t.Fatalf("login error: %q", errs)
	}

	// 8. Reset ends the process and removes its files.
	f.ag.Reset()
	time.Sleep(200 * time.Millisecond)
	left, _ := filepath.Glob(filepath.Join(ClaudeCodeWorkDir(), "*"))
	if len(left) != 0 {
		t.Fatalf("files left: %v", left)
	}
}

func TestClaudeCodeOld(t *testing.T) {
	f := newCCFixture(t)
	t.Setenv("CIRSSH_FAKE_OLD", "1")
	f.ask("hello")
	waitIdle(t, f.r)
	_, errs := f.texts()
	if len(errs) != 1 || !strings.Contains(errs[0], "claude update") {
		t.Fatalf("errs %q", errs)
	}
}

func TestClaudeCodeFind(t *testing.T) {
	t.Setenv("CIRSSH_FAKE_CLAUDE", "1")
	if p, err := FindClaudeCode(os.Args[0]); err != nil || p != os.Args[0] {
		t.Fatal(p, err)
	}
	if _, err := FindClaudeCode(filepath.Join(t.TempDir(), "nope.exe")); err == nil {
		t.Fatal("found a missing program")
	}
	s, err := ClaudeCodeStatus(context.Background(), os.Args[0])
	if err != nil || !strings.Contains(s, "me@example.com") || !strings.Contains(s, "max plan") {
		t.Fatal(s, err)
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("PATH", t.TempDir())
	if _, err := FindClaudeCode(""); err == nil || !strings.Contains(err.Error(), "claude.com/claude-code") {
		t.Fatal("want not-found error, got", err)
	}
}

func TestMCPServer(t *testing.T) {
	s, err := bridge()
	if err != nil {
		t.Fatal(err)
	}
	post := func(token, body string) (int, string) {
		req, _ := http.NewRequest("POST", s.url, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var b bytes.Buffer
		b.ReadFrom(resp.Body)
		return resp.StatusCode, b.String()
	}
	if code, _ := post("", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); code != 401 {
		t.Fatal("no token:", code)
	}
	if code, _ := post("wrong", `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`); code != 401 {
		t.Fatal("wrong token:", code)
	}
	h := &echoHandler{}
	tok := s.register(h)
	defer s.unregister(tok)
	if code, body := post(tok, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`); code != 200 || !strings.Contains(body, `"2025-03-26"`) || !strings.Contains(body, `"tools"`) {
		t.Fatal(code, body)
	}
	if code, _ := post(tok, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); code != 202 {
		t.Fatal("notification:", code)
	}
	if _, body := post(tok, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`); !strings.Contains(body, `"run_command"`) || !strings.Contains(body, `"inputSchema"`) {
		t.Fatal(body)
	}
	if _, body := post(tok, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"run_command","arguments":{"command":"x"}}}`); !strings.Contains(body, `run_command {\"command\":\"x\"}`) || !strings.Contains(body, `"isError":false`) {
		t.Fatal(body)
	}
	if _, body := post(tok, `{"jsonrpc":"2.0","id":4,"method":"nope"}`); !strings.Contains(body, "-32601") {
		t.Fatal(body)
	}
	req, _ := http.NewRequest("GET", s.url, nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	if resp.StatusCode != 405 {
		t.Fatal("GET:", resp.StatusCode)
	}
}

type echoHandler struct{}

func (echoHandler) mcpTools() []ToolSpec { return Tools }
func (echoHandler) mcpCall(_ context.Context, name string, args json.RawMessage) (string, bool) {
	return name + " " + string(args), false
}

func argIndex(a []string, s string) int {
	for i, x := range a {
		if x == s {
			return i
		}
	}
	return -1
}

func lastUsage(r *rec) Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	var u Event
	for _, e := range r.events {
		if e.Type == "usage" {
			u = e
		}
	}
	return u
}

func TestClaudeCodeConfig(t *testing.T) {
	edited := Config{Providers: []ProviderConfig{{ID: "new1", Name: " Sub ", Kind: KindClaudeCode, Program: ` "C:\x\claude.exe" `, BaseURL: "http://x"}}, Default: "new1"}
	c, err := Merge(DefaultConfig(), edited, map[string]string{"new1": "sk-should-be-ignored"})
	if err != nil {
		t.Fatal(err)
	}
	p := c.Providers[0]
	if p.Kind != KindClaudeCode || p.KeyEnc != "" || p.HasKey || p.BaseURL != "" || p.Model != "" || p.Program != `C:\x\claude.exe` || p.Name != "Sub" || c.Default != p.ID {
		t.Fatalf("%+v default %q", p, c.Default)
	}
	if _, key, err := c.Provider(p.ID); err != nil || key != "" {
		t.Fatal(key, err)
	}
	if m, _ := ListModels(context.Background(), p, ""); len(m) != len(ClaudeCodeModels) {
		t.Fatal(m)
	}
	// Program is only kept for Claude Code.
	c2 := Config{Providers: []ProviderConfig{{ID: "a", Kind: KindOpenAI, Program: "x", BaseURL: "http://h/v1"}}}.normalize()
	if c2.Providers[0].Program != "" {
		t.Fatal("program kept for openai")
	}
}
