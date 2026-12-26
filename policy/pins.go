package policy

import (
	"errors"
	"slices"
	"strconv"

	"openwrt.home/native/driver"
)

var ErrPin = errors.New("pin")
var ErrPinLimit = errors.New("pinLimit")

// Reserved listeners follow the shared group. Each additional endpoint gets
// a TCP redirect, a DNS redirect and a loopback-only DNS health probe.
const MaxPinned = 3

type exitLane struct {
	lane
	index int
}

func extraLanes(c Service) ([]exitLane, error) {
	var indices []int
	for mac, index := range c.Pins {
		if index < 0 || index >= len(c.Servers) || !slices.Contains(c.Devices, Client{MAC: mac, Mode: "strict"}) {
			return nil, ErrPin
		}
		if !slices.Contains(indices, index) {
			indices = append(indices, index)
		}
	}
	if len(indices) > MaxPinned {
		return nil, ErrPinLimit
	}
	slices.Sort(indices)
	var out []exitLane
	for _, index := range indices {
		// A pin to the current shared profile must survive a later server switch.
		if index == c.Selected {
			continue
		}
		name := "pin" + strconv.Itoa(len(out)+1)
		out = append(out, exitLane{lane: lane{name, "ether saddr @" + name, 21011 + 3*len(out)}, index: index})
	}
	return out, nil
}

func outbound(p driver.Compiled, tag string, provider object) object {
	out := p.Outbound
	out["tag"] = tag
	out["domain_resolver"] = provider
	return out
}
func secureResolver(name, tag string) object {
	return object{"type": "tls", "tag": name, "server": "1.1.1.1", "server_port": 853, "tls": object{"enabled": true, "server_name": "1.1.1.1"}, "detour": tag}
}
func laneList(c Service, extra []exitLane) []lane {
	all := lanes(c.Routes.Split)
	for _, x := range extra {
		all = append(all, x.lane)
	}
	return all
}
