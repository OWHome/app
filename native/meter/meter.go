// Package meter manages optional router-side byte totals independent of optional services.
// The only input to its SSH scripts is a validated meter plan.
package meter

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

//go:embed count.awk
var counter string

//go:embed boot.sh
var template string

//go:embed wan.sh
var wan string

//go:embed inspect.sh
var inspect string

//go:embed stage.sh
var stage string

//go:embed confirm.sh
var confirm string

//go:embed snapshot.sh
var snapshot string

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

// Keep the exact previously shipped worker readable and removable. Only an
// approved restart replaces it, retaining the current checkpoint.
const legacyHash = "92816a9c0920968807ed2b2e46b1738991f5dd5c6a74c92abf61fe06c9a4ae1d"

var boot = strings.NewReplacer("#OWH_COUNT", counter, "#OWH_WAN", wan).Replace(template)
var hardwareBoot = strings.Replace(boot, "hardware=0", "hardware=1", 1)

func BootHash() string { return digest(boot) }
func hashes() string {
	return fmt.Sprintf("\nstandard_hash=%s\nhardware_hash=%s\nlegacy_hash=%s\n", BootHash(), digest(hardwareBoot), legacyHash)
}
func preamble(worker string) string {
	return worker + hashes() + "expected=" + digest(worker) + "\n" + inspect + "\n"
}
func Inspect(action string) string {
	// Removal must work even when the driver or ethtool disappears.
	if action == "restart" {
		return preamble(boot) + "action=restart\nassess\n"
	}
	if action == "verify" {
		return preamble(boot) + "action=verify\nassess\n"
	}
	return preamble(boot) + "action=inspect\nassess\n"
}
func Snapshot() string {
	return wan + hashes() + snapshot
}

type Request struct {
	Action   string `json:"action"`
	Approval string `json:"approval,omitempty"`
}
type Plan struct {
	LAN    string `json:"lan"`
	Port   string `json:"port,omitempty"`
	Action string `json:"action"`
	Token  string `json:"token"`
	before string
}

var statePattern = regexp.MustCompile(`^(on|off) ([A-Za-z0-9_][A-Za-z0-9_.-]{0,14}) (none|[a-f0-9]{64})(?: ([A-Za-z0-9_][A-Za-z0-9_.-]{0,14}) (mac|mt7530|qca8k|mv88e6xxx|mtk))?\n$`)

func Prepare(raw, action string) (Plan, error) {
	switch raw {
	case "pending\n", "space\n", "clock\n", "unsupportedMeter\n", "conflict\n", "offload\n", "ethtool\n":
		return Plan{}, errors.New(strings.TrimSpace(raw))
	}
	m := statePattern.FindStringSubmatch(raw)
	if m == nil || (m[1] == "off") != (m[3] == "none") || m[4] == m[2] || (action == "remove" && m[4] != "") {
		return Plan{}, errors.New("conflict")
	}
	if !(m[1] == "off" && action == "install" || m[1] == "on" && (action == "remove" || action == "restart")) {
		return Plan{}, errors.New("stale")
	}
	return Plan{LAN: m[2], Port: m[4], Action: action, Token: digest(raw + action + hashes()), before: strings.TrimSuffix(raw, "\n")}, nil
}

func (p Plan) Scripts() (string, string) {
	if p.Token == "" || p.Action != "install" && p.Action != "remove" && p.Action != "restart" {
		return "exit 1\n", "exit 1\n"
	}
	worker := boot
	if p.Port != "" {
		worker = hardwareBoot
	}
	header := preamble(worker) + fmt.Sprintf("action=%s\nbefore='%s'\ntx=%s\n", p.Action, p.before, rand.Text())
	write := "cat >\"$ctl/trial\" <<'OWH_TRIAL_END'\n" + worker + "OWH_TRIAL_END\n"
	return header + strings.Replace(stage, "#OWH_TRIAL", write, 1), header + confirm
}
