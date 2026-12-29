// Package policy compiles typed intents. It only emits validated dnsmasq
// directives. An extension cannot provide a config fragment or a command.
package policy

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

var (
	ErrDomain      = errors.New("domain")
	ErrConflict    = errors.New("conflict")
	ErrSpace       = errors.New("space")
	ErrPending     = errors.New("pending")
	ErrUnsupported = errors.New("unsupportedDNS")
)

// These bounds protect the desktop/phone transport. Router capacity is checked
// separately against the generated file, /tmp, overlay and MemAvailable.
const MaxDNSInput = 512 << 10
const MaxDNSConfig = 3 << 20

type Sources struct {
	Mobile  bool `json:"mobile"`
	Russian bool `json:"russian"`
	Shadow  bool `json:"shadow"`
	Daily   bool `json:"daily"`
}

func (s *Sources) Enabled() bool { return s != nil && (s.Mobile || s.Russian || s.Shadow) }
func (s Sources) Flags() string {
	flags := []byte("0000")
	for i, on := range []bool{s.Mobile, s.Russian, s.Shadow, s.Daily} {
		if on {
			flags[i] = '1'
		}
	}
	return string(flags)
}

type DNS struct {
	Sources  *Sources `json:"sources,omitempty"`
	Auto     bool     `json:"auto"`
	Personal []string `json:"personal"`
	Feed     []string `json:"feed"`
}
type Plan struct {
	Config DNS
	Text   string
	Count  int
	Hash   string
}
type Preflight struct {
	Free, Temp, Available        int
	Supported, Conflict, Pending bool
}

func (f Preflight) Check(size int) error {
	switch {
	case f.Pending:
		return ErrPending
	case f.Conflict:
		return ErrConflict
	case !f.Supported:
		return ErrUnsupported
	// Keep room for the previous state, trial file, new generation and init code.
	case f.Free < 512+(size+1023)/1024*3 || f.Temp < 512+(size+1023)/1024*2 || f.Available < 8192+size/128:
		return ErrSpace
	}
	return nil
}

var label = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)
var numeric = regexp.MustCompile(`^[0-9]+$`)

func domains(input []string, limit int) ([]string, error) {
	if len(input) > limit {
		return nil, ErrDomain
	}
	result := make([]string, 0, len(input))
	for _, value := range input {
		name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(value), "."))
		parts := strings.Split(name, ".")
		last := parts[len(parts)-1]
		if len(name) > 253 || len(parts) < 2 || len(last) < 2 || numeric.MatchString(last) || slices.Contains([]string{"lan", "local", "localhost", "arpa", "internal", "invalid", "home", "onion"}, last) {
			return nil, ErrDomain
		}
		for _, part := range parts {
			if !label.MatchString(part) {
				return nil, ErrDomain
			}
		}
		result = append(result, name)
	}
	slices.Sort(result)
	return slices.Compact(result), nil
}

func CompileDNS(c DNS) (Plan, error) {
	var err error
	c.Personal, err = domains(c.Personal, MaxDNSInput/6)
	if err != nil {
		return Plan{}, err
	}
	c.Feed, err = domains(c.Feed, MaxDNSInput/6)
	if err != nil {
		return Plan{}, err
	}
	size := 0
	for _, list := range [][]string{c.Personal, c.Feed} {
		for _, name := range list {
			size += len(name) + 3
		}
	}
	if size > MaxDNSInput {
		return Plan{}, ErrDomain
	}
	active := slices.Clone(c.Personal)
	if c.Auto {
		active = append(active, c.Feed...)
	}
	slices.Sort(active)
	active = slices.Compact(active)
	var out strings.Builder
	fmt.Fprintf(&out, "# OpenWrt Home DNS v1\n# automatic %t\n", c.Auto)
	if c.Sources != nil {
		fmt.Fprintf(&out, "# sources %s\n", c.Sources.Flags())
	}
	for _, domain := range c.Personal {
		fmt.Fprintf(&out, "# personal %s\n", domain)
	}
	for _, domain := range c.Feed {
		fmt.Fprintf(&out, "# feed %s\n", domain)
	}
	// Reserved local canary. Neither the client nor the router has to send a
	// personal domain to an upstream resolver in order to verify activation.
	out.WriteString("address=/owh-check.invalid/192.0.2.253\nlocal=/owh-check.invalid/\n")
	for _, domain := range active {
		fmt.Fprintf(&out, "local=/%s/\n", domain)
	}
	if out.Len() > MaxDNSConfig {
		return Plan{}, ErrDomain
	}
	text := out.String()
	return Plan{Config: c, Count: len(active), Text: text, Hash: Digest(text)}, nil
}
func Digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func ReadDNS(text string) (Plan, error) {
	c := DNS{}
	for _, line := range strings.Split(text, "\n") {
		if flags, ok := strings.CutPrefix(line, "# sources "); ok && len(flags) == 4 {
			c.Sources = &Sources{Mobile: flags[0] == '1', Russian: flags[1] == '1', Shadow: flags[2] == '1', Daily: flags[3] == '1'}
		}
		if line == "# automatic true" {
			c.Auto = true
		}
		if domain, ok := strings.CutPrefix(line, "# feed "); ok {
			c.Feed = append(c.Feed, domain)
		}
		if domain, ok := strings.CutPrefix(line, "# personal "); ok {
			c.Personal = append(c.Personal, domain)
		}
	}
	p, err := CompileDNS(c)
	if err != nil || p.Text != text {
		return Plan{}, ErrConflict
	}
	return p, nil
}
