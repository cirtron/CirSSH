package forward_test

import (
	"bufio"
	"context"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"cirssh/internal/forward"
	"cirssh/internal/sshconn"
	"cirssh/internal/store"
	"cirssh/internal/testsrv"
)

func echoServer(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { io.Copy(c, c); c.Close() }()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func freePort(t *testing.T) int {
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	p := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	return p
}

func roundTrip(t *testing.T, port int) {
	t.Helper()
	var c net.Conn
	var err error
	for i := 0; i < 50; i++ { // remote listeners may take a moment
		if c, err = net.Dial("tcp", net.JoinHostPort("127.0.0.1", itoa(port))); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	io.WriteString(c, "ping\n")
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil || line != "ping\n" {
		t.Fatalf("got %q %v", line, err)
	}
}

func itoa(i int) string { return strconv.Itoa(i) }

func TestLocalAndRemoteForward(t *testing.T) {
	s := testsrv.Start(t)
	res, err := sshconn.Dial(context.Background(), sshconn.Config{
		Host: s.Host, Port: s.Port, User: "u", Password: "secret",
		KnownHostsPath: filepath.Join(t.TempDir(), "kh"),
	}, &testsrv.Prompter{TrustHost: true})
	if err != nil {
		t.Fatal(err)
	}
	defer res.Client.Close()

	echo := echoServer(t)
	lp, rp := freePort(t), freePort(t)
	set, st := forward.Start(res.Client, []store.Forward{
		{Type: "L", BindPort: lp, DestHost: "127.0.0.1", DestPort: echo},
		{Type: "R", BindAddr: "127.0.0.1", BindPort: rp, DestHost: "127.0.0.1", DestPort: echo},
		{Type: "X", BindPort: 1, DestHost: "h", DestPort: 1},
	})
	defer set.Close()
	if !st[0].Active || !st[1].Active || st[2].Active || st[2].Error == "" {
		t.Fatalf("status %+v", st)
	}
	roundTrip(t, lp)
	roundTrip(t, rp)

	set.Close()
	if c, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", itoa(lp)), time.Second); err == nil {
		c.Close()
		t.Fatal("local listener still open after Close")
	}
}
