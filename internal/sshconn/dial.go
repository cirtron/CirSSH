// Package sshconn opens authenticated SSH connections.
package sshconn

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// Prompter is how the connection asks the user for input.
type Prompter interface {
	// Secret asks for a password/passphrase/answer. echo=false hides input.
	// ok=false means the user canceled.
	Secret(title, message string, echo bool) (value string, ok bool)
	// HostKey asks whether to trust an unknown host key.
	HostKey(host, keyType, fingerprint string) bool
}

// Config describes one connection attempt.
type Config struct {
	Host           string
	Port           int
	User           string
	AuthType       string // auto | password | key
	KeyPath        string
	Password       string // saved password, may be empty
	Passphrase     string // saved key passphrase, may be empty
	KnownHostsPath string
	Timeout        time.Duration
	KeepAlive      time.Duration
}

// Result carries the connection plus secrets the user typed during login,
// so the caller can offer to save them.
type Result struct {
	Client          *ssh.Client
	TypedPassword   string
	TypedPassphrase string
}

// Addr returns host:port for c.
func (c Config) Addr() string {
	port := c.Port
	if port == 0 {
		port = 22
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(port))
}

// Dial connects and authenticates.
func Dial(ctx context.Context, c Config, p Prompter) (*Result, error) {
	if c.Host == "" {
		return nil, errors.New("host is empty")
	}
	if c.User == "" {
		u, ok := p.Secret("Login", "User name for "+c.Host, true)
		if !ok || u == "" {
			return nil, ErrCanceled
		}
		c.User = u
	}
	if c.Timeout == 0 {
		c.Timeout = 15 * time.Second
	}
	addr := c.Addr()
	res := &Result{}

	hkcb, err := hostKeyCallback(c.KnownHostsPath, p.HostKey)
	if err != nil {
		return nil, err
	}

	var auths []ssh.AuthMethod
	authType := c.AuthType
	if authType == "" {
		authType = "auto"
	}

	// Public key.
	if (authType == "key" || authType == "auto") && c.KeyPath != "" {
		signer, typed, err := LoadSigner(c.KeyPath, c.Passphrase, func(attempt int) (string, bool) {
			msg := "Passphrase for key " + c.KeyPath
			if attempt > 1 {
				msg = "Wrong passphrase. " + msg
			}
			return p.Secret("Key passphrase", msg, false)
		})
		if err != nil {
			if authType == "key" {
				return nil, err
			}
		} else {
			if typed != c.Passphrase {
				res.TypedPassphrase = typed
			}
			auths = append(auths, ssh.PublicKeys(signer))
		}
	} else if authType == "key" {
		return nil, errors.New("no private key file set for this session")
	}

	// Password and keyboard-interactive.
	if authType == "password" || authType == "auto" {
		target := c.User + "@" + c.Host
		usedSaved := false
		nextPassword := func(retry bool) (string, bool) {
			if !usedSaved && c.Password != "" {
				usedSaved = true
				return c.Password, true
			}
			msg := "Password for " + target
			if retry {
				msg = "Access denied. " + msg
			}
			pw, ok := p.Secret("Password", msg, false)
			if ok {
				res.TypedPassword = pw
			}
			return pw, ok
		}
		calls := 0
		auths = append(auths, ssh.RetryableAuthMethod(ssh.PasswordCallback(func() (string, error) {
			calls++
			pw, ok := nextPassword(calls > 1)
			if !ok {
				return "", ErrCanceled
			}
			return pw, nil
		}), 3))
		kiCalls := 0
		auths = append(auths, ssh.RetryableAuthMethod(ssh.KeyboardInteractive(
			func(name, instruction string, questions []string, echos []bool) ([]string, error) {
				answers := make([]string, len(questions))
				if len(questions) == 0 {
					return answers, nil
				}
				kiCalls++
				for i, q := range questions {
					if !echos[i] && strings.Contains(strings.ToLower(q), "password") {
						pw, ok := nextPassword(kiCalls > 1 || calls > 0)
						if !ok {
							return nil, ErrCanceled
						}
						answers[i] = pw
						continue
					}
					msg := strings.TrimSpace(strings.Join([]string{name, instruction, q}, "\n"))
					a, ok := p.Secret("Server prompt", msg, echos[i])
					if !ok {
						return nil, ErrCanceled
					}
					answers[i] = a
				}
				return answers, nil
			}), 3))
	}
	if len(auths) == 0 {
		return nil, errors.New("no authentication method available")
	}

	cfg := &ssh.ClientConfig{
		User:              c.User,
		Auth:              auths,
		HostKeyCallback:   hkcb,
		HostKeyAlgorithms: knownAlgorithms(c.KnownHostsPath, addr),
		Timeout:           c.Timeout,
		ClientVersion:     "SSH-2.0-CirSSH_1.0",
	}

	d := net.Dialer{Timeout: c.Timeout, KeepAlive: 30 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connect %s: %w", addr, err)
	}
	// Abort the handshake if ctx is canceled (e.g. tab closed while a prompt is open).
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()

	sc, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		conn.Close()
		if ctx.Err() != nil {
			return nil, ErrCanceled
		}
		var changed *ErrHostKeyChanged
		if errors.As(err, &changed) {
			return nil, changed
		}
		if errors.Is(err, ErrCanceled) {
			return nil, ErrCanceled
		}
		return nil, fmt.Errorf("ssh login to %s failed: %w", addr, err)
	}
	if !stop() {
		sc.Close()
		return nil, ErrCanceled
	}
	res.Client = ssh.NewClient(sc, chans, reqs)
	if c.KeepAlive > 0 {
		go keepAlive(res.Client, c.KeepAlive)
	}
	return res, nil
}

func keepAlive(c *ssh.Client, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for range t.C {
		if _, _, err := c.SendRequest("keepalive@openssh.com", true, nil); err != nil {
			c.Close()
			return
		}
	}
}
