package sshconn

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"
	"os"

	"github.com/kayrus/putty"
	"golang.org/x/crypto/ssh"
)

// ErrCanceled is returned when the user dismisses a prompt.
var ErrCanceled = errors.New("canceled by user")

// AskFunc asks the user for a secret. ok=false means the user canceled.
type AskFunc func(attempt int) (value string, ok bool)

// LoadSigner reads a private key file in OpenSSH, PEM (PKCS#1/PKCS#8) or
// PuTTY .ppk (v2/v3) format. If the key is encrypted, passphrase is tried
// first and ask is called (up to 3 times) when it is empty or wrong.
// It returns the signer and the passphrase that worked ("" if none needed).
func LoadSigner(path, passphrase string, ask AskFunc) (ssh.Signer, string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", fmt.Errorf("read key %s: %w", path, err)
	}
	return ParseSigner(data, passphrase, ask)
}

// ParseSigner is LoadSigner for in-memory key data.
func ParseSigner(data []byte, passphrase string, ask AskFunc) (ssh.Signer, string, error) {
	if bytes.HasPrefix(bytes.TrimSpace(data), []byte("PuTTY-User-Key-File-")) {
		return parsePPK(data, passphrase, ask)
	}

	signer, err := ssh.ParsePrivateKey(data)
	if err == nil {
		return signer, "", nil
	}
	var missing *ssh.PassphraseMissingError
	if !errors.As(err, &missing) {
		return nil, "", fmt.Errorf("parse key: %w", err)
	}
	return withPassphrase(passphrase, ask, func(pw string) (ssh.Signer, error) {
		return ssh.ParsePrivateKeyWithPassphrase(data, []byte(pw))
	})
}

func parsePPK(data []byte, passphrase string, ask AskFunc) (ssh.Signer, string, error) {
	build := func(pw string) (ssh.Signer, error) {
		// putty.Key.decrypt mutates the key, so parse fresh each attempt.
		k, err := putty.New(data)
		if err != nil {
			return nil, fmt.Errorf("parse .ppk: %w", err)
		}
		raw, err := k.ParseRawPrivateKey([]byte(pw))
		if err != nil {
			return nil, err
		}
		if p, ok := raw.(*ed25519.PrivateKey); ok {
			raw = *p
		}
		return ssh.NewSignerFromKey(raw)
	}
	k, err := putty.New(data)
	if err != nil {
		return nil, "", fmt.Errorf("parse .ppk: %w", err)
	}
	if k.Encryption == "none" {
		s, err := build("")
		return s, "", err
	}
	return withPassphrase(passphrase, ask, build)
}

func withPassphrase(passphrase string, ask AskFunc, build func(string) (ssh.Signer, error)) (ssh.Signer, string, error) {
	if passphrase != "" {
		if s, err := build(passphrase); err == nil {
			return s, passphrase, nil
		}
	}
	if ask == nil {
		return nil, "", errors.New("private key is encrypted and no passphrase was given")
	}
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		pw, ok := ask(attempt)
		if !ok {
			return nil, "", ErrCanceled
		}
		s, err := build(pw)
		if err == nil {
			return s, pw, nil
		}
		lastErr = err
	}
	return nil, "", fmt.Errorf("wrong passphrase: %w", lastErr)
}
