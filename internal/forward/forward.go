// Package forward implements SSH local (-L) and remote (-R) port forwarding.
package forward

import (
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"

	"cirssh/internal/store"

	"golang.org/x/crypto/ssh"
)

// Status reports whether a rule is active.
type Status struct {
	Rule   string `json:"rule"`
	Active bool   `json:"active"`
	Error  string `json:"error"`
}

// Set is the group of listeners for one connection.
type Set struct {
	mu        sync.Mutex
	listeners []net.Listener
	closed    bool
}

// Describe renders a rule like "L 127.0.0.1:8080 → db:5432".
func Describe(f store.Forward) string {
	bind := f.BindAddr
	if bind == "" {
		if f.Type == "R" {
			bind = "localhost"
		} else {
			bind = "127.0.0.1"
		}
	}
	return fmt.Sprintf("%s %s → %s", f.Type, net.JoinHostPort(bind, strconv.Itoa(f.BindPort)),
		net.JoinHostPort(f.DestHost, strconv.Itoa(f.DestPort)))
}

// Start opens every rule. A rule that fails is reported but does not stop the others.
func Start(c *ssh.Client, rules []store.Forward) (*Set, []Status) {
	s := &Set{}
	var st []Status
	for _, r := range rules {
		desc := Describe(r)
		ln, err := s.listen(c, r)
		if err != nil {
			st = append(st, Status{Rule: desc, Error: err.Error()})
			continue
		}
		s.mu.Lock()
		s.listeners = append(s.listeners, ln)
		s.mu.Unlock()
		st = append(st, Status{Rule: desc, Active: true})
	}
	return s, st
}

func (s *Set) listen(c *ssh.Client, r store.Forward) (net.Listener, error) {
	if r.BindPort <= 0 || r.BindPort > 65535 || r.DestPort <= 0 || r.DestPort > 65535 || r.DestHost == "" {
		return nil, fmt.Errorf("invalid rule")
	}
	dest := net.JoinHostPort(r.DestHost, strconv.Itoa(r.DestPort))
	switch r.Type {
	case "L":
		bind := r.BindAddr
		if bind == "" {
			bind = "127.0.0.1"
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(r.BindPort)))
		if err != nil {
			return nil, err
		}
		go serve(ln, func() (net.Conn, error) { return c.Dial("tcp", dest) })
		return ln, nil
	case "R":
		bind := r.BindAddr
		if bind == "" {
			bind = "localhost"
		}
		ln, err := c.Listen("tcp", net.JoinHostPort(bind, strconv.Itoa(r.BindPort)))
		if err != nil {
			return nil, err
		}
		go serve(ln, func() (net.Conn, error) { return net.Dial("tcp", dest) })
		return ln, nil
	}
	return nil, fmt.Errorf("unknown forward type %q", r.Type)
}

func serve(ln net.Listener, dial func() (net.Conn, error)) {
	for {
		in, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			out, err := dial()
			if err != nil {
				in.Close()
				return
			}
			pipe(in, out)
		}()
	}
}

func pipe(a, b net.Conn) {
	var once sync.Once
	closeBoth := func() { a.Close(); b.Close() }
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); io.Copy(a, b); once.Do(closeBoth) }()
	go func() { defer wg.Done(); io.Copy(b, a); once.Do(closeBoth) }()
	wg.Wait()
}

// Close stops all listeners.
func (s *Set) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	for _, ln := range s.listeners {
		ln.Close()
	}
}
