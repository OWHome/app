package native

import (
	"bytes"
	"errors"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"openwrt.home/native/dns"
	"openwrt.home/tools"
)

type Target struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
}

var userName = regexp.MustCompile("^[a-zA-Z_][a-zA-Z0-9._-]{0,31}$")
var label = regexp.MustCompile("^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?$")
var numeric = regexp.MustCompile("^[0-9.]+$")
var fingerprint = regexp.MustCompile("^SHA256:[a-zA-Z0-9+/]{43}$")

func (t Target) valid() bool {
	if t.Port < 1 || t.Port > 65535 || !userName.MatchString(t.User) || len(t.Host) > 253 {
		return false
	}
	if ip := net.ParseIP(t.Host); ip != nil {
		return !ip.IsUnspecified() && !ip.IsMulticast()
	}
	if numeric.MatchString(t.Host) {
		return false
	}
	for _, part := range strings.Split(t.Host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}

type routerSession interface {
	exec(string, io.Reader) (string, error)
	ping() error
	Close() error
}

type sshSession struct{ *ssh.Client }

func (r Request) connect() (routerSession, Reply) {
	if r.local != nil {
		if r.local.ctx.Err() != nil || !r.local.host.Verify() {
			return nil, fail("offline")
		}
		return localSession{r.local.ctx}, Reply{}
	}

	if !r.Target.valid() {
		return nil, fail("invalid")
	}
	probing := r.Op == "probe"
	if probing {
		if r.Pin != "" || r.Password != "" {
			return nil, fail("invalid")
		}
	} else if !fingerprint.MatchString(r.Pin) || len(r.Password) < 1 || len(r.Password) > 512 || strings.ContainsAny(r.Password, "\x00\r\n") {
		return nil, fail("invalid")
	}
	address := net.JoinHostPort(r.Target.Host, strconv.Itoa(r.Target.Port))
	conn, err := net.DialTimeout("tcp", address, 6*time.Second)
	if err != nil {
		return nil, fail("offline")
	}
	timeout := 18 * time.Second
	if r.Op == "diagnose" {
		timeout = 30 * time.Second
	}
	if r.Op == "dns" || r.Op == "service" || r.Op == "sqm" || r.Op == "telegram" || r.Op == "mobile" {
		timeout = 120 * time.Second
	}
	conn.SetDeadline(time.Now().Add(timeout))
	var identity Reply
	stop := errors.New("stop before authentication")
	changed := false
	attempted := false
	cfg := &ssh.ClientConfig{User: r.Target.User, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		identity = Reply{Pin: ssh.FingerprintSHA256(key), Algorithm: key.Type()}
		if probing {
			return stop
		}
		if identity.Pin != r.Pin {
			changed = true
			return stop
		}
		return nil
	}}
	if !probing {
		cfg.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) {
			if identity.Pin != r.Pin || attempted {
				return "", stop
			}
			attempted = true
			return r.Password, nil
		})}
	}
	c, chans, requests, err := ssh.NewClientConn(conn, address, cfg)
	if err != nil {
		conn.Close()
		switch {
		case changed:
			return nil, fail("changed")
		case probing && identity.Pin != "":
			return nil, identity
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, fail("auth")
		default:
			return nil, fail("offline")
		}
	}
	if !attempted || probing {
		c.Close()
		return nil, fail("unprotected")
	}
	return sshSession{ssh.NewClient(c, chans, requests)}, Reply{}
}

type boundedOutput struct {
	bytes.Buffer
	limit int
}

func outputFor(script string) boundedOutput {
	return boundedOutput{limit: dns.OutputLimit(script)}
}

func (out *boundedOutput) Write(p []byte) (int, error) {
	if out.Len()+len(p) > max(out.limit, 262144) {
		return 0, errors.New("response too large")
	}
	return out.Buffer.Write(p)
}

func (client sshSession) exec(script string, input io.Reader) (string, error) {
	session, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()
	out := outputFor(script)
	if input == nil {
		input = strings.NewReader(script)
		script = "sh -s"
	}
	session.Stdin = input
	session.Stdout = &out
	if err = session.Run(script); err != nil {
		return "", err
	}
	return out.String(), nil
}
func (client sshSession) ping() error {
	_, _, err := client.SendRequest("keepalive@openssh.com", true, nil)
	return err
}
func run(client routerSession, script string) (string, error) {
	return client.exec(script, nil)
}

func handle(r Request) Reply {
	if r.Op == "mobile" {
		return mobileOperation(r)
	}
	if r.Op == "telegram" {
		return telegramOperation(r)
	}
	if r.Op == "sqm" {
		return sqmOperation(r)
	}
	if r.Op == "diagnose" {
		return diagnose(r)
	}
	if r.Op == "meter" {
		return meterOperation(r)
	}
	if r.Op == "service" {
		return serviceOperation(r)
	}
	if r.Op == "dns" {
		return dnsOperation(r)
	}
	if r.Op == "extensions" {
		return extensions(r)
	}
	if r.Op != "probe" && r.Op != "read" {
		return fail("invalid")
	}
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	raw, err := run(client, tools.Live())
	if err != nil {
		var status *ssh.ExitError
		if errors.As(err, &status) {
			return fail("unsupported")
		}
		return fail("offline")
	}
	if !strings.HasSuffix(raw, "\ndone\n") {
		return fail("incomplete")
	}
	reply := Reply{Raw: raw}
	r.Facts = raw
	if store, err := r.store(); err == nil {
		reply.Extensions = store.Status()
	}
	return reply
}
