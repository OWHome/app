package policy

import (
	"encoding/json"
	"errors"
	"net"
	"openwrt.home/native/driver"
	routing "openwrt.home/native/services/routing"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var ErrPolicy = errors.New("policy")
var lanName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,14}$`)

type Client struct {
	MAC  string `json:"mac"`
	Mode string `json:"mode"`
}
type Rule struct {
	Domain string `json:"domain"`
	Exact  bool   `json:"exact"`
	Action string `json:"action"`
}
type Routes struct {
	Split bool   `json:"split"`
	Rules []Rule `json:"rules"`
}
type Service struct {
	Codec    driver.Codec   `json:"-"`
	Pins     map[string]int `json:"pins,omitempty"`
	Servers  []driver.Profile
	Selected int
	Enabled  bool
	Devices  []Client
	Routes   Routes
	Database []byte `json:"database,omitempty"`
}
type ServicePlan struct {
	Protocols               []string
	Extra                   int
	Box, Table, Lease, Seal string
}

var Russian = []string{"ru", "su", "xn--p1ai", "xn--80asehdb", "xn--80aswg", "yandex.com", "yandex.net", "yastatic.net", "yandexcloud.net", "vk.com", "vk.me", "vkuseraudio.net", "vkuserlive.net", "userapi.com", "mycdn.me", "ozonusercontent.com", "2gis.com", "wb.ru", "wbbasket.ru"}

func ValidMAC(mac string) bool {
	hw, err := net.ParseMAC(mac)
	return err == nil && len(hw) == 6 && hw[0]&1 == 0 && hw.String() == mac && mac != "00:00:00:00:00:00"
}

func CompileService(c Service, lan string, dns DNS) (ServicePlan, error) {
	if c.Codec == nil || !lanName.MatchString(lan) || len(c.Servers) > driver.MaxProfiles || c.Selected < 0 || c.Selected >= len(c.Servers) || len(c.Devices) > 128 || len(c.Routes.Rules) > 128 {
		return ServicePlan{}, ErrPolicy
	}
	compiled := make([]driver.Compiled, len(c.Servers))
	protocols := make([]string, len(c.Servers))
	for i, p := range c.Servers {
		v, e := c.Codec.Compile(p)
		if e != nil {
			return ServicePlan{}, e
		}
		compiled[i] = v
		protocols[i] = v.Label
		if !p.Valid() {
			return ServicePlan{}, driver.ErrProfile
		}
	}
	addresses := map[string]bool{}
	for _, d := range c.Devices {
		if !ValidMAC(d.MAC) || addresses[d.MAC] || !slices.Contains([]string{"guard", "strict", "service"}, d.Mode) {
			return ServicePlan{}, ErrPolicy
		}
		addresses[d.MAC] = true
	}
	decisions := map[string]bool{}
	for _, r := range c.Routes.Rules {
		k := r.Domain
		if r.Exact {
			k = "=" + k
		}
		ds, err := domains([]string{r.Domain}, 1)
		if err != nil || ds[0] != r.Domain || decisions[k] || !slices.Contains([]string{"block", "service", "direct"}, r.Action) {
			return ServicePlan{}, ErrPolicy
		}
		decisions[k] = true
	}
	if _, err := CompileDNS(dns); err != nil {
		return ServicePlan{}, err
	}
	extra, err := extraLanes(c)
	if err != nil {
		return ServicePlan{}, err
	}
	box, err := networkConfig(c, extra, compiled)
	if err != nil {
		return ServicePlan{}, err
	}
	table, lease := firewall(c, lan, extra)
	c.Enabled = false
	seal, _ := firewall(c, lan, extra)
	return ServicePlan{Protocols: protocols, Extra: len(extra), Box: string(box) + "\n", Table: table, Lease: lease, Seal: seal}, nil
}

type object = map[string]any
type lane struct {
	name, selector string
	port           int
}

func lanes(split bool) []lane {
	result := []lane{{"strict", "ether saddr @strict", 21001}, {"guard", "ether saddr @guard ether saddr @live", 21003}, {"ordinary", "ether saddr @ordinary ether saddr @live", 21007}}
	if split {
		result = append(result, lane{"restricted", "ether saddr @guard ether saddr != @live", 21005})
	}
	return result
}

// The same match is compiled for DNS and the corresponding TCP listener.
// Strict and probe listeners have no direct route, even with split enabled.
func networkConfig(c Service, extra []exitLane, compiled []driver.Compiled) ([]byte, error) {
	var database routing.List
	if len(c.Database) > 0 {
		var err error
		database, err = routing.Verified(c.Database)
		if err != nil {
			return nil, err
		}
	}
	p := compiled[c.Selected]
	provider := object{"server": "bootstrap", "strategy": "ipv4_only"}
	service := outbound(p, "service", provider)
	resolvers := []object{{"type": "udp", "tag": "bootstrap", "server": "127.0.0.1"}, secureResolver("secure", "service")}
	outs := []object{service, {"type": "direct", "tag": "provider", "domain_resolver": provider}}
	ins := []object{{"type": "direct", "tag": "probe", "listen": "127.0.0.1", "listen_port": 21009}}
	ins = append(ins, object{"type": "direct", "tag": "verify", "listen": "127.0.0.1", "listen_port": 21010})
	data, dnsListeners := []string{}, []string{"probe", "verify"}
	for _, l := range laneList(c, extra) {
		data = append(data, l.name)
		dnsListeners = append(dnsListeners, l.name+"-dns")
		ins = append(ins, object{"type": "redirect", "tag": l.name, "listen": "0.0.0.0", "listen_port": l.port},
			object{"type": "direct", "tag": l.name + "-dns", "listen": "0.0.0.0", "listen_port": l.port + 1})
	}
	for _, x := range extra {
		ins = append(ins, object{"type": "direct", "tag": x.name + "-probe", "listen": "127.0.0.1", "listen_port": x.port + 2})
		dnsListeners = append(dnsListeners, x.name+"-probe")
		outs = append(outs, outbound(compiled[x.index], x.name, provider))
		resolvers = append(resolvers, secureResolver(x.name+"-secure", x.name))
	}
	rules := []object{{"inbound": dnsListeners, "action": "hijack-dns"}}

	rules = append(rules, object{"inbound": data, "action": "sniff", "sniffer": []string{"http", "tls"}, "timeout": "500ms"})
	dnsRules := []object{
		{"inbound": "verify", "rule_set": "filters", "action": "predefined", "rcode": "NXDOMAIN"},
		{"inbound": "verify", "action": "predefined", "rcode": "REFUSED"},
		{"inbound": "probe", "action": "route", "server": "secure"},
	}
	add := func(inputs []string, key string, values []string, action string) {
		if len(inputs) == 0 || len(values) == 0 {
			return
		}
		tags := make([]string, len(inputs))
		for i, name := range inputs {
			tags[i] = name + "-dns"
		}
		route := object{"inbound": inputs, key: values, "action": "route"}
		resolver := object{"inbound": tags, key: values, "action": "route"}
		switch action {
		case "block":
			route["action"] = "reject"
			resolver["action"] = "predefined"
			resolver["rcode"] = "NXDOMAIN"
		case "direct":
			route["outbound"] = "provider"
			resolver["server"] = "bootstrap"
		case "service":
			route["outbound"] = "service"
			resolver["server"] = "secure"
		}
		rules = append(rules, route)
		dnsRules = append(dnsRules, resolver)
	}
	for _, x := range extra {
		dnsRules = append(dnsRules, object{"inbound": x.name + "-probe", "action": "route", "server": x.name + "-secure"})
	}
	add(data, "rule_set", []string{"filters"}, "block")
	sorted := orderedRules(c.Routes.Rules)
	for _, r := range sorted {
		key := "domain_suffix"
		if r.Exact {
			key = "domain"
		}
		if r.Action == "block" {
			add(data, key, []string{r.Domain}, "block")
			continue
		}
		add([]string{"ordinary", "guard"}, key, []string{r.Domain}, r.Action)
		if r.Action == "service" && c.Routes.Split {
			add([]string{"restricted"}, key, []string{r.Domain}, "block")
		}
	}
	if c.Routes.Split {
		eligible := []string{"ordinary", "guard", "restricted"}
		add(eligible, "domain_suffix", append(slices.Clone(Russian), database.Suffix...), "direct")
		add(eligible, "domain", database.Exact, "direct")
		rules = append(rules, object{"inbound": "restricted", "action": "reject"})
		dnsRules = append(dnsRules, object{"inbound": "restricted-dns", "action": "predefined", "rcode": "REFUSED"})
	}
	// Dedicated strict listeners match only global blocks above. Their final
	// actions cannot select the shared service, a direct exception or a RU route.
	for _, x := range extra {
		rules = append(rules, object{"inbound": x.name, "action": "route", "outbound": x.name})
		dnsRules = append(dnsRules, object{"inbound": x.name + "-dns", "action": "route", "server": x.name + "-secure"})
	}
	return json.Marshal(object{
		"log":      object{"disabled": true},
		"dns":      object{"servers": resolvers, "rules": dnsRules, "final": "secure", "strategy": "ipv4_only", "disable_cache": true},
		"inbounds": ins, "outbounds": outs, "route": object{"rule_set": []object{{"type": "local", "tag": "filters", "format": "source", "path": c.Codec.Details().Filters}}, "rules": rules, "final": "service"},
	})
}

// The health lease expires for ordinary users. The protected MAC set never
// expires and is present even in the persistent manually stopped generation.
func firewall(c Service, lan string, extra []exitLane) (string, string) {
	var table, redirect, allow strings.Builder
	sets := map[string][]string{}
	for _, d := range c.Devices {
		group := d.Mode
		if index, bound := c.Pins[d.MAC]; bound {
			for _, x := range extra {
				if x.index == index {
					group = x.name
				}
			}
		}
		if group == "service" {
			group = "ordinary"
		}
		sets[group] = append(sets[group], d.MAC)
		if d.Mode != "service" {
			sets["protected"] = append(sets["protected"], d.MAC)
		}
		if d.Mode != "strict" {
			sets["renew"] = append(sets["renew"], d.MAC)
		}
	}
	table.WriteString("add table inet " + c.Codec.Details().Table + "\ndelete table inet " + c.Codec.Details().Table + "\ntable inet " + c.Codec.Details().Table + " {\n chain owh_owned_v1 {}\n")
	groups := []string{"protected", "guard", "strict", "ordinary"}
	for _, x := range extra {
		groups = append(groups, x.name)
	}
	for _, name := range groups {
		table.WriteString(" set " + name + " { type ether_addr; ")
		if len(sets[name]) > 0 {
			table.WriteString("elements = { " + strings.Join(sets[name], ", ") + " }; ")
		}
		table.WriteString("}\n")
	}
	table.WriteString(" set live { type ether_addr; flags timeout; timeout 45s; }\n")
	lease := "flush set inet " + c.Codec.Details().Table + " live\n"
	if len(sets["renew"]) > 0 {
		lease += "add element inet " + c.Codec.Details().Table + " live { " + strings.Join(sets["renew"], ", ") + " }\n"
	}
	prefix := "  iifname \"" + lan + "\" meta nfproto ipv4 "
	if c.Enabled {
		// Testing only removes the handoff to the proxy. The normal protected
		// set never changes. Independent hooks count and stop any fall-through.
		table.WriteString(` set testing { type ether_addr; flags timeout; timeout 12s; size 1; }
 chain guard_before {
  type filter hook forward priority -15; policy accept;
  ether saddr @testing meta nfproto ipv4 counter
  ether saddr @testing meta nfproto ipv6 counter
 }
 chain guard_input {
  type filter hook input priority -15; policy accept;
  ether saddr @testing ct status dnat meta l4proto { tcp, udp } th dport 21001-21010 drop
  ether saddr @testing meta l4proto { tcp, udp } th dport 53 counter
 }
 chain guard_after {
  type filter hook forward priority -9; policy accept;
  ether saddr @testing counter drop
 }
 chain guard_resolver {
  type filter hook input priority -9; policy accept;
  ether saddr @testing meta l4proto { tcp, udp } th dport 53 counter drop
 }
`)
		redirect.WriteString("  ether saddr @testing return\n")
		for _, l := range laneList(c, extra) {
			spec := prefix + l.selector + " "
			tcp, dns := strconv.Itoa(l.port), strconv.Itoa(l.port+1)
			redirect.WriteString(spec + "meta l4proto { tcp, udp } th dport 53 counter redirect to :" + dns + "\n")
			allow.WriteString(spec + "ct status dnat meta l4proto { tcp, udp } th dport " + dns + " counter accept\n")
			allow.WriteString(spec + "ct status dnat tcp dport " + tcp + " counter accept\n")
		}
		redirect.WriteString("  fib daddr type local return\n")
		for _, l := range laneList(c, extra) {
			redirect.WriteString(prefix + l.selector + " meta l4proto tcp counter redirect to :" + strconv.Itoa(l.port) + "\n")
		}
	}
	table.WriteString(" chain dispatch {\n  type nat hook prerouting priority -105; policy accept;\n" + redirect.String() + " }\n")
	table.WriteString(" chain local {\n  type filter hook input priority -10; policy accept;\n  iifname \"lo\" accept\n" + allow.String() +
		"  meta l4proto { tcp, udp } th dport 21001-21010 counter drop\n  ether saddr @protected meta l4proto { tcp, udp } th dport 53 counter drop\n")
	if c.Enabled {
		table.WriteString("  ether saddr @ordinary ether saddr @live meta l4proto { tcp, udp } th dport 53 counter drop\n")
	}
	table.WriteString(" }\n chain lock {\n  type filter hook forward priority -10; policy accept;\n  ether saddr @protected counter drop\n")
	if c.Enabled {
		table.WriteString("  ether saddr @ordinary ether saddr @live counter drop\n")
	}
	table.WriteString(" }\n}\n")
	text := table.String()
	if len(extra) > 0 {
		text = strings.ReplaceAll(text, "21001-21010", "21001-"+strconv.Itoa(21010+3*len(extra)))
	}
	return text, lease
}

func orderedRules(rules []Rule) []Rule {
	sorted := slices.Clone(rules)
	slices.SortStableFunc(sorted, func(a, b Rule) int {
		if a.Action == "block" && b.Action != "block" {
			return -1
		}
		if b.Action == "block" && a.Action != "block" {
			return 1
		}
		if a.Domain == b.Domain && a.Exact != b.Exact {
			if a.Exact {
				return -1
			}
			return 1
		}
		return len(b.Domain) - len(a.Domain)
	})
	return sorted
}

type Decision struct {
	Action string `json:"action"`
	Reason string `json:"reason"`
}

// Predict uses the current committed intent. The queried hostname never
// reaches the router, the resolver, the installed service or persistent storage.
func Predict(c Service, d DNS, mac, host string, online bool) (Decision, error) {
	ds, err := domains([]string{host}, 1)
	if err != nil || ds[0] != host || !ValidMAC(mac) {
		return Decision{}, ErrDomain
	}
	matches := func(s string) bool { return host == s || strings.HasSuffix(host, "."+s) }
	if slices.ContainsFunc(d.Personal, matches) || d.Auto && slices.ContainsFunc(d.Feed, matches) {
		return Decision{"block", "dns"}, nil
	}
	mode := "direct"
	for _, dev := range c.Devices {
		if dev.MAC == mac {
			mode = dev.Mode
			break
		}
	}
	if mode == "direct" {
		return Decision{"direct", "direct"}, nil
	}
	_, pinned := c.Pins[mac]
	if !c.Enabled || (!online && !pinned) {
		if mode == "service" {
			return Decision{"direct", "fallback"}, nil
		}
		if !c.Enabled {
			return Decision{"block", "off"}, nil
		}
		if mode == "strict" || !c.Routes.Split {
			return Decision{"block", "outage"}, nil
		}
	}
	for _, r := range orderedRules(c.Routes.Rules) {
		if r.Exact && r.Domain != host || !matches(r.Domain) {
			continue
		}
		if r.Action == "block" {
			return Decision{"block", "rule"}, nil
		}
		if mode == "strict" {
			break
		}
		if online {
			return Decision{r.Action, "rule"}, nil
		}
		if r.Action == "service" {
			return Decision{"block", "required"}, nil
		}
	}
	if mode == "strict" {
		if pinned {
			return Decision{"service", "pin"}, nil
		}
		return Decision{"service", "strict"}, nil
	}
	extra := false
	if c.Routes.Split && len(c.Database) > 0 {
		database, err := routing.Verified(c.Database)
		if err != nil {
			return Decision{}, err
		}
		extra = database.Matches(host)
	}
	if c.Routes.Split && (extra || slices.ContainsFunc(Russian, matches)) {
		return Decision{"direct", "ru"}, nil
	}
	if !online {
		return Decision{"block", "outage"}, nil
	}
	return Decision{"service", "default"}, nil
}
