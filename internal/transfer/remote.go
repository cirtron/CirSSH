// Package transfer provides the SFTP file browser operations and the
// upload/download queue.
package transfer

import (
	"os"
	"path"
	"strconv"

	"cirssh/internal/localfs"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Remote wraps an SFTP client for browsing.
type Remote struct {
	C *sftp.Client
}

// NewRemote opens the SFTP subsystem on an existing SSH connection.
func NewRemote(c *ssh.Client) (*Remote, error) {
	s, err := sftp.NewClient(c,
		sftp.UseConcurrentWrites(true),
		sftp.UseConcurrentReads(true),
		sftp.MaxConcurrentRequestsPerFile(64),
	)
	if err != nil {
		return nil, err
	}
	return &Remote{C: s}, nil
}

// Close closes the SFTP session.
func (r *Remote) Close() error { return r.C.Close() }

// Home returns the remote login folder.
func (r *Remote) Home() (string, error) { return r.C.RealPath(".") }

// List lists a remote folder (symlinks are resolved to show their target type).
func (r *Remote) List(dir string) (*localfs.Listing, error) {
	if dir == "" {
		dir = "."
	}
	dir, err := r.C.RealPath(dir)
	if err != nil {
		return nil, err
	}
	fis, err := r.C.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	l := &localfs.Listing{Path: dir, Entries: make([]localfs.Entry, 0, len(fis))}
	if p := path.Dir(dir); p != dir {
		l.Parent = p
	}
	for _, fi := range fis {
		e := localfs.Entry{
			Name:    fi.Name(),
			Path:    path.Join(dir, fi.Name()),
			Size:    fi.Size(),
			ModTime: fi.ModTime().Unix(),
			Mode:    fi.Mode().String(),
			IsDir:   fi.IsDir(),
			IsLink:  fi.Mode()&os.ModeSymlink != 0,
		}
		if e.IsLink {
			if t, err := r.C.Stat(e.Path); err == nil {
				e.IsDir = t.IsDir()
				e.Size = t.Size()
			}
		}
		if e.IsDir {
			e.Size = 0
		}
		l.Entries = append(l.Entries, e)
	}
	localfs.Sort(l.Entries)
	return l, nil
}

// Mkdir creates a remote folder (and parents).
func (r *Remote) Mkdir(p string) error { return r.C.MkdirAll(p) }

// Rename renames or moves a remote file or folder.
func (r *Remote) Rename(from, to string) error {
	if err := r.C.PosixRename(from, to); err == nil {
		return nil
	}
	return r.C.Rename(from, to)
}

// Remove deletes remote files or folders (recursively).
func (r *Remote) Remove(paths []string) error {
	for _, p := range paths {
		fi, err := r.C.Lstat(p)
		if err != nil {
			return err
		}
		if fi.IsDir() {
			err = r.C.RemoveAll(p)
		} else {
			err = r.C.Remove(p)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Chmod sets permissions from an octal string such as "644" or "0755".
func (r *Remote) Chmod(p, octal string) error {
	m, err := strconv.ParseUint(octal, 8, 32)
	if err != nil {
		return err
	}
	return r.C.Chmod(p, os.FileMode(m))
}
