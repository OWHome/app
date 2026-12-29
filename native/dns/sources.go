package dns

import (
	"fmt"
	"openwrt.home/policy"
	"regexp"
	"strconv"
	"strings"
)

// Only the router fetches subscriptions. A saved configuration contains
// preferences and local rules, never remotely supplied dnsmasq directives.
type List struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Count   int    `json:"count"`
}

var versionPattern = regexp.MustCompile(`^[0-9]+(\.[0-9]+)+$`)
var remoteDomain = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)*\.[a-z]{2,63}$`)

func enabled(c policy.DNS) []string {
	if !c.Auto || !c.Sources.Enabled() {
		return nil
	}
	var ids []string
	if c.Sources.Mobile {
		ids = append(ids, "mobile")
	}
	if c.Sources.Russian {
		ids = append(ids, "russian")
	}
	if c.Sources.Shadow {
		ids = append(ids, "shadow")
	}
	return ids
}

// A generation is a canonical local policy followed by sorted source blocks.
// Overlaps retain source membership for offline edits, but only one directive.
func snapshot(text string) (policy.Plan, []List, int, error) {
	reject := func() (policy.Plan, []List, int, error) { return policy.Plan{}, nil, 0, policy.ErrConflict }
	base, tail, found := strings.Cut(text, "# downloaded\n")
	p, err := policy.ReadDNS(base)
	if err != nil || len(text) > 8<<20 {
		return reject()
	}
	ids := enabled(p.Config)
	if len(ids) == 0 && !found {
		return p, nil, p.Count, nil
	}
	if len(ids) == 0 || !found {
		return reject()
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(base, "\n") {
		if strings.HasPrefix(line, "local=/") {
			seen[line[7:len(line)-1]] = true
		}
	}
	var lists []List
	for _, id := range ids {
		line, rest, ok := strings.Cut(tail, "\n")
		fields := strings.Fields(line)
		if !ok || len(fields) != 5 || len(fields[3]) > 32 || !versionPattern.MatchString(fields[3]) {
			return reject()
		}
		count, err := strconv.Atoi(fields[4])
		if err != nil || count < 1 || line != fmt.Sprintf("# list %s %s %d", id, fields[3], count) {
			return reject()
		}
		lists = append(lists, List{id, fields[3], count})
		tail = rest
		last := ""
		for i := 0; i < count; i++ {
			line, rest, ok = strings.Cut(tail, "\n")
			if !ok {
				return reject()
			}
			domain, duplicate := strings.CutPrefix(line, "# also ")
			if !duplicate {
				if !strings.HasPrefix(line, "local=/") || !strings.HasSuffix(line, "/") || len(line) < 9 {
					return reject()
				}
				domain = line[7 : len(line)-1]
			}
			if domain <= last || len(domain) > 253 || !remoteDomain.MatchString(domain) || seen[domain] != duplicate {
				return reject()
			}
			for _, label := range strings.Split(domain, ".") {
				if len(label) > 63 || strings.HasSuffix(label, "-") {
					return reject()
				}
			}
			seen[domain] = true
			last = domain
			tail = rest
		}
	}
	if tail != "" {
		return reject()
	}
	return p, lists, len(seen) - 1, nil // exclude the local canary
}

func (s Status) Generation() string { return s.current }

func (s Status) capacity(p policy.Plan) (int, error) {
	// Start with the prior counts or conservative first-download estimates.
	rules := p.Count
	ids := enabled(p.Config)
	for _, id := range ids {
		n := map[string]int{"mobile": 1200, "russian": 750, "shadow": 33000}[id]
		for _, l := range s.Lists {
			if l.ID == id {
				n = l.Count
			}
		}
		rules += n
	}
	size := (len(p.Text)+1023)/1024 + (rules-p.Count)*36/1024
	disk := 512 + size*3
	tmp := 512 + size*2
	ram := 8192 + size*2 + rules/2
	if len(ids) > 0 {
		tmp += 6144
		ram += 16384 + rules/2
		if p.Config.Sources.Shadow {
			tmp = max(tmp, 9216)
			ram = max(ram, 57344)
		}
	}
	if s.preflight.Free < disk || s.preflight.Temp < tmp || s.preflight.Available < ram {
		return disk, policy.ErrSpace
	}
	return disk, nil
}
