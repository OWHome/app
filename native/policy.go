package native

import (
	"openwrt.home/native/dns"
	"openwrt.home/plugins"
)

func dnsOperation(r Request) Reply {
	if r.DNS == nil || r.Op != "dns" {
		return fail("denied")
	}
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	raw, err := run(client, dns.Inspect())
	if err != nil {
		return fail("unsupportedDNS")
	}
	status, err := dns.Parse(raw)
	if err != nil {
		return fail("conflict")
	}
	r.Facts = ""
	store, err := r.store()
	if err != nil {
		return fail("denied")
	}
	store.Device = plugins.Device{Firmware: status.Firmware, Services: []string{"dnsmasq"}}
	if !store.Allows("home.adblock", "dns.block") {
		return fail("denied")
	}
	if r.DNS.Action == "backup" {
		data, err := status.Export()
		if err != nil {
			return fail("noConfig")
		}
		return Reply{SecureCopy: data}
	}
	if r.DNS.Action == "status" {
		return Reply{DNS: &status}
	}
	p, err := status.Prepare(*r.DNS, func() (string, error) { return run(client, dns.Backup()) })
	if err != nil {
		return fail(err.Error())
	}
	if r.DNS.Approval == "" {
		reply := Reply{Plan: &p}
		if (p.Action == "remove" || p.Action == "recover") && status.Installed {
			reply.SecureCopy, err = status.Export()
			if err != nil {
				return fail("noConfig")
			}
		}
		return reply
	}
	if r.DNS.Approval != p.Token {
		return fail("stale")
	}
	trial, confirm := p.Scripts()
	if !store.Allows("home.adblock", "dns.block") {
		return fail("denied")
	}
	output, err := run(client, trial)
	if err == nil {
		switch output {
		case "space\n", "network\n", "invalid\n", "vpn\n":
			return fail(output[:len(output)-1])
		case "same\n":
			raw, err = run(client, dns.Inspect())
			if err == nil {
				if updated, e := dns.Parse(raw); e == nil && p.Matches(updated) {
					return Reply{DNS: &updated}
				}
			}
			return fail("uncertain")
		}
	}
	if err != nil || output != "trial\n" {
		return fail("uncertain")
	}
	if !r.clientConfirmed() {
		return fail("uncertain")
	}
	client.Close()
	other, _ := r.connect()
	if other == nil {
		return fail("uncertain")
	}
	defer other.Close()
	if !store.Allows("home.adblock", "dns.block") {
		return fail("uncertain")
	}
	output, err = run(other, confirm)
	if err != nil || output != "confirmed\n" {
		return fail("uncertain")
	}
	raw, err = run(other, dns.Inspect())
	if err != nil {
		return fail("uncertain")
	}
	status, err = dns.Parse(raw)
	if err != nil || !p.Matches(status) {
		return fail("uncertain")
	}
	return Reply{DNS: &status}
}
