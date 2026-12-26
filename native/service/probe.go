package service

import (
	"openwrt.home/policy"
	"strconv"
	"strings"
)

type Probe struct {
	IPv4    uint64 `json:"ipv4"`
	IPv6    uint64 `json:"ipv6"`
	DNS     uint64 `json:"dns"`
	Escapes uint64 `json:"escapes"`
}

func (p Proposal) CheckScript() string {
	if !policy.ValidMAC(p.probeMAC) || p.Action != "checkGuard" || p.before != p.after || !p.Enabled {
		return "exit 1\n"
	}
	return preamble(p.runtime) + "before=" + p.before + "\nmac=" + p.probeMAC + "\nexpected_table=" + policy.Digest(p.plan.Table) + "\n" + p.runtime.Probe
}

// Reject missing or reset counters. A report of all zeros is inconclusive.
func ParseProbe(raw string) (Probe, error) {
	rows := strings.Split(raw, "\n")
	if len(rows) != 4 || rows[2] != "restored" || rows[3] != "" {
		return Probe{}, errDenied
	}
	var deltas [5]uint64
	for i, row := range rows[:2] {
		fields := strings.Fields(row)
		if len(fields) != len(deltas) {
			return Probe{}, errDenied
		}
		for j, field := range fields {
			n, err := strconv.ParseUint(field, 10, 52)
			if err != nil || n < deltas[j] {
				return Probe{}, errDenied
			}
			if i == 0 {
				deltas[j] = n
			} else {
				deltas[j] = n - deltas[j]
			}
		}
	}
	return Probe{deltas[0], deltas[1], deltas[2], deltas[3] + deltas[4]}, nil
}
