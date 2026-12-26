package service

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"

	"openwrt.home/native/driver"
	"openwrt.home/policy"
)

func TestExplicitGuardCheck(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.Connected = true
	const chosen = "02:00:00:00:01:02"
	const second = "02:00:00:00:01:03"
	s.known[second] = true
	s.state = policy.Service{Servers: []driver.Profile{{Name: "One", Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()}}, Enabled: true, Devices: []policy.Client{{MAC: chosen, Mode: "strict"}, {MAC: second, Mode: "guard"}}}
	b, _ := json.Marshal(s.state)
	s.current = policy.Digest(string(b) + "\n")
	g := Grants{Service: true, Protect: true}
	r := Request{Action: "checkGuard", MAC: chosen}
	if _, err := s.Prepare(r, Grants{Service: true}); err == nil {
		t.Fatal("missing protection grant")
	}
	p, err := s.Prepare(r, g)
	if err != nil || p.Download || p.before != p.after {
		t.Fatal("check must not change the generation", err)
	}
	if !strings.Contains(p.plan.Table, "set testing") || !strings.Contains(p.plan.Table, "timeout 12s") || !strings.Contains(p.plan.Table, "ether saddr @protected counter drop") {
		t.Fatal("missing timeout or protection")
	}
	r.MAC = second
	q, err := s.Prepare(r, g)
	if err != nil || p.Token == q.Token {
		t.Fatal("approval must be device-specific")
	}
	for _, mac := range []string{"", "02:00:00:00:01:09", second + ";"} {
		r.MAC = mac
		if _, err := s.Prepare(r, g); err == nil {
			t.Fatal("unknown target")
		}
	}
	r.MAC = chosen
	s.state.Devices[0].Mode = "service"
	if _, err := s.Prepare(r, g); err == nil {
		t.Fatal("unprotected device")
	}
	s.state.Devices[0].Mode = "guard"
	s.Connected = false
	if _, err := s.Prepare(r, g); err == nil {
		t.Fatal("not connected")
	}
}

func TestOnlyReportVerifiedGuardCounters(t *testing.T) {
	p, err := ParseProbe("7 9 2 0 0\n10 11 2 0 0\nrestored\n")
	if err != nil || p.IPv4 != 3 || p.IPv6 != 2 || p.DNS != 0 || p.Escapes != 0 {
		t.Fatal("bad deltas")
	}
	p, err = ParseProbe("3 1 4 2 1\n3 1 5 3 2\nrestored\n")
	if err != nil || p.Escapes != 2 {
		t.Fatal("failed to report emergency drops")
	}
	for _, invalid := range []string{"0 0 0 0 0\n1 1 1 1 1\n", "1 0 0 0 0\n0 0 0 0 0\nrestored\n", "0 0 0 0 0\n-1 0 0 0 0\nrestored\n"} {
		if _, err = ParseProbe(invalid); err == nil {
			t.Fatal("reported incomplete test")
		}
	}
}
