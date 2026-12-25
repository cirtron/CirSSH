package sshconn_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cirssh/internal/sshconn"
	"cirssh/internal/testsrv"

	"golang.org/x/crypto/ssh"
)

func cfg(t *testing.T, s *testsrv.Server, kh string) sshconn.Config {
	return sshconn.Config{Host: s.Host, Port: s.Port, User: "alice", KnownHostsPath: kh}
}

func runShell(t *testing.T, c *ssh.Client) string {
	t.Helper()
	sess, err := c.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	out, _ := sess.StdoutPipe()
	if err := sess.Shell(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	n, _ := out.Read(buf)
	return string(buf[:n])
}

func TestPasswordSavedAndPrompted(t *testing.T) {
	s := testsrv.Start(t)
	kh := filepath.Join(t.TempDir(), "known_hosts")

	// Saved password works, host key prompt accepted.
	c := cfg(t, s, kh)
	c.Password = "secret"
	p := &testsrv.Prompter{TrustHost: true}
	res, err := sshconn.Dial(context.Background(), c, p)
	if err != nil {
		t.Fatal(err)
	}
	if got := runShell(t, res.Client); !strings.HasPrefix(got, "hello alice") {
		t.Fatalf("shell said %q", got)
	}
	res.Client.Close()
	if p.HostAsks != 1 || res.TypedPassword != "" {
		t.Fatalf("hostAsks=%d typed=%q", p.HostAsks, res.TypedPassword)
	}

	// Wrong saved password → prompt; host now known (no second host prompt).
	c.Password = "wrong"
	p = &testsrv.Prompter{Secrets: []string{"secret"}}
	res, err = sshconn.Dial(context.Background(), c, p)
	if err != nil {
		t.Fatal(err)
	}
	res.Client.Close()
	if p.HostAsks != 0 || res.TypedPassword != "secret" {
		t.Fatalf("hostAsks=%d typed=%q asked=%v", p.HostAsks, res.TypedPassword, p.Asked)
	}

	// User cancels the password prompt.
	c.Password = ""
	_, err = sshconn.Dial(context.Background(), c, &testsrv.Prompter{})
	if err == nil {
		t.Fatal("expected failure")
	}
}

func TestHostKeyRejectedAndChanged(t *testing.T) {
	s := testsrv.Start(t)
	kh := filepath.Join(t.TempDir(), "known_hosts")
	c := cfg(t, s, kh)
	c.Password = "secret"

	if _, err := sshconn.Dial(context.Background(), c, &testsrv.Prompter{TrustHost: false}); err == nil {
		t.Fatal("expected rejection")
	}
	b, _ := os.ReadFile(kh)
	if len(b) != 0 {
		t.Fatal("rejected key was saved")
	}

	res, err := sshconn.Dial(context.Background(), c, &testsrv.Prompter{TrustHost: true})
	if err != nil {
		t.Fatal(err)
	}
	res.Client.Close()
	s.Close()

	// Same address, different host key → must refuse without asking.
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	hk2, _ := ssh.NewSignerFromKey(priv)
	s2 := testsrv.StartWithHostKeyOnPort(t, hk2, s.Port)
	c.Port = s2.Port
	p := &testsrv.Prompter{TrustHost: true}
	_, err = sshconn.Dial(context.Background(), c, p)
	var changed *sshconn.ErrHostKeyChanged
	if !errors.As(err, &changed) || p.HostAsks != 0 {
		t.Fatalf("expected ErrHostKeyChanged without prompt, got %v (asks=%d)", err, p.HostAsks)
	}
}

func TestOpenSSHKeyWithPassphrase(t *testing.T) {
	s := testsrv.Start(t)
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sp, _ := ssh.NewPublicKey(pub)
	s.AllowKey(sp)
	blk, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("kp"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	kp := filepath.Join(dir, "id_ed25519")
	os.WriteFile(kp, pem.EncodeToMemory(blk), 0o600)

	c := cfg(t, s, filepath.Join(dir, "known_hosts"))
	c.AuthType = "key"
	c.KeyPath = kp
	p := &testsrv.Prompter{TrustHost: true, Secrets: []string{"bad", "kp"}}
	res, err := sshconn.Dial(context.Background(), c, p)
	if err != nil {
		t.Fatal(err)
	}
	res.Client.Close()
	if res.TypedPassphrase != "kp" || len(p.Asked) != 2 {
		t.Fatalf("typed=%q asked=%v", res.TypedPassphrase, p.Asked)
	}
}

func TestPPKKeys(t *testing.T) {
	for _, name := range []string{"ed25519-v2-enc.ppk", "rsa-v3-argon2.ppk"} {
		t.Run(name, func(t *testing.T) {
			kp := filepath.Join("testdata", name)
			signer, _, err := sshconn.LoadSigner(kp, "testkey", nil)
			if err != nil {
				t.Fatal(err)
			}
			s := testsrv.Start(t)
			s.AllowKey(signer.PublicKey())
			c := cfg(t, s, filepath.Join(t.TempDir(), "known_hosts"))
			c.AuthType = "key"
			c.KeyPath = kp
			c.Passphrase = "testkey"
			res, err := sshconn.Dial(context.Background(), c, &testsrv.Prompter{TrustHost: true})
			if err != nil {
				t.Fatal(err)
			}
			res.Client.Close()
		})
	}
}
