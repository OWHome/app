package policy

import (
	"crypto/rand"
	"encoding/json"
	"openwrt.home/internal/testdriver"
	"openwrt.home/native/driver"
	"strings"
	"testing"
)

func sampleService() Service {
	return Service{Codec: testdriver.Codec{}, Enabled: true, Servers: []driver.Profile{{Name: "Fixture", Server: "192.0.2.1", Port: 443, SNI: "host.example.net", Password: rand.Text()}}, Devices: []Client{{"02:00:00:00:01:02", "strict"}, {"02:00:00:00:01:04", "guard"}, {"02:00:00:00:01:06", "service"}}, Routes: Routes{Split: true, Rules: []Rule{{Domain: "test.example.net", Action: "direct"}, {Domain: "forced.ru", Action: "service"}, {Domain: "disabled.example.com", Action: "block"}}}}
}
func TestServiceBindings(t *testing.T) {
	c := sampleService()
	plan, err := CompileService(c, "br-lan", DNS{Personal: []string{"ads.example.net"}})
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid([]byte(plan.Box)) || !strings.Contains(plan.Box, `"disabled":true`) || !strings.Contains(plan.Box, "filters.json") || strings.Contains(plan.Box, "ads.example.net") || !strings.Contains(plan.Box, `"detour":"service"`) || !strings.Contains(plan.Box, `"disable_cache":true`) {
		t.Fatal("missing protected DNS or logging enabled")
	}
	if strings.Contains(plan.Table, c.Servers[0].Password) || !strings.Contains(plan.Table, "hook forward") || !strings.Contains(plan.Table, "ether saddr @protected") || !strings.Contains(plan.Table, "hook input") || !strings.Contains(plan.Table, "timeout 45s") {
		t.Fatal("wrong firewall")
	}
	for _, v := range []string{"strict", "guard", "ordinary", "restricted"} {
		if !strings.Contains(plan.Box, `"tag":"`+v+`"`) {
			t.Fatal("missing lane", v)
		}
	}
	if strings.Contains(plan.Table, "@strict ether saddr @live") {
		t.Fatal("strict depends on health")
	}
	c.Enabled = false
	off, err := CompileService(c, "br-lan", DNS{})
	if err != nil || strings.Contains(off.Table, "redirect to") || !strings.Contains(off.Table, "ether saddr @protected") || strings.Contains(off.Table, "ether saddr @ordinary") {
		t.Fatal("manual stop degraded protection")
	}
}
func TestRejectInvalidServicePolicy(t *testing.T) {
	for i, mutate := range []func(*Service){
		func(c *Service) { c.Servers = nil }, func(c *Service) { c.Selected = 9 }, func(c *Service) { c.Devices[0].Mode = "bogus" },
		func(c *Service) { c.Devices = append(c.Devices, c.Devices[0]) }, func(c *Service) { c.Devices[0].MAC = "ff:ff:ff:ff:ff:ff" },
		func(c *Service) { c.Devices[0].MAC = "00:00:00:00:00:00" }, func(c *Service) { c.Devices[0].MAC = "02:00:00:00:00:00;echo" },
		func(c *Service) { c.Routes.Rules[0].Domain = "a.com\nend" }, func(c *Service) { c.Routes.Rules = append(c.Routes.Rules, c.Routes.Rules[0]) },
		func(c *Service) { c.Routes.Rules[0].Action = "script" },
	} {
		c := sampleService()
		mutate(&c)
		if _, err := CompileService(c, "br-lan", DNS{}); err == nil {
			t.Fatal("accepted invalid field", i)
		}
	}
	if _, err := CompileService(sampleService(), "bad;name", DNS{}); err == nil {
		t.Fatal("bad LAN")
	}
}
func TestLiveForecast(t *testing.T) {
	c := sampleService()
	c.Routes.Rules = append(c.Routes.Rules, Rule{Domain: "vk.com", Action: "direct"}, Rule{Domain: "video.vk.com", Action: "service"})
	dns := DNS{Personal: []string{"ads.test"}}
	for _, row := range []struct {
		mac, host string
		up        bool
		want      string
	}{
		{c.Devices[0].MAC, "vk.com", true, "service"}, {c.Devices[0].MAC, "vk.com", false, "block"}, {c.Devices[1].MAC, "vk.com", false, "direct"}, {c.Devices[1].MAC, "video.vk.com", false, "block"}, {c.Devices[1].MAC, "test.example.net", false, "block"}, {c.Devices[1].MAC, "test.example.net", true, "direct"}, {c.Devices[2].MAC, "disabled.example.com", true, "block"}, {c.Devices[2].MAC, "disabled.example.com", false, "direct"}, {"02:00:00:02:01:02", "ads.test", false, "block"},
	} {
		got, err := Predict(c, dns, row.mac, row.host, row.up)
		if err != nil || got.Action != row.want || got.Reason == "" {
			t.Fatal("unexpected decision", row, got)
		}
	}
	c.Enabled = false
	got, err := Predict(c, dns, c.Devices[1].MAC, "vk.com", true)
	if err != nil || got.Action != "block" {
		t.Fatal("manual stop")
	}
}
