// Package sqm owns one pair of CAKE queues on the verified WAN interface.
// Installing signed dependencies and changing traffic are separate approvals.
package sqm

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

//go:embed boot.sh
var boot string

//go:embed inspect.sh
var inspect string

//go:embed install.sh
var install string

//go:embed trial.sh
var trial string

//go:embed commit.sh
var commit string

func digest(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }
func header() string         { return boot + "\nexpected=" + digest(boot) + "\n" + inspect + "\n" }
func Inspect() string        { return header() + "assess\n" }

type Request struct {
	Action   string `json:"action"`
	Down     int    `json:"down,omitempty"`
	Up       int    `json:"up,omitempty"`
	Overhead int    `json:"overhead,omitempty"`
	Approval string `json:"approval,omitempty"`
}
type Status struct {
	Ready     bool   `json:"ready"`
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	WAN       string `json:"wan"`
	Down      int    `json:"down"`
	Up        int    `json:"up"`
	Overhead  int    `json:"overhead"`
	Reason    string `json:"reason,omitempty"`
	raw       string
}
type Plan struct {
	Request
	WAN    string `json:"wan"`
	Token  string `json:"token"`
	before string
}

var record = regexp.MustCompile(`^(missing|ready|active|inactive) ([0-9A-Za-z_][0-9A-Za-z_.-]{0,14}) ([0-9]{1,4}) ([0-9]{1,4}) ([0-9]{1,3}) (none|[a-f0-9]{64})\n$`)
var unsafe = errors.New("conflict")

func valid(d, u, o int) bool { return d >= 5 && d <= 1000 && u >= 5 && u <= 1000 && o >= 0 && o <= 128 }
func Parse(raw string) (Status, error) {
	var s Status
	switch raw {
	case "space\n", "pending\n", "unsupportedSQM\n", "offload\n", "conflict\n", "resources\n", "feed\n":
		s.Reason = strings.TrimSpace(raw)
		return s, nil
	}
	m := record.FindStringSubmatch(raw)
	if m == nil {
		return s, unsafe
	}
	s.raw = strings.TrimSuffix(raw, "\n")
	s.WAN = m[2]
	s.Down, _ = strconv.Atoi(m[3])
	s.Up, _ = strconv.Atoi(m[4])
	s.Overhead, _ = strconv.Atoi(m[5])
	s.Ready = m[1] != "missing"
	s.Active = m[1] == "active"
	s.Installed = s.Active || m[1] == "inactive"
	if (m[1] == "ready") != (m[6] == "none") || s.Installed && !valid(s.Down, s.Up, s.Overhead) || !s.Installed && (s.Down+s.Up+s.Overhead != 0) {
		return Status{}, unsafe
	}
	return s, nil
}
func (s Status) Prepare(r Request) (Plan, error) {
	if s.Reason != "" {
		return Plan{}, errors.New(s.Reason)
	}
	if s.raw == "" {
		return Plan{}, unsafe
	}
	switch r.Action {
	case "apply":
		if !s.Ready || !valid(r.Down, r.Up, r.Overhead) {
			return Plan{}, errors.New("rates")
		}
		if s.Active && s.Down == r.Down && s.Up == r.Up && s.Overhead == r.Overhead {
			return Plan{}, errors.New("unchanged")
		}
	case "install", "remove":
		if r.Action == "install" && s.Ready || r.Action == "remove" && !s.Installed || r.Down != 0 || r.Up != 0 || r.Overhead != 0 {
			return Plan{}, errors.New("stale")
		}
	default:
		return Plan{}, errors.New("denied")
	}
	r.Approval = ""
	return Plan{Request: r, WAN: s.WAN, before: s.raw, Token: digest(fmt.Sprintf("%s\n%v\n%s", s.raw, r, digest(boot+inspect+install+trial+commit)))}, nil
}
func (p Plan) Matches(s Status) bool {
	if s.Reason != "" || s.WAN != p.WAN || !s.Ready {
		return false
	}
	if p.Action != "apply" {
		return !s.Installed
	}
	return s.Active && p.Down == s.Down && p.Up == s.Up && p.Overhead == s.Overhead
}
func (p Plan) Scripts() (string, string) {
	if p.before == "" || p.Token == "" {
		return "exit 1\n", ""
	}
	pre := header() + fmt.Sprintf("before='%s'\n", p.before)
	if p.Action == "install" {
		return pre + install, ""
	}
	if p.Action != "remove" && p.Action != "apply" {
		return "exit 1\n", ""
	}
	pre += fmt.Sprintf("action=%s\ntx=%s\ndown=%d\nup=%d\noverhead=%d\n", p.Action, rand.Text(), p.Down, p.Up, p.Overhead)
	return pre + strings.Replace(trial, "#OWH_TRIAL", "cat >\"$ctl/trial\" <<'OWH_END'\n"+boot+"OWH_END", 1), pre + commit
}
