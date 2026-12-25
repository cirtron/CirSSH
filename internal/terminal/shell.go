// Package terminal runs an interactive PTY shell over SSH.
package terminal

import (
	"io"
	"sync"

	"golang.org/x/crypto/ssh"
)

// Shell is one interactive login shell.
type Shell struct {
	sess  *ssh.Session
	stdin io.WriteCloser
	mu    sync.Mutex
	once  sync.Once
	tap   func([]byte) // extra reader of the output (AI commands run in the terminal)
	tail  []byte       // last bytes of output, to see whether a prompt is showing
}

const tailSize = 512

// Start opens a session with a PTY of cols x rows and starts the user's
// shell. onData receives output; onExit is called once when the shell ends.
func Start(c *ssh.Client, cols, rows int, onData func([]byte), onExit func(error)) (*Shell, error) {
	if cols <= 0 {
		cols = 80
	}
	if rows <= 0 {
		rows = 24
	}
	sess, err := c.NewSession()
	if err != nil {
		return nil, err
	}
	modes := ssh.TerminalModes{
		ssh.ECHO:          1,
		ssh.TTY_OP_ISPEED: 115200,
		ssh.TTY_OP_OSPEED: 115200,
	}
	if err := sess.RequestPty("xterm-256color", rows, cols, modes); err != nil {
		sess.Close()
		return nil, err
	}
	_ = sess.Setenv("LANG", "en_US.UTF-8") // usually refused by AcceptEnv; harmless
	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	stdout, err := sess.StdoutPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	stderr, err := sess.StderrPipe()
	if err != nil {
		sess.Close()
		return nil, err
	}
	if err := sess.Shell(); err != nil {
		sess.Close()
		return nil, err
	}
	sh := &Shell{sess: sess, stdin: stdin}

	var wg sync.WaitGroup
	pump := func(r io.Reader) {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				out := make([]byte, n)
				copy(out, buf[:n])
				sh.mu.Lock()
				onData(out)
				sh.tail = append(sh.tail, out...)
				if len(sh.tail) > tailSize {
					sh.tail = append([]byte(nil), sh.tail[len(sh.tail)-tailSize:]...)
				}
				if sh.tap != nil {
					sh.tap(out)
				}
				sh.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}
	wg.Add(2)
	go pump(stdout)
	go pump(stderr)
	go func() {
		err := sess.Wait()
		wg.Wait()
		if onExit != nil {
			onExit(err)
		}
	}()
	return sh, nil
}

// Write sends keyboard input to the shell.
func (s *Shell) Write(p []byte) error {
	_, err := s.stdin.Write(p)
	return err
}

// SetTap sets (or with nil removes) a function that also receives the output.
func (s *Shell) SetTap(f func([]byte)) {
	s.mu.Lock()
	s.tap = f
	s.mu.Unlock()
}

// Tail returns the last bytes the shell printed.
func (s *Shell) Tail() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]byte(nil), s.tail...)
}

// Resize changes the PTY size.
func (s *Shell) Resize(cols, rows int) error {
	if cols <= 0 || rows <= 0 {
		return nil
	}
	return s.sess.WindowChange(rows, cols)
}

// Close ends the shell session.
func (s *Shell) Close() {
	s.once.Do(func() { s.sess.Close() })
}
