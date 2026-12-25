//go:build !windows

package secret

import (
	"encoding/base64"
	"errors"
)

// Non-Windows builds exist only for development and tests: values are
// encoded, not encrypted.
func encrypt(b []byte) (string, error) {
	return prefixPlain + base64.StdEncoding.EncodeToString(b), nil
}

func unprotect([]byte) ([]byte, error) {
	return nil, errors.New("secret: DPAPI tokens can only be decrypted on Windows")
}
