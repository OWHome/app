package dns

import (
	"openwrt.home/policy"
	"testing"
)

func TestRecompileLocalCopy(t *testing.T) {
	s := Status{Installed: true, Config: policy.DNS{Personal: []string{"example.org"}}}
	data, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	next := Status{instance: "dns", current: "none", previous: "none", preflight: policy.Preflight{Supported: true, Free: 4096, Temp: 8192, Available: 16000}}
	p, err := next.Prepare(Request{Action: "recover", Saved: data}, nil)
	if err != nil || p.Count != 1 || p.Token == "" {
		t.Fatal("restore", err)
	}
	if _, err := next.Prepare(Request{Action: "recover", Saved: append(data, []byte("bad\n")...)}, nil); err == nil {
		t.Fatal("accepted extra directives")
	}
	if _, err := next.Export(); err == nil {
		t.Fatal("exported absent configuration")
	}
}
