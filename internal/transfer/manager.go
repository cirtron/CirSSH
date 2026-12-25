package transfer

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"cirssh/internal/store"

	"github.com/pkg/sftp"
)

// Decision answers an "overwrite existing file?" question.
type Decision string

const (
	Overwrite    Decision = "overwrite"
	Skip         Decision = "skip"
	OverwriteAll Decision = "overwriteAll"
	SkipAll      Decision = "skipAll"
	CancelJob    Decision = "cancel"
)

// ConflictFunc is asked when the destination file already exists.
type ConflictFunc func(job Job, dst string, srcSize, dstSize int64) Decision

// Job is a snapshot of one queued transfer (one file or folder the user picked).
type Job struct {
	ID        string  `json:"id"`
	Direction string  `json:"direction"` // upload | download
	Name      string  `json:"name"`
	Src       string  `json:"src"`
	DstDir    string  `json:"dstDir"`
	Total     int64   `json:"total"`
	Done      int64   `json:"done"`
	Files     int     `json:"files"`
	FilesDone int     `json:"filesDone"`
	Skipped   int     `json:"skipped"`
	Current   string  `json:"current"`
	State     string  `json:"state"` // queued | running | done | error | canceled
	Error     string  `json:"error"`
	Speed     float64 `json:"speed"` // bytes per second
}

type job struct {
	mu       sync.Mutex
	j        Job
	done     atomic.Int64
	ctx      context.Context
	cancel   context.CancelFunc
	src, dst fsys
	all      Decision // remembered OverwriteAll / SkipAll
	started  time.Time
	lastEmit time.Time
}

// Manager runs transfers for one SFTP connection.
type Manager struct {
	sftp       *sftp.Client
	local      fsys
	remote     fsys
	onUpdate   func(Job)
	onConflict ConflictFunc
	sem        chan struct{}

	// ProgressInterval throttles onUpdate calls during a copy (default 200ms).
	ProgressInterval time.Duration

	mu    sync.Mutex
	jobs  map[string]*job
	order []string
}

// NewManager creates a transfer queue running up to parallel jobs at once.
func NewManager(c *sftp.Client, parallel int, onUpdate func(Job), onConflict ConflictFunc) *Manager {
	if parallel < 1 {
		parallel = 1
	}
	return &Manager{
		sftp:       c,
		local:      localFS{},
		remote:     remoteFS{c},
		onUpdate:   onUpdate,
		onConflict: onConflict,
		sem:        make(chan struct{}, parallel),
		jobs:       map[string]*job{},

		ProgressInterval: 200 * time.Millisecond,
	}
}

// Upload queues local files/folders to be copied into remoteDir.
func (m *Manager) Upload(localPaths []string, remoteDir string) []string {
	return m.enqueue("upload", m.local, m.remote, localPaths, remoteDir)
}

// Download queues remote files/folders to be copied into localDir.
func (m *Manager) Download(remotePaths []string, localDir string) []string {
	return m.enqueue("download", m.remote, m.local, remotePaths, localDir)
}

func (m *Manager) enqueue(dir string, src, dst fsys, paths []string, dstDir string) []string {
	var ids []string
	for _, p := range paths {
		ctx, cancel := context.WithCancel(context.Background())
		jb := &job{
			j:      Job{ID: store.NewID(), Direction: dir, Name: src.Base(p), Src: p, DstDir: dstDir, State: "queued"},
			ctx:    ctx,
			cancel: cancel,
			src:    src,
			dst:    dst,
		}
		m.mu.Lock()
		m.jobs[jb.j.ID] = jb
		m.order = append(m.order, jb.j.ID)
		m.mu.Unlock()
		ids = append(ids, jb.j.ID)
		m.emit(jb, true)
		go m.run(jb)
	}
	return ids
}

// Cancel stops a queued or running job.
func (m *Manager) Cancel(id string) {
	m.mu.Lock()
	jb := m.jobs[id]
	m.mu.Unlock()
	if jb != nil {
		jb.cancel()
	}
}

// CancelAll stops every job (used when the connection closes).
func (m *Manager) CancelAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, jb := range m.jobs {
		jb.cancel()
	}
}

// List returns snapshots of all jobs in queue order.
func (m *Manager) List() []Job {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Job, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.jobs[id].snapshot())
	}
	return out
}

// ClearFinished drops finished, failed and canceled jobs from the list.
func (m *Manager) ClearFinished() {
	m.mu.Lock()
	defer m.mu.Unlock()
	keep := m.order[:0]
	for _, id := range m.order {
		jb := m.jobs[id]
		s := jb.snapshot().State
		if s == "queued" || s == "running" {
			keep = append(keep, id)
		} else {
			delete(m.jobs, id)
		}
	}
	m.order = keep
}

// Wait blocks until the job finishes and returns its final state (for tests).
func (m *Manager) Wait(id string) Job {
	for {
		m.mu.Lock()
		jb := m.jobs[id]
		m.mu.Unlock()
		if jb == nil {
			return Job{}
		}
		s := jb.snapshot()
		if s.State != "queued" && s.State != "running" {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (jb *job) snapshot() Job {
	jb.mu.Lock()
	defer jb.mu.Unlock()
	s := jb.j
	s.Done = jb.done.Load()
	if s.State == "running" {
		if el := time.Since(jb.started).Seconds(); el > 0 {
			s.Speed = float64(s.Done) / el
		}
	}
	return s
}

func (m *Manager) emit(jb *job, force bool) {
	jb.mu.Lock()
	if !force && time.Since(jb.lastEmit) < m.ProgressInterval {
		jb.mu.Unlock()
		return
	}
	jb.lastEmit = time.Now()
	jb.mu.Unlock()
	if m.onUpdate != nil {
		m.onUpdate(jb.snapshot())
	}
}

func (m *Manager) set(jb *job, f func(j *Job)) {
	jb.mu.Lock()
	f(&jb.j)
	jb.mu.Unlock()
}

type item struct {
	src, dst string
	dir      bool
	size     int64
	mtime    time.Time
}

func (m *Manager) run(jb *job) {
	select {
	case m.sem <- struct{}{}:
	case <-jb.ctx.Done():
		m.finish(jb, jb.ctx.Err())
		return
	}
	defer func() { <-m.sem }()

	jb.mu.Lock()
	jb.started = time.Now()
	jb.j.State = "running"
	jb.mu.Unlock()
	m.emit(jb, true)

	items, err := m.plan(jb)
	if err != nil {
		m.finish(jb, err)
		return
	}
	var total int64
	files := 0
	for _, it := range items {
		if !it.dir {
			total += it.size
			files++
		}
	}
	m.set(jb, func(j *Job) { j.Total = total; j.Files = files })
	m.emit(jb, true)

	for _, it := range items {
		if err := jb.ctx.Err(); err != nil {
			m.finish(jb, err)
			return
		}
		if it.dir {
			if err := jb.dst.MkdirAll(it.dst); err != nil {
				m.finish(jb, fmt.Errorf("create folder %s: %w", it.dst, err))
				return
			}
			continue
		}
		m.set(jb, func(j *Job) { j.Current = it.src })
		if err := m.copyItem(jb, it); err != nil {
			if errors.Is(err, errSkipped) {
				jb.done.Add(it.size)
				m.set(jb, func(j *Job) { j.Skipped++; j.FilesDone++ })
				continue
			}
			m.finish(jb, err)
			return
		}
		m.set(jb, func(j *Job) { j.FilesDone++ })
		m.emit(jb, false)
	}
	m.finish(jb, nil)
}

// plan expands the source into a list of folders and files to create.
func (m *Manager) plan(jb *job) ([]item, error) {
	root := jb.j.Src
	fi, err := jb.src.Stat(root)
	if err != nil {
		return nil, err
	}
	dstRoot := jb.dst.Join(jb.j.DstDir, jb.src.Base(root))
	if !fi.IsDir() {
		return []item{{src: root, dst: dstRoot, size: fi.Size(), mtime: fi.ModTime()}}, nil
	}
	var items []item
	err = jb.src.Walk(root, func(p string, fi os.FileInfo) error {
		if err := jb.ctx.Err(); err != nil {
			return err
		}
		rel, err := jb.src.Rel(root, p)
		if err != nil {
			return err
		}
		dst := dstRoot
		if rel != "." {
			dst = jb.dst.Join(append([]string{dstRoot}, jb.src.Split(rel)...)...)
		}
		items = append(items, item{src: p, dst: dst, dir: fi.IsDir(), size: fi.Size(), mtime: fi.ModTime()})
		return nil
	})
	return items, err
}

var errSkipped = errors.New("skipped")

func (m *Manager) copyItem(jb *job, it item) error {
	if dfi, err := jb.dst.Stat(it.dst); err == nil {
		if dfi.IsDir() {
			return fmt.Errorf("%s is a folder", it.dst)
		}
		d := jb.all
		if d == "" {
			if m.onConflict == nil {
				d = Overwrite
			} else {
				d = m.onConflict(jb.snapshot(), it.dst, it.size, dfi.Size())
			}
		}
		switch d {
		case SkipAll:
			jb.all = SkipAll
			return errSkipped
		case Skip:
			return errSkipped
		case OverwriteAll:
			jb.all = OverwriteAll
		case Overwrite:
		default:
			jb.cancel()
			return context.Canceled
		}
	}

	in, err := jb.src.Open(it.src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := jb.dst.Create(it.dst)
	if err != nil {
		return fmt.Errorf("create %s: %w", it.dst, err)
	}
	start := jb.done.Load()
	progress := func(n int) error {
		jb.done.Add(int64(n))
		m.emit(jb, false)
		return jb.ctx.Err()
	}
	var n int64
	switch {
	case isSFTP(out):
		n, err = out.(*sftp.File).ReadFrom(&progReader{r: in, remain: it.size, progress: progress})
	case isSFTP(in):
		n, err = in.(*sftp.File).WriteTo(&progWriter{w: out, progress: progress})
	default:
		n, err = io.CopyBuffer(&progWriter{w: out, progress: progress}, in, make([]byte, 32*1024))
	}
	cerr := out.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n != it.size {
		// The file changed size while copying; adjust the totals.
		jb.done.Store(start + n)
	}
	if err != nil {
		_ = jb.dst.Remove(it.dst) // do not leave a partial file behind
		if jb.ctx.Err() != nil {
			return jb.ctx.Err()
		}
		return fmt.Errorf("%s: %w", it.src, err)
	}
	_ = jb.dst.Chtimes(it.dst, it.mtime)
	return nil
}

func isSFTP(x any) bool { _, ok := x.(*sftp.File); return ok }

func (m *Manager) finish(jb *job, err error) {
	m.set(jb, func(j *Job) {
		j.Current = ""
		switch {
		case err == nil:
			j.State = "done"
		case errors.Is(err, context.Canceled):
			j.State = "canceled"
		default:
			j.State = "error"
			j.Error = err.Error()
		}
		if el := time.Since(jb.started).Seconds(); el > 0 && !jb.started.IsZero() {
			j.Speed = float64(jb.done.Load()) / el
		}
	})
	jb.cancel()
	m.emit(jb, true)
}

// progReader reports bytes read and exposes the remaining size so sftp
// can use concurrent writes.
type progReader struct {
	r        io.Reader
	remain   int64
	progress func(int) error
}

func (p *progReader) Size() int64 { return p.remain }
func (p *progReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.remain -= int64(n)
		if perr := p.progress(n); perr != nil {
			return n, perr
		}
	}
	return n, err
}

type progWriter struct {
	w        io.Writer
	progress func(int) error
}

func (p *progWriter) Write(b []byte) (int, error) {
	n, err := p.w.Write(b)
	if n > 0 {
		if perr := p.progress(n); perr != nil {
			return n, perr
		}
	}
	return n, err
}
