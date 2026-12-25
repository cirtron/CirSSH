package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	aipkg "cirssh/internal/ai"
	"cirssh/internal/edit"
	"cirssh/internal/secret"
	"cirssh/internal/settings"
	"cirssh/internal/store"
	"cirssh/internal/testsrv"
	"io"
	"net/http"
	"net/http/httptest"
)

// harness runs an App without Wails: events are captured and prompts are
// answered by the given function.
type harness struct {
	a      *App
	mu     sync.Mutex
	events map[string][][]interface{}
	output strings.Builder
}

func newHarness(t *testing.T, answer func(p Prompt) PromptAnswer) *harness {
	h := &harness{a: NewApp(), events: map[string][][]interface{}{}}
	h.a.ctx = context.Background()
	if err := h.a.init(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	h.a.editRoot = t.TempDir()
	h.a.emit = func(ev string, data ...interface{}) {
		h.mu.Lock()
		h.events[ev] = append(h.events[ev], data)
		if strings.HasPrefix(ev, "term:data:") {
			b, _ := base64.StdEncoding.DecodeString(data[0].(string))
			h.output.Write(b)
		}
		h.mu.Unlock()
		if ev == "prompt" {
			p := data[0].(Prompt)
			go func() { h.a.AnswerPrompt(p.ID, answer(p)) }() // answer off the emitting goroutine
		}
	}
	return h
}

func (h *harness) count(ev string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.events[ev])
}

func (h *harness) waitOutput(t *testing.T, want string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		h.mu.Lock()
		got := h.output.String()
		h.mu.Unlock()
		if strings.Contains(got, want) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("terminal output never contained %q", want)
}

func TestAppConnectRememberUploadDisconnect(t *testing.T) {
	srv := testsrv.Start(t)
	var asked []string
	var mu sync.Mutex
	h := newHarness(t, func(p Prompt) PromptAnswer {
		mu.Lock()
		asked = append(asked, p.Kind+":"+p.Title)
		mu.Unlock()
		switch p.Kind {
		case "hostkey":
			return PromptAnswer{OK: true}
		case "secret":
			if !p.AllowRemember {
				t.Errorf("saved session should offer to remember the password")
			}
			return PromptAnswer{OK: true, Value: "secret", Remember: true}
		}
		return PromptAnswer{OK: true, Value: "overwrite"}
	})
	a := h.a

	form, err := a.SaveSession(SessionForm{Name: "Test server", Host: srv.Host, Port: srv.Port, User: "bob", AuthType: "password",
		Forwards: []store.Forward{}})
	if err != nil {
		t.Fatal(err)
	}
	if form.Name != "Test server" || form.HasPassword {
		t.Fatalf("unexpected form %+v", form)
	}

	info, err := a.Connect("tab1", form.ID, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	if info.SFTPError != "" || info.RemoteHome == "" {
		t.Fatalf("info %+v", info)
	}
	h.waitOutput(t, "hello bob")
	if err := a.TermWrite("tab1", "echo-me\n"); err != nil {
		t.Fatal(err)
	}
	h.waitOutput(t, "echo-me")
	if err := a.TermResize("tab1", 120, 40); err != nil {
		t.Fatal(err)
	}

	// The typed password was saved encrypted.
	s, _ := a.store.Get(form.ID)
	if pw, _ := secret.Decrypt(s.PasswordEnc); pw != "secret" {
		t.Fatalf("password not remembered (%q)", pw)
	}
	if h.count("sessions:changed") != 1 {
		t.Fatal("sessions:changed not emitted")
	}
	if a.ListSessions()[0].HasPassword != true {
		t.Fatal("HasPassword not reported")
	}

	// Upload via the App bindings.
	src := filepath.Join(t.TempDir(), "hello.txt")
	os.WriteFile(src, []byte("hi there"), 0o644)
	dst := t.TempDir()
	ids, err := a.Upload("tab1", []string{src}, dst)
	if err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	c := a.conns["tab1"]
	a.mu.Unlock()
	if j := c.xfer.Wait(ids[0]); j.State != "done" {
		t.Fatalf("upload %+v", j)
	}
	if b, _ := os.ReadFile(filepath.Join(dst, "hello.txt")); string(b) != "hi there" {
		t.Fatal("uploaded content wrong")
	}
	l, err := a.RemoteList("tab1", dst)
	if err != nil || len(l.Entries) != 1 {
		t.Fatalf("remote list %v %+v", err, l)
	}
	if n := len(a.ListTransfers("tab1")); n != 1 {
		t.Fatalf("transfers %d", n)
	}

	// Second connect uses the saved password: no secret prompt, no host prompt.
	mu.Lock()
	before := len(asked)
	mu.Unlock()
	if _, err := a.Connect("tab2", form.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(asked) != before {
		t.Fatalf("unexpected prompts: %v", asked[before:])
	}
	mu.Unlock()

	a.Disconnect("tab1")
	a.Disconnect("tab2")
	if _, err := a.RemoteList("tab1", "/"); err == nil {
		t.Fatal("still connected after Disconnect")
	}
	if h.count("conn:closed") != 2 {
		t.Fatalf("conn:closed emitted %d times", h.count("conn:closed"))
	}
	if !strings.Contains(strings.Join(asked, ","), "hostkey:") {
		t.Fatal("host key prompt never shown")
	}
}

func TestAppQuickConnectAndCancel(t *testing.T) {
	srv := testsrv.Start(t)
	block := make(chan struct{})
	h := newHarness(t, func(p Prompt) PromptAnswer {
		if p.Kind == "hostkey" {
			return PromptAnswer{OK: true}
		}
		if p.AllowRemember {
			t.Errorf("quick connect must not offer to save secrets")
		}
		<-block // never answered: the tab is closed instead
		return PromptAnswer{}
	})
	defer close(block)
	a := h.a

	done := make(chan error, 1)
	go func() {
		_, err := a.QuickConnect("q1", "carol@"+srv.Addr(), 80, 24)
		done <- err
	}()
	// Wait until the password prompt is pending, then close the tab.
	for i := 0; i < 300 && h.count("prompt") < 2; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	a.Disconnect("q1")
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected cancel error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("QuickConnect did not return after Disconnect")
	}
	if h.count("prompt:cancel") != 1 {
		t.Fatalf("prompt:cancel emitted %d times", h.count("prompt:cancel"))
	}
	if len(a.store.List()) != 0 {
		t.Fatal("quick connect saved a session")
	}
}

func TestSaveSessionValidation(t *testing.T) {
	h := newHarness(t, nil)
	if _, err := h.a.SaveSession(SessionForm{}); err == nil {
		t.Fatal("empty host accepted")
	}
	if _, err := h.a.SaveSession(SessionForm{Host: "h"}); err == nil || !strings.Contains(err.Error(), "name") {
		t.Fatalf("empty name accepted: %v", err)
	}
	if _, err := h.a.SaveSession(SessionForm{Name: "  ", Host: "h"}); err == nil {
		t.Fatal("blank name accepted")
	}
	if _, err := h.a.SaveSession(SessionForm{Name: "n", Host: "h", Forwards: []store.Forward{{Type: "L", BindPort: 0, DestHost: "x", DestPort: 1}}}); err == nil {
		t.Fatal("bad forward accepted")
	}
	f, err := h.a.SaveSession(SessionForm{Name: "n", Host: "h", Password: "pw"})
	if err != nil || !f.HasPassword || f.Port != 22 || f.AuthType != "auto" {
		t.Fatalf("%+v %v", f, err)
	}
	f, _ = h.a.SaveSession(SessionForm{ID: f.ID, Name: "n", Host: "h"}) // password kept when not retyped
	if !f.HasPassword {
		t.Fatal("password dropped on edit")
	}
	f, _ = h.a.SaveSession(SessionForm{ID: f.ID, Name: "n", Host: "h", ForgetSecrets: true})
	if f.HasPassword {
		t.Fatal("ForgetSecrets ignored")
	}
	d, err := h.a.DuplicateSession(f.ID)
	if err != nil || d.ID == f.ID || !strings.HasSuffix(d.Name, "(copy)") {
		t.Fatalf("duplicate %+v %v", d, err)
	}
}

func TestAppEditRemoteAndSettings(t *testing.T) {
	srv := testsrv.Start(t)
	h := newHarness(t, func(p Prompt) PromptAnswer {
		if p.Kind == "secret" {
			return PromptAnswer{OK: true, Value: "secret"}
		}
		return PromptAnswer{OK: true}
	})
	a := h.a

	// Settings: defaults, validation, save and reload.
	if a.GetSettings() != settings.Defaults() {
		t.Fatalf("defaults %+v", a.GetSettings())
	}
	s := a.GetSettings()
	s.Editor = filepath.Join(t.TempDir(), "no-such-editor.exe")
	if _, err := a.SaveSettings(s); err == nil {
		t.Fatal("missing editor accepted")
	}
	s.Editor, s.FontSize, s.Theme = "", 18, "light"
	if got, err := a.SaveSettings(s); err != nil || got.FontSize != 18 {
		t.Fatalf("save %+v %v", got, err)
	}
	b := NewApp()
	b.ctx = context.Background()
	if err := b.init(a.dataDir); err != nil || b.GetSettings().Theme != "light" {
		t.Fatalf("reload %+v %v", b.GetSettings(), err)
	}

	// Edit a server file: the editor gets a local copy, and saving uploads it.
	var mu sync.Mutex
	var started [][2]string
	a.startEditor = func(prog, file string) error {
		mu.Lock()
		started = append(started, [2]string{prog, file})
		mu.Unlock()
		return nil
	}
	if _, err := a.QuickConnect("tab1", "bob@"+srv.Addr(), 80, 24); err != nil {
		t.Fatal(err)
	}
	a.mu.Lock()
	a.conns["tab1"].edit.Interval = 20 * time.Millisecond
	a.mu.Unlock()
	remote := filepath.Join(t.TempDir(), "site.conf")
	os.WriteFile(remote, []byte("old"), 0o644)
	if err := a.EditRemote("tab1", remote); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(started) != 1 || started[0][0] == "" {
		t.Fatalf("editor started %v", started)
	}
	local := started[0][1]
	mu.Unlock()
	os.WriteFile(local, []byte("new"), 0o600)
	future := time.Now().Add(time.Second)
	os.Chtimes(local, future, future)
	for i := 0; i < 250 && h.count("edit:update") < 2; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	h.mu.Lock()
	evs := h.events["edit:update"]
	h.mu.Unlock()
	if len(evs) < 2 || evs[1][1].(edit.Event).State != "uploaded" {
		t.Fatalf("edit events %v", evs)
	}
	if got, _ := os.ReadFile(remote); string(got) != "new" {
		t.Fatalf("server file = %q", got)
	}

	if err := a.EditRemote("nope", remote); err == nil {
		t.Fatal("unknown tab accepted")
	}
	a.Disconnect("tab1")
	if err := a.EditRemote("tab1", remote); err == nil {
		t.Fatal("edit after disconnect accepted")
	}
}

func TestAppExportImport(t *testing.T) {
	src := newHarness(t, nil).a
	f1, err := src.SaveSession(SessionForm{Name: "web1", Folder: "Prod", Host: "10.0.0.11", User: "deploy", Password: "pw",
		AuthType: "key", KeyPath: filepath.Join(t.TempDir(), "gone.ppk")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := src.SaveSession(SessionForm{Name: "db1", Folder: "Prod", Host: "10.0.0.12", Port: 2222}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.SaveSession(SessionForm{Name: "pi", Host: "pi.local"}); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "s.json")
	if n, err := src.exportTo(file, nil); err != nil || n != 3 {
		t.Fatalf("export all: %d %v", n, err)
	}
	b, _ := os.ReadFile(file)
	if strings.Contains(string(b), "dpapi") || strings.Contains(string(b), "plain:") || strings.Contains(string(b), f1.ID) {
		t.Fatalf("export leaks secrets or ids:\n%s", b)
	}
	one := filepath.Join(t.TempDir(), "one.json")
	if n, err := src.exportTo(one, []string{f1.ID}); err != nil || n != 1 {
		t.Fatalf("export one: %d %v", n, err)
	}
	if _, err := src.exportTo(one, []string{"nope"}); err == nil {
		t.Fatal("exported nothing without error")
	}

	// Import into another (empty) app, then again: the second time all are duplicates.
	h := newHarness(t, nil)
	dst := h.a
	r, err := dst.importFrom(file)
	if err != nil || r.Added != 3 || r.Duplicates != 0 || len(r.MissingKeys) != 1 || r.MissingKeys[0] != "web1" {
		t.Fatalf("import: %+v %v", r, err)
	}
	if h.count("sessions:changed") != 1 {
		t.Fatal("sessions:changed not emitted")
	}
	list := dst.ListSessions()
	if len(list) != 3 || list[0].HasPassword {
		t.Fatalf("imported list %+v", list)
	}
	r, err = dst.importFrom(file)
	if err != nil || r.Added != 0 || r.Duplicates != 3 {
		t.Fatalf("re-import: %+v %v", r, err)
	}
	if h.count("sessions:changed") != 1 {
		t.Fatal("sessions:changed emitted with nothing added")
	}

	bad := filepath.Join(t.TempDir(), "bad.json")
	os.WriteFile(bad, []byte(`{"hello":1}`), 0o600)
	if _, err := dst.importFrom(bad); err == nil {
		t.Fatal("imported a foreign file")
	}
}

func TestAppSnippets(t *testing.T) {
	h := newHarness(t, func(Prompt) PromptAnswer { return PromptAnswer{} })
	a := h.a
	web, err := a.SaveSession(SessionForm{Name: "Web", Host: "web.example", Port: 22, User: "u"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := a.SaveSnippet(store.Snippet{Command: " \r\n \n"}); err == nil {
		t.Fatal("empty command accepted")
	}
	if _, err := a.SaveSnippet(store.Snippet{Command: "ls", SessionID: "nope"}); err == nil {
		t.Fatal("unknown session accepted")
	}
	if _, err := a.SaveSnippet(store.Snippet{Command: strings.Repeat("x", MaxSnippetSize+1)}); err == nil {
		t.Fatal("huge command accepted")
	}

	long := "echo " + strings.Repeat("a", 60)
	l, err := a.SaveSnippet(store.Snippet{Command: "\r\n" + long + "\r\necho done\r\n\r\n", Run: true})
	if err != nil || len(l) != 1 {
		t.Fatalf("save: %+v %v", l, err)
	}
	if got := l[0]; got.Command != long+"\necho done" || len([]rune(got.Name)) != 40 || !strings.HasPrefix(got.Name, "echo aaa") || !got.Run {
		t.Fatalf("tidied: %+v", got)
	}
	if l, err = a.SaveSnippet(store.Snippet{Name: "Restart web", Command: "sudo systemctl restart nginx", SessionID: web.ID}); err != nil || len(l) != 2 {
		t.Fatalf("session snippet: %+v %v", l, err)
	}

	// Saved commands survive a restart.
	b := NewApp()
	if err := b.init(a.dataDir); err != nil || len(b.ListSnippets()) != 2 {
		t.Fatalf("reload: %v %+v", err, b.ListSnippets())
	}

	// Deleting the session removes only its own commands.
	if err := a.DeleteSession(web.ID); err != nil {
		t.Fatal(err)
	}
	if l = a.ListSnippets(); len(l) != 1 || l[0].SessionID != "" {
		t.Fatalf("after DeleteSession: %+v", l)
	}
	if l, err = a.DeleteSnippet(l[0].ID); err != nil || len(l) != 0 {
		t.Fatalf("delete: %+v %v", l, err)
	}
}

func TestAppAI(t *testing.T) {
	srv := testsrv.Start(t)
	h := newHarness(t, func(p Prompt) PromptAnswer {
		if p.Kind == "secret" {
			return PromptAnswer{OK: true, Value: "secret"}
		}
		return PromptAnswer{OK: true}
	})
	a := h.a

	// A fake OpenAI-compatible server: first asks to run "echo from-ai", then answers.
	var mu sync.Mutex
	var reqs []string
	ai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		reqs = append(reqs, string(b))
		n := len(reqs)
		mu.Unlock()
		if n == 1 {
			io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"Checking.","tool_calls":[{"id":"c1","type":"function","function":{"name":"run_command","arguments":"{\"command\":\"echo from-ai\",\"reason\":\"test\",\"timeout_sec\":0}"}}]},"finish_reason":"tool_calls"}]}`)
			return
		}
		io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"All fine."},"finish_reason":"stop"}]}`)
	}))
	defer ai.Close()

	if err := a.AIAsk("nope", "", "hi", ""); err == nil {
		t.Fatal("AIAsk without a connection accepted")
	}
	cfg := a.AIConfig()
	cfg.Providers = append(cfg.Providers, aipkg.ProviderConfig{ID: "new1", Name: "Local", Kind: aipkg.KindOpenAI, BaseURL: ai.URL, Model: "m"})
	cfg.Default = "new1"
	saved, err := a.SaveAIConfig(cfg, map[string]string{"new1": "k-secret"})
	if err != nil || len(saved.Providers) != 1 || !saved.Providers[0].HasKey || saved.Providers[0].KeyEnc != "" {
		t.Fatalf("save: %+v %v", saved, err)
	}

	form, _ := a.SaveSession(SessionForm{Name: "S", Host: srv.Host, Port: srv.Port, User: "bob", AuthType: "password", Forwards: []store.Forward{}})
	if _, err := a.Connect("t1", form.ID, 80, 24); err != nil {
		t.Fatal(err)
	}
	if st, err := a.AIGetState("t1"); err != nil || st.Mode != "channel" || st.Busy {
		t.Fatalf("state: %+v %v", st, err)
	}
	if err := a.AIAsk("t1", "", "is it ok?", "\x1b[31merror: x\x1b[0m"); err != nil {
		t.Fatal(err)
	}
	// Wait for the request to finish.
	for i := 0; i < 500; i++ {
		if st, _ := a.AIGetState("t1"); !st.Busy && h.count("ai:event") > 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(reqs) != 2 {
		t.Fatalf("AI requests: %d", len(reqs))
	}
	if !strings.Contains(reqs[0], "error: x") || strings.Contains(reqs[0], "\\u001b[31m") || !strings.Contains(reqs[0], "is it ok?") {
		t.Fatalf("attached terminal text: %s", reqs[0])
	}
	if !strings.Contains(reqs[1], "from-ai") || !strings.Contains(reqs[1], "Exit status: 0") {
		t.Fatalf("command result not sent back: %s", reqs[1])
	}
	a.Disconnect("t1")
}
