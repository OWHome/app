package policy

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestStrictServerPin(t *testing.T) {
	c := sampleService()
	second := c.Servers[0]
	second.Name = "Second"
	second.Server = "192.0.2.3"
	c.Servers = append(c.Servers, second)
	mac := c.Devices[0].MAC
	c.Pins = map[string]int{mac: 1}
	p, e := CompileService(c, "br-lan", DNS{})
	if e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(p.Table, "set pin1 { type ether_addr; elements = { "+mac+" }") ||
		!strings.Contains(p.Table, "ether saddr @pin1 meta l4proto tcp counter redirect to :21011") ||
		!strings.Contains(p.Table, "ether saddr @pin1 meta l4proto { tcp, udp } th dport 53 counter redirect to :21012") ||
		strings.Contains(p.Lease, mac) || !strings.Contains(p.Seal, mac) || strings.Contains(p.Seal, "redirect to") {
		t.Fatal("pinned firewall")
	}
	var v struct {
		Outbounds []object
		DNS       struct {
			Servers []object
			Rules   []object
		}
		Route struct{ Rules []object }
	}
	if json.Unmarshal([]byte(p.Box), &v) != nil || len(v.Outbounds) != 3 || v.Outbounds[2]["server"] != second.Server || v.DNS.Servers[2]["detour"] != "pin1" {
		t.Fatal("missing dedicated exit or DNS")
	}
	for _, rule := range append(v.Route.Rules, v.DNS.Rules...) {
		encoded, _ := json.Marshal(rule["inbound"])
		if strings.Contains(string(encoded), "pin1") && (rule["outbound"] == "provider" || rule["server"] == "bootstrap") {
			t.Fatal("an exception may bypass a pin")
		}
	}
	if p.Extra != 1 || !strings.Contains(p.Box, `"inbound":"pin1","outbound":"pin1"`) {
		t.Fatal("missing explicit route")
	}
	if d, e := Predict(c, DNS{}, mac, "vk.com", false); e != nil || d.Reason != "pin" || d.Action != "service" {
		t.Fatal("shared outage must not change a pinned decision")
	}
	c.Enabled = false
	if d, _ := Predict(c, DNS{}, mac, "vk.com", true); d.Action != "block" {
		t.Fatal("manual stop")
	}
	for _, pins := range []map[string]int{{mac: -1}, {mac: 2}, {c.Devices[1].MAC: 1}, {"02:00:00:00:01:0a": 0}} {
		c.Pins = pins
		if _, e := CompileService(c, "br-lan", DNS{}); e == nil {
			t.Fatal("invalid binding")
		}
	}
}

func TestDeterministicPinnedSlotsAndCapacity(t *testing.T) {
	c := sampleService()
	c.Pins = map[string]int{}
	c.Devices = nil
	for i, mac := range []string{"02:00:00:00:01:0a", "02:00:00:00:01:0b", "02:00:00:00:01:0c", "02:00:00:00:01:0d"} {
		profile := c.Servers[0]
		profile.Server = []string{"192.0.2.10", "192.0.2.11", "192.0.2.12", "192.0.2.13"}[i]
		c.Servers = append(c.Servers, profile)
		c.Devices = append(c.Devices, Client{MAC: mac, Mode: "strict"})
		c.Pins[mac] = i + 1
	}
	if _, err := CompileService(c, "br-lan", DNS{}); err != ErrPinLimit {
		t.Fatal("unbounded extra exits")
	}
	c.Pins[c.Devices[3].MAC] = 1
	plan, err := CompileService(c, "br-lan", DNS{})
	if err != nil || plan.Extra != 3 || !strings.Contains(plan.Table, "21001-21019") || !strings.Contains(plan.Box, `"listen_port":21019`) {
		t.Fatal("missing port protection")
	}
	for range 20 {
		other, e := CompileService(c, "br-lan", DNS{})
		if e != nil || !reflect.DeepEqual(other, plan) {
			t.Fatal("map order changed a route or approval")
		}
	}
	c.Selected = 1
	plan, err = CompileService(c, "br-lan", DNS{})
	if err != nil || plan.Extra != 2 || !strings.Contains(plan.Table, "set strict { type ether_addr; elements = { 02:00:00:00:01:0a, 02:00:00:00:01:0d }") {
		t.Fatal("shared profile lost strict clients")
	}
}
