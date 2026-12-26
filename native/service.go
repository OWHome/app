package native

import (
	"openwrt.home/native/dns"
	"openwrt.home/native/driver"
	"openwrt.home/native/service"
	routing "openwrt.home/native/services/routing"
	"openwrt.home/plugins"
)

func readService(client routerSession, engine *driver.Engine) (service.Status, error) {
	raw, err := run(client, service.Inspect(engine.Runtime))
	if err != nil {
		return service.Status{}, err
	}
	resolver, err := run(client, dns.Inspect())
	if err != nil {
		return service.Status{}, err
	}
	d, err := dns.Parse(resolver)
	if err != nil {
		return service.Status{}, err
	}
	return service.Parse(raw, d, engine)
}

func uploadBox(client routerSession, runtime driver.Runtime, pkg []byte) bool {
	if !service.Verify(runtime, pkg) {
		return false
	}
	out, err := pipeCommand(client, service.Upload(runtime), pkg)
	return err == nil && out == "verified\n"
}

func serviceOperation(r Request) Reply {
	if r.Service == nil || r.Op != "service" {
		return fail("denied")
	}
	r.Facts = ""
	store, err := r.store()
	if err != nil {
		return fail("denied")
	}
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	engine, err := openService(client, &store)
	if err != nil {
		return fail("denied")
	}
	defer engine.Close()
	s, err := readService(client, engine)
	if err != nil {
		return fail("conflict")
	}
	store.Device = plugins.Device{Arch: s.Arch, Firmware: s.Firmware, Services: []string{"fw4", "nft"}}
	grants := func() service.Grants {
		pkg, err := store.Provider()
		if err != nil || pkg.Digest != engine.Identity() {
			return service.Grants{}
		}
		return service.Grants{Service: true, Protect: store.Allows(pkg.Manifest.ID, "policy.protect"), Routes: store.HasPermission("policy.route")}
	}
	g := grants()
	if !g.Service {
		return fail("denied")
	}
	if r.Service.Action == "fetchRU" {
		if !g.Routes || !s.Installed || s.Reason != "" || s.Repair {
			return fail("denied")
		}
		data, err := routing.Fetch(engine.ListURL)
		if err != nil {
			return fail("routeCatalog")
		}
		return Reply{ReviewedList: data}
	}
	if r.Service.Action == "subscription" {
		if s.Reason != "" {
			return fail(s.Reason)
		}
		body, err := driver.Fetch(r.Service.Text, r.Service.ExpectedHost)
		if err != nil {
			return fail("subscription")
		}
		return Reply{Downloaded: body}
	}
	if r.Service.Action == "predict" {
		if !g.Routes {
			return fail("denied")
		}
		result, err := s.Predict(*r.Service)
		if err != nil {
			return fail(err.Error())
		}
		return Reply{Prediction: &result}
	}
	if r.Service.Action == "backup" {
		data, err := s.Export()
		if err != nil {
			return fail("noConfig")
		}
		return Reply{SecureCopy: data}
	}
	if r.Service.Action == "status" {
		return Reply{Service: &s}
	}
	p, err := s.Prepare(*r.Service, g)
	if err != nil {
		return fail(err.Error())
	}
	if r.Service.Approval == "" {
		reply := Reply{ServicePlan: &p}
		if (p.Action == "remove" || p.Action == "recover") && s.Installed {
			reply.SecureCopy, err = s.Export()
			if err != nil {
				return fail("noConfig")
			}
		}
		return reply
	}
	if p.Token != r.Service.Approval {
		return fail("stale")
	}
	if p.Download {
		client.Close()
		pkg, err := r.boxPackage(engine.Runtime)
		if err != nil {
			return fail("source")
		}
		if grants() != g {
			return fail("denied")
		}
		client, res = r.connect()
		if client == nil {
			return res
		}
		defer client.Close()
		if !uploadBox(client, engine.Runtime, pkg) {
			return fail("upload")
		}
	}
	if grants() != g {
		return fail("denied")
	}
	if p.Action == "checkGuard" {
		report, err := run(client, p.CheckScript())
		if err != nil {
			return fail("probeFailed")
		}
		counts, err := service.ParseProbe(report)
		if err != nil {
			return fail("probeFailed")
		}
		client.Close()
		other, _ := r.connect()
		if other == nil {
			return fail("probeFailed")
		}
		defer other.Close()
		s, err = readService(other, engine)
		if err != nil || !p.Matches(s) || grants() != g {
			return fail("probeFailed")
		}
		s.Probe = &counts
		return Reply{Service: &s}
	}
	apply, confirm := p.Scripts()
	result, err := run(client, apply)
	if result == "occupied\n" {
		return fail("pinPort")
	}
	if result == "rejected\n" {
		return fail("profile")
	}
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
	if grants() != g {
		return fail("uncertain")
	}
	result, err = run(other, confirm)
	if result == "offline\n" {
		return fail("serviceDown")
	}
	if err != nil || result != "confirmed\n" {
		return fail("uncertain")
	}
	s, err = readService(other, engine)
	if err != nil || !p.Matches(s) {
		return fail("uncertain")
	}
	return Reply{Service: &s}
}

// Read actual capabilities before resolving an optional provider. A stale
// UI snapshot must not authorize script access or a subsequent operation.
func openService(client routerSession, store *plugins.Store) (*driver.Engine, error) {
	caps, err := run(client, "ubus call system board | jsonfilter -e '@.release.version'\nuname -m\ncommand -v fw4 >/dev/null && command -v nft >/dev/null\n")
	if err != nil || caps != "25.12.7\naarch64\n" {
		return nil, plugins.ErrRouter
	}
	store.Device = plugins.Device{Firmware: "25.12.7", Arch: "aarch64", Services: []string{"fw4", "nft"}}
	pkg, err := store.Provider()
	if err != nil {
		return nil, err
	}
	return pkg.Open()
}
