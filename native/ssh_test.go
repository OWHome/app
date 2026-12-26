package native

import (
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/crypto/ssh"
)

func testRouter(t *testing.T) (Target, string, *atomic.Int32) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pass := rand.Text()
	calls := new(atomic.Int32)
	cfg := &ssh.ServerConfig{PasswordCallback: func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		calls.Add(1)
		if string(pw) != pass {
			return nil, errors.New("denied")
		}
		return nil, nil
	}}
	cfg.AddHostKey(signer)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
				if err != nil {
					return
				}
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					stream, requests, err := ch.Accept()
					if err != nil {
						return
					}
					for req := range requests {
						var cmd struct{ Value string }
						if req.Type != "exec" || ssh.Unmarshal(req.Payload, &cmd) != nil || cmd.Value != "sh -s" {
							req.Reply(false, nil)
							continue
						}
						req.Reply(true, nil)
						script, _ := io.ReadAll(stream)
						if len(script) > 0 && !strings.Contains(string(script), pass) {
							fmt.Fprint(stream, "model\tTest\ndone\n")
						}
						stream.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
						stream.Close()
					}
				}
			}()
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	return Target{Host: "127.0.0.1", Port: n, User: "root"}, pass, calls
}

func TestSSHTrustBeforePassword(t *testing.T) {
	target, password, calls := testRouter(t)
	probe := handle(Request{Op: "probe", Target: target})
	if !strings.HasPrefix(probe.Pin, "SHA256:") || probe.Error != "" || calls.Load() != 0 {
		t.Fatal("probe authenticated or did not return a key")
	}
	req := Request{Op: "read", Target: target, Password: password}
	if handle(req).Error != "invalid" || calls.Load() != 0 {
		t.Fatal("missing pin")
	}
	req.Pin = probe.Pin
	other, _, otherCalls := testRouter(t)
	req.Target = other
	if handle(req).Error != "changed" || otherCalls.Load() != 0 {
		t.Fatal("password attempted after key change")
	}
	req.Target = target
	req.Password = rand.Text()
	if handle(req).Error != "auth" || calls.Load() != 1 {
		t.Fatal("wrong password handling")
	}
	req.Password = password
	if handle(req).Raw != "model\tTest\ndone\n" || calls.Load() != 2 {
		t.Fatal("read failed")
	}
	req.Op = "exec"
	if handle(req).Error != "invalid" || calls.Load() != 2 {
		t.Fatal("arbitrary operation allowed")
	}
}

func TestRequestValidation(t *testing.T) {
	for _, host := range []string{"-o", "a;echo", "a\nb", "a b", "root@example.org", "host:22", "foo..org", "https://router", "999.1.1.1"} {
		if (Target{Host: host, Port: 22, User: "root"}).valid() {
			t.Errorf("accepted %q", host)
		}
	}
	for _, host := range []string{"router", "openwrt.lan", "192.0.2.1", "fd00::1"} {
		if !(Target{Host: host, Port: 22, User: "root"}).valid() {
			t.Errorf("rejected %q", host)
		}
	}
}
