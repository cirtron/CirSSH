package ai

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pkg/sftp"

	"cirssh/internal/testsrv"
)

// fakeConv replies with scripted turns and records what it received.
type fakeConv struct {
	mu      sync.Mutex
	turns   []Turn
	got     [][]ToolResult
	texts   []string
	system  string
	failNth int // fail this call (1-based)
	calls   int
}

func (f *fakeConv) Send(ctx context.Context, results []ToolResult, text string, onText func(string)) (Turn, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.calls == f.failNth {
		return Turn{}, context.DeadlineExceeded
	}
	f.got = append(f.got, results)
	f.texts = append(f.texts, text)
	if len(f.turns) == 0 {
		return Turn{Text: "done", Stop: StopEnd}, nil
	}
	t := f.turns[0]
	f.turns = f.turns[1:]
	if onText != nil && t.Text != "" {
		onText(t.Text)
	}
	return t, nil
}

func call(id, name string, in map[string]any) ToolCall {
	b, _ := json.Marshal(in)
	return ToolCall{ID: id, Name: name, Input: b}
}

type rec struct {
	mu     sync.Mutex
	events []Event
	idle   chan struct{}
	wait   chan *Step
}

func newRec() *rec { return &rec{idle: make(chan struct{}, 10), wait: make(chan *Step, 10)} }

func (r *rec) emit(e Event) {
	r.mu.Lock()
	r.events = append(r.events, e)
	r.mu.Unlock()
	if e.Type == "busy" && !e.Busy {
		r.idle <- struct{}{}
	}
	if e.Type == "step" && e.Step.Status == "waiting" {
		r.wait <- e.Step
	}
}

func (r *rec) steps() []Step {
	r.mu.Lock()
	defer r.mu.Unlock()
	last := map[string]Step{}
	var order []string
	for _, e := range r.events {
		if e.Step != nil {
			if _, ok := last[e.Step.ID]; !ok {
				order = append(order, e.Step.ID)
			}
			last[e.Step.ID] = *e.Step
		}
	}
	out := make([]Step, 0, len(order))
	for _, id := range order {
		out = append(out, last[id])
	}
	return out
}

func waitIdle(t *testing.T, r *rec) {
	t.Helper()
	select {
	case <-r.idle:
	case <-time.After(20 * time.Second):
		t.Fatal("agent did not finish")
	}
}

func nextWait(t *testing.T, r *rec) *Step {
	t.Helper()
	select {
	case s := <-r.wait:
		return s
	case <-time.After(20 * time.Second):
		t.Fatal("no step waiting for approval")
	}
	return nil
}

func TestAgent(t *testing.T) {
	srv := testsrv.Start(t)
	ch := dial(t, srv)
	sc, _ := sftp.NewClient(ch.Client)
	defer sc.Close()
	dir := t.TempDir()
	r := newRec()
	fc := &fakeConv{}
	ag := NewAgent(Host{Ch: ch, Files: &Files{SFTP: sc, Ch: ch}}, ModeChannel, r.emit)
	ag.NewConv = func(system string, tools []ToolSpec) (Conversation, error) {
		fc.system = system
		return fc, nil
	}
	opts := Options{AutoReadOnly: true, Timeout: 10 * time.Second}

	// 1. A read-only command runs at once; a change waits; the user edits it.
	fc.turns = []Turn{
		{Text: "Looking.", Stop: StopTools, Calls: []ToolCall{
			call("c1", "run_command", map[string]any{"command": "echo hello", "reason": "test", "timeout_sec": 0}),
			call("c2", "run_command", map[string]any{"command": "touch " + filepath.Join(dir, "a"), "reason": "make a", "timeout_sec": 0}),
		}},
		{Text: "Done.", Stop: StopEnd},
	}
	if err := ag.Ask("p1", "check the server", opts, nil); err != nil {
		t.Fatal(err)
	}
	st := nextWait(t, r)
	if st.Command != "touch "+filepath.Join(dir, "a") || st.Why == "" || st.Auto {
		t.Fatalf("waiting step: %+v", st)
	}
	if err := ag.Ask("p1", "again", opts, nil); err == nil {
		t.Fatal("second Ask while busy accepted")
	}
	ag.Answer(st.ID, Answer{Run: true, Command: "touch " + filepath.Join(dir, "b")})
	waitIdle(t, r)
	if _, err := os.Stat(filepath.Join(dir, "b")); err != nil {
		t.Fatal("edited command did not run")
	}
	if _, err := os.Stat(filepath.Join(dir, "a")); err == nil {
		t.Fatal("original command ran instead of the edited one")
	}
	res := fc.got[1]
	if len(res) != 2 || !strings.Contains(res[0].Content, "hello") || res[0].IsError || !strings.Contains(res[1].Content, "user edited") {
		t.Fatalf("results: %+v", res)
	}
	if !strings.Contains(fc.system, "user: ") || !strings.Contains(fc.texts[0], "CHANNEL") || !strings.Contains(fc.texts[0], "check the server") {
		t.Fatalf("system/first message: %q / %q", fc.system, fc.texts[0])
	}
	steps := r.steps()
	if len(steps) != 2 || !steps[0].Auto || steps[0].Status != "done" || steps[1].Status != "done" {
		t.Fatalf("steps: %+v", steps)
	}

	// 2. Declined with a note; dangerous commands are marked.
	fc.turns = []Turn{
		{Stop: StopTools, Calls: []ToolCall{call("d1", "run_command", map[string]any{"command": "rm -rf " + dir, "reason": "clean", "timeout_sec": 0})}},
	}
	ag.Ask("p1", "clean up", opts, nil)
	st = nextWait(t, r)
	if st.Danger == "" {
		t.Fatalf("danger not marked: %+v", st)
	}
	ag.Answer(st.ID, Answer{Run: false, Note: "keep the files"})
	waitIdle(t, r)
	if res := fc.got[len(fc.got)-1]; !res[0].IsError || !strings.Contains(res[0].Content, "keep the files") {
		t.Fatalf("decline result: %+v", res)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("declined command ran")
	}

	// 3. Stop while waiting: the result is sent with the next message.
	fc.turns = []Turn{
		{Stop: StopTools, Calls: []ToolCall{call("s1", "run_command", map[string]any{"command": "touch x", "reason": "", "timeout_sec": 0})}},
	}
	ag.Ask("p1", "go", opts, nil)
	nextWait(t, r)
	ag.Stop()
	waitIdle(t, r)
	n := len(fc.got)
	ag.Ask("p1", "what now?", opts, nil)
	waitIdle(t, r)
	if got := fc.got[n]; len(got) != 1 || got[0].ID != "s1" || !strings.Contains(got[0].Content, "Stop") || fc.texts[n] != "what now?" {
		t.Fatalf("pending results: %+v %q", got, fc.texts[n])
	}

	// 4. write_file: diff, approval, backup.
	conf := filepath.Join(dir, "app.conf")
	os.WriteFile(conf, []byte("port=80\n"), 0o644)
	fc.turns = []Turn{
		{Stop: StopTools, Calls: []ToolCall{call("w1", "write_file", map[string]any{"path": conf, "content": "port=8080\n", "reason": "change port"})}},
	}
	ag.Ask("p1", "use port 8080", opts, nil)
	st = nextWait(t, r)
	if st.Tool != "write_file" || !strings.Contains(st.Diff, "- port=80\n+ port=8080") {
		t.Fatalf("write step: %+v", st)
	}
	ag.Answer(st.ID, Answer{Run: true})
	waitIdle(t, r)
	if b, _ := os.ReadFile(conf); string(b) != "port=8080\n" {
		t.Fatalf("written: %q", b)
	}
	if res := fc.got[len(fc.got)-1]; !strings.Contains(res[0].Content, ".cirssh-bak-") {
		t.Fatalf("write result: %+v", res)
	}

	// 5. Pause after many steps; read_file runs automatically.
	StepsBeforePause = 2
	defer func() { StepsBeforePause = 40 }()
	fc.turns = []Turn{
		{Stop: StopTools, Calls: []ToolCall{
			call("r1", "read_file", map[string]any{"path": conf, "max_bytes": 0}),
			call("r2", "run_command", map[string]any{"command": "echo 2", "reason": "", "timeout_sec": 0}),
			call("r3", "run_command", map[string]any{"command": "echo 3", "reason": "", "timeout_sec": 0}),
		}},
	}
	ag.Ask("p1", "many", opts, nil)
	st = nextWait(t, r)
	if st.Tool != "continue" {
		t.Fatalf("expected the continue question, got %+v", st)
	}
	ag.Answer(st.ID, Answer{Run: false})
	waitIdle(t, r)
	res = fc.got[len(fc.got)-1]
	if len(res) != 3 || res[0].Content != "port=8080\n" || !res[2].IsError {
		t.Fatalf("pause results: %+v", res)
	}

	// 6. Switching provider starts a new conversation; a failed request keeps nothing half-sent.
	calls := 0
	ag.NewConv = func(string, []ToolSpec) (Conversation, error) { calls++; return &fakeConv{failNth: 1}, nil }
	ag.Ask("p2", "hi", opts, nil)
	waitIdle(t, r)
	if calls != 1 {
		t.Fatalf("new conversation not started: %d", calls)
	}
	var sawErr bool
	for _, e := range r.events {
		sawErr = sawErr || e.Type == "error"
	}
	if !sawErr {
		t.Fatal("request error not reported")
	}
}
