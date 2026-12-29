// Package dns coordinates two SSH sessions. Persistent state is updated only
// after a second connection confirms the tmpfs trial and resolver health.
package dns

import (
	"crypto/rand"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"openwrt.home/policy"
)

//go:embed boot.sh
var template string

//go:embed sources.sh
var sources string

//go:embed adguard.awk
var parser string

// The same audited transaction is used by SSH and the detached daily task.
var boot = strings.NewReplacer(
	"# OWH_INSPECT", inspect,
	"# OWH_SOURCES", strings.Replace(sources, "# OWH_PARSER", parser, 1),
	"# OWH_STAGE", stage,
	"# OWH_CONFIRM", confirm,
).Replace(template)

//go:embed inspect.sh
var inspect string

//go:embed stage.sh
var stage string

//go:embed confirm.sh
var confirm string

var ErrUnchanged = errors.New("unchanged")
var instancePattern = regexp.MustCompile("^[0-9A-Za-z_]{1,48}$")
var digestPattern = regexp.MustCompile("^[a-f0-9]{64}$")

type Request struct {
	Saved    []byte     `json:"saved,omitempty"`
	Action   string     `json:"action"`
	Config   policy.DNS `json:"config"`
	Approval string     `json:"approval,omitempty"`
}
type Status struct {
	Lists                       []List `json:"lists,omitempty"`
	Checked                     int64  `json:"checked,omitempty"`
	Issue                       string `json:"issue,omitempty"`
	base                        string
	Installed                   bool       `json:"installed"`
	Backup                      bool       `json:"backup"`
	Reason                      string     `json:"reason,omitempty"`
	Outcome                     string     `json:"outcome,omitempty"`
	Config                      policy.DNS `json:"config"`
	Default                     []string   `json:"defaults"`
	Count                       int        `json:"count"`
	Free                        int        `json:"free"`
	Firmware                    string     `json:"-"`
	preflight                   policy.Preflight
	instance, current, previous string
}
type Proposal struct {
	Details             string `json:"details"`
	Action              string `json:"action"`
	Count               int    `json:"count"`
	Space               int    `json:"space"`
	Token               string `json:"token"`
	text, after, header string
}

func preamble() string { return boot + "\nboot_hash=" + policy.Digest(boot) + "\n" }
func Inspect() string  { return preamble() + "report\n" }
func Backup() string {
	return boot + "\nowned && regular \"$root/previous\" || exit 36\ncat \"$root/previous\"\n"
}

// Keep larger responses restricted to the two read-only generation exports.
func OutputLimit(script string) int {
	if script == Inspect() || script == Backup() {
		return 9 << 20
	}
	return 256 << 10
}
func Parse(raw string) (Status, error) {
	reject := func() (Status, error) { return Status{}, policy.ErrConflict }
	if !strings.HasSuffix(raw, "\ndone\n") {
		return reject()
	}
	fields := map[string]string{}
	head, body, found := strings.Cut(strings.TrimSuffix(raw, "done\n"), "# OpenWrt Home DNS v1\n")
	for _, row := range strings.Split(strings.TrimSpace(head), "\n") {
		key, val, ok := strings.Cut(row, "\t")
		if !ok || fields[key] != "" {
			return reject()
		}
		fields[key] = val
	}
	s := Status{current: "none", previous: "none", Firmware: fields["firmware"], Default: []string{}, Config: policy.DNS{Personal: []string{}, Feed: []string{}, Auto: true}}
	switch fields["reason"] {
	case "pending", "conflict", "unsupportedDNS":
		s.Reason = fields["reason"]
		return s, nil
	case "ok":
	default:
		return reject()
	}
	if !instancePattern.MatchString(fields["id"]) || s.Firmware == "" {
		return reject()
	}
	s.instance = fields["id"]
	s.Free, _ = strconv.Atoi(fields["overlay"])
	s.preflight.Free = s.Free
	s.preflight.Temp, _ = strconv.Atoi(fields["tmp"])
	s.preflight.Available, _ = strconv.Atoi(fields["ram"])
	s.preflight.Supported = true
	if err := s.preflight.Check(0); err != nil {
		s.Reason = err.Error()
	}
	switch fields["result"] {
	case "committed", "reverted":
		s.Outcome = fields["result"]
	}
	if previous := fields["previous"]; previous != "" {
		if !digestPattern.MatchString(previous) {
			return reject()
		}
		s.previous = previous
		s.Backup = true
	}
	if found {
		text := "# OpenWrt Home DNS v1\n" + body
		p, lists, count, err := snapshot(text)
		if err != nil || policy.Digest(text) != fields["current"] {
			return reject()
		}
		s.Config = p.Config
		s.Count = count
		s.Lists = lists
		s.base = p.Hash
		s.current = fields["current"]
		if len(lists) > 0 {
			s.Checked, _ = strconv.ParseInt(fields["checked"], 10, 64)
			switch fields["issue"] {
			case "space", "network", "invalid", "verify", "vpn":
				s.Issue = fields["issue"]
			}
		}
		s.Installed = true
	} else if fields["current"] != "" || s.Backup {
		return reject()
	}
	return s, nil
}

func (s Status) Prepare(r Request, backup func() (string, error)) (Proposal, error) {
	var p Proposal
	if s.Reason != "" {
		return p, errors.New(s.Reason)
	}
	p.Action = r.Action
	var next policy.Plan
	var err error
	switch r.Action {
	case "recover":
		if len(r.Saved) > policy.MaxDNSConfig {
			return p, policy.ErrConflict
		}
		next, err = policy.ReadDNS(string(r.Saved))
	case "refresh":
		if len(enabled(s.Config)) == 0 {
			return p, policy.ErrUnsupported
		}
		next, err = policy.CompileDNS(s.Config)
	case "apply":
		if r.Config.Sources == nil && s.Config.Sources != nil {
			r.Config.Sources = s.Config.Sources
		}
		next, err = policy.CompileDNS(r.Config)
	case "restore":
		if !s.Backup || backup == nil {
			return p, policy.ErrConflict
		}
		var text string
		text, err = backup()
		if err != nil || policy.Digest(text) != s.previous {
			return p, policy.ErrConflict
		}
		next, _, _, err = snapshot(text)
	case "remove":
		next.Hash = "none"
	default:
		return p, policy.ErrUnsupported
	}
	if err != nil {
		return p, err
	}
	if (next.Hash == s.current || next.Hash == s.base) && r.Action != "refresh" && r.Action != "restore" {
		return p, ErrUnchanged
	}
	if err = s.preflight.Check(len(next.Text)); err != nil {
		return p, err
	}
	p.Space, err = s.capacity(next)
	if err != nil {
		return p, err
	}
	if ids := enabled(next.Config); len(ids) > 0 {
		names := map[string]string{"mobile": "AdGuard Mobile", "russian": "AdGuard Russian", "shadow": "ShadowWhisperer Ads"}
		for i, id := range ids {
			ids[i] = names[id]
		}
		p.Details = "Базы на роутере · " + strings.Join(ids, ", ") + "."
		if next.Config.Sources.Daily {
			p.Details += " Обновлять раз в сутки."
		}
	}
	p.Count = next.Count
	p.text = next.Text
	p.after = next.Hash
	p.header = fmt.Sprintf("instance=%s\nbefore=%s\nprevious=%s\nafter=%s\nrequired=%d\n", s.instance, s.current, s.previous, next.Hash, p.Space)
	p.header += "mode=" + r.Action + "\n"
	p.Token = policy.Digest(r.Action + "\n" + p.header + policy.Digest(boot))
	return p, nil
}
func (p Proposal) Scripts() (string, string) {
	// Header identifiers and hashes were validated above. Here-documents have
	// fixed, quoted delimiters that cannot occur in compiled directives.
	header := preamble() + p.header + "tx=" + rand.Text() + "\n"
	files := "cat >\"$ctl/watch\" <<'OWH_BOOT_END'\n" + boot + "OWH_BOOT_END\n"
	if p.after != "none" {
		files += "cat >\"$ctl/candidate\" <<'OWH_DNS_END'\n" + p.text + "OWH_DNS_END\n"
	}
	return header + "locked\nprepare_trial\n" + files + "start_trial\n", header + "locked\nconfirm_trial\n"
}

func (p Proposal) Matches(s Status) bool {
	return s.Reason == "" && (s.base == p.after || s.current == p.after)
}

func (s Status) Export() ([]byte, error) {
	if !s.Installed || s.Reason != "" {
		return nil, policy.ErrConflict
	}
	p, err := policy.CompileDNS(s.Config)
	if err != nil {
		return nil, err
	}
	return []byte(p.Text), nil
}
