package native

import (
	"openwrt.home/native/services/sqm"
	"strings"
)

func sqmOperation(r Request) Reply {
	if r.SQM == nil || r.Op != "sqm" {
		return fail("denied")
	}
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	caps, err := run(client, "ubus call system board | jsonfilter -e '@.release.version'\n")
	if err != nil || caps != "25.12.7\n" {
		return fail("unsupportedSQM")
	}
	r.Facts = "firmware\t" + caps
	store, storeErr := r.store()
	allowed := func() bool { return storeErr == nil && store.Allows("home.sqm", "sqm.manage") }
	if !allowed() {
		return fail("denied")
	}
	raw, err := run(client, sqm.Inspect())
	if err != nil {
		return fail("unsupportedSQM")
	}
	status, err := sqm.Parse(raw)
	if err != nil {
		return fail("conflict")
	}
	if r.SQM.Action == "status" {
		return Reply{SQM: &status}
	}
	p, err := status.Prepare(*r.SQM)
	if err != nil {
		return fail(err.Error())
	}
	if r.SQM.Approval == "" {
		return Reply{SQMPlan: &p}
	}
	if r.SQM.Approval != p.Token {
		return fail("stale")
	}
	if !allowed() {
		return fail("denied")
	}
	stage, commit := p.Scripts()
	result, err := run(client, stage)
	if err != nil {
		return fail("uncertain")
	}
	switch result {
	case "offload\n", "resources\n", "feed\n", "conflict\n":
		return fail(strings.TrimSpace(result))
	}
	if (p.Action == "install" && result != "installed\n") || (p.Action != "install" && result != "trial\n") {
		return fail("uncertain")
	}
	if commit != "" && !r.clientConfirmed() {
		return fail("uncertain")
	}
	client.Close()
	other, _ := r.connect()
	if other == nil {
		return fail("uncertain")
	}
	defer other.Close()
	if !allowed() {
		return fail("uncertain")
	}
	if commit != "" {
		result, err = run(other, commit)
		if err != nil || result != "confirmed\n" {
			return fail("uncertain")
		}
	}
	raw, err = run(other, sqm.Inspect())
	if err != nil {
		return fail("uncertain")
	}
	status, err = sqm.Parse(raw)
	if err != nil || !p.Matches(status) {
		return fail("uncertain")
	}
	return Reply{SQM: &status}
}
