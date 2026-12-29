package native

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"openwrt.home/native/driver"
	"openwrt.home/native/service"
	"openwrt.home/tools"
)

// LocalHost is used by the privileged half of the router service. The HTTPS
// process has no access to these functions, credentials, or command streams.
type LocalHost struct {
	Extensions    string
	Verify        func() bool
	WaitForClient func(context.Context) bool
	Notifier      func() []byte
	NotifierHash  string
}

type localRequest struct {
	ctx  context.Context
	host LocalHost
}

func (host LocalHost) Run(ctx context.Context, req Request) Reply {
	if host.Verify == nil || !filepath.IsAbs(host.Extensions) || ctx.Err() != nil {
		return fail("denied")
	}
	switch req.Op {
	case "read", "extensions", "dns", "service", "sqm", "telegram", "meter", "diagnose":
	default:
		return fail("denied")
	}
	req.local = &localRequest{ctx: ctx, host: host}
	req.Target = Target{}
	req.Password = ""
	req.Pin = ""
	req.Facts = ""
	if req.Op == "extensions" {
		session, reply := req.connect()
		if session == nil {
			return reply
		}
		defer session.Close()
		facts, err := run(session, tools.Capabilities())
		if err != nil {
			return fail("offline")
		}
		req.Facts = facts
	}
	return handle(req)
}

func (r Request) clientConfirmed() bool {
	if r.local == nil {
		return true
	}
	return r.local.host.WaitForClient != nil && r.local.host.WaitForClient(r.local.ctx)
}

func (r Request) boxPackage(runtime driver.Runtime) ([]byte, error) {
	if r.local != nil {
		return service.PackageContext(runtime, r.local.ctx, "")
	}
	return service.Package(runtime)
}

type localSession struct{ ctx context.Context }

func (s localSession) Close() error { return nil }
func (s localSession) ping() error  { return s.ctx.Err() }
func (s localSession) exec(script string, input io.Reader) (string, error) {
	ctx, cancel := context.WithTimeout(s.ctx, 110*time.Second)
	defer cancel()
	var cmd *exec.Cmd
	if input == nil {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-s")
		input = strings.NewReader(script)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", script)
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.Stdin = input
	out := outputFor(script)
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return out.String(), nil
}
