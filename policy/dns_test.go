package policy

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDNSIndependentListsAndIdempotence(t *testing.T) {
	c := DNS{Auto: true, Personal: []string{"News.EXAMPLE.org.", "news.example.org"}, Feed: []string{"ads.example.net", "news.example.org"}}
	p, err := CompileDNS(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(p.Text, "local=/news.example.org/") != 1 || !strings.Contains(p.Text, "local=/ads.example.net/") {
		t.Fatal("feed merge")
	}
	if p.Count != 2 {
		t.Fatal("duplicate count")
	}
	parsed, err := ReadDNS(p.Text)
	if err != nil || !reflect.DeepEqual(parsed, p) {
		t.Fatal("round trip")
	}
	c.Auto = false
	p, err = CompileDNS(c)
	if err != nil || strings.Contains(p.Text, "local=/ads.example.net/") || !strings.Contains(p.Text, "local=/news.example.org/") {
		t.Fatal("automatic toggle altered personal policy")
	}
	if _, err = ReadDNS(p.Text + "server=127.0.0.1\n"); err == nil {
		t.Fatal("accepted foreign content")
	}
}
func TestDNSRejectsNonDomainsAndOversize(t *testing.T) {
	for _, s := range []string{"lan", "a.lan", "a.home.arpa", "a.local", "router.localhost", "10.0.0.1", "https://example.com", "foo..org", "foo/-\nserver=evil", "*.net", "a.org;id", "a.org$()", "a.123", "-www.example.com", strings.Repeat("a", 64) + ".org"} {
		if _, err := CompileDNS(DNS{Personal: []string{s}}); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if _, err := CompileDNS(DNS{Feed: make([]string, 4097)}); err == nil {
		t.Fatal("oversized feed")
	}
}
func TestDNSPlanGates(t *testing.T) {
	test := Preflight{Free: 2000, Temp: 2000, Available: 32000, Supported: true}
	if err := test.Check(32768); err != nil {
		t.Fatal(err)
	}
	test.Free = 32
	if !errors.Is(test.Check(32768), ErrSpace) {
		t.Fatal("no disk check")
	}
	test.Free = 2000
	test.Available = 128
	if !errors.Is(test.Check(32768), ErrSpace) {
		t.Fatal("no memory check")
	}
	test.Available = 32000
	test.Conflict = true
	if !errors.Is(test.Check(32768), ErrConflict) {
		t.Fatal("foreign DNS conflict")
	}
	test.Conflict = false
	test.Pending = true
	if !errors.Is(test.Check(32768), ErrPending) {
		t.Fatal("uncertain previous write")
	}
}
