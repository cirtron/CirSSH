package ai

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"cirssh/internal/sshconn"
	"cirssh/internal/testsrv"
)

func dial(t *testing.T, srv *testsrv.Server) *Channel {
	t.Helper()
	res, err := sshconn.Dial(context.Background(), sshconn.Config{
		Host: srv.Host, Port: srv.Port, User: "bob", AuthType: "password", Password: srv.Password,
		KnownHostsPath: filepath.Join(t.TempDir(), "known_hosts"),
	}, &testsrv.Prompter{TrustHost: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Client.Close() })
	return &Channel{Client: res.Client}
}

func TestChannelRun(t *testing.T) {
	srv := testsrv.Start(t)
	ch := dial(t, srv)
	ctx := context.Background()

	r, err := ch.Run(ctx, "echo out; echo err >&2; exit 3", 10*time.Second)
	if err != nil || r.Exit != 3 || !strings.Contains(r.Output, "out") || !strings.Contains(r.Output, "err") {
		t.Fatalf("run: %+v %v", r, err)
	}

	r, _ = ch.Run(ctx, "sleep 5", 300*time.Millisecond)
	if !r.TimedOut || r.Exit != -1 || r.Duration > 3*time.Second {
		t.Fatalf("timeout: %+v", r)
	}

	cctx, cancel := context.WithCancel(ctx)
	go func() { time.Sleep(200 * time.Millisecond); cancel() }()
	r, _ = ch.Run(cctx, "sleep 5", 10*time.Second)
	if r.Exit != -1 || !strings.Contains(r.Note, "Stopped") || r.Duration > 3*time.Second {
		t.Fatalf("stop: %+v", r)
	}

	r, _ = ch.Run(ctx, "head -c 2000000 /dev/zero | tr '\\0' x", 10*time.Second)
	if len(r.Output) != MaxShown || !r.Truncated {
		t.Fatalf("cap: %d %v", len(r.Output), r.Truncated)
	}
	if a := ForAI(r.Output); len(a) > MaxForAI+100 || !strings.Contains(a, "bytes cut") {
		t.Fatalf("ForAI: %d", len(a))
	}
}

// A fake sudo on PATH: needs password "pw" on stdin unless -n and SUDO_NOPASS=1.
func fakeSudo(t *testing.T, nopass bool) []string {
	dir := t.TempDir()
	script := `#!/bin/sh
if [ "$1" = "-n" ]; then
  shift
  if [ "$SUDO_NOPASS" = 1 ]; then exec "$@"; fi
  echo "sudo: a password is required" >&2; exit 1
fi
if [ "$1" = "-S" ]; then
  shift; shift; shift   # -S -p ''
  read pw
  if [ "$pw" != "pw" ]; then echo "Sorry, try again." >&2; exit 1; fi
  exec "$@"
fi
echo "sudo: a terminal is required" >&2; exit 1
`
	os.WriteFile(filepath.Join(dir, "sudo"), []byte(script), 0o755)
	env := []string{"PATH=" + dir + ":" + os.Getenv("PATH")}
	if nopass {
		env = append(env, "SUDO_NOPASS=1")
	}
	return env
}

func TestChannelSudo(t *testing.T) {
	srv := testsrv.Start(t)
	srv.Env = fakeSudo(t, false)
	ch := dial(t, srv)
	asked := 0
	answer := "wrong"
	ch.AskSudo = func(context.Context) (string, bool) { asked++; return answer, true }
	ctx := context.Background()

	r, err := ch.Run(ctx, "sudo echo hi", 10*time.Second)
	if err != nil || r.Exit == 0 || !strings.Contains(r.Note, "wrong") {
		t.Fatalf("wrong password: %+v %v", r, err)
	}
	answer = "pw"
	r, _ = ch.Run(ctx, "sudo echo hi", 10*time.Second)
	if r.Exit != 0 || strings.TrimSpace(r.Output) != "hi" || asked != 2 {
		t.Fatalf("sudo: %+v asked=%d", r, asked)
	}
	r, _ = ch.Run(ctx, "sudo echo again", 10*time.Second)
	if r.Exit != 0 || asked != 2 {
		t.Fatalf("cached: %+v asked=%d", r, asked)
	}

	// Cancelled password prompt.
	ch.Forget()
	ch.AskSudo = func(context.Context) (string, bool) { return "", false }
	if _, err := ch.Run(ctx, "sudo echo x", 10*time.Second); err == nil {
		t.Fatal("cancelled sudo should fail")
	}

	// NOPASSWD: never asks.
	srv2 := testsrv.Start(t)
	srv2.Env = fakeSudo(t, true)
	ch2 := dial(t, srv2)
	ch2.AskSudo = func(context.Context) (string, bool) { t.Error("asked"); return "", false }
	r, _ = ch2.Run(ctx, "sudo echo free", 10*time.Second)
	if r.Exit != 0 || strings.TrimSpace(r.Output) != "free" {
		t.Fatalf("nopass: %+v", r)
	}
}

// fakeTerm echoes what is typed like a shell would, then runs a scripted reply.
type fakeTerm struct {
	mu    sync.Mutex
	tap   func([]byte)
	tail  []byte
	reply func(line string) string
}

func (f *fakeTerm) SetTap(fn func([]byte)) { f.mu.Lock(); f.tap = fn; f.mu.Unlock() }
func (f *fakeTerm) Tail() []byte           { f.mu.Lock(); defer f.mu.Unlock(); return f.tail }
func (f *fakeTerm) out(s string) {
	f.mu.Lock()
	tap := f.tap
	f.tail = []byte(s)
	f.mu.Unlock()
	if tap != nil {
		tap([]byte(s))
	}
}
func (f *fakeTerm) Write(p []byte) error {
	line := strings.TrimSuffix(string(p), "\r")
	go func() {
		// The echo wraps with a CR in the middle, then output arrives in pieces.
		f.out(line[:10] + "\r\n" + line[10:] + "\r\n")
		for _, part := range strings.SplitAfter(f.reply(line), "|") {
			f.out(strings.TrimSuffix(part, "|"))
			time.Sleep(5 * time.Millisecond)
		}
	}()
	return nil
}

func TestRunInTerminal(t *testing.T) {
	var id string
	ft := &fakeTerm{}
	ft.tail = []byte("\x1b[32mbob@web\x1b[0m:~$ ")
	ft.reply = func(line string) string {
		id = line[strings.Index(line, "CIRSSH:")+7:]
		id = id[:8]
		return "\x1b[1mhello\x1b[0m\r\nwor|ld\r\n\x1eCIRS|SH:" + id + ":7\x1e" + "bob@web:~$ "
	}
	r, err := RunInTerminal(context.Background(), ft, "echo hello", 5*time.Second)
	if err != nil || r.Exit != 7 || r.Output != "hello\nworld" {
		t.Fatalf("terminal run: %+v %v", r, err)
	}

	// Not at a prompt.
	ft.tail = []byte("-- INSERT --")
	if _, err := RunInTerminal(context.Background(), ft, "ls", time.Second); err != ErrTermBusy {
		t.Fatalf("busy: %v", err)
	}

	// No marker: timeout with the output so far.
	ft.tail = []byte("root@x:~# ")
	ft.reply = func(string) string { return "Password: " }
	r, _ = RunInTerminal(context.Background(), ft, "passwd", 300*time.Millisecond)
	if !r.TimedOut || r.Exit != -1 || r.Output != "Password:" {
		t.Fatalf("timeout: %+v", r)
	}
}

func TestAtPrompt(t *testing.T) {
	for s, want := range map[string]bool{
		"user@host:~$ ": true, "root@h:/# ": true, "% ": true, "\x1b[01;32mme@h\x1b[00m:\x1b[01;34m~\x1b[00m$ ": true,
		"Password: ": false, "": false, "--More--": false, "mysql> ": true,
	} {
		if AtPrompt([]byte(s)) != want {
			t.Errorf("AtPrompt(%q) != %v", s, want)
		}
	}
}
