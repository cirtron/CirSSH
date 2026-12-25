// Package testsrv runs an in-process SSH + SFTP server for tests.
package testsrv

import (
	"crypto/ed25519"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"testing"

	gssh "github.com/gliderlabs/ssh"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Server is a running test server.
type Server struct {
	Host     string
	Port     int
	HostKey  ssh.Signer
	Password string
	Env      []string // extra environment for exec commands (e.g. PATH with fake programs)
	mu       sync.Mutex
	keys     []ssh.PublicKey
	srv      *gssh.Server
}

// AllowKey authorizes a public key.
func (s *Server) AllowKey(k ssh.PublicKey) {
	s.mu.Lock()
	s.keys = append(s.keys, k)
	s.mu.Unlock()
}

// Addr returns host:port.
func (s *Server) Addr() string { return net.JoinHostPort(s.Host, strconv.Itoa(s.Port)) }

// Start launches a server accepting password "secret" and any AllowKey'd key.
// The shell echoes "hello <user>" then echoes input lines back.
func Start(t testing.TB) *Server {
	t.Helper()
	_, priv, _ := ed25519.GenerateKey(rand.Reader)
	hk, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return StartWithHostKey(t, hk)
}

// StartWithHostKey is Start with a given host key.
func StartWithHostKey(t testing.TB, hk ssh.Signer) *Server {
	t.Helper()
	return StartWithHostKeyOnPort(t, hk, 0)
}

// StartWithHostKeyOnPort starts a server on a specific port (0 = any), e.g.
// to simulate a host whose key changed.
func StartWithHostKeyOnPort(t testing.TB, hk ssh.Signer, port int) *Server {
	t.Helper()
	s := &Server{Host: "127.0.0.1", HostKey: hk, Password: "secret"}
	fwd := &gssh.ForwardedTCPHandler{}
	s.srv = &gssh.Server{
		Handler: func(sess gssh.Session) {
			if cmd := sess.RawCommand(); cmd != "" {
				// exec request: run it with the local shell (tests only).
				c := exec.CommandContext(sess.Context(), "sh", "-c", cmd)
				c.Stdin, c.Stdout, c.Stderr = sess, sess, sess.Stderr()
				c.Env = append(os.Environ(), s.Env...)
				err := c.Run()
				code := 0
				if ee, ok := err.(*exec.ExitError); ok {
					code = ee.ExitCode()
				} else if err != nil {
					code = 255
				}
				sess.Exit(code)
				return
			}
			fmt.Fprintf(sess, "hello %s\n", sess.User())
			io.Copy(sess, sess)
		},
		PasswordHandler: func(ctx gssh.Context, pw string) bool { return pw == s.Password },
		PublicKeyHandler: func(ctx gssh.Context, key gssh.PublicKey) bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			for _, k := range s.keys {
				if gssh.KeysEqual(k, key) {
					return true
				}
			}
			return false
		},
		SubsystemHandlers: map[string]gssh.SubsystemHandler{
			"sftp": func(sess gssh.Session) {
				srv, err := sftp.NewServer(sess)
				if err != nil {
					return
				}
				srv.Serve()
				srv.Close()
			},
		},
		LocalPortForwardingCallback:   func(gssh.Context, string, uint32) bool { return true },
		ReversePortForwardingCallback: func(gssh.Context, string, uint32) bool { return true },
		ChannelHandlers: map[string]gssh.ChannelHandler{
			"session":      gssh.DefaultSessionHandler,
			"direct-tcpip": gssh.DirectTCPIPHandler,
		},
		RequestHandlers: map[string]gssh.RequestHandler{
			"tcpip-forward":        fwd.HandleSSHRequest,
			"cancel-tcpip-forward": fwd.HandleSSHRequest,
		},
	}
	s.srv.AddHostKey(hk)
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}
	s.Port = ln.Addr().(*net.TCPAddr).Port
	go s.srv.Serve(ln)
	t.Cleanup(func() { s.srv.Close() })
	return s
}

// Prompter is a scripted sshconn.Prompter.
type Prompter struct {
	mu        sync.Mutex
	Secrets   []string // answers returned in order; when exhausted, Secret cancels
	TrustHost bool
	Asked     []string // titles asked
	HostAsks  int
}

func (p *Prompter) Secret(title, msg string, echo bool) (string, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Asked = append(p.Asked, title)
	if len(p.Secrets) == 0 {
		return "", false
	}
	v := p.Secrets[0]
	p.Secrets = p.Secrets[1:]
	return v, true
}

func (p *Prompter) HostKey(host, keyType, fp string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.HostAsks++
	return p.TrustHost
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }
