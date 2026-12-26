// Package service plans whole generations from typed extension requests. No
// password, endpoint, configuration file, command or raw SSH transcript is
// exported to the WebView.
package service

import (
	"encoding/json"
	"errors"
	"maps"
	"openwrt.home/native/driver"
	routing "openwrt.home/native/services/routing"
	"openwrt.home/policy"
	"slices"
	"strings"
)

var (
	errDenied    = errors.New("denied")
	errProtected = errors.New("protected")
	errMissing   = errors.New("missingDevice")
	errSame      = errors.New("unchanged")
)

type Grants struct{ Service, Protect, Routes bool }
type Request struct {
	Saved        []byte        `json:"saved,omitempty"`
	Domain       string        `json:"domain,omitempty"`
	Refresh      bool          `json:"refresh,omitempty"`
	ExpectedHost string        `json:"expectedHost,omitempty"`
	Action       string        `json:"action"`
	Text         string        `json:"text,omitempty"`
	MAC          string        `json:"mac,omitempty"`
	Mode         string        `json:"mode,omitempty"`
	Index        int           `json:"index,omitempty"`
	Routes       policy.Routes `json:"routes,omitempty"`
	Approval     string        `json:"approval,omitempty"`
}
type Status struct {
	codec                      driver.Codec
	Protocols                  []string         `json:"protocols,omitempty"`
	Pins                       map[string]int   `json:"pins,omitempty"`
	Database                   *routing.Version `json:"database,omitempty"`
	Probe                      *Probe           `json:"probe,omitempty"`
	Repair                     bool             `json:"repair"`
	Installed                  bool             `json:"installed"`
	Enabled                    bool             `json:"enabled"`
	Connected                  bool             `json:"connected"`
	Backup                     bool             `json:"backup"`
	Free                       int              `json:"free"`
	Names                      []string         `json:"names"`
	Selected                   int              `json:"selected"`
	Devices                    []policy.Client  `json:"devices"`
	Routes                     policy.Routes    `json:"routes"`
	Outcome                    string           `json:"outcome,omitempty"`
	Reason                     string           `json:"reason,omitempty"`
	Firmware                   string           `json:"-"`
	Arch                       string           `json:"-"`
	LAN                        string           `json:"-"`
	Temp                       int              `json:"-"`
	RAM                        int              `json:"-"`
	state, backup              policy.Service
	current, previous, dnsHash string
	dns                        policy.DNS
	known                      map[string]bool
}
type Proposal struct {
	RecoveryScope                                 string `json:"recoveryScope,omitempty"`
	runtime                                       driver.Runtime
	Component                                     string `json:"component,omitempty"`
	Pinned                                        string `json:"pinned,omitempty"`
	Assignments                                   int    `json:"assignments,omitempty"`
	oldPorts                                      int
	Database                                      *routing.Version `json:"database,omitempty"`
	probeMAC                                      string
	Updated                                       int      `json:"updated"`
	Action                                        string   `json:"action"`
	Token                                         string   `json:"token"`
	Download                                      bool     `json:"download"`
	Space                                         int      `json:"space"`
	Names                                         []string `json:"names"`
	Skipped                                       int      `json:"skipped"`
	Duplicates                                    int      `json:"duplicates"`
	Count                                         int      `json:"count"`
	Selected                                      string   `json:"selected"`
	Enabled                                       bool     `json:"enabled"`
	Protected                                     int      `json:"protected"`
	plan                                          policy.ServicePlan
	record, before, previous, after, dnsHash, lan string
}

func (s Status) check() error {
	if s.Reason != "" {
		return errors.New(s.Reason)
	}
	if s.Arch != "aarch64" || s.Firmware != "25.12.7" {
		return errors.New("unsupportedService")
	}
	if s.Free < 2048 || s.Temp < 4096 || s.RAM < 49152 || (!s.Installed || s.Repair) && (s.Free < 66560 || s.Temp < 25600 || s.RAM < 108544) {
		return policy.ErrSpace
	}
	return nil
}
func guarded(mode string) bool { return mode == "strict" || mode == "guard" }
func (s Status) Prepare(r Request, g Grants) (Proposal, error) {
	var p Proposal
	if !g.Service || s.codec == nil {
		return p, errDenied
	}
	if err := s.check(); err != nil {
		return p, err
	}
	if s.Repair != (r.Action == "repair") {
		return p, errDenied
	}
	if !s.Installed && r.Action != "import" && r.Action != "recover" {
		return p, errDenied
	}
	p = Proposal{RecoveryScope: s.codec.Details().LegacyMode, runtime: s.codec.Details(), Component: s.codec.Details().Build, Action: r.Action, Download: !s.Installed || s.Repair, Names: []string{}, Space: 2048, before: s.current, previous: s.previous, after: "none", dnsHash: s.dnsHash, lan: s.LAN}
	if p.Download {
		p.Space = 66560
	}
	c := s.state
	c.Codec = s.codec
	c.Pins = maps.Clone(c.Pins)
	if c.Enabled {
		indices := map[int]bool{}
		for _, i := range c.Pins {
			if i != c.Selected {
				indices[i] = true
			}
		}
		p.oldPorts = len(indices)
	}
	c.Devices = slices.Clone(c.Devices)
	c.Servers = slices.Clone(c.Servers)
	switch r.Action {
	case "import":
		report, err := s.codec.Import(r.Text)
		if err != nil {
			return p, err
		}
		p.Skipped = report.Skipped
		p.Duplicates = report.Duplicates
		seen := map[string]bool{}
		for _, item := range report.Entries {
			if r.Refresh {
				compiled, err := s.codec.Compile(item)
				if err != nil || seen[item.Name] || item.Name == compiled.Label {
					return p, driver.ErrProfile
				}
				seen[item.Name] = true
				found := -1
				for i, old := range c.Servers {
					if old.Name == item.Name {
						if found >= 0 {
							return p, driver.ErrProfile
						}
						found = i
					}
				}
				if found >= 0 && c.Servers[found] != item {
					p.Updated++
					p.Names = append(p.Names, item.Name)
					c.Servers[found] = item
					continue
				}
			}
			if slices.Contains(c.Servers, item) {
				p.Duplicates++
				continue
			}
			if len(c.Servers) >= driver.MaxProfiles {
				return p, driver.ErrProfile
			}
			p.Names = append(p.Names, item.Name)
			c.Servers = append(c.Servers, item)
		}
		if len(p.Names) == 0 {
			return p, errSame
		}
		if !s.Installed {
			c.Enabled = true
		}
	case "pin":
		if !g.Protect || !policy.ValidMAC(r.MAC) || !slices.Contains(c.Devices, policy.Client{MAC: r.MAC, Mode: "strict"}) || r.Index < -1 || r.Index >= len(c.Servers) {
			return p, errDenied
		}
		if r.Index == -1 {
			delete(c.Pins, r.MAC)
		} else {
			if c.Pins == nil {
				c.Pins = map[string]int{}
			}
			c.Pins[r.MAC] = r.Index
			p.Pinned = c.Servers[r.Index].Name
		}
	case "select":
		c.Selected = r.Index
	case "forget":
		if r.Index < 0 || r.Index >= len(c.Servers) || r.Index == c.Selected {
			return p, errDenied
		}
		for mac, i := range c.Pins {
			if i == r.Index {
				return p, policy.ErrPin
			}
			if i > r.Index {
				c.Pins[mac] = i - 1
			}
		}
		c.Servers = slices.Delete(c.Servers, r.Index, r.Index+1)
		if c.Selected > r.Index {
			c.Selected--
		}
	case "checkGuard":
		if !g.Protect || !policy.ValidMAC(r.MAC) || !s.known[r.MAC] || !c.Enabled || !s.Connected ||
			!slices.ContainsFunc(c.Devices, func(d policy.Client) bool { return d.MAC == r.MAC && guarded(d.Mode) }) {
			return p, errDenied
		}
		p.probeMAC = r.MAC
	case "repair":
	case "restart":
		if !c.Enabled {
			return p, errDenied
		}
	case "start", "stop":
		c.Enabled = r.Action == "start"
	case "device":
		if _, ok := c.Pins[r.MAC]; ok && r.Mode != "strict" {
			return p, policy.ErrPin
		}
		if !policy.ValidMAC(r.MAC) {
			return p, policy.ErrPolicy
		}
		old := slices.IndexFunc(c.Devices, func(d policy.Client) bool { return d.MAC == r.MAC })
		if old < 0 && !s.known[r.MAC] {
			return p, errMissing
		}
		if (guarded(r.Mode) || old >= 0 && guarded(c.Devices[old].Mode)) && !g.Protect {
			return p, errProtected
		}
		if old >= 0 {
			c.Devices = slices.Delete(c.Devices, old, old+1)
		}
		if r.Mode != "direct" {
			c.Devices = append(c.Devices, policy.Client{MAC: r.MAC, Mode: r.Mode})
		}
		slices.SortFunc(c.Devices, func(a, b policy.Client) int { return strings.Compare(a.MAC, b.MAC) })
	case "updateRU", "builtinRU":
		if !g.Routes {
			return p, errDenied
		}
		if r.Action == "builtinRU" {
			c.Database = nil
		} else {
			database, err := routing.Update(r.Saved)
			if err != nil {
				return p, err
			}
			c.Database = slices.Clone(r.Saved)
			p.Database = database.Version()
		}
	case "routes":
		if !g.Routes {
			return p, errDenied
		}
		c.Routes = r.Routes
	case "restore", "recover":
		candidate := s.backup
		if r.Action == "recover" {
			candidate = policy.Service{}
			if len(r.Saved) > 96*1024 || json.Unmarshal(r.Saved, &candidate) != nil {
				return p, policy.ErrConflict
			}
			canonical, err := json.Marshal(candidate)
			if err != nil || string(canonical) != string(r.Saved) {
				return p, policy.ErrConflict
			}
			candidate = readRecord(candidate, s.codec)
			for _, profile := range candidate.Servers {
				p.Names = append(p.Names, profile.Name)
			}
		} else if s.previous == "none" {
			return p, errDenied
		}
		for _, d := range c.Devices {
			if guarded(d.Mode) && !slices.Contains(candidate.Devices, d) {
				return p, errProtected
			}
		}
		for _, d := range candidate.Devices {
			if guarded(d.Mode) && !slices.Contains(c.Devices, d) && !g.Protect {
				return p, errProtected
			}
		}
		if !g.Protect && !maps.Equal(c.Pins, candidate.Pins) {
			return p, errProtected
		}
		if !g.Routes && (!slices.Equal(c.Database, candidate.Database) || c.Routes.Split != candidate.Routes.Split || !slices.Equal(c.Routes.Rules, candidate.Routes.Rules)) {
			return p, errDenied
		}
		c = candidate
		c.Codec = s.codec
	case "remove":
		if slices.ContainsFunc(c.Devices, func(d policy.Client) bool { return guarded(d.Mode) }) {
			return p, errProtected
		}
	default:
		return p, errDenied
	}
	if p.Action != "remove" {
		plan, err := policy.CompileService(c, s.LAN, s.dns)
		if err != nil {
			return p, err
		}
		p.plan = plan
		b, err := writeRecord(c)
		if err != nil || len(b) > 96*1024 {
			return p, policy.ErrPolicy
		}
		p.record = string(b) + "\n"
		p.after = policy.Digest(p.record)
		if p.after == s.current && r.Action != "restart" && r.Action != "repair" && r.Action != "checkGuard" {
			return p, errSame
		}
		p.Enabled = c.Enabled
		p.Count = len(c.Devices)
		p.Assignments = len(c.Pins)
		p.Selected = c.Servers[c.Selected].Name
		for _, d := range c.Devices {
			if guarded(d.Mode) {
				p.Protected++
			}
		}
	}
	p.Token = policy.Digest(strings.Join([]string{p.Action, p.probeMAC, p.lan, p.dnsHash, p.before, p.previous, p.after, s.codec.Identity(), p.runtime.ArchiveSHA, policy.Digest(p.plan.Box), policy.Digest(p.plan.Table)}, "\n"))
	return p, nil
}
func (p Proposal) Matches(s Status) bool {
	return s.Reason == "" && p.after == s.current && !s.Repair && (!p.Enabled || s.Connected)
}
func (s Status) Predict(r Request) (policy.Decision, error) {
	if !s.Installed || s.Reason != "" {
		return policy.Decision{}, errDenied
	}
	if !s.known[r.MAC] && !slices.ContainsFunc(s.Devices, func(d policy.Client) bool { return d.MAC == r.MAC }) {
		return policy.Decision{}, errMissing
	}
	return policy.Predict(s.state, s.dns, r.MAC, r.Domain, s.Connected)
}

// Export is only used by the native encrypted recovery store.
func (s Status) Export() ([]byte, error) {
	if !s.Installed || s.Reason != "" || s.Repair {
		return nil, errDenied
	}
	s.state.Codec = s.codec
	if _, err := policy.CompileService(s.state, s.LAN, s.dns); err != nil {
		return nil, err
	}
	return writeRecord(s.state)
}

// Service records already on disk use the provider's original mode names.
// Translate only typed enum fields. Never rewrite a label or a credential.
func translate(c policy.Service, from, to string) policy.Service {
	c.Devices = slices.Clone(c.Devices)
	c.Routes.Rules = slices.Clone(c.Routes.Rules)
	for i := range c.Devices {
		if c.Devices[i].Mode == from {
			c.Devices[i].Mode = to
		}
	}
	for i := range c.Routes.Rules {
		if c.Routes.Rules[i].Action == from {
			c.Routes.Rules[i].Action = to
		}
	}
	return c
}
func readRecord(c policy.Service, codec driver.Codec) policy.Service {
	c.Codec = codec
	return translate(c, codec.Details().LegacyMode, "service")
}
func writeRecord(c policy.Service) ([]byte, error) {
	if c.Codec == nil {
		return nil, errDenied
	}
	return json.Marshal(translate(c, "service", c.Codec.Details().LegacyMode))
}
