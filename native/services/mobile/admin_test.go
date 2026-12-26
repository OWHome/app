package mobile

import (
	"crypto/x509"
	"encoding/json"
	"strings"
	"testing"
)

func TestConsentAndBoundCertificate(t *testing.T) {
	for _, raw := range []string{"ok br-lan 192.0.2.1/24 22\n", "ok br-home 10.1.1.1/24 2200\n"} {
		s, err := Inspect(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, e := s.Prepare(Request{Action: "install", Manage: true}, false); e == nil {
			t.Fatal("unapproved control")
		}
		p, e := s.Prepare(Request{Action: "install"}, false)
		if e != nil {
			t.Fatal(e)
		}
		q, e := s.Prepare(Request{Action: "install", Manage: true}, true)
		if e != nil || q.Token == p.Token {
			t.Fatal("grant binding")
		}
		ca, leaf, e := Certificate(s.IP)
		if e != nil {
			t.Fatal(e)
		}
		cert, err := x509.ParseCertificate(leaf.Cert)
		if err != nil || cert.VerifyHostname(s.IP) != nil || cert.VerifyHostname("example.test") == nil || cert.IsCA {
			t.Fatal("wrong server identity")
		}
		if cert, err := x509.ParseCertificate(ca); err != nil || !cert.IsCA || !cert.MaxPathLenZero {
			t.Fatal("root")
		}
		b, _ := json.Marshal(p)
		if strings.Contains(string(b), "key") {
			t.Fatal("private key escaped")
		}
	}
}
func TestRefuseNonLANAndAmbiguousNames(t *testing.T) {
	for _, raw := range []string{"ok br-lan 0.0.0.0/0 22\n", "ok br-lan 8.8.8.8/24 22\n", "ok br-lan 127.0.0.1/8 22\n", "ok lo 192.168.0.1/24 22\n", "ok br-lan;id 192.168.0.1/24 22\n", "ok br-lan 10.0.0.1/24 22\nextra"} {
		if _, e := Inspect(raw); e == nil {
			t.Fatal("unsafe LAN")
		}
	}
}
