package service

import (
	"crypto/rand"
	"encoding/json"
	"openwrt.home/internal/testdriver"
	"openwrt.home/native/driver"
	"openwrt.home/policy"
	"strings"
	"testing"
)

func fresh() Status {
	return Status{codec: testdriver.Codec{}, Firmware: "25.12.7", Arch: "aarch64", LAN: "br-lan", Free: 80000, Temp: 180000, RAM: 300000, current: "none", previous: "none", dnsHash: "none", known: map[string]bool{"02:00:00:00:01:02": true}}
}
func TestApprovalBindsSecretsAndState(t *testing.T) {
	s := fresh()
	grant := Grants{Service: true}
	password := rand.Text()
	r := Request{Action: "import", Text: "test://" + password + "@edge.example.test:443#North"}
	p, err := s.Prepare(r, grant)
	if err != nil || !p.Download || len(p.Names) != 1 || p.Names[0] != "North" {
		t.Fatal("plan")
	}
	raw, _ := json.Marshal(p)
	if strings.Contains(string(raw), password) || strings.Contains(string(raw), "edge.example.test") {
		t.Fatal("sensitive plan")
	}
	r.Text = strings.Replace(r.Text, password, rand.Text(), 1)
	next, _ := s.Prepare(r, grant)
	if next.Token == p.Token {
		t.Fatal("approval replayed")
	}
	s.Free = 900
	if _, err = s.Prepare(r, grant); err != policy.ErrSpace {
		t.Fatal("space")
	}
	if _, err = s.Prepare(r, Grants{}); err == nil {
		t.Fatal("permissions")
	}
}
func TestLocksSurvivePluginLossAndRollbacks(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.current = strings.Repeat("a", 64)
	s.state = policy.Service{Servers: []driver.Profile{{Name: "One", Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()}}, Enabled: true, Devices: []policy.Client{{MAC: "02:00:00:00:01:02", Mode: "strict"}}}
	s.previous = strings.Repeat("b", 64)
	s.backup = s.state
	s.backup.Devices = nil
	g := Grants{Service: true}
	for _, r := range []Request{{Action: "builtinRU"}, {Action: "updateRU"}, {Action: "device", MAC: s.state.Devices[0].MAC, Mode: "direct"}, {Action: "remove"}, {Action: "restore"}, {Action: "routes", Routes: policy.Routes{Split: true}}, {Action: "device", MAC: "02:00:01:02:03:04", Mode: "service"}} {
		if _, err := s.Prepare(r, g); err == nil {
			t.Fatal("accepted", r.Action)
		}
	}
	g.Protect = true
	if _, err := s.Prepare(Request{Action: "restore"}, g); err == nil {
		t.Fatal("undo could lift lock")
	}
	if _, err := s.Prepare(Request{Action: "device", MAC: s.state.Devices[0].MAC, Mode: "direct"}, g); err != nil {
		t.Fatal(err)
	}
	p, err := s.Prepare(Request{Action: "stop"}, Grants{Service: true})
	if err != nil || !strings.Contains(p.plan.Table, "ether saddr @protected") || strings.Contains(p.plan.Table, "redirect to") {
		t.Fatal("stop changed protected mode")
	}
}
func TestRejectMismatchedDownloads(t *testing.T) {
	if Verify(testdriver.Codec{}.Details(), []byte("tampered")) {
		t.Fatal("accepted corrupted download")
	}
	if !allowedHost("https://release-assets.githubusercontent.com/path") || allowedHost("https://github.com.evil.example/a") || allowedHost("http://github.com/a") || allowedHost("https://user@github.com/a") {
		t.Fatal("bad download boundary")
	}
}
func TestExplicitRefreshReplacesOnlyUniqueLabels(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.current = strings.Repeat("a", 64)
	s.state = policy.Service{Servers: []driver.Profile{{Name: "One", Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()}}, Enabled: true}
	text := "test://" + rand.Text() + "@new.example.test#One"
	p, err := s.Prepare(Request{Action: "import", Text: text, Refresh: true}, Grants{Service: true})
	if err != nil || p.Updated != 1 || strings.Contains(p.record, "\"example.test\"") || !strings.Contains(p.record, "new.example.test") {
		t.Fatal("failed explicit refresh")
	}
	if _, err = s.Prepare(Request{Action: "import", Text: text + "\ntest://" + rand.Text() + "@other.test#One", Refresh: true}, Grants{Service: true}); err == nil {
		t.Fatal("ambiguous refresh accepted")
	}
}
func TestMissingEngineRequiresARepairPlan(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.Repair = true
	s.state = policy.Service{Servers: []driver.Profile{{Name: "One", Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()}}, Enabled: true, Devices: []policy.Client{{MAC: "02:00:00:00:01:02", Mode: "strict"}}}
	b, _ := json.Marshal(s.state)
	s.current = policy.Digest(string(b) + "\n")
	if _, err := s.Prepare(Request{Action: "restart"}, Grants{Service: true}); err == nil {
		t.Fatal("unapproved repair")
	}
	p, err := s.Prepare(Request{Action: "repair"}, Grants{Service: true})
	if err != nil || !p.Download || p.before != p.after || !strings.Contains(p.plan.Seal, "ether saddr @protected") || strings.Contains(p.plan.Seal, "redirect to") {
		t.Fatal("protection did not survive repair")
	}
}

func TestPinRequiresStrictModeAndExplicitRemoval(t *testing.T) {
	s := fresh()
	s.Installed = true
	s.current = strings.Repeat("a", 64)
	mac := "02:00:00:00:01:02"
	s.state = policy.Service{Enabled: true, Devices: []policy.Client{{MAC: mac, Mode: "guard"}}}
	for _, name := range []string{"One", "Two", "Three"} {
		s.state.Servers = append(s.state.Servers, driver.Profile{Name: name, Server: "example.test", Port: 443, SNI: "example.test", Password: rand.Text()})
	}
	grant := Grants{Service: true, Protect: true}
	request := Request{Action: "pin", MAC: mac, Index: 2}
	if _, err := s.Prepare(request, grant); err == nil {
		t.Fatal("guard must not be silently promoted")
	}
	s.state.Devices[0].Mode = "strict"
	if _, err := s.Prepare(request, Grants{Service: true}); err == nil {
		t.Fatal("missing protect")
	}
	plan, err := s.Prepare(request, grant)
	if err != nil || plan.Pinned != "Three" || len(s.state.Pins) != 0 {
		t.Fatal("bad preview", err)
	}
	_, confirm := plan.Scripts()
	if !strings.Contains(confirm, "21013") {
		t.Fatal("no extra probe before commit")
	}
	s.state.Pins = map[string]int{mac: 2}
	for _, bad := range []Request{{Action: "device", MAC: mac, Mode: "service"}, {Action: "forget", Index: 2}} {
		if _, err := s.Prepare(bad, grant); err == nil {
			t.Fatal("pin silently lost")
		}
	}
	plan, err = s.Prepare(Request{Action: "forget", Index: 1}, grant)
	var next policy.Service
	if err != nil || json.Unmarshal([]byte(plan.record), &next) != nil || next.Pins[mac] != 1 || next.Servers[1].Name != "Three" || s.state.Pins[mac] != 2 {
		t.Fatal("pin changed during reindex")
	}
	if _, err := s.Prepare(Request{Action: "pin", MAC: mac, Index: -1}, grant); err != nil {
		t.Fatal(err)
	}
}
