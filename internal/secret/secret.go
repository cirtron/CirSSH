// Package secret encrypts small secrets (saved passwords, key passphrases)
// so they are never written to disk in clear text.
//
// On Windows it uses DPAPI (CryptProtectData) bound to the current user
// account. On other platforms (used only for development and tests) the
// value is merely encoded and marked as such.
package secret

import (
	"encoding/base64"
	"errors"
	"strings"
)

const (
	prefixDPAPI = "dpapi:"
	prefixPlain = "plain:"
)

// Encrypt protects s and returns a printable token suitable for JSON storage.
// An empty input yields an empty token.
func Encrypt(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	return encrypt([]byte(s))
}

// Decrypt reverses Encrypt. An empty token yields an empty string.
func Decrypt(token string) (string, error) {
	switch {
	case token == "":
		return "", nil
	case strings.HasPrefix(token, prefixDPAPI):
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(token, prefixDPAPI))
		if err != nil {
			return "", err
		}
		out, err := unprotect(raw)
		return string(out), err
	case strings.HasPrefix(token, prefixPlain):
		raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(token, prefixPlain))
		return string(raw), err
	}
	return "", errors.New("secret: unknown token format")
}
