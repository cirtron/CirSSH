package ai

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Output limits.
const (
	MaxShown  = 1 << 20  // bytes of output kept for the panel
	MaxForAI  = 30 << 10 // bytes of output sent to the model
	MaxTimout = 600 * time.Second
)

// Result is the outcome of one command.
type Result struct {
	Output    string        `json:"output"`
	Exit      int           `json:"exit"` // -1 = unknown (killed, timed out)
	Duration  time.Duration `json:"-"`
	Truncated bool          `json:"truncated"`
	TimedOut  bool          `json:"timedOut"`
	Note      string        `json:"note"`
}

// capBuffer keeps at most max bytes and counts the rest.
type capBuffer struct {
	mu      sync.Mutex
	b       bytes.Buffer
	max     int
	dropped int
}

func (c *capBuffer) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	room := c.max - c.b.Len()
	if room > 0 {
		n := min(room, len(p))
		c.b.Write(p[:n])
		c.dropped += len(p) - n
	} else {
		c.dropped += len(p)
	}
	return len(p), nil
}

func (c *capBuffer) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.b.String()
}

// Channel runs commands on separate SSH sessions of an existing connection.
type Channel struct {
	Client *ssh.Client
	// AskSudo asks the user for the sudo password; ok=false if they cancel.
	AskSudo func(ctx context.Context) (password string, ok bool)

	mu       sync.Mutex
	sudoPass string // kept in memory for this connection only
	nopass   bool   // sudo works without a password
}

var sudoPrefix = regexp.MustCompile(`^sudo(\s+(-[A-Za-z]+|-[ug]\s+\S+))*\s+`)

// Run runs cmd and returns its combined output. A leading "sudo" is given the
// password on stdin (asked once per connection) unless sudo needs none.
func (ch *Channel) Run(ctx context.Context, cmd string, timeout time.Duration) (Result, error) {
	stdin := ""
	if loc := sudoPrefix.FindStringIndex(cmd); loc != nil {
		pw, err := ch.sudoPassword(ctx)
		if err != nil {
			return Result{}, err
		}
		if pw != "" {
			// sudo -S reads the password from stdin; -p '' hides its prompt.
			cmd = "sudo -S -p '' " + cmd[len("sudo "):]
			stdin = pw + "\n"
		} else {
			cmd = "sudo -n " + cmd[len("sudo "):]
		}
	}
	res, err := ch.exec(ctx, cmd, stdin, timeout)
	if err == nil && stdin != "" && res.Exit != 0 && regexp.MustCompile(`(?i)incorrect password|sorry, try again|authentication failure`).MatchString(res.Output) {
		ch.mu.Lock()
		ch.sudoPass = ""
		ch.mu.Unlock()
		res.Note = "The sudo password was wrong; it will be asked again next time."
	}
	return res, err
}

// sudoPassword returns the cached password, "" if sudo needs none, or asks.
func (ch *Channel) sudoPassword(ctx context.Context) (string, error) {
	ch.mu.Lock()
	pw, nopass := ch.sudoPass, ch.nopass
	ch.mu.Unlock()
	if nopass || pw != "" {
		return pw, nil
	}
	if r, err := ch.exec(ctx, "sudo -n true", "", 15*time.Second); err == nil && r.Exit == 0 {
		ch.mu.Lock()
		ch.nopass = true
		ch.mu.Unlock()
		return "", nil
	}
	if ch.AskSudo == nil {
		return "", errors.New("sudo needs a password")
	}
	pw, ok := ch.AskSudo(ctx)
	if !ok {
		return "", errors.New("sudo password not given")
	}
	ch.mu.Lock()
	ch.sudoPass = pw
	ch.mu.Unlock()
	return pw, nil
}

// Forget clears the cached sudo password.
func (ch *Channel) Forget() {
	ch.mu.Lock()
	ch.sudoPass, ch.nopass = "", false
	ch.mu.Unlock()
}

func (ch *Channel) exec(ctx context.Context, cmd, stdin string, timeout time.Duration) (Result, error) {
	if timeout <= 0 || timeout > MaxTimout {
		timeout = MaxTimout
	}
	sess, err := ch.Client.NewSession()
	if err != nil {
		return Result{}, fmt.Errorf("open channel: %w", err)
	}
	defer sess.Close()
	out := &capBuffer{max: MaxShown}
	sess.Stdout = out
	sess.Stderr = out
	if stdin != "" {
		sess.Stdin = strings.NewReader(stdin)
	} else {
		sess.Stdin = eofReader{}
	}
	start := time.Now()
	if err := sess.Start(cmd); err != nil {
		return Result{}, fmt.Errorf("start command: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- sess.Wait() }()

	res := Result{Exit: -1}
	t := time.NewTimer(timeout)
	defer t.Stop()
	select {
	case err = <-done:
		var ee *ssh.ExitError
		switch {
		case err == nil:
			res.Exit = 0
		case errors.As(err, &ee):
			res.Exit = ee.ExitStatus()
		}
	case <-t.C:
		res.TimedOut = true
		_ = sess.Signal(ssh.SIGKILL)
		sess.Close()
		res.Note = fmt.Sprintf("Stopped after %s (timeout).", timeout)
	case <-ctx.Done():
		_ = sess.Signal(ssh.SIGKILL)
		sess.Close()
		res.Note = "Stopped by the user."
	}
	res.Duration = time.Since(start)
	res.Output = out.String()
	res.Truncated = out.dropped > 0
	return res, nil
}

type eofReader struct{}

func (eofReader) Read([]byte) (int, error) { return 0, io.EOF }

// ForAI shortens output for the model, keeping the start and the end.
func ForAI(s string) string {
	if len(s) <= MaxForAI {
		return s
	}
	head := s[:MaxForAI/3]
	tail := s[len(s)-MaxForAI*2/3:]
	return head + fmt.Sprintf("\n… [%d bytes cut] …\n", len(s)-len(head)-len(tail)) + tail
}
