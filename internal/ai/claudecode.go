package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Claude Code as the AI: the user's installed `claude` program (logged in with
// a Claude subscription) runs in the background in print mode with streaming
// JSON in and out. All its built-in tools are removed (--tools ""), so it
// cannot touch this PC; its only tools are CirSSH's, served over MCP (mcp.go).
// A tool call from Claude Code becomes a Turn with Calls, so Agent.run handles
// it like any other provider: approval cards, modes, sudo, Stop.

// ClaudeCodeModels are the model aliases offered in Settings ("" = Claude Code's default).
var ClaudeCodeModels = []string{"opus", "sonnet", "fable", "haiku"}

// ClaudeCodeWorkDir is where Claude Code runs: an empty folder, so no project
// CLAUDE.md or settings are picked up. The per-conversation config files live here too.
var ClaudeCodeWorkDir = func() string {
	d, err := os.UserCacheDir()
	if err != nil {
		d = os.TempDir()
	}
	return filepath.Join(d, "CirSSH", "claude-work")
}

// How long gatherCalls waits for more tool calls made in parallel.
var ccGather = 100 * time.Millisecond

var errNoClaudeCode = errors.New("Claude Code was not found. Install it from https://claude.com/claude-code, " +
	"run `claude` once in a terminal to log in, then try again (or enter its path in Settings → AI)")

// FindClaudeCode returns the claude program to run: the configured path, the
// native installer's location, or claude on PATH.
func FindClaudeCode(program string) (string, error) {
	if program = strings.Trim(strings.TrimSpace(program), `"`); program != "" {
		if st, err := os.Stat(program); err == nil && !st.IsDir() {
			return program, nil
		}
		if p, err := exec.LookPath(program); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("Claude Code program not found: %s", program)
	}
	if home, err := os.UserHomeDir(); err == nil {
		for _, n := range []string{"claude.exe", "claude"} {
			p := filepath.Join(home, ".local", "bin", n)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, nil
			}
		}
	}
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	return "", errNoClaudeCode
}

// ClaudeCodeStatus runs `claude auth status` (no request to Claude) and
// describes the login, or explains how to log in.
func ClaudeCodeStatus(ctx context.Context, program string) (string, error) {
	cmd := exec.CommandContext(ctx, program, "auth", "status")
	hideWindow(cmd)
	out, err := cmd.Output()
	var st struct {
		LoggedIn         bool   `json:"loggedIn"`
		AuthMethod       string `json:"authMethod"`
		Email            string `json:"email"`
		SubscriptionType string `json:"subscriptionType"`
	}
	if jerr := json.Unmarshal(out, &st); jerr != nil {
		text := strings.TrimSpace(StripANSI(string(out)))
		if err != nil {
			if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
				text = strings.TrimSpace(text + "\n" + StripANSI(string(ee.Stderr)))
			}
			return "", fmt.Errorf("Claude Code is not logged in (or too old): run `claude` in a terminal and log in, or `claude update`.\n%s", text)
		}
		return text, nil
	}
	if !st.LoggedIn {
		return "", errors.New("Claude Code is not logged in: run `claude` in a terminal and log in with your Claude account")
	}
	s := "Logged in to Claude Code"
	if st.Email != "" {
		s += " as " + st.Email
	}
	if st.SubscriptionType != "" {
		s += " (" + st.SubscriptionType + " plan)"
	}
	if st.AuthMethod != "" && st.AuthMethod != "claude.ai" {
		s += ". Note: it uses " + st.AuthMethod + ", not a Claude subscription"
	}
	return s + ".", nil
}

type ccCall struct {
	call  ToolCall
	reply chan ToolResult
}

// ccProc is one running claude process.
type ccProc struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	events chan []byte   // stdout lines; closed when stdout ends
	quit   chan struct{} // closed by stop
	done   chan struct{} // closed when the process has exited
	stderr *tailBuf
	once   sync.Once
}

func (p *ccProc) stop() {
	p.once.Do(func() {
		close(p.quit)
		p.stdin.Close()
		if p.cmd.Process != nil {
			p.cmd.Process.Kill()
		}
	})
}

func (p *ccProc) exited() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

type ccConv struct {
	program string
	model   string
	tools   []ToolSpec
	srv     *mcpServer
	token   string
	dir     string
	cfgFile string
	sysFile string
	calls   chan *ccCall

	mu      sync.Mutex
	proc    *ccProc
	session string          // for --resume after the process was stopped
	inTurn  bool            // a message was sent and its result has not arrived
	turnCtx context.Context // the request that sent that message
	waiting map[string]*ccCall
	closed  bool
}

func newClaudeCode(p ProviderConfig, system string, tools []ToolSpec) (*ccConv, error) {
	prog, err := FindClaudeCode(p.Program)
	if err != nil {
		return nil, err
	}
	srv, err := bridge()
	if err != nil {
		return nil, fmt.Errorf("cannot start the tool server for Claude Code: %w", err)
	}
	c := &ccConv{program: prog, model: p.Model, tools: tools, srv: srv, dir: ClaudeCodeWorkDir(),
		calls: make(chan *ccCall, 16), waiting: map[string]*ccCall{}}
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return nil, err
	}
	c.token = srv.register(c)
	cfg, _ := json.Marshal(map[string]any{"mcpServers": map[string]any{"cirssh": map[string]any{
		"type": "http", "url": srv.url, "headers": map[string]string{"Authorization": "Bearer " + c.token},
	}}})
	c.cfgFile = filepath.Join(c.dir, "mcp-"+c.token[:16]+".json")
	c.sysFile = filepath.Join(c.dir, "system-"+c.token[:16]+".txt")
	if err := os.WriteFile(c.cfgFile, cfg, 0o600); err != nil {
		c.Close()
		return nil, err
	}
	if err := os.WriteFile(c.sysFile, []byte(system), 0o600); err != nil {
		c.Close()
		return nil, err
	}
	return c, nil
}

func (c *ccConv) mcpTools() []ToolSpec { return c.tools }

// mcpCall is a tool call from Claude Code: hand it to Send and wait for the result.
func (c *ccConv) mcpCall(ctx context.Context, name string, args json.RawMessage) (string, bool) {
	cl := &ccCall{call: ToolCall{ID: "cc" + newToken()[:16], Name: name, Input: args}, reply: make(chan ToolResult, 1)}
	c.mu.Lock()
	if c.closed || !c.inTurn {
		c.mu.Unlock()
		return "Not run: CirSSH is not expecting tool calls now (the user stopped the request).", true
	}
	c.waiting[cl.call.ID] = cl
	c.mu.Unlock()
	forget := func() {
		c.mu.Lock()
		delete(c.waiting, cl.call.ID)
		c.mu.Unlock()
	}
	select {
	case c.calls <- cl:
	case <-ctx.Done():
		forget()
		return "Cancelled.", true
	}
	select {
	case r := <-cl.reply:
		return r.Content, r.IsError
	case <-ctx.Done():
		forget()
		return "Cancelled.", true
	}
}

func (c *ccConv) allowedTools() string {
	names := make([]string, len(c.tools))
	for i, t := range c.tools {
		names[i] = "mcp__cirssh__" + t.Name
	}
	return strings.Join(names, ",")
}

// args builds the claude command line.
func (c *ccConv) args(resume string) []string {
	a := []string{"-p",
		"--input-format", "stream-json", "--output-format", "stream-json", "--include-partial-messages", "--verbose",
		"--tools", "", // no built-in tools: nothing runs on this PC
		"--strict-mcp-config", "--mcp-config", c.cfgFile,
		"--permission-mode", "dontAsk", // anything not allowed below is refused, never prompted
		"--system-prompt-file", c.sysFile,
	}
	if len(c.tools) > 0 {
		a = append(a, "--allowedTools", c.allowedTools())
	}
	if c.model != "" {
		a = append(a, "--model", c.model)
	}
	if resume != "" {
		a = append(a, "--resume", resume)
	}
	return a
}

func (c *ccConv) start() (*ccProc, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("conversation closed")
	}
	resume := c.session
	c.mu.Unlock()
	cmd := exec.Command(c.program, c.args(resume)...)
	cmd.Dir = c.dir
	cmd.Env = append(os.Environ(), "MCP_TOOL_TIMEOUT=86400000", "MCP_TIMEOUT=30000")
	hideWindow(cmd)
	p := &ccProc{cmd: cmd, events: make(chan []byte, 64), quit: make(chan struct{}), done: make(chan struct{}), stderr: &tailBuf{max: 4096}}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = p.stderr
	p.stdin = stdin
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("cannot start Claude Code (%s): %w", c.program, err)
	}
	go func() {
		r := bufio.NewReaderSize(stdout, 1<<16)
		for {
			line, err := r.ReadBytes('\n')
			if line = bytes.TrimSpace(line); len(line) > 0 && line[0] == '{' {
				select {
				case p.events <- line:
				case <-p.quit:
				}
			}
			if err != nil {
				break
			}
		}
		close(p.events)
		cmd.Wait()
		close(p.done)
	}()
	c.mu.Lock()
	c.proc = p
	c.mu.Unlock()
	return p, nil
}

// kill stops the process (after Stop); waiting tool calls are answered.
func (c *ccConv) kill() {
	c.mu.Lock()
	p := c.proc
	c.proc, c.inTurn = nil, false
	ws := c.waiting
	c.waiting = map[string]*ccCall{}
	c.mu.Unlock()
	for _, w := range ws {
		w.reply <- ToolResult{ID: w.call.ID, Content: "Not run: the user pressed Stop.", IsError: true}
	}
	if p != nil {
		p.stop()
	}
}

// Close ends the conversation and its process.
func (c *ccConv) Close() {
	c.mu.Lock()
	already := c.closed
	c.closed = true
	c.mu.Unlock()
	if already {
		return
	}
	c.kill()
	if c.token != "" {
		c.srv.unregister(c.token)
	}
	if c.cfgFile != "" {
		os.Remove(c.cfgFile)
	}
	if c.sysFile != "" {
		os.Remove(c.sysFile)
	}
}

func (c *ccConv) Send(ctx context.Context, results []ToolResult, text string, onText func(string)) (Turn, error) {
	// Stop while the model is mid-turn (even between two Sends, e.g. while the
	// user decides on a step) stops the process; the next message resumes the session.
	// The func runs on its own goroutine after the request ended too, so it only
	// stops the turn of this request, never one that a newer message started.
	context.AfterFunc(ctx, func() {
		c.mu.Lock()
		mid := c.inTurn && c.turnCtx == ctx
		c.mu.Unlock()
		if mid {
			c.kill()
		}
	})
	c.mu.Lock()
	for _, r := range results {
		if w := c.waiting[r.ID]; w != nil {
			delete(c.waiting, r.ID)
			w.reply <- r
		}
	}
	p, mid := c.proc, c.inTurn
	c.mu.Unlock()

	if text == "" {
		if p == nil || !mid {
			return Turn{Stop: StopEnd}, nil
		}
		return c.read(ctx, p, onText)
	}
	if p == nil || p.exited() {
		var err error
		if p, err = c.start(); err != nil {
			return Turn{}, err
		}
	}
	line, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}})
	c.mu.Lock()
	c.inTurn, c.turnCtx = true, ctx
	c.mu.Unlock()
	if _, err := p.stdin.Write(append(line, '\n')); err != nil {
		select {
		case <-p.done:
		case <-time.After(3 * time.Second):
		}
		c.mu.Lock()
		c.inTurn = false
		c.mu.Unlock()
		return Turn{}, c.exitError(p)
	}
	return c.read(ctx, p, onText)
}

type ccEvent struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
	Event     *struct {
		Type  string `json:"type"`
		Delta *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	Message *struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"message"`
	IsError bool     `json:"is_error"`
	Result  string   `json:"result"`
	Errors  []string `json:"errors"`
	Usage   *struct {
		InputTokens   int64 `json:"input_tokens"`
		OutputTokens  int64 `json:"output_tokens"`
		CacheCreation int64 `json:"cache_creation_input_tokens"`
		CacheRead     int64 `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

// read follows the stream until Claude Code calls tools or finishes the turn.
func (c *ccConv) read(ctx context.Context, p *ccProc, onText func(string)) (Turn, error) {
	var (
		buf    strings.Builder
		calls  []ToolCall
		gather <-chan time.Time
		deltas bool // text of the current message arrived as deltas
		newMsg bool
	)
	add := func(s string) {
		if s == "" {
			return
		}
		if newMsg && buf.Len() > 0 && !strings.HasSuffix(buf.String(), "\n") {
			s = "\n\n" + s
		}
		newMsg = false
		buf.WriteString(s)
		if onText != nil {
			onText(s)
		}
	}
	for {
		select {
		case <-ctx.Done():
			c.kill()
			return Turn{}, ctx.Err()
		case cl := <-c.calls:
			c.mu.Lock()
			_, live := c.waiting[cl.call.ID]
			c.mu.Unlock()
			if live {
				calls = append(calls, cl.call)
				if gather == nil {
					gather = time.After(ccGather)
				}
			}
		case <-gather:
			return Turn{Text: buf.String(), Calls: calls, Stop: StopTools}, nil
		case line, ok := <-p.events:
			if !ok {
				<-p.done
				c.mu.Lock()
				if c.proc == p {
					c.proc, c.inTurn = nil, false
				}
				c.mu.Unlock()
				if ctx.Err() != nil {
					return Turn{}, ctx.Err()
				}
				return Turn{}, c.exitError(p)
			}
			var ev ccEvent
			if json.Unmarshal(line, &ev) != nil {
				continue
			}
			switch ev.Type {
			case "system":
				if ev.SessionID != "" {
					c.mu.Lock()
					c.session = ev.SessionID
					c.mu.Unlock()
				}
			case "stream_event":
				if ev.Event == nil {
					continue
				}
				switch ev.Event.Type {
				case "message_start":
					deltas, newMsg = false, true
				case "content_block_delta":
					if ev.Event.Delta != nil && ev.Event.Delta.Type == "text_delta" {
						deltas = true
						add(ev.Event.Delta.Text)
					}
				}
			case "assistant":
				if !deltas && ev.Message != nil { // no partial messages: take the whole text
					newMsg = true
					for _, b := range ev.Message.Content {
						if b.Type == "text" {
							add(b.Text)
						}
					}
				}
				deltas = false
			case "result":
				if ev.SessionID != "" {
					c.mu.Lock()
					c.session = ev.SessionID
					c.mu.Unlock()
				}
				c.mu.Lock()
				c.inTurn = false
				c.mu.Unlock()
				t := Turn{Text: buf.String(), Stop: StopEnd}
				if ev.Usage != nil {
					t.InputTokens = ev.Usage.InputTokens + ev.Usage.CacheCreation + ev.Usage.CacheRead
					t.OutputTokens = ev.Usage.OutputTokens
					t.CachedTokens = ev.Usage.CacheRead
				}
				if ev.IsError || (ev.Subtype != "" && ev.Subtype != "success") {
					return t, resultError(ev)
				}
				return t, nil
			}
		}
	}
}

func resultError(ev ccEvent) error {
	msg := strings.TrimSpace(ev.Result)
	if msg == "" {
		msg = strings.Join(ev.Errors, "; ")
	}
	if msg == "" {
		msg = ev.Subtype
	}
	low := strings.ToLower(msg)
	if strings.Contains(low, "login") || strings.Contains(low, "log in") || strings.Contains(low, "auth") || strings.Contains(low, "api key") {
		msg += "\nRun `claude` in a terminal and log in with your Claude account, then try again."
	}
	return errors.New("Claude Code: " + msg)
}

// exitError explains why the process ended.
func (c *ccConv) exitError(p *ccProc) error {
	tail := strings.TrimSpace(StripANSI(p.stderr.String()))
	switch {
	case strings.Contains(tail, "unknown option") || strings.Contains(tail, "Unknown option"):
		return errors.New("this Claude Code is too old for CirSSH: run `claude update` in a terminal.\n" + tail)
	case tail != "":
		return errors.New("Claude Code stopped: " + tail)
	}
	if st := p.cmd.ProcessState; st != nil {
		return fmt.Errorf("Claude Code stopped (exit status %d)", st.ExitCode())
	}
	return errors.New("Claude Code stopped")
}

// tailBuf keeps the last max bytes written to it.
type tailBuf struct {
	mu  sync.Mutex
	b   []byte
	max int
}

func (t *tailBuf) Write(p []byte) (int, error) {
	t.mu.Lock()
	t.b = append(t.b, p...)
	if len(t.b) > t.max {
		t.b = t.b[len(t.b)-t.max:]
	}
	t.mu.Unlock()
	return len(p), nil
}

func (t *tailBuf) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}
