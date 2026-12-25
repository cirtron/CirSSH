package sshconn

import (
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

// HostKeyDecider is asked whether to trust a host key that is not yet in
// known_hosts. Returning true saves the key.
type HostKeyDecider func(host, keyType, fingerprint string) bool

// ErrHostKeyChanged is returned when a server presents a key different
// from the one recorded in known_hosts.
type ErrHostKeyChanged struct {
	Host        string
	Fingerprint string
	File        string
	Line        int
}

func (e *ErrHostKeyChanged) Error() string {
	return fmt.Sprintf("WARNING: the host key for %s has CHANGED (now %s). This could be a man-in-the-middle attack. "+
		"If the change is expected, remove line %d of %s and connect again.", e.Host, e.Fingerprint, e.Line, e.File)
}

var khMu sync.Mutex // serialises known_hosts reads/writes inside this process

func ensureFile(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDONLY, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// hostKeyCallback builds a callback that checks known_hosts at path and
// asks decide for unknown keys.
func hostKeyCallback(path string, decide HostKeyDecider) (ssh.HostKeyCallback, error) {
	if err := ensureFile(path); err != nil {
		return nil, err
	}
	return func(hostname string, remote net.Addr, key ssh.PublicKey) error {
		khMu.Lock()
		check, err := knownhosts.New(path)
		khMu.Unlock()
		if err != nil {
			return err
		}
		err = check(hostname, remote, key)
		if err == nil {
			return nil
		}
		var ke *knownhosts.KeyError
		if !errors.As(err, &ke) {
			return err
		}
		fp := ssh.FingerprintSHA256(key)
		if len(ke.Want) > 0 {
			return &ErrHostKeyChanged{Host: hostname, Fingerprint: fp, File: ke.Want[0].Filename, Line: ke.Want[0].Line}
		}
		if decide == nil || !decide(hostname, key.Type(), fp) {
			return errors.New("host key not accepted")
		}
		khMu.Lock()
		defer khMu.Unlock()
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = f.WriteString(knownhosts.Line([]string{knownhosts.Normalize(hostname)}, key) + "\n")
		return err
	}, nil
}

// knownAlgorithms returns the host key algorithms already recorded for
// addr, so the handshake negotiates a key type we can verify instead of
// failing with a false "key changed" error.
func knownAlgorithms(path, addr string) []string {
	khMu.Lock()
	check, err := knownhosts.New(path)
	khMu.Unlock()
	if err != nil {
		return nil
	}
	var ke *knownhosts.KeyError
	if !errors.As(check(addr, &net.TCPAddr{IP: net.IPv4zero}, probeKey{}), &ke) {
		return nil
	}
	var algos []string
	seen := map[string]bool{}
	add := func(a string) {
		if !seen[a] {
			seen[a] = true
			algos = append(algos, a)
		}
	}
	for _, w := range ke.Want {
		switch t := w.Key.Type(); t {
		case ssh.KeyAlgoRSA:
			add(ssh.KeyAlgoRSASHA512)
			add(ssh.KeyAlgoRSASHA256)
			add(ssh.KeyAlgoRSA)
		default:
			add(t)
		}
	}
	return algos
}

// probeKey never matches a real key; it is used to list known keys.
type probeKey struct{}

func (probeKey) Type() string                        { return "cirssh-probe" }
func (probeKey) Marshal() []byte                     { return []byte("cirssh-probe") }
func (probeKey) Verify([]byte, *ssh.Signature) error { return errors.New("probe") }
