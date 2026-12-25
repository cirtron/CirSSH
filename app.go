package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"cirssh/internal/ai"
	"cirssh/internal/edit"
	"cirssh/internal/forward"
	"cirssh/internal/localfs"
	"cirssh/internal/secret"
	"cirssh/internal/settings"
	"cirssh/internal/sshconn"
	"cirssh/internal/store"
	"cirssh/internal/terminal"
	"cirssh/internal/transfer"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/crypto/ssh"
)

// App is bound to the front end: every exported method is callable from JS.
type App struct {
	ctx     context.Context
	dataDir string
	store   *store.Store
	snips   *store.Snippets
	emit    func(event string, data ...interface{}) // runtime.EventsEmit; replaced in tests

	// startEditor runs prog with file as its argument; replaced in tests.
	startEditor func(prog, file string) error
	editRoot    string // temp folder for files being edited

	setMu    sync.Mutex
	settings settings.Settings

	aiMu  sync.Mutex
	aiCfg ai.Config

	mu      sync.Mutex
	conns   map[string]*conn
	prompts sync.Map // prompt id → chan PromptAnswer
}

type conn struct {
	id        string
	sessionID string
	title     string
	cancel    context.CancelFunc
	client    *ssh.Client
	shell     *terminal.Shell
	remote    *transfer.Remote
	xfer      *transfer.Manager
	edit      *edit.Manager
	fwd       *forward.Set
	aiMu      sync.Mutex
	ai        *ai.Agent   // AI assistant of this tab (created when first used)
	aiCh      *ai.Channel // runs AI commands; holds the sudo password in memory
	closeOnce sync.Once
}

// NewApp creates the application state.
func NewApp() *App {
	a := &App{conns: map[string]*conn{}}
	a.emit = func(event string, data ...interface{}) { runtime.EventsEmit(a.ctx, event, data...) }
	a.startEditor = func(prog, file string) error {
		cmd := exec.Command(prog, file)
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait() // reap; the editor outlives nothing of ours
		return nil
	}
	a.settings = settings.Defaults()
	a.aiCfg = ai.DefaultConfig()
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	base, err := os.UserConfigDir() // %APPDATA% on Windows
	if err != nil {
		base = "."
	}
	if err := a.init(filepath.Join(base, "CirSSH")); err != nil {
		runtime.LogErrorf(ctx, "load: %v", err)
	}
	go edit.CleanOld(a.editRoot, 7*24*time.Hour) // copies left by earlier runs
}

// init loads sessions from dir. If sessions.json is unreadable it is left
// untouched and a separate file is used, so nothing is overwritten.
func (a *App) init(dir string) error {
	a.dataDir = dir
	a.editRoot = filepath.Join(os.TempDir(), "CirSSH-edit")
	_ = os.MkdirAll(dir, 0o700)
	var err, setErr, snipErr, aiErr error
	if a.settings, setErr = settings.Load(filepath.Join(dir, "settings.json")); setErr != nil {
		setErr = fmt.Errorf("settings.json: %w (using defaults)", setErr)
	}
	a.store, err = store.Open(filepath.Join(dir, "sessions.json"))
	if err != nil {
		a.store, _ = store.Open(filepath.Join(dir, "sessions.recovered.json"))
	}
	if a.snips, snipErr = store.OpenSnippets(filepath.Join(dir, "snippets.json")); snipErr != nil {
		snipErr = fmt.Errorf("snippets.json: %w", snipErr)
		a.snips, _ = store.OpenSnippets(filepath.Join(dir, "snippets.recovered.json"))
	}
	if a.aiCfg, aiErr = ai.LoadConfig(filepath.Join(dir, "ai.json")); aiErr != nil {
		aiErr = fmt.Errorf("ai.json: %w", aiErr)
	}
	return errors.Join(err, setErr, snipErr, aiErr)
}

func (a *App) shutdown(ctx context.Context) {
	a.mu.Lock()
	cs := make([]*conn, 0, len(a.conns))
	for _, c := range a.conns {
		cs = append(cs, c)
	}
	a.mu.Unlock()
	for _, c := range cs {
		a.closeConn(c, nil)
	}
}

// ───────────────────────────── Sessions ─────────────────────────────

// SessionForm is a session as shown and edited in the UI. Secrets are
// never sent to the UI; Password/Passphrase are only used to set new values.
type SessionForm struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Folder        string          `json:"folder"`
	Host          string          `json:"host"`
	Port          int             `json:"port"`
	User          string          `json:"user"`
	AuthType      string          `json:"authType"`
	KeyPath       string          `json:"keyPath"`
	KeepAlive     int             `json:"keepAlive"`
	Forwards      []store.Forward `json:"forwards"`
	RemoteDir     string          `json:"remoteDir"`
	LocalDir      string          `json:"localDir"`
	HasPassword   bool            `json:"hasPassword"`
	HasPassphrase bool            `json:"hasPassphrase"`
	Password      string          `json:"password"`      // new password to save (empty = keep)
	Passphrase    string          `json:"passphrase"`    // new key passphrase to save (empty = keep)
	ForgetSecrets bool            `json:"forgetSecrets"` // delete saved password and passphrase
}

func toForm(s store.Session) SessionForm {
	return SessionForm{
		ID: s.ID, Name: s.Name, Folder: s.Folder, Host: s.Host, Port: s.Port, User: s.User,
		AuthType: s.AuthType, KeyPath: s.KeyPath, KeepAlive: s.KeepAlive, Forwards: s.Forwards,
		RemoteDir: s.RemoteDir, LocalDir: s.LocalDir,
		HasPassword: s.PasswordEnc != "", HasPassphrase: s.PassphraseEnc != "",
	}
}

// ListSessions returns all saved sessions.
func (a *App) ListSessions() []SessionForm {
	list := a.store.List()
	out := make([]SessionForm, 0, len(list))
	for _, s := range list {
		out = append(out, toForm(s))
	}
	return out
}

// SaveSession creates or updates a session.
func (a *App) SaveSession(f SessionForm) (SessionForm, error) {
	f.Host = strings.TrimSpace(f.Host)
	if f.Host == "" {
		return SessionForm{}, errors.New("host is required")
	}
	if f.Port == 0 {
		f.Port = 22
	}
	if f.Port < 1 || f.Port > 65535 {
		return SessionForm{}, errors.New("port must be 1-65535")
	}
	if f.AuthType == "" {
		f.AuthType = "auto"
	}
	if strings.TrimSpace(f.Name) == "" {
		return SessionForm{}, errors.New("name is required")
	}
	for i, fw := range f.Forwards {
		if fw.Type != "L" && fw.Type != "R" {
			return SessionForm{}, fmt.Errorf("forward %d: type must be L or R", i+1)
		}
		if fw.BindPort < 1 || fw.BindPort > 65535 || fw.DestPort < 1 || fw.DestPort > 65535 || fw.DestHost == "" {
			return SessionForm{}, fmt.Errorf("forward %d: ports and destination host are required", i+1)
		}
	}
	s := store.Session{}
	if f.ID != "" {
		if old, ok := a.store.Get(f.ID); ok {
			s = old
		}
	}
	s.ID, s.Name, s.Folder, s.Host, s.Port, s.User = f.ID, strings.TrimSpace(f.Name), strings.TrimSpace(f.Folder), f.Host, f.Port, strings.TrimSpace(f.User)
	s.AuthType, s.KeyPath, s.KeepAlive, s.Forwards = f.AuthType, strings.TrimSpace(f.KeyPath), f.KeepAlive, f.Forwards
	s.RemoteDir, s.LocalDir = f.RemoteDir, f.LocalDir
	if f.ForgetSecrets {
		s.PasswordEnc, s.PassphraseEnc = "", ""
	}
	if f.Password != "" {
		enc, err := secret.Encrypt(f.Password)
		if err != nil {
			return SessionForm{}, err
		}
		s.PasswordEnc = enc
	}
	if f.Passphrase != "" {
		enc, err := secret.Encrypt(f.Passphrase)
		if err != nil {
			return SessionForm{}, err
		}
		s.PassphraseEnc = enc
	}
	saved, err := a.store.Put(s)
	if err != nil {
		return SessionForm{}, err
	}
	return toForm(saved), nil
}

// DeleteSession removes a saved session and the commands saved only for it.
func (a *App) DeleteSession(id string) error {
	if err := a.store.Delete(id); err != nil {
		return err
	}
	_, err := a.snips.DeleteForSession(id)
	return err
}

// DuplicateSession copies a session (including saved secrets).
func (a *App) DuplicateSession(id string) (SessionForm, error) {
	s, ok := a.store.Get(id)
	if !ok {
		return SessionForm{}, errors.New("session not found")
	}
	s.ID = ""
	s.Name += " (copy)"
	s.Forwards = append([]store.Forward(nil), s.Forwards...)
	saved, err := a.store.Put(s)
	return toForm(saved), err
}

// PickKeyFile shows an Open dialog for a private key.
func (a *App) PickKeyFile() (string, error) {
	dir := filepath.Join(localfs.Home(), ".ssh")
	if _, err := os.Stat(dir); err != nil {
		dir = localfs.Home()
	}
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Choose private key",
		DefaultDirectory: dir,
		Filters: []runtime.FileFilter{
			{DisplayName: "Private keys (*.ppk;*.pem;id_*;*.key)", Pattern: "*.ppk;*.pem;id_*;*.key"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
}

// PickLocalFolder shows a folder chooser.
func (a *App) PickLocalFolder(start string) (string, error) {
	return runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose folder", DefaultDirectory: start})
}

// DataDir returns where CirSSH keeps sessions.json and known_hosts.
func (a *App) DataDir() string { return a.dataDir }

// ───────────────────────────── Prompts ─────────────────────────────

// Prompt is a question shown to the user while connecting or transferring.
type Prompt struct {
	ID            string   `json:"id"`
	ConnID        string   `json:"connId"`
	Kind          string   `json:"kind"` // secret | hostkey | conflict
	Title         string   `json:"title"`
	Message       string   `json:"message"`
	Echo          bool     `json:"echo"`
	AllowRemember bool     `json:"allowRemember"`
	Host          string   `json:"host"`
	KeyType       string   `json:"keyType"`
	Fingerprint   string   `json:"fingerprint"`
	Choices       []string `json:"choices"`
}

// PromptAnswer is the user's reply to a Prompt.
type PromptAnswer struct {
	OK       bool   `json:"ok"`
	Value    string `json:"value"`
	Remember bool   `json:"remember"`
}

func (a *App) ask(ctx context.Context, p Prompt) PromptAnswer {
	p.ID = store.NewID()
	ch := make(chan PromptAnswer, 1)
	a.prompts.Store(p.ID, ch)
	defer a.prompts.Delete(p.ID)
	a.emit("prompt", p)
	select {
	case ans := <-ch:
		return ans
	case <-ctx.Done():
		a.emit("prompt:cancel", p.ID)
		return PromptAnswer{}
	}
}

// AnswerPrompt delivers the user's answer to a pending prompt.
func (a *App) AnswerPrompt(id string, ans PromptAnswer) {
	if v, ok := a.prompts.Load(id); ok {
		select {
		case v.(chan PromptAnswer) <- ans:
		default:
		}
	}
}

type prompter struct {
	a           *App
	ctx         context.Context
	connID      string
	canRemember bool
	remember    bool
}

func (p *prompter) Secret(title, message string, echo bool) (string, bool) {
	ans := p.a.ask(p.ctx, Prompt{ConnID: p.connID, Kind: "secret", Title: title, Message: message, Echo: echo,
		AllowRemember: p.canRemember && !echo && (title == "Password" || title == "Key passphrase")})
	if ans.OK && ans.Remember {
		p.remember = true
	}
	return ans.Value, ans.OK
}

func (p *prompter) HostKey(host, keyType, fp string) bool {
	return p.a.ask(p.ctx, Prompt{ConnID: p.connID, Kind: "hostkey", Title: "Unknown host key",
		Message: "The authenticity of host " + host + " can't be established. Trust this key and continue?",
		Host:    host, KeyType: keyType, Fingerprint: fp}).OK
}

// ───────────────────────────── Connections ─────────────────────────────

// ConnInfo describes an open connection to the UI.
type ConnInfo struct {
	ID         string           `json:"id"`
	Title      string           `json:"title"`
	SessionID  string           `json:"sessionId"`
	RemoteHome string           `json:"remoteHome"`
	LocalDir   string           `json:"localDir"`
	SFTPError  string           `json:"sftpError"`
	Forwards   []forward.Status `json:"forwards"`
}

// Connect opens a saved session in the tab tabID. The UI subscribes to
// "term:data:<tabID>" before calling. Prompts may be emitted while this runs.
func (a *App) Connect(tabID, sessionID string, cols, rows int) (*ConnInfo, error) {
	s, ok := a.store.Get(sessionID)
	if !ok {
		return nil, errors.New("session not found")
	}
	return a.connect(tabID, s, true, cols, rows)
}

// QuickConnect opens [user@]host[:port] without saving a session.
func (a *App) QuickConnect(tabID, target string, cols, rows int) (*ConnInfo, error) {
	target = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(target), "ssh "))
	s := store.Session{Port: 22, AuthType: "auto", KeepAlive: 30}
	if i := strings.LastIndex(target, "@"); i >= 0 {
		s.User, target = target[:i], target[i+1:]
	}
	host := target
	if h, p, err := splitHostPort(target); err == nil {
		host = h
		s.Port = p
	}
	s.Host = strings.Trim(host, "[]")
	if s.Host == "" {
		return nil, errors.New("enter user@host[:port]")
	}
	// Use the default OpenSSH key if one exists.
	for _, k := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
		p := filepath.Join(localfs.Home(), ".ssh", k)
		if _, err := os.Stat(p); err == nil {
			s.KeyPath = p
			break
		}
	}
	return a.connect(tabID, s, false, cols, rows)
}

func splitHostPort(t string) (string, int, error) {
	i := strings.LastIndex(t, ":")
	if i < 0 || strings.Count(t, ":") > 1 && !strings.HasPrefix(t, "[") {
		return "", 0, errors.New("no port")
	}
	p, err := strconv.Atoi(t[i+1:])
	if err != nil {
		return "", 0, err
	}
	return t[:i], p, nil
}

func (a *App) connect(tabID string, s store.Session, saved bool, cols, rows int) (*ConnInfo, error) {
	if tabID == "" {
		return nil, errors.New("missing tab id")
	}
	ctx, cancel := context.WithCancel(a.ctx)
	c := &conn{id: tabID, sessionID: s.ID, cancel: cancel, title: s.Name}
	if c.title == "" {
		c.title = s.Host
		if s.User != "" {
			c.title = s.User + "@" + s.Host
		}
	}
	a.mu.Lock()
	if old := a.conns[tabID]; old != nil {
		a.mu.Unlock()
		a.closeConn(old, nil)
		a.mu.Lock()
	}
	a.conns[tabID] = c
	a.mu.Unlock()

	fail := func(err error) (*ConnInfo, error) {
		a.mu.Lock()
		if a.conns[tabID] == c {
			delete(a.conns, tabID)
		}
		a.mu.Unlock()
		cancel()
		return nil, err
	}

	pw, _ := secret.Decrypt(s.PasswordEnc)
	pp, _ := secret.Decrypt(s.PassphraseEnc)
	pr := &prompter{a: a, ctx: ctx, connID: tabID, canRemember: saved}
	res, err := sshconn.Dial(ctx, sshconn.Config{
		Host: s.Host, Port: s.Port, User: s.User, AuthType: s.AuthType, KeyPath: s.KeyPath,
		Password: pw, Passphrase: pp,
		KnownHostsPath: filepath.Join(a.dataDir, "known_hosts"),
		KeepAlive:      time.Duration(s.KeepAlive) * time.Second,
	}, pr)
	if err != nil {
		return fail(err)
	}
	if ctx.Err() != nil { // tab closed while logging in
		res.Client.Close()
		return fail(sshconn.ErrCanceled)
	}
	a.mu.Lock()
	c.client = res.Client
	a.mu.Unlock()

	// Save secrets the user typed and asked us to remember.
	if saved && pr.remember && (res.TypedPassword != "" || res.TypedPassphrase != "") {
		if cur, ok := a.store.Get(s.ID); ok {
			if res.TypedPassword != "" {
				cur.PasswordEnc, _ = secret.Encrypt(res.TypedPassword)
			}
			if res.TypedPassphrase != "" {
				cur.PassphraseEnc, _ = secret.Encrypt(res.TypedPassphrase)
			}
			if _, err := a.store.Put(cur); err == nil {
				a.emit("sessions:changed")
			}
		}
	}

	dataEvent := "term:data:" + tabID
	sh, err := terminal.Start(res.Client, cols, rows,
		func(b []byte) { a.emit(dataEvent, base64.StdEncoding.EncodeToString(b)) },
		func(err error) { a.closeConn(c, nil) })
	if err != nil {
		res.Client.Close()
		return fail(fmt.Errorf("start shell: %w", err))
	}
	c.shell = sh

	info := &ConnInfo{ID: tabID, Title: c.title, SessionID: s.ID, LocalDir: s.LocalDir}
	if info.LocalDir == "" {
		info.LocalDir = localfs.Home()
	}
	if r, err := transfer.NewRemote(res.Client); err != nil {
		info.SFTPError = "SFTP not available: " + err.Error()
	} else {
		c.remote = r
		info.RemoteHome, _ = r.Home()
		if s.RemoteDir != "" {
			info.RemoteHome = s.RemoteDir
		}
		c.xfer = transfer.NewManager(r.C, 2,
			func(j transfer.Job) { a.emit("transfer:update", tabID, j) },
			func(j transfer.Job, dst string, srcSize, dstSize int64) transfer.Decision {
				ans := a.ask(ctx, Prompt{ConnID: tabID, Kind: "conflict", Title: "File exists",
					Message: fmt.Sprintf("%s already exists (%s). Replace it with %s (%s)?",
						dst, humanSize(dstSize), filepath.Base(dst), humanSize(srcSize)),
					Choices: []string{string(transfer.Overwrite), string(transfer.Skip),
						string(transfer.OverwriteAll), string(transfer.SkipAll), string(transfer.CancelJob)}})
				if !ans.OK {
					return transfer.CancelJob
				}
				return transfer.Decision(ans.Value)
			})
		c.edit = edit.NewManager(r.C, filepath.Join(a.editRoot, tabID), a.openEditor,
			func(e edit.Event) { a.emit("edit:update", tabID, e) },
			func(remote string) bool {
				ans := a.ask(ctx, Prompt{ConnID: tabID, Kind: "conflict", Title: "Server file changed",
					Message: fmt.Sprintf("%s was changed on the server after you opened it. Overwrite it with your edited copy?", remote),
					Choices: []string{string(transfer.Overwrite), string(transfer.Skip)}})
				return ans.OK && ans.Value == string(transfer.Overwrite)
			})
	}
	if len(s.Forwards) > 0 {
		c.fwd, info.Forwards = forward.Start(res.Client, s.Forwards)
	}

	// Detect dropped connections.
	go func() {
		err := res.Client.Wait()
		a.closeConn(c, err)
	}()
	return info, nil
}

func (a *App) closeConn(c *conn, err error) {
	c.closeOnce.Do(func() {
		c.cancel()
		c.aiMu.Lock()
		if c.ai != nil {
			c.ai.Close() // also ends a Claude Code process
		}
		if c.aiCh != nil {
			c.aiCh.Forget()
		}
		c.aiMu.Unlock()
		if c.xfer != nil {
			c.xfer.CancelAll()
		}
		if c.edit != nil {
			c.edit.Close()
		}
		if c.fwd != nil {
			c.fwd.Close()
		}
		if c.shell != nil {
			c.shell.Close()
		}
		if c.remote != nil {
			c.remote.Close()
		}
		if c.client != nil {
			c.client.Close()
		}
		a.mu.Lock()
		if a.conns[c.id] == c {
			delete(a.conns, c.id)
		}
		a.mu.Unlock()
		msg := ""
		if err != nil && !errors.Is(err, context.Canceled) {
			msg = err.Error()
		}
		a.emit("conn:closed", c.id, msg)
	})
}

// Disconnect closes a tab's connection (or cancels it while connecting).
func (a *App) Disconnect(tabID string) {
	a.mu.Lock()
	c := a.conns[tabID]
	a.mu.Unlock()
	if c != nil {
		a.closeConn(c, nil)
	}
}

func (a *App) get(tabID string) (*conn, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c := a.conns[tabID]
	if c == nil || c.client == nil {
		return nil, errors.New("not connected")
	}
	return c, nil
}

// TermWrite sends keystrokes to the shell.
func (a *App) TermWrite(tabID, data string) error {
	c, err := a.get(tabID)
	if err != nil {
		return err
	}
	if c.shell == nil {
		return errors.New("no shell")
	}
	return c.shell.Write([]byte(data))
}

// TermResize updates the remote PTY size.
func (a *App) TermResize(tabID string, cols, rows int) error {
	c, err := a.get(tabID)
	if err != nil || c.shell == nil {
		return err
	}
	return c.shell.Resize(cols, rows)
}

// ───────────────────────────── Remote files ─────────────────────────────

func (a *App) remote(tabID string) (*conn, error) {
	c, err := a.get(tabID)
	if err != nil {
		return nil, err
	}
	if c.remote == nil {
		return nil, errors.New("SFTP is not available on this connection")
	}
	return c, nil
}

// RemoteList lists a remote folder.
func (a *App) RemoteList(tabID, dir string) (*localfs.Listing, error) {
	c, err := a.remote(tabID)
	if err != nil {
		return nil, err
	}
	return c.remote.List(dir)
}

// RemoteMkdir creates a remote folder.
func (a *App) RemoteMkdir(tabID, p string) error {
	c, err := a.remote(tabID)
	if err != nil {
		return err
	}
	return c.remote.Mkdir(p)
}

// RemoteRename renames a remote item.
func (a *App) RemoteRename(tabID, from, to string) error {
	c, err := a.remote(tabID)
	if err != nil {
		return err
	}
	return c.remote.Rename(from, to)
}

// RemoteDelete deletes remote items (folders recursively).
func (a *App) RemoteDelete(tabID string, paths []string) error {
	c, err := a.remote(tabID)
	if err != nil {
		return err
	}
	return c.remote.Remove(paths)
}

// RemoteChmod sets permissions, e.g. "755".
func (a *App) RemoteChmod(tabID, p, mode string) error {
	c, err := a.remote(tabID)
	if err != nil {
		return err
	}
	return c.remote.Chmod(p, mode)
}

// ───────────────────────────── Local files ─────────────────────────────

// LocalList lists a local folder ("" lists drives on Windows).
func (a *App) LocalList(dir string) (*localfs.Listing, error) { return localfs.List(dir) }

// LocalHome returns the user's home folder.
func (a *App) LocalHome() string { return localfs.Home() }

// LocalJoin joins a folder and a name with the OS separator.
func (a *App) LocalJoin(dir, name string) string { return localfs.Join(dir, name) }

// LocalMkdir creates a local folder.
func (a *App) LocalMkdir(p string) error { return localfs.Mkdir(p) }

// LocalRename renames a local item.
func (a *App) LocalRename(from, to string) error { return localfs.Rename(from, to) }

// LocalDelete deletes local items (folders recursively).
func (a *App) LocalDelete(paths []string) error { return localfs.Remove(paths) }

// LocalOpen opens a local file or folder with its default Windows program.
func (a *App) LocalOpen(p string) { runtime.BrowserOpenURL(a.ctx, "file:///"+filepath.ToSlash(p)) }

// ───────────────────────────── Transfers ─────────────────────────────

// Upload queues local paths for upload into remoteDir.
func (a *App) Upload(tabID string, localPaths []string, remoteDir string) ([]string, error) {
	c, err := a.remote(tabID)
	if err != nil {
		return nil, err
	}
	return c.xfer.Upload(localPaths, remoteDir), nil
}

// Download queues remote paths for download into localDir.
func (a *App) Download(tabID string, remotePaths []string, localDir string) ([]string, error) {
	c, err := a.remote(tabID)
	if err != nil {
		return nil, err
	}
	return c.xfer.Download(remotePaths, localDir), nil
}

// CancelTransfer stops one transfer.
func (a *App) CancelTransfer(tabID, jobID string) {
	if c, err := a.remote(tabID); err == nil {
		c.xfer.Cancel(jobID)
	}
}

// ListTransfers returns the transfer queue of a tab.
func (a *App) ListTransfers(tabID string) []transfer.Job {
	if c, err := a.remote(tabID); err == nil {
		return c.xfer.List()
	}
	return []transfer.Job{}
}

// ClearTransfers removes finished transfers from the list.
func (a *App) ClearTransfers(tabID string) {
	if c, err := a.remote(tabID); err == nil {
		c.xfer.ClearFinished()
	}
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

// ───────────────────────────── Edit & settings ─────────────────────────────

// EditRemote opens a server file in the local editor and uploads it back on every save.
func (a *App) EditRemote(tabID, remotePath string) error {
	c, err := a.remote(tabID)
	if err != nil {
		return err
	}
	return c.edit.Edit(remotePath)
}

// openEditor opens a local file in the editor chosen in Settings (Notepad by default).
func (a *App) openEditor(file string) error {
	prog := a.GetSettings().Editor
	if prog == "" {
		prog = "notepad.exe"
		if goruntime.GOOS != "windows" {
			prog = "xdg-open"
		}
	}
	if err := a.startEditor(prog, file); err != nil {
		return fmt.Errorf("start %s: %w", filepath.Base(prog), err)
	}
	return nil
}

// GetSettings returns the current preferences.
func (a *App) GetSettings() settings.Settings {
	a.setMu.Lock()
	defer a.setMu.Unlock()
	return a.settings
}

// SaveSettings stores new preferences and returns them as saved.
func (a *App) SaveSettings(s settings.Settings) (settings.Settings, error) {
	if s.Editor != "" {
		if _, err := exec.LookPath(strings.Trim(strings.TrimSpace(s.Editor), `"`)); err != nil {
			return a.GetSettings(), fmt.Errorf("editor not found: %s", s.Editor)
		}
	}
	a.setMu.Lock()
	defer a.setMu.Unlock()
	saved, err := settings.Save(filepath.Join(a.dataDir, "settings.json"), s)
	if err != nil {
		return a.settings, err
	}
	a.settings = saved
	return saved, nil
}

// PickEditor shows a chooser for the editor program.
func (a *App) PickEditor() (string, error) {
	return runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:   "Choose editor program",
		Filters: []runtime.FileFilter{{DisplayName: "Programs (*.exe;*.cmd;*.bat)", Pattern: "*.exe;*.cmd;*.bat"}},
	})
}

// ───────────────────────────── Saved commands ─────────────────────────────

// MaxSnippetSize limits the length of a saved command.
const MaxSnippetSize = 64 << 10

// ListSnippets returns all saved commands sorted by name.
func (a *App) ListSnippets() []store.Snippet { return a.snips.List() }

// SaveSnippet adds or updates a saved command and returns the full list.
func (a *App) SaveSnippet(sn store.Snippet) ([]store.Snippet, error) {
	sn.Command = strings.ReplaceAll(sn.Command, "\r\n", "\n")
	sn.Command = strings.TrimRight(strings.TrimLeft(sn.Command, "\n"), " \t\n")
	sn.Name = strings.TrimSpace(sn.Name)
	if strings.TrimSpace(sn.Command) == "" {
		return nil, errors.New("command is empty")
	}
	if len(sn.Command) > MaxSnippetSize {
		return nil, fmt.Errorf("command is too long (max %d KB)", MaxSnippetSize>>10)
	}
	if sn.Name == "" {
		sn.Name = strings.TrimSpace(strings.SplitN(sn.Command, "\n", 2)[0])
		if r := []rune(sn.Name); len(r) > 40 {
			sn.Name = string(r[:39]) + "…"
		}
	}
	if sn.SessionID != "" {
		if _, ok := a.store.Get(sn.SessionID); !ok {
			return nil, errors.New("session not found")
		}
	}
	if _, err := a.snips.Put(sn); err != nil {
		return nil, err
	}
	return a.snips.List(), nil
}

// DeleteSnippet removes a saved command and returns the full list.
func (a *App) DeleteSnippet(id string) ([]store.Snippet, error) {
	if err := a.snips.Delete(id); err != nil {
		return nil, err
	}
	return a.snips.List(), nil
}

// ───────────────────────────── Import / export ─────────────────────────────

// ImportResult says what ImportSessions did.
type ImportResult struct {
	File        string   `json:"file"`
	Added       int      `json:"added"`
	Duplicates  int      `json:"duplicates"`  // already in the list (same name, host, port and user)
	Skipped     []string `json:"skipped"`     // unusable entries
	MissingKeys []string `json:"missingKeys"` // sessions whose key file is not on this PC
}

// ExportSessions saves the given sessions (all when ids is empty) to a file
// the user picks. Passwords are never exported. Returns "" if cancelled.
func (a *App) ExportSessions(ids []string) (string, error) {
	p, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Export sessions",
		DefaultDirectory: localfs.Home(),
		DefaultFilename:  "CirSSH-sessions-" + time.Now().Format("2006-01-02") + ".json",
		Filters:          []runtime.FileFilter{{DisplayName: "CirSSH sessions (*.json)", Pattern: "*.json"}},
	})
	if err != nil || p == "" {
		return "", err
	}
	if filepath.Ext(p) == "" {
		p += ".json"
	}
	if _, err := a.exportTo(p, ids); err != nil {
		return "", err
	}
	return p, nil
}

func (a *App) exportTo(path string, ids []string) (int, error) {
	var list []store.Session
	if len(ids) == 0 {
		list = a.store.List()
	} else {
		for _, id := range ids {
			if s, ok := a.store.Get(id); ok {
				list = append(list, s)
			}
		}
	}
	if len(list) == 0 {
		return 0, errors.New("no sessions to export")
	}
	b, err := store.Export(list, time.Now())
	if err != nil {
		return 0, err
	}
	return len(list), os.WriteFile(path, b, 0o600)
}

// ImportSessions adds the sessions from a file the user picks. Sessions that
// are already in the list are not added twice. Returns nil if cancelled.
func (a *App) ImportSessions() (*ImportResult, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Import sessions",
		DefaultDirectory: localfs.Home(),
		Filters: []runtime.FileFilter{
			{DisplayName: "CirSSH sessions (*.json)", Pattern: "*.json"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil || p == "" {
		return nil, err
	}
	r, err := a.importFrom(p)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (a *App) importFrom(path string) (ImportResult, error) {
	r := ImportResult{File: path, Skipped: []string{}, MissingKeys: []string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if len(b) > 10<<20 {
		return r, errors.New("file is too large to be a session list")
	}
	in, skipped, err := store.ParseExport(b)
	if err != nil {
		return r, err
	}
	r.Skipped = append(r.Skipped, skipped...)
	have := a.store.List()
	for _, s := range in {
		dup := false
		for _, h := range have {
			if store.SameTarget(h, s) {
				dup = true
				break
			}
		}
		if dup {
			r.Duplicates++
			continue
		}
		saved, err := a.store.Put(s)
		if err != nil {
			return r, err
		}
		have = append(have, saved)
		r.Added++
		if saved.KeyPath != "" {
			if _, err := os.Stat(saved.KeyPath); err != nil {
				r.MissingKeys = append(r.MissingKeys, saved.Name)
			}
		}
	}
	if r.Added > 0 {
		a.emit("sessions:changed")
	}
	return r, nil
}
