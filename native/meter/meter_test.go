package meter

import (
	"os/exec"
	"strings"
	"testing"
)

func TestPlansDoNotAcceptUnknownOwnersOrShellFields(t *testing.T) {
	inst, err := Prepare("off br-lan none\n", "install")
	if err != nil || inst.Token == "" || inst.LAN != "br-lan" {
		t.Fatal("install rejected", err)
	}
	current := "on br-lan " + strings.Repeat("a", 64) + "\n"
	other, err := Prepare(current, "remove")
	if err != nil || other.Token == inst.Token {
		t.Fatal("wrong consent")
	}
	changed, err := Prepare(strings.ReplaceAll(current, "aaaa", "bbbb"), "remove")
	if err != nil || changed.Token == other.Token {
		t.Fatal("stale removal")
	}
	for _, input := range [][2]string{
		{"off br-lan;id none\n", "install"}, {"off br-lan none\nextra\n", "install"},
		{"off br-lan none\n", "remove"}, {current, "install"}, {current, "shell"},
		{"on br-lan none\n", "remove"}, {"pending\n", "install"}, {"space\n", "install"},
		{"conflict\n", "remove"}, {"off -bad none\n", "install"},
	} {
		if _, err := Prepare(input[0], input[1]); err == nil {
			t.Fatal("accepted invalid plan")
		}
	}
	stage, commit := inst.Scripts()
	if !strings.Contains(stage, "setsid") || !strings.Contains(stage, "pending") || !strings.Contains(commit, "confirmed") {
		t.Fatal("missing recovery")
	}
	for _, s := range []string{Inspect("install"), Snapshot(), stage, commit} {
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(s)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
}

func TestHardwareApprovalBindsPortAndPair(t *testing.T) {
	plan, err := Prepare("off br-lan none wan mt7530\n", "install")
	if err != nil || plan.Port != "wan" {
		t.Fatal("no hardware plan", err)
	}
	for _, input := range []string{"wan mac", "eth1 mt7530"} {
		other, err := Prepare("off br-lan none "+input+"\n", "install")
		if err != nil || plan.Token == other.Token {
			t.Fatal("approval reused across sources")
		}
	}
	for _, input := range []string{"wan unknown", "br-lan mac", "-x mac", "wan;id mac", "wan mac\nother", "wan"} {
		if _, err := Prepare("off br-lan none "+input+"\n", "install"); err == nil {
			t.Fatal("accepted", input)
		}
	}
	stage, confirm := plan.Scripts()
	for _, script := range []string{stage, confirm} {
		if !strings.Contains(script, "hardware=1\n") || !strings.Contains(script, "expected="+digest(hardwareBoot)) {
			t.Fatal("wrong hardware worker")
		}
		cmd := exec.Command("sh", "-n")
		cmd.Stdin = strings.NewReader(script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
}
