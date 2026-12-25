package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"cirssh/internal/store"
)

// StepsBeforePause is how many tool calls run before the agent asks to go on.
var StepsBeforePause = 40

// Host is what the agent may use on the server.
type Host struct {
	Ch    *Channel // separate-channel commands (always present)
	Files *Files
	Term  Term // the visible terminal (nil if none)
}

// Step is one tool call as shown in the panel.
type Step struct {
	ID        string `json:"id"`
	Tool      string `json:"tool"` // run_command | read_file | write_file | continue
	Command   string `json:"command"`
	Path      string `json:"path"`
	Content   string `json:"content"` // write_file: the new content
	Diff      string `json:"diff"`
	Reason    string `json:"reason"`
	Mode      string `json:"mode"` // where a command runs
	Auto      bool   `json:"auto"` // ran without asking
	Danger    string `json:"danger"`
	Why       string `json:"why"`    // why approval is needed
	Status    string `json:"status"` // waiting | running | done | skipped | error | stopped
	Output    string `json:"output"`
	Exit      int    `json:"exit"`
	Ms        int64  `json:"ms"`
	Truncated bool   `json:"truncated"`
	Note      string `json:"note"`
}

// Event goes to the UI as "ai:event".
type Event struct {
	Type         string `json:"type"` // busy | text-delta | text | step | note | error | usage
	ID           string `json:"id"`   // message id for text-delta / text
	Text         string `json:"text"`
	Step         *Step  `json:"step,omitempty"`
	Busy         bool   `json:"busy"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
	CachedTokens int64  `json:"cachedTokens"`
}

// Answer is the user's decision on a waiting step.
type Answer struct {
	Run     bool   `json:"run"`
	Command string `json:"command"` // edited command ("" = as proposed)
	Content string `json:"content"` // edited file content ("" = as proposed)
	Note    string `json:"note"`    // optional message to the AI when skipping
}

// Options are read from the AI settings for each request.
type Options struct {
	AutoReadOnly bool
	Timeout      time.Duration
}

// Agent is the AI assistant of one tab.
type Agent struct {
	Host Host
	Emit func(Event)
	// NewConv starts a conversation with the chosen provider.
	NewConv NewConvFunc

	mu       sync.Mutex
	conv     Conversation
	provider string // id the conversation was started with
	mode     string
	sentMode string // mode the AI was last told about
	busy     bool
	cancel   context.CancelFunc
	waits    map[string]chan Answer
	pending  []ToolResult // results the model has not received yet (after Stop or an error)
	facts    string
	in, out  int64
	cached   int64
}

// NewAgent creates an agent; mode is ModeChannel or ModeTerminal.
func NewAgent(h Host, mode string, emit func(Event)) *Agent {
	if mode != ModeTerminal {
		mode = ModeChannel
	}
	return &Agent{Host: h, Emit: emit, mode: mode, waits: map[string]chan Answer{}}
}

// Tools offered to the model.
var Tools = []ToolSpec{
	{
		Name: "run_command",
		Description: "Run a shell command on the server and get its output and exit status. Read-only commands may run at once; " +
			"anything else is shown to the user, who may approve, edit or decline it. Use non-interactive commands only " +
			"(no editors, pagers or prompts; add --no-pager, -y only when the user agreed to the change).",
		Properties: map[string]any{
			"command":     map[string]any{"type": "string", "description": "The shell command (sh/bash syntax)."},
			"reason":      map[string]any{"type": "string", "description": "One short sentence for the user: why this command."},
			"timeout_sec": map[string]any{"type": "integer", "description": "Seconds before the command is stopped; 0 for the default."},
		},
	},
	{
		Name:        "read_file",
		Description: "Read a text file on the server (as the login user, up to 256 KB).",
		Properties: map[string]any{
			"path":      map[string]any{"type": "string", "description": "Absolute path."},
			"max_bytes": map[string]any{"type": "integer", "description": "Bytes to read; 0 for the default (64 KB)."},
		},
	},
	{
		Name: "write_file",
		Description: "Replace (or create) a text file on the server with the full new content. The user sees a diff and must approve. " +
			"The old file is kept as <path>.cirssh-bak-<time>; owner and permissions stay. Root-owned files are written with sudo.",
		Properties: map[string]any{
			"path":    map[string]any{"type": "string", "description": "Absolute path."},
			"content": map[string]any{"type": "string", "description": "The complete new file content."},
			"reason":  map[string]any{"type": "string", "description": "One short sentence for the user: what changes and why."},
		},
	},
}

// Mode returns where commands run.
func (a *Agent) Mode() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.mode
}

// SetMode switches where commands run (the AI is told with the next message).
func (a *Agent) SetMode(m string) {
	if m != ModeTerminal {
		m = ModeChannel
	}
	a.mu.Lock()
	a.mode = m
	a.mu.Unlock()
}

// Busy reports whether a request is running.
func (a *Agent) Busy() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.busy
}

// NewConvFunc starts a conversation with a provider.
type NewConvFunc func(system string, tools []ToolSpec) (Conversation, error)

// Ask sends the user's message and works until the model is done. It returns
// at once; progress arrives as events. newConv (if not nil) replaces how new
// conversations are started.
func (a *Agent) Ask(providerID, text string, opts Options, newConv NewConvFunc) error {
	a.mu.Lock()
	if a.busy {
		a.mu.Unlock()
		return errors.New("the AI is still working: wait or press Stop")
	}
	if newConv != nil {
		a.NewConv = newConv
	}
	switched := a.conv != nil && a.provider != providerID
	var old Conversation
	if switched {
		old = a.conv
		a.conv, a.pending, a.facts = nil, nil, ""
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.busy, a.cancel = true, cancel
	a.mu.Unlock()
	if switched {
		CloseConv(old)
		a.Emit(Event{Type: "note", Text: "Switched AI server: started a new conversation."})
	}
	a.Emit(Event{Type: "busy", Busy: true})

	go func() {
		defer func() {
			cancel()
			a.mu.Lock()
			a.busy, a.cancel = false, nil
			a.mu.Unlock()
			a.Emit(Event{Type: "busy", Busy: false})
		}()
		if err := a.run(ctx, providerID, text, opts); err != nil {
			if ctx.Err() != nil {
				a.Emit(Event{Type: "note", Text: "Stopped."})
			} else {
				a.Emit(Event{Type: "error", Text: err.Error()})
			}
		}
	}()
	return nil
}

// Stop cancels the running request (and a running command).
func (a *Agent) Stop() {
	a.mu.Lock()
	c := a.cancel
	a.mu.Unlock()
	if c != nil {
		c()
	}
}

// Reset stops and forgets the conversation.
func (a *Agent) Reset() {
	a.Stop()
	a.mu.Lock()
	old := a.conv
	a.conv, a.pending, a.facts, a.provider, a.sentMode = nil, nil, "", "", ""
	a.in, a.out, a.cached = 0, 0, 0
	a.mu.Unlock()
	if old != nil {
		CloseConv(old)
	}
}

// Close stops the agent and ends its conversation (the tab is closing).
func (a *Agent) Close() { a.Reset() }

// Answer passes the user's decision to a waiting step.
func (a *Agent) Answer(stepID string, ans Answer) error {
	a.mu.Lock()
	ch := a.waits[stepID]
	a.mu.Unlock()
	if ch == nil {
		return errors.New("this step is no longer waiting")
	}
	select {
	case ch <- ans:
		return nil
	default:
		return errors.New("already answered")
	}
}

func (a *Agent) run(ctx context.Context, providerID, text string, opts Options) error {
	a.mu.Lock()
	conv, mode, sentMode, newConv := a.conv, a.mode, a.sentMode, a.NewConv
	a.mu.Unlock()
	if conv == nil {
		facts := a.gatherFacts(ctx)
		c, err := newConv(systemPrompt(facts), Tools)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.conv, a.provider, a.facts, a.sentMode = c, providerID, facts, mode
		conv = c
		a.mu.Unlock()
		text = modeNote(mode) + "\n\n" + text
	} else if sentMode != mode {
		text = "[Note: " + modeNote(mode) + "]\n\n" + text
		a.mu.Lock()
		a.sentMode = mode
		a.mu.Unlock()
	}

	a.mu.Lock()
	results := a.pending
	a.pending = nil
	a.mu.Unlock()

	steps := 0
	for {
		msgID := store.NewID()
		turn, err := conv.Send(ctx, results, text, func(d string) {
			a.Emit(Event{Type: "text-delta", ID: msgID, Text: d})
		})
		if err != nil {
			a.mu.Lock()
			a.pending = results // keep them for the next message
			a.mu.Unlock()
			return err
		}
		text = ""
		a.mu.Lock()
		a.in += turn.InputTokens
		a.out += turn.OutputTokens
		a.cached += turn.CachedTokens
		usage := Event{Type: "usage", InputTokens: a.in, OutputTokens: a.out, CachedTokens: a.cached}
		a.mu.Unlock()
		a.Emit(Event{Type: "text", ID: msgID, Text: turn.Text})
		a.Emit(usage)
		if turn.Note != "" {
			a.Emit(Event{Type: "note", Text: turn.Note})
		}
		switch turn.Stop {
		case StopTools:
		case StopMaxTokens:
			a.Emit(Event{Type: "note", Text: "The answer was cut off (too long). Send \"continue\" to let the AI go on."})
			return nil
		default:
			return nil
		}

		results = make([]ToolResult, 0, len(turn.Calls))
		for _, call := range turn.Calls {
			if steps > 0 && steps%StepsBeforePause == 0 {
				if !a.askContinue(ctx, steps) {
					results = append(results, ToolResult{ID: call.ID, Content: "Not run: the user stopped after " + fmt.Sprint(steps) + " steps.", IsError: true})
					continue
				}
			}
			steps++
			if ctx.Err() != nil {
				results = append(results, ToolResult{ID: call.ID, Content: "Not run: the user pressed Stop.", IsError: true})
				continue
			}
			results = append(results, a.handle(ctx, call, opts))
		}
		if ctx.Err() != nil {
			a.mu.Lock()
			a.pending = results
			a.mu.Unlock()
			return ctx.Err()
		}
	}
}

func modeNote(mode string) string {
	if mode == ModeTerminal {
		return "Command mode: TERMINAL. run_command types commands into the user's interactive terminal: `cd`, variables " +
			"and `sudo -i` carry over between commands, and the user sees everything. Avoid pagers (use --no-pager, | cat) " +
			"and prompts; if sudo asks for a password the user types it in the terminal."
	}
	return "Command mode: CHANNEL. Each run_command runs on its own fresh, non-interactive channel: `cd` and variables do not " +
		"carry over (use absolute paths or `cd /dir && cmd`). Put `sudo` only at the very start of a command (e.g. " +
		"`sudo systemctl restart nginx`, or `sudo sh -c '...'` for pipes/redirections); CirSSH supplies the password."
}

func systemPrompt(facts string) string {
	return `You are the AI assistant inside CirSSH, an SSH client. You help the user set up and debug the Linux/Unix server of this tab, by running commands on it with your tools.

How to work:
- First investigate with read-only commands (status, logs, config files) before proposing changes. Keep each command focused and its output small (use head, tail -n, grep, --no-pager).
- Before every change, say briefly what you will change and why. Commands that change the server wait for the user's approval; the user may edit or decline them. If declined, do not try to get around it: ask or suggest another way.
- Back up config files before editing them (write_file does this automatically). After a change, check it: test the config (nginx -t, sshd -t, apachectl -t, named-checkconf…) BEFORE reloading or restarting, then verify the service works.
- Never reboot, shut down, wipe or format disks, delete data recursively, flush the firewall, or stop SSH/networking unless the user explicitly asks for exactly that — they could lose access to the server.
- Never print or ask for passwords or private keys. If a secret is needed, tell the user to enter it themselves.
- If a command fails, read the error and adapt. Stop and ask when you are unsure what the user wants.
- When done, give a short summary: what was wrong, what you changed (with backup file names), and how to undo it.
- Reply in the language the user writes in. Be concise.

Server facts (gathered at the start):
` + facts
}

const factsCmd = `uname -srm 2>/dev/null; grep -E '^(PRETTY_NAME|ID|ID_LIKE|VERSION_ID)=' /etc/os-release 2>/dev/null; echo "hostname: $(hostname 2>/dev/null)"; echo "user: $(id -un) (uid $(id -u))"; echo "shell: $SHELL"; echo "home: $HOME"; for c in sudo systemctl service docker podman apt dnf yum apk nginx apache2 httpd mysql psql php python3 node; do command -v $c >/dev/null 2>&1 && printf '%s ' $c; done; echo`

func (a *Agent) gatherFacts(ctx context.Context) string {
	if a.Host.Ch == nil {
		return "(unknown)"
	}
	r, err := a.Host.Ch.exec(ctx, factsCmd, "", 15*time.Second)
	if err != nil || strings.TrimSpace(r.Output) == "" {
		return "(could not be read)"
	}
	lines := strings.Split(strings.TrimSpace(r.Output), "\n")
	if n := len(lines); n > 0 {
		lines[n-1] = "available programs: " + lines[n-1]
	}
	return strings.Join(lines, "\n")
}

// askContinue pauses after many steps.
func (a *Agent) askContinue(ctx context.Context, steps int) bool {
	st := &Step{ID: store.NewID(), Tool: "continue", Status: "waiting",
		Why: fmt.Sprintf("The AI has used %d tools for this request. Let it continue?", steps)}
	ans, ok := a.wait(ctx, st)
	st.Status = "done"
	if !ok || !ans.Run {
		st.Status = "skipped"
	}
	a.Emit(Event{Type: "step", Step: st})
	return ok && ans.Run
}

// wait shows a waiting step and blocks until the user answers or Stop.
func (a *Agent) wait(ctx context.Context, st *Step) (Answer, bool) {
	ch := make(chan Answer, 1)
	a.mu.Lock()
	a.waits[st.ID] = ch
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		delete(a.waits, st.ID)
		a.mu.Unlock()
	}()
	a.Emit(Event{Type: "step", Step: st})
	select {
	case ans := <-ch:
		return ans, true
	case <-ctx.Done():
		return Answer{}, false
	}
}

type cmdInput struct {
	Command    string  `json:"command"`
	Reason     string  `json:"reason"`
	TimeoutSec int     `json:"timeout_sec"`
	Path       string  `json:"path"`
	MaxBytes   int     `json:"max_bytes"`
	Content    *string `json:"content"`
}

func (a *Agent) handle(ctx context.Context, call ToolCall, opts Options) ToolResult {
	var in cmdInput
	if err := json.Unmarshal(call.Input, &in); err != nil {
		return ToolResult{ID: call.ID, Content: "Invalid tool input (not valid JSON): " + err.Error(), IsError: true}
	}
	switch call.Name {
	case "run_command":
		if strings.TrimSpace(in.Command) == "" {
			return ToolResult{ID: call.ID, Content: "Invalid input: command is empty.", IsError: true}
		}
		return a.runCommand(ctx, call.ID, in, opts)
	case "read_file":
		if !strings.HasPrefix(in.Path, "/") && !strings.HasPrefix(in.Path, "~") {
			return ToolResult{ID: call.ID, Content: "Invalid input: path must be absolute.", IsError: true}
		}
		return a.readFile(ctx, call.ID, in, opts)
	case "write_file":
		if !strings.HasPrefix(in.Path, "/") || in.Content == nil {
			return ToolResult{ID: call.ID, Content: "Invalid input: an absolute path and the full content are required.", IsError: true}
		}
		return a.writeFile(ctx, call.ID, in)
	}
	return ToolResult{ID: call.ID, Content: "Unknown tool " + call.Name, IsError: true}
}

func (a *Agent) runCommand(ctx context.Context, id string, in cmdInput, opts Options) ToolResult {
	mode := a.Mode()
	v := Classify(in.Command)
	st := &Step{ID: store.NewID(), Tool: "run_command", Command: in.Command, Reason: in.Reason, Mode: mode, Danger: v.Danger, Exit: -1}
	if opts.AutoReadOnly && v.ReadOnly {
		st.Auto = true
	} else {
		st.Status = "waiting"
		st.Why = v.Why
		if !opts.AutoReadOnly && v.ReadOnly {
			st.Why = "you asked to approve every command"
		}
		ans, ok := a.wait(ctx, st)
		if !ok {
			st.Status = "stopped"
			a.Emit(Event{Type: "step", Step: st})
			return ToolResult{ID: id, Content: "Not run: the user pressed Stop.", IsError: true}
		}
		if !ans.Run {
			st.Status, st.Note = "skipped", ans.Note
			a.Emit(Event{Type: "step", Step: st})
			msg := "The user declined to run this command."
			if ans.Note != "" {
				msg += " The user says: " + ans.Note
			}
			return ToolResult{ID: id, Content: msg, IsError: true}
		}
		if c := strings.TrimSpace(ans.Command); c != "" && c != strings.TrimSpace(in.Command) {
			st.Command, st.Note = c, "edited by the user"
		}
	}

	timeout := opts.Timeout
	if in.TimeoutSec > 0 {
		timeout = time.Duration(in.TimeoutSec) * time.Second
	}
	st.Status = "running"
	a.Emit(Event{Type: "step", Step: st})
	var (
		res Result
		err error
	)
	if mode == ModeTerminal {
		if a.Host.Term == nil {
			err = errors.New("no terminal")
		} else {
			res, err = RunInTerminal(ctx, a.Host.Term, st.Command, timeout)
		}
	} else {
		res, err = a.Host.Ch.Run(ctx, st.Command, timeout)
	}
	if err != nil {
		st.Status, st.Output = "error", err.Error()
		a.Emit(Event{Type: "step", Step: st})
		return ToolResult{ID: id, Content: "Could not run the command: " + err.Error(), IsError: true}
	}
	st.Status, st.Output, st.Exit, st.Ms, st.Truncated = "done", res.Output, res.Exit, res.Duration.Milliseconds(), res.Truncated
	if res.Note != "" {
		st.Note = strings.TrimSpace(st.Note + " " + res.Note)
	}
	if ctx.Err() != nil {
		st.Status = "stopped"
	}
	a.Emit(Event{Type: "step", Step: st})

	var b strings.Builder
	if st.Note == "edited by the user" || strings.HasPrefix(st.Note, "edited by the user") {
		fmt.Fprintf(&b, "The user edited the command before running it. It ran as:\n%s\n\n", st.Command)
	}
	if res.Exit >= 0 {
		fmt.Fprintf(&b, "Exit status: %d\n", res.Exit)
	}
	if res.Note != "" {
		b.WriteString(res.Note + "\n")
	}
	out := ForAI(res.Output)
	if out == "" {
		out = "(no output)"
	}
	b.WriteString("Output:\n" + out)
	return ToolResult{ID: id, Content: b.String(), IsError: res.Exit != 0}
}

func (a *Agent) readFile(ctx context.Context, id string, in cmdInput, opts Options) ToolResult {
	st := &Step{ID: store.NewID(), Tool: "read_file", Path: in.Path, Auto: opts.AutoReadOnly, Exit: -1}
	if !opts.AutoReadOnly {
		st.Status, st.Why = "waiting", "you asked to approve every step"
		ans, ok := a.wait(ctx, st)
		if !ok || !ans.Run {
			st.Status = "skipped"
			a.Emit(Event{Type: "step", Step: st})
			return ToolResult{ID: id, Content: "The user declined to let you read this file.", IsError: true}
		}
	}
	if a.Host.Files == nil {
		return ToolResult{ID: id, Content: "File access is not available; use run_command with cat.", IsError: true}
	}
	s, err := a.Host.Files.Read(in.Path, in.MaxBytes)
	if err != nil {
		st.Status, st.Output = "error", err.Error()
		a.Emit(Event{Type: "step", Step: st})
		return ToolResult{ID: id, Content: err.Error(), IsError: true}
	}
	st.Status, st.Output, st.Exit = "done", s, 0
	a.Emit(Event{Type: "step", Step: st})
	return ToolResult{ID: id, Content: ForAI(s)}
}

func (a *Agent) writeFile(ctx context.Context, id string, in cmdInput) ToolResult {
	if a.Host.Files == nil {
		return ToolResult{ID: id, Content: "File access is not available on this server.", IsError: true}
	}
	content := *in.Content
	old, exists := a.Host.Files.Current(ctx, in.Path)
	st := &Step{ID: store.NewID(), Tool: "write_file", Path: in.Path, Content: content, Reason: in.Reason, Status: "waiting", Exit: -1,
		Why: "changes a file on the server"}
	if exists {
		st.Diff = Diff(old, content)
		if st.Diff == "" {
			return ToolResult{ID: id, Content: "The file already has exactly this content; nothing written."}
		}
	} else {
		st.Diff = Diff("", content)
		st.Why = "creates a new file on the server"
	}
	if d := Danger("cat > " + in.Path); d != "" {
		st.Danger = d
	}
	ans, ok := a.wait(ctx, st)
	if !ok || !ans.Run {
		st.Status = "skipped"
		if !ok {
			st.Status = "stopped"
		}
		st.Note = ans.Note
		a.Emit(Event{Type: "step", Step: st})
		msg := "The user declined this file change."
		if ans.Note != "" {
			msg += " The user says: " + ans.Note
		}
		return ToolResult{ID: id, Content: msg, IsError: true}
	}
	edited := false
	if ans.Content != "" && ans.Content != content {
		content, edited = ans.Content, true
		st.Content, st.Diff, st.Note = content, Diff(old, content), "edited by the user"
	}
	st.Status = "running"
	a.Emit(Event{Type: "step", Step: st})
	bak, err := a.Host.Files.Write(ctx, in.Path, content)
	if err != nil {
		st.Status, st.Output = "error", err.Error()
		a.Emit(Event{Type: "step", Step: st})
		return ToolResult{ID: id, Content: "Write failed: " + err.Error(), IsError: true}
	}
	st.Status, st.Exit = "done", 0
	msg := "Written " + in.Path + "."
	if bak != "" {
		msg += " Backup of the old file: " + bak
	}
	st.Output = msg
	a.Emit(Event{Type: "step", Step: st})
	if edited {
		msg += "\nThe user edited the content before writing; the file now contains:\n" + ForAI(content)
	}
	return ToolResult{ID: id, Content: msg}
}
