package service

import (
	"crypto/rand"
	"openwrt.home/native/driver"
	"openwrt.home/policy"
	"testing"
)

func TestRestoreVerifiesRolesAndExistingProtection(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.state = policy.Service{Servers: []driver.Profile{{Name: "One", Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()}}, Enabled: true, Devices: []policy.Client{{MAC: "02:00:00:00:01:02", Mode: "strict"}}, Routes: policy.Routes{Split: true}}
	saved, err := s.Export()
	if err != nil {
		t.Fatal(err)
	}
	s.current = policy.Digest(string(saved) + "\n")
	all := Grants{Service: true, Protect: true, Routes: true}
	r := Request{Action: "recover", Saved: saved}
	for _, g := range []Grants{{Service: true, Routes: true}, {Service: true, Protect: true}, {Protect: true, Routes: true}} {
		if _, err := fresh().Prepare(r, g); err == nil {
			t.Fatal("missing permission")
		}
	}
	p, err := fresh().Prepare(r, all)
	if err != nil || !p.Download || p.after != s.current || p.Protected != 1 {
		t.Fatal("restore on clean router", err)
	}
	less := s
	less.state.Devices = nil
	r.Saved, err = less.Export()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Prepare(r, all); err != errProtected {
		t.Fatal("restored a weaker policy")
	}
	for _, bad := range [][]byte{nil, append(saved, 'x'), []byte("{}"), []byte("null")} {
		r.Saved = bad
		if _, err := fresh().Prepare(r, all); err == nil {
			t.Fatal("accepted malformed archive")
		}
	}
}
