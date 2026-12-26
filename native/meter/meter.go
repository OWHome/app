// Package meter manages optional router-side byte totals independent of optional services.
// The only input to its SSH scripts is a validated plan for a known table.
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

//go:embed inspect.sh
var inspect string

//go:embed stage.sh
var stage string

//go:embed confirm.sh
var confirm string

//go:embed snapshot.sh
var snapshot string

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

var boot = strings.Replace(template, "#OWH_COUNT", counter, 1)

func BootHash() string { return digest(boot) }
func preamble() string { return boot + "\nexpected=" + BootHash() + "\n" + inspect + "\n" }
func Inspect() string  { return preamble() + "assess\n" }
func Snapshot() string {
	return "(\nexpected=" + BootHash() + "\n" + snapshot + "\n) 2>/dev/null || printf 'meter\\tinactive\\n'\n"
}

type Request struct {
	Action   string `json:"action"`
	Approval string `json:"approval,omitempty"`
}
type Plan struct {
	LAN    string `json:"lan"`
	Action string `json:"action"`
	Token  string `json:"token"`
	before string
}

var statePattern = regexp.MustCompile(`^(on|off) ([A-Za-z0-9_][A-Za-z0-9_.-]{0,14}) (none|[a-f0-9]{64})\n$`)

func Prepare(raw, action string) (Plan, error) {
	switch raw {
	case "pending\n", "space\n", "clock\n", "unsupportedMeter\n", "conflict\n", "offload\n":
		return Plan{}, errors.New(strings.TrimSpace(raw))
	}
	m := statePattern.FindStringSubmatch(raw)
	if m == nil || (m[1] == "off") != (m[3] == "none") {
		return Plan{}, errors.New("conflict")
	}
	if !(m[1] == "off" && action == "install" || m[1] == "on" && (action == "remove" || action == "restart")) {
		return Plan{}, errors.New("stale")
	}
	return Plan{LAN: m[2], Action: action, Token: digest(raw + action + "\n" + BootHash()), before: strings.TrimSuffix(raw, "\n")}, nil
}

func (p Plan) Scripts() (string, string) {
	if p.Token == "" || p.Action != "install" && p.Action != "remove" && p.Action != "restart" {
		return "exit 1\n", "exit 1\n"
	}
	header := preamble() + fmt.Sprintf("action=%s\nbefore='%s'\ntx=%s\n", p.Action, p.before, rand.Text())
	write := "cat >\"$ctl/trial\" <<'OWH_TRIAL_END'\n" + boot + "OWH_TRIAL_END\n"
	return header + strings.Replace(stage, "#OWH_TRIAL", write, 1), header + confirm
}
