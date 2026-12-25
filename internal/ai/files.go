package ai

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

// File size limits.
const (
	DefaultReadSize = 64 << 10
	MaxReadSize     = 256 << 10
	MaxWriteSize    = 1 << 20
)

// Files reads and writes server files for the model over SFTP, falling back to
// sudo (through Channel) for files the login user may not write.
type Files struct {
	SFTP *sftp.Client
	Ch   *Channel
}

// Read returns up to max bytes of a text file.
func (f *Files) Read(path string, max int) (string, error) {
	if f.SFTP == nil {
		return "", errors.New("SFTP is not available on this server; use run_command with cat")
	}
	if max <= 0 {
		max = DefaultReadSize
	}
	max = min(max, MaxReadSize)
	fh, err := f.SFTP.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return "", fmt.Errorf("%s: permission denied for the login user; use run_command with sudo cat", path)
		}
		return "", err
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, int64(max)+1))
	if err != nil {
		return "", err
	}
	if bytes.IndexByte(b, 0) >= 0 {
		return "", fmt.Errorf("%s is a binary file", path)
	}
	s := string(b)
	if len(b) > max {
		s = s[:max] + fmt.Sprintf("\n… [file continues; only the first %d bytes were read]", max)
	}
	return s, nil
}

// Current returns the file's content for a diff ("" if it does not exist).
func (f *Files) Current(ctx context.Context, path string) (string, bool) {
	if s, err := f.Read(path, MaxWriteSize); err == nil {
		return s, true
	}
	if f.Ch != nil { // perhaps readable only with sudo; do not ask for a password here
		if r, err := f.Ch.exec(ctx, "cat -- "+shellQuote(path), "", 15*time.Second); err == nil && r.Exit == 0 {
			return r.Output, true
		}
	}
	return "", false
}

// Write replaces (or creates) path with content, keeping a backup of the old
// file next to it. It keeps the file's owner and permissions.
func (f *Files) Write(ctx context.Context, path, content string) (backup string, err error) {
	if len(content) > MaxWriteSize {
		return "", fmt.Errorf("content is larger than %d bytes", MaxWriteSize)
	}
	stamp := time.Now().Format("20060102-150405")
	bak := path + ".cirssh-bak-" + stamp
	if f.SFTP != nil {
		backup, err = f.writeSFTP(path, bak, content)
		if err == nil || !errors.Is(err, os.ErrPermission) {
			return backup, err
		}
	}
	if f.Ch == nil {
		return "", err
	}
	return f.writeSudo(ctx, path, bak, content)
}

func (f *Files) writeSFTP(path, bak, content string) (string, error) {
	backup := ""
	if st, err := f.SFTP.Stat(path); err == nil {
		if st.IsDir() {
			return "", fmt.Errorf("%s is a folder", path)
		}
		if err := f.copySFTP(path, bak, st.Mode().Perm()); err != nil {
			return "", err
		}
		backup = bak
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	fh, err := f.SFTP.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		if backup != "" {
			_ = f.SFTP.Remove(backup)
		}
		return "", err
	}
	if _, err := fh.Write([]byte(content)); err != nil {
		fh.Close()
		return backup, err
	}
	return backup, fh.Close()
}

func (f *Files) copySFTP(src, dst string, mode os.FileMode) error {
	in, err := f.SFTP.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := f.SFTP.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		f.SFTP.Remove(dst)
		return err
	}
	_ = out.Chmod(mode)
	return out.Close()
}

// writeSudo uploads to /tmp, then copies into place as root with
// "cat tmp > file", so the existing owner and permissions stay.
func (f *Files) writeSudo(ctx context.Context, path, bak, content string) (string, error) {
	if f.SFTP == nil {
		return "", errors.New("SFTP is not available on this server")
	}
	var rb [6]byte
	_, _ = rand.Read(rb[:])
	tmp := "/tmp/cirssh-" + hex.EncodeToString(rb[:])
	fh, err := f.SFTP.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return "", fmt.Errorf("upload to %s: %w", tmp, err)
	}
	_ = fh.Chmod(0o600)
	if _, err := fh.Write([]byte(content)); err != nil {
		fh.Close()
		f.SFTP.Remove(tmp)
		return "", err
	}
	fh.Close()
	defer f.SFTP.Remove(tmp) // normally already removed by the script

	script := `if [ -e "$1" ]; then cp -p "$1" "$3" || exit 1; echo BACKUP; fi; cat "$2" > "$1" && rm -f "$2"`
	cmd := "sudo sh -c " + shellQuote(script) + " sh " + shellQuote(path) + " " + shellQuote(tmp) + " " + shellQuote(bak)
	r, err := f.Ch.Run(ctx, cmd, 60*time.Second)
	if err != nil {
		return "", err
	}
	if r.Exit != 0 {
		return "", fmt.Errorf("write with sudo failed: %s %s", strings.TrimSpace(r.Output), r.Note)
	}
	if strings.Contains(r.Output, "BACKUP") {
		return bak, nil
	}
	return "", nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// Diff returns a line diff of a and b with 3 lines of context ("" if equal).
func Diff(a, b string) string {
	if a == b {
		return ""
	}
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	if a == "" {
		x = nil
	}
	if len(x)*len(y) > 4_000_000 {
		return fmt.Sprintf("(too large to compare: %d lines → %d lines)", len(x), len(y))
	}
	// LCS table from the end.
	n, m := len(x), len(y)
	lcs := make([][]int32, n+1)
	for i := range lcs {
		lcs[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	type op struct {
		k    byte
		text string
	}
	var ops []op
	i, j := 0, 0
	for i < n || j < m {
		switch {
		case i < n && j < m && x[i] == y[j]:
			ops = append(ops, op{' ', x[i]})
			i++
			j++
		case i < n && (j == m || lcs[i+1][j] >= lcs[i][j+1]):
			ops = append(ops, op{'-', x[i]})
			i++
		default:
			ops = append(ops, op{'+', y[j]})
			j++
		}
	}
	// Keep changes with 3 lines of context around them.
	keep := make([]bool, len(ops))
	for k, o := range ops {
		if o.k != ' ' {
			for d := max(0, k-3); d <= min(len(ops)-1, k+3); d++ {
				keep[d] = true
			}
		}
	}
	var sb strings.Builder
	gap := false
	for k, o := range ops {
		if !keep[k] {
			gap = true
			continue
		}
		if gap && sb.Len() > 0 {
			sb.WriteString("…\n")
		}
		gap = false
		sb.WriteByte(o.k)
		sb.WriteByte(' ')
		sb.WriteString(o.text)
		sb.WriteByte('\n')
	}
	return sb.String()
}
