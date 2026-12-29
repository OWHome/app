package service

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"openwrt.home/native/dns"
	"openwrt.home/native/driver"
	"openwrt.home/native/meter"
	routing "openwrt.home/native/services/routing"
	"openwrt.home/policy"
	"regexp"
	"strconv"
	"strings"
)

var lanName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,14}$`)

func preamble(r driver.Runtime) string {
	boot, inspect := r.Boot, r.Inspect
	return boot + "\nboot_hash=" + policy.Digest(boot) + "\nmeter_hash=" + meter.BootHash() + "\n" + inspect + "\n"
}
func Inspect(r driver.Runtime) string { return preamble(r) + "report\n" }

// Archive upload is a separate binary stream. There is no data-derived shell
// command, host filename or URL on the guest.
func Upload(r driver.Runtime) string {
	boot, archiveSHA := r.Boot, r.ArchiveSHA
	return boot + "\nlock\n" + `
absent "$ctl/pending" && (absent "$root" || (owned && absent "$root/box")) || exit 32
temp=$(mktemp "$ctl/.archive.XXXXXX")
trap 'rm -f "$temp"' EXIT
cat >"$temp"
[ "$(hash_file "$temp")" = "` + archiveSHA + `" ] || exit 32
mv -f "$temp" "$ctl/archive"
echo verified
`
}
func Parse(raw string, d dns.Status, codec driver.Codec) (Status, error) {
	reject := func() (Status, error) { return Status{}, policy.ErrConflict }
	if codec == nil || !strings.HasSuffix(raw, "\ndone\n") {
		return reject()
	}
	fields := map[string]string{}
	s := Status{codec: codec, current: "none", previous: "none", dnsHash: "none", known: map[string]bool{}, Names: []string{}, Devices: []policy.Client{}, Routes: policy.Routes{Rules: []policy.Rule{}}}
	for _, line := range strings.Split(strings.TrimSuffix(raw, "\ndone\n"), "\n") {
		key, value, ok := strings.Cut(line, "\t")
		if !ok {
			return reject()
		}
		if key == "mac" {
			mac := strings.ToLower(value)
			if policy.ValidMAC(mac) {
				s.known[mac] = true
			}
			continue
		}
		if _, ok := fields[key]; ok {
			return reject()
		}
		fields[key] = value
	}
	s.Firmware = fields["firmware"]
	s.Arch = fields["arch"]
	if strings.HasPrefix(fields["reason"], "unsupported") {
		fields["reason"] = "unsupportedService"
	}
	switch fields["reason"] {
	case "pending", "conflict", "unsupportedService", "firewall":
		s.Reason = fields["reason"]
		return s, nil
	case "ok":
	default:
		return reject()
	}
	if d.Reason != "" {
		s.Reason = d.Reason
		return s, nil
	}
	if d.Installed {
		p, err := policy.CompileDNS(d.Config)
		if err != nil {
			return reject()
		}
		s.dnsHash = d.Generation()
		if s.dnsHash == "" {
			s.dnsHash = p.Hash
		}
		s.dns = p.Config
	}
	s.LAN = fields["lan"]
	if !lanName.MatchString(s.LAN) {
		return reject()
	}
	s.Free, _ = strconv.Atoi(fields["overlay"])
	s.RAM, _ = strconv.Atoi(fields["ram"])
	s.Temp, _ = strconv.Atoi(fields["tmp"])
	switch fields["result"] {
	case "committed", "reverted":
		s.Outcome = fields["result"]
	}
	for _, field := range []string{"current", "previous"} {
		v := fields[field]
		if v == "" {
			continue
		}
		var c policy.Service
		if len(v) > 96*1024 || json.Unmarshal([]byte(v), &c) != nil {
			return reject()
		}
		canonical, _ := json.Marshal(c)
		if string(canonical) != v {
			return reject()
		}
		c = readRecord(c, codec)
		plan, err := policy.CompileService(c, s.LAN, s.dns)
		if err == driver.ErrProfile {
			// A previous package may not know a new record kind. Do not edit or
			// discard either generation, even if only the saved one is affected.
			s.Reason = "profileVersion"
			return s, nil
		}
		if err != nil {
			return reject()
		}
		digest := policy.Digest(v + "\n")
		if field == "previous" {
			if !s.Installed {
				return reject()
			}
			s.previous = digest
			s.backup = c
			s.Backup = true
			continue
		}
		s.Protocols = plan.Protocols
		s.Installed = true
		s.Repair = fields["repair"] == "1"
		s.Enabled = c.Enabled
		s.Connected = c.Enabled && fields["healthy"] == "1"
		s.current = digest
		s.state = c
		s.Selected = c.Selected
		s.Pins = c.Pins
		s.Devices = append(s.Devices, c.Devices...)
		if len(c.Database) > 0 {
			list, err := routing.Verified(c.Database)
			if err != nil {
				return reject()
			}
			s.Database = list.Version()
		}
		s.Routes.Split = c.Routes.Split
		s.Routes.Rules = append(s.Routes.Rules, c.Routes.Rules...)
		for _, profile := range c.Servers {
			s.Names = append(s.Names, profile.Name)
		}
	}
	if err := s.check(); err != nil {
		s.Reason = err.Error()
	}
	return s, nil
}
func (p Proposal) Scripts() (string, string) {
	tx := rand.Text()
	operation := "apply"
	if p.Action == "repair" {
		operation = "repair"
	}
	r := p.runtime
	boot, stage, confirm := r.Boot, r.Stage, r.Confirm
	header := preamble(r) + "operation=" + operation + "\n" + fmt.Sprintf("expected_lan=%s\nexpected_dns=%s\nbefore=%s\nprevious=%s\nafter=%s\nrequired=%d\narchive_hash=%s\nbinary_hash=%s\nbinary_path=%s/%s\ntx=%s\n", p.lan, p.dnsHash, p.before, p.previous, p.after, p.Space, r.ArchiveSHA, r.BinarySHA, r.Build, r.Binary, tx)
	var ports, probes []string
	for i := 0; i < p.plan.Extra; i++ {
		probes = append(probes, strconv.Itoa(21013+3*i))
		if i >= p.oldPorts {
			for offset := 0; offset < 3; offset++ {
				ports = append(ports, fmt.Sprintf("%04X", 21011+3*i+offset))
			}
		}
	}
	header += "extra_ports='" + strings.Join(ports, "|") + "'\nextra_probes='" + strings.Join(probes, " ") + "'\n"
	files := "cat >\"$ctl/watch\" <<'OWH_BOOT_END'\n" + boot + "OWH_BOOT_END\n"
	if p.after != "none" {
		on := "off\n"
		if p.Enabled {
			on = "on\n"
		}
		files += "mkdir -m 700 \"$ctl/trial\"\n"
		sums := ""
		for _, item := range [][2]string{{"state", p.record}, {"config", p.plan.Box}, {"table", p.plan.Table}, {"seal", p.plan.Seal}, {"renew", p.plan.Lease}, {"enabled", on}} {
			// JSON is compact and escaped, nft rules are synthesized from validated
			// interfaces, canonical MACs and fixed constants. No shell substitution.
			files += "cat >\"$ctl/trial/" + item[0] + "\" <<'OWH_FILE_END'\n" + item[1] + "OWH_FILE_END\n"
			sums += policy.Digest(item[1]) + "  " + item[0] + "\n"
		}
		files += "cat >\"$ctl/trial/sums\" <<'OWH_FILE_END'\n" + sums + "OWH_FILE_END\n"
	}
	return header + strings.Replace(stage, "# OWH_FILES", files, 1), header + confirm
}
