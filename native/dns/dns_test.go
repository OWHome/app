package dns

import (
	"errors"
	"openwrt.home/policy"
	"testing"
)

func TestInvalidState(t *testing.T) {
	for _, raw := range []string{"", "reason\tok\ndone\n", "reason\tok\nid\tbad;cmd\nfirmware\t25.12.7\ndone\n",
		"reason\tok\nid\tcfg01\nfirmware\t25.12.7\ncurrent\tbad\nserver=foreign\ndone\n"} {
		if _, err := Parse(raw); err == nil {
			t.Fatal("untrusted state accepted")
		}
	}
}
func TestNoWriteOnUnknownResult(t *testing.T) {
	for _, code := range []string{"pending", "conflict", "unsupportedDNS"} {
		s, err := Parse("reason\t" + code + "\nfirmware\t25.12.7\ndone\n")
		if err != nil {
			t.Fatal(err)
		}
		_, err = s.Prepare(Request{Action: "apply", Config: policy.DNS{Auto: true}}, nil)
		if err == nil || err.Error() != code {
			t.Fatal("unsafe retry", code, err)
		}
	}
}
func TestBackupAndConsent(t *testing.T) {
	p, _ := policy.CompileDNS(policy.DNS{Personal: []string{"test.example.org"}})
	s, err := Parse("reason\tok\nid\tcfg01\nfirmware\t25.12.7\noverlay\t9000\ntmp\t9000\nram\t64000\ncurrent\t" + p.Hash + "\n" + p.Text + "done\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Prepare(Request{Action: "apply", Config: p.Config}, nil); !errors.Is(err, ErrUnchanged) {
		t.Fatal("repeated write")
	}
	plan, err := s.Prepare(Request{Action: "remove"}, nil)
	if err != nil || plan.Token == "" || plan.Count != 0 {
		t.Fatal("bad plan")
	}
	_, err = s.Prepare(Request{Action: "apply", Config: policy.DNS{Personal: []string{"x.com; echo"}}}, nil)
	if err == nil {
		t.Fatal("untrusted domain in plan")
	}
}
