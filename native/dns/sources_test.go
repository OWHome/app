package dns

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"openwrt.home/policy"
)

func TestSourceTransaction(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	run := func(code string) string {
		t.Helper()
		cmd := exec.Command("sh", "-s")
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(boot + `
root=$PWD
ctl=$PWD
resources() { return 0; }
download() {
 case "$1" in
  */11.txt) cp mobile "$work/input";;
  */1.txt) cp russian "$work/input";;
  */Lists/Ads) cp shadow "$work/input";;
  *) return 1;;
 esac
}
` + code + "\n")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	c := policy.DNS{Auto: true, Sources: &policy.Sources{Mobile: true, Russian: true, Shadow: true, Daily: true}, Personal: []string{"personal.example.org"}, Feed: []string{"same.example.org"}}
	local, err := policy.CompileDNS(c)
	if err != nil {
		t.Fatal(err)
	}
	write("candidate", local.Text)
	for _, list := range []struct {
		id, title string
		n         int
	}{{"mobile", "Mobile Ads", 924}, {"russian", "Russian", 493}} {
		var b strings.Builder
		fmt.Fprintf(&b, "! Title: AdGuard %s filter\n! Version: 2.0.1\n", list.title)
		b.WriteString("||same.example.org^\n||safe.example.org^\n@@||child.safe.example.org^\n||ads.local^\n||unsupported.example.org^$third-party\n")
		b.WriteString("||push.apple.com^\n||1.courier-push-apple.com.akadns.net^\n")
		for i := 1; i < list.n; i++ {
			fmt.Fprintf(&b, "||%s%d.example.net^\n", list.id, i)
		}
		write(list.id, b.String())
	}
	var b strings.Builder
	b.WriteString("# File: Ads\n# Domains: 31,892\n# Updated: 12/23/2026\n")
	b.WriteString("push.apple.com\n1-courier.push.apple.com\ncourier-push-apple.com.akadns.net\ncourier-sandbox-push-apple.com.akadns.net\n")
	b.WriteString("doubleclick.net\nnotpush.apple.com\n")
	for i := 0; i < 31886; i++ {
		fmt.Fprintf(&b, "s%d.example.net\n", i)
	}
	write("shadow", b.String())
	raw := run("mode=apply; build_sources; cat candidate")
	p, lists, count, err := snapshot(raw)
	if err != nil || p.Hash != local.Hash || len(lists) != 3 || lists[2].Version != "2026.12.23" || count != 33305 || strings.Contains(raw, "safe.example.org") || strings.Contains(raw, "ads.local") {
		t.Fatalf("merge failed %v %v %d %q", err, lists, count, raw[:min(500, len(raw))])
	}
	for _, name := range []string{"doubleclick.net", "notpush.apple.com"} {
		if !strings.Contains(raw, "local=/"+name+"/\n") {
			t.Fatal("lost unrelated domain", name)
		}
	}
	if strings.Contains(raw, "/push.apple.com/") || strings.Contains(raw, ".push.apple.com/") || strings.Contains(raw, "push-apple.com.akadns.net") {
		t.Fatal("subscription blocks Apple Push")
	}
	if _, _, _, err = snapshot(raw + "server=/foreign/\n"); err == nil {
		t.Fatal("foreign rule")
	}
	text := "reason\tok\nfirmware\t25.12.7\nid\tcfg01\noverlay\t9000\ntmp\t32000\nram\t96000\ncurrent\t" + policy.Digest(raw) + "\n" + raw + "done\n"
	s, err := Parse(text)
	if err != nil || s.Count != count || s.Generation() != policy.Digest(raw) {
		t.Fatal("generation", err)
	}
	data, err := s.Export()
	if err != nil || string(data) != local.Text {
		t.Fatal("backup")
	}
	plan, err := s.Prepare(Request{Action: "refresh"}, nil)
	if err != nil || !plan.Matches(s) {
		t.Fatal("refresh", err)
	}
	trial, confirm := plan.Scripts()
	for _, script := range []string{Inspect(), trial, confirm} {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("invalid sh: %s", output)
		}
	}
	s.preflight.Available = 20000
	if _, err := s.Prepare(Request{Action: "refresh"}, nil); err != policy.ErrSpace {
		t.Fatal("low RAM", err)
	}
	write("current", raw)
	for _, mode := range []string{"daily", "refresh", "recover"} {
		write("candidate", local.Text)
		if got := run("mode=" + mode + "; build_sources; cat candidate"); got != raw {
			t.Fatal(mode, "drift")
		}
	}
	// A pre-upgrade cache may contain blocked suffixes and individual hosts.
	legacy := strings.Replace(raw, "# list shadow 2026.12.23 31888\n", "# list shadow 2026.12.23 31890\nlocal=/1-courier.push.apple.com/\nlocal=/1.courier-sandbox-push-apple.com.akadns.net/\n", 1)
	if _, _, _, err := snapshot(legacy); err != nil || legacy == raw {
		t.Fatal("invalid legacy fixture", err)
	}
	for mode, source := range map[string]string{"apply": "current", "restore": "previous"} {
		write("current", "")
		write("previous", "")
		write(source, legacy)
		write("candidate", local.Text)
		if got := run("mode=" + mode + "; download(){ exit 9; }; build_sources; cat candidate"); got != raw {
			t.Fatal(mode, "failed to clean cached rules")
		}
	}
	write("current", raw)
	personal := c
	personal.Personal = []string{"push.apple.com"}
	explicit, err := policy.CompileDNS(personal)
	if err != nil {
		t.Fatal(err)
	}
	write("candidate", explicit.Text)
	if got := run("mode=apply; build_sources; cat candidate"); !strings.Contains(got, "local=/push.apple.com/\n") {
		t.Fatal("lost personal block")
	}
	c.Sources.Shadow = false
	small, _ := policy.CompileDNS(c)
	write("candidate", small.Text)
	smallRaw := run("mode=apply; download(){ exit 9; }; build_sources; cat candidate")
	if _, lists, n, e := snapshot(smallRaw); e != nil || len(lists) != 2 || n != 1417 {
		t.Fatal("offline toggle", e, n)
	}
	write("candidate", local.Text)
	write("shadow", "# File: Ads\n# Domains: 31,892\n# Updated: 12/24/2026\nmalformed URL\n")
	if run("mode=daily; build_sources") != "invalid\n" || run("cat current") != raw {
		t.Fatal("invalid update published")
	}
	write("candidate", local.Text)
	if run("mode=daily; download(){ return 1; }; build_sources") != "network\n" || run("cat current") != raw {
		t.Fatal("network failure published")
	}
	write("candidate", local.Text)
	if run("mode=daily; resources(){ return 1; }; build_sources") != "space\n" {
		t.Fatal("memory guard")
	}
	if run(`scheduled; date(){ echo 1800000000; }
 echo '1799913601 ok' >check; if due; then exit 8; fi
 echo '1799913600 ok' >check; due
 echo '1799996400 network' >check; due
 echo '1799996500 network' >check; if due; then exit 8; fi
 echo ok`) != "ok\n" {
		t.Fatal("schedule")
	}
	write("current", strings.Replace(local.Text, "# sources 1111", "# sources 1110", 1))
	if run("if scheduled; then exit 8; fi; echo off") != "off\n" {
		t.Fatal("daily disabled")
	}
}

func TestSubscriptionScriptUpgrade(t *testing.T) {
	// With unchanged rules, a confirmed refresh must still replace an old
	// scheduler. Stop at candidate validation, before touching any resolver.
	cmd := exec.Command("sh", "-s")
	cmd.Dir = t.TempDir()
	cmd.Stdin = strings.NewReader(boot + `
root=$PWD
ctl=$PWD
boot_hash=new
before=rules
after=rules
mode=refresh
installed=0cc3b2f7d2f8d75471ad61c15ee78f9ae42dc2002c14aff6971966a2f7136fce
hash_file() {
 case "$1" in
  */boot) echo "$installed";;
  */watch) echo "$boot_hash";;
  */candidate) echo rules;;
  *) exit 1;;
 esac
}
build_sources() { :; }
check_candidate() { echo upgrade; exit 0; }
known_boot
(start_trial)
installed=unknown
if known_boot; then exit 1; fi
installed=new
known_boot
start_trial
`)
	if out, err := cmd.CombinedOutput(); err != nil || string(out) != "upgrade\nsame\n" {
		t.Fatalf("boot migration: %v %s", err, out)
	}
}
