package sqm

import (
	"strings"
	"testing"
)

func TestPlanBoundsAndOwnership(t *testing.T) {
	raw := "ready eth1 0 0 0 none\n"
	s, err := Parse(raw)
	if err != nil || s.Installed || !s.Ready {
		t.Fatal("not ready", err)
	}
	r := Request{Action: "apply", Down: 100, Up: 30, Overhead: 44}
	p, err := s.Prepare(r)
	if err != nil || !p.Matches(Status{Ready: true, Installed: true, Active: true, WAN: "eth1", Down: 100, Up: 30, Overhead: 44}) {
		t.Fatal("invalid plan", err)
	}
	for _, bad := range []Request{{Action: "apply", Down: 4, Up: 20}, {Action: "apply", Down: 20, Up: 1001}, {Action: "apply", Down: 10, Up: 20, Overhead: 129}, {Action: "apply", Down: 10, Up: 20, Overhead: -1}, {Action: "remove"}, {Action: "install"}, {Action: "enable"}} {
		if _, err := s.Prepare(bad); err == nil {
			t.Fatal("unsafe request")
		}
	}
	r.Down++
	q, _ := s.Prepare(r)
	if p.Token == q.Token {
		t.Fatal("unbound speeds")
	}
	for _, bad := range []string{"ready eth1;id 0 0 0 none\n", "ready ../name 0 0 0 none\n", "active eth1 100 30 44 none\n", "unknown\n", "ready eth1 0 0 0 none\nmore\n"} {
		if _, err := Parse(bad); err == nil {
			t.Fatal("ambiguous device")
		}
	}
	for _, reason := range []string{"space", "unsupportedSQM", "offload", "conflict", "pending", "resources", "feed"} {
		st, err := Parse(reason + "\n")
		if err != nil || st.Reason != reason {
			t.Fatal("missing reason")
		}
		if _, err := st.Prepare(r); err == nil {
			t.Fatal("ignored refusal")
		}
	}
}
func TestComponentsSeparateFromTrafficShaping(t *testing.T) {
	s, err := Parse("missing pppoe-wan 0 0 0 " + strings.Repeat("a", 64) + "\n")
	if err != nil || s.Ready {
		t.Fatal("bad components")
	}
	if _, err := s.Prepare(Request{Action: "apply", Down: 50, Up: 30}); err == nil {
		t.Fatal("no dependencies")
	}
	p, err := s.Prepare(Request{Action: "install"})
	if err != nil {
		t.Fatal(err)
	}
	stage, confirm := p.Scripts()
	if strings.Contains(stage, "allow-untrusted") || !strings.Contains(stage, "--keys-dir") || !strings.Contains(stage, "--simulate") || confirm != "" {
		t.Fatal("package boundary")
	}
}
