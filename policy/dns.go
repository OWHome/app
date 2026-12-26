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

type DNS struct {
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
	c.Personal, err = domains(c.Personal, 512)
	if err != nil {
		return Plan{}, err
	}
	c.Feed, err = domains(c.Feed, 4096)
	if err != nil {
		return Plan{}, err
	}
	active := slices.Clone(c.Personal)
	if c.Auto {
		active = append(active, c.Feed...)
	}
	slices.Sort(active)
	active = slices.Compact(active)
	var out strings.Builder
	fmt.Fprintf(&out, "# OpenWrt Home DNS v1\n# automatic %t\n", c.Auto)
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
	if out.Len() > 96*1024 {
		return Plan{}, ErrDomain
	}
	text := out.String()
	return Plan{Config: c, Count: len(active), Text: text, Hash: Digest(text)}, nil
}
func Digest(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func ReadDNS(text string) (Plan, error) {
	c := DNS{}
	for _, line := range strings.Split(text, "\n") {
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
