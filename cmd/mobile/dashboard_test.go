package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"openwrt.home/native"
	"openwrt.home/native/dns"
	"openwrt.home/native/service"
	"openwrt.home/plugins"
)

func TestDashboardRejectsInternalCommands(t *testing.T) {
	for _, c := range []dashboardCommand{
		{Op: "mobile"},
		{Op: "probe"},
		{Op: "read", Service: &service.Request{Action: "status"}},
		{Op: "extensions", Extension: &plugins.Change{Action: "remove", ID: "home.mobile"}},
		{Op: "extensions", Extension: &plugins.Change{Action: "disable", ID: "home.mobile"}},
		{Op: "extensions", Extension: &plugins.Change{Action: "install", Approval: "forged"}},
		{Op: "extensions", Extension: &plugins.Change{Action: "install", Review: true}},
		{Op: "dns", DNS: &dns.Request{Action: "backup"}},
		{Op: "dns", DNS: &dns.Request{Action: "recover", Saved: []byte("forged")}},
		{Op: "service", Service: &service.Request{Action: "updateRU", Saved: []byte("forged")}},
		{Op: "service", Service: &service.Request{Action: "subscription", ExpectedHost: "fixture.example"}},
		{Op: "backups", Backup: &backupCommand{Action: "delete", Copy: "../owner"}},
	} {
		if _, _, err := c.request(); err == nil {
			t.Fatalf("accepted forbidden %s request", c.Op)
		}
	}
	good := dashboardCommand{Op: "extensions", Extension: &plugins.Change{Action: "disable", ID: "home.sqm"}}
	if req, _, err := good.request(); err != nil || !req.Change.Review {
		t.Fatal("missing review")
	}
}

func TestDashboardNeverReturnsPrivateNativeReply(t *testing.T) {
	const private = "fixture-secret"
	reply := native.Reply{Raw: "test", SecureCopy: []byte(private), Downloaded: private, Archive: []byte(private), Invitation: private, Certificate: []byte(private), Approval: &plugins.Consent{Token: private}, ServicePlan: &service.Proposal{Token: private}}
	output, err := json.Marshal(dashboardPublic(reply))
	if err != nil || strings.Contains(string(output), private) || strings.Contains(string(output), "SecureCopy") {
		t.Fatal("private native data escaped")
	}
}

func TestDashboardTrialWaitsForClient(t *testing.T) {
	task := &dashboardJob{confirm: make(chan struct{}, 1)}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if task.trial(ctx) {
		t.Fatal("cancelled trial can commit")
	}
	task.confirm <- struct{}{}
	if !task.trial(context.Background()) {
		t.Fatal("confirmed trial did not commit")
	}
}
