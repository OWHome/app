package native

import "openwrt.home/native/meter"

func meterOperation(r Request) Reply {
	if r.Meter == nil || r.Op != "meter" {
		return fail("denied")
	}
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	raw, err := run(client, meter.Inspect())
	if err != nil {
		return fail("unsupportedMeter")
	}
	p, err := meter.Prepare(raw, r.Meter.Action)
	if err != nil {
		return fail(err.Error())
	}
	if r.Meter.Approval == "" {
		return Reply{MeterPlan: &p}
	}
	if r.Meter.Approval != p.Token {
		return fail("stale")
	}
	stage, commit := p.Scripts()
	result, err := run(client, stage)
	if err != nil || result != "trial\n" {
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
	result, err = run(other, commit)
	if err != nil || result != "confirmed\n" {
		return fail("uncertain")
	}
	raw, err = run(other, meter.Inspect())
	if err != nil {
		return fail("uncertain")
	}
	next := "remove"
	if p.Action == "remove" {
		next = "install"
	}
	if _, err = meter.Prepare(raw, next); err != nil {
		return fail("uncertain")
	}
	return Reply{MeterUpdated: true}
}
