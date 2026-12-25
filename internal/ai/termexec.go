package ai

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Term is the visible terminal (implemented by terminal.Shell).
type Term interface {
	Write(p []byte) error
	SetTap(func([]byte))
	Tail() []byte
}

// ErrTermBusy is returned when the terminal is not at a shell prompt.
var ErrTermBusy = errors.New("the terminal is busy (not at a shell prompt): finish what is running there, or switch the AI to the separate channel")

var (
	ansiRe   = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][0-9A-Za-z]|\x1b[=>78]`)
	promptRe = regexp.MustCompile(`[$#%>] ?$`)
)

// StripANSI removes terminal escape sequences and carriage returns.
func StripANSI(s string) string {
	s = ansiRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	// A lone \r returns to the line start: keep what was written last.
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		if j := strings.LastIndex(l, "\r"); j >= 0 {
			lines[i] = l[j+1:]
		}
	}
	return strings.Join(lines, "\n")
}

// AtPrompt reports whether the terminal output ends with a shell prompt.
func AtPrompt(tail []byte) bool {
	s := StripANSI(string(tail))
	if i := strings.LastIndex(s, "\n"); i >= 0 {
		s = s[i+1:]
	}
	return promptRe.MatchString(s) && strings.TrimSpace(s) != ""
}

// RunInTerminal types cmd into the visible terminal and returns its output.
// The command is followed by printf '\036CIRSSH:<id>:%d\036' $? so the end and
// the exit status can be found; the echoed command line contains the text
// "\036" rather than the byte, so it cannot be mistaken for the marker.
func RunInTerminal(ctx context.Context, t Term, cmd string, timeout time.Duration) (Result, error) {
	if !AtPrompt(t.Tail()) {
		return Result{}, ErrTermBusy
	}
	if timeout <= 0 || timeout > MaxTimout {
		timeout = MaxTimout
	}
	var idb [4]byte
	_, _ = rand.Read(idb[:])
	id := hex.EncodeToString(idb[:])
	marker := regexp.MustCompile("\x1eCIRSSH:" + id + ":(-?[0-9]+)\x1e")

	var (
		mu   sync.Mutex
		buf  bytes.Buffer
		done = make(chan struct{}, 1)
	)
	t.SetTap(func(b []byte) {
		mu.Lock()
		if buf.Len() < MaxShown*2 {
			buf.Write(b)
		}
		found := marker.Match(buf.Bytes())
		mu.Unlock()
		if found {
			select {
			case done <- struct{}{}:
			default:
			}
		}
	})
	defer t.SetTap(nil)

	line := " " + strings.TrimRight(cmd, "\n") + "; printf '\\036CIRSSH:" + id + ":%d\\036' $?"
	line = strings.ReplaceAll(line, "\n", "\r")
	start := time.Now()
	if err := t.Write([]byte(line + "\r")); err != nil {
		return Result{}, err
	}
	res := Result{Exit: -1}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
	case <-timer.C:
		res.TimedOut = true
		res.Note = fmt.Sprintf("No result after %s. The command may still be running or waiting for input in the terminal (the user can press Ctrl+C).", timeout)
	case <-ctx.Done():
		res.Note = "Stopped by the user (the command may still be running in the terminal)."
	}
	res.Duration = time.Since(start)
	mu.Lock()
	raw := buf.String()
	mu.Unlock()
	res.Output, res.Exit = parseTermOutput(raw, id, marker)
	if len(res.Output) > MaxShown {
		res.Output = res.Output[:MaxShown]
		res.Truncated = true
	}
	return res, nil
}

// parseTermOutput takes what the terminal printed after the command was typed
// and returns the command's own output and exit status.
func parseTermOutput(raw, id string, marker *regexp.Regexp) (string, int) {
	exit := -1
	end := len(raw)
	if m := marker.FindStringSubmatchIndex(raw); m != nil {
		end = m[0]
		exit, _ = strconv.Atoi(raw[m[2]:m[3]])
	}
	body := raw[:end]
	// Skip the echoed command: it ends with "...:%d\036' $?" then a newline.
	echoEnd := "CIRSSH:" + id + ":%d\\036' $?"
	if i := strings.Index(body, echoEnd); i >= 0 {
		body = body[i+len(echoEnd):]
		if j := strings.Index(body, "\n"); j >= 0 {
			body = body[j+1:]
		} else {
			body = ""
		}
	} else if j := strings.Index(body, "\n"); j >= 0 {
		body = body[j+1:]
	}
	return strings.TrimRight(StripANSI(body), "\n "), exit
}
