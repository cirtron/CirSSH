package transfer

import (
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
)

// fsys abstracts the local disk and the SFTP server so one copy routine
// serves both directions.
type fsys interface {
	Stat(p string) (os.FileInfo, error)
	// Walk visits root and everything below it. Symlinks to folders are not followed.
	Walk(root string, fn func(p string, fi os.FileInfo) error) error
	Open(p string) (io.ReadCloser, error)
	Create(p string) (io.WriteCloser, error)
	MkdirAll(p string) error
	Remove(p string) error
	Chtimes(p string, t time.Time) error
	Join(elem ...string) string
	Split(rel string) []string // split a relative path into components
	Rel(base, p string) (string, error)
	Base(p string) string
}

type localFS struct{}

func (localFS) Stat(p string) (os.FileInfo, error) { return os.Stat(p) }
func (localFS) Walk(root string, fn func(string, os.FileInfo) error) error {
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := os.Stat(p)
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 && fi.IsDir() {
			return nil // do not follow folder links
		}
		return fn(p, fi)
	})
}
func (localFS) Open(p string) (io.ReadCloser, error)    { return os.Open(p) }
func (localFS) Create(p string) (io.WriteCloser, error) { return os.Create(p) }
func (localFS) MkdirAll(p string) error                 { return os.MkdirAll(p, 0o755) }
func (localFS) Remove(p string) error                   { return os.Remove(p) }
func (localFS) Chtimes(p string, t time.Time) error     { return os.Chtimes(p, t, t) }
func (localFS) Join(e ...string) string                 { return filepath.Join(e...) }
func (localFS) Split(rel string) []string               { return strings.Split(filepath.ToSlash(rel), "/") }
func (localFS) Rel(b, p string) (string, error)         { return filepath.Rel(b, p) }
func (localFS) Base(p string) string                    { return filepath.Base(p) }

type remoteFS struct{ c *sftp.Client }

func (r remoteFS) Stat(p string) (os.FileInfo, error) { return r.c.Stat(p) }
func (r remoteFS) Walk(root string, fn func(string, os.FileInfo) error) error {
	w := r.c.Walk(root)
	for w.Step() {
		if err := w.Err(); err != nil {
			return err
		}
		fi := w.Stat()
		if fi.Mode()&os.ModeSymlink != 0 {
			t, err := r.c.Stat(w.Path())
			if err != nil || t.IsDir() {
				continue // broken link or folder link: skip
			}
			fi = t
		}
		if err := fn(w.Path(), fi); err != nil {
			return err
		}
	}
	return nil
}
func (r remoteFS) Open(p string) (io.ReadCloser, error) { return r.c.Open(p) }
func (r remoteFS) Create(p string) (io.WriteCloser, error) {
	return r.c.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
}
func (r remoteFS) MkdirAll(p string) error             { return r.c.MkdirAll(p) }
func (r remoteFS) Remove(p string) error               { return r.c.Remove(p) }
func (r remoteFS) Chtimes(p string, t time.Time) error { return r.c.Chtimes(p, t, t) }
func (remoteFS) Join(e ...string) string               { return path.Join(e...) }
func (remoteFS) Split(rel string) []string             { return strings.Split(rel, "/") }
func (remoteFS) Base(p string) string                  { return path.Base(p) }
func (remoteFS) Rel(b, p string) (string, error) {
	b = strings.TrimSuffix(b, "/")
	if p == b {
		return ".", nil
	}
	return strings.TrimPrefix(p, b+"/"), nil
}
