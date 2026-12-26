package native

import (
	_ "embed"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"

	"openwrt.home/plugins"
)

//go:embed diagnose.sh
var diagnosticScript string

type Ping struct {
	Replies int      `json:"replies"`
	MS      *float64 `json:"ms"`
}
type Resolution struct {
	OK bool     `json:"ok"`
	MS *float64 `json:"ms"`
}
type Diagnostic struct {
	WAN      *bool       `json:"wan"`
	Local    *float64    `json:"local"`
	Gateway  *Ping       `json:"gateway"`
	Internet Ping        `json:"internet"`
	DNS      Resolution  `json:"dns"`
	Service  *Resolution `json:"service,omitempty"`
}

var errMeasurement = errors.New("invalid measurement")

func parsePing(line string, maximum int) (Ping, error) {
	fields := strings.Split(line, " ")
	if len(fields) != 2 {
		return Ping{}, errMeasurement
	}
	count, err := strconv.Atoi(fields[0])
	if err != nil || count < 0 || count > maximum {
		return Ping{}, errMeasurement
	}
	if count == 0 && fields[1] == "-" {
		return Ping{}, nil
	}
	value, err := strconv.ParseFloat(fields[1], 64)
	if err != nil || count == 0 || value < 0 || value > 30000 || math.IsNaN(value) || math.IsInf(value, 0) {
		return Ping{}, errMeasurement
	}
	return Ping{count, &value}, nil
}
func parseDNS(line string) (Resolution, error) {
	p, err := parsePing(line, 1)
	return Resolution{p.Replies == 1, p.MS}, err
}
func parseDiagnostic(raw string) (Diagnostic, error) {
	lines := strings.Split(raw, "\n")
	if len(lines) != 5 || lines[4] != "" {
		return Diagnostic{}, errMeasurement
	}
	var d Diagnostic
	switch lines[0] {
	case "true", "false":
		value := lines[0] == "true"
		d.WAN = &value
	case "unknown":
	default:
		return Diagnostic{}, errMeasurement
	}
	if lines[1] != "- -" {
		gateway, err := parsePing(lines[1], 3)
		if err != nil {
			return Diagnostic{}, errMeasurement
		}
		d.Gateway = &gateway
	}
	var err error
	d.Internet, err = parsePing(lines[2], 3)
	if err != nil {
		return Diagnostic{}, errMeasurement
	}
	d.DNS, err = parseDNS(lines[3])
	return d, err
}

func diagnose(r Request) Reply {
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	started := time.Now()
	for range 3 {
		// A negative SSH reply is still a round trip on the pinned connection.
		if err := client.ping(); err != nil {
			return fail("offline")
		}
	}
	elapsed := float64(time.Since(started).Microseconds()) / 3000
	out, err := run(client, "check_service=0\n"+diagnosticScript)
	if err != nil {
		return fail("diagnostics")
	}
	d, err := parseDiagnostic(out)
	if err != nil {
		return fail("diagnostics")
	}
	if r.local == nil {
		d.Local = &elapsed
	}
	if r.CheckService {
		r.Facts = ""
		store, err := r.store()
		if err == nil {
			engine, err := openService(client, &store)
			if err != nil {
				return Reply{Diagnostic: &d}
			}
			defer engine.Close()
			s, err := readService(client, engine)
			store.Device = plugins.Device{Arch: s.Arch, Firmware: s.Firmware, Services: []string{"fw4", "nft"}}
			if err == nil && s.Reason == "" && s.Installed && s.Enabled && !s.Repair && store.Allows(engine.ID, "service.manage") {
				if raw, err := run(client, "check_service=1\n"+diagnosticScript); err == nil {
					if result, err := parseDNS(strings.TrimSuffix(raw, "\n")); err == nil {
						d.Service = &result
					}
				}
			}
		}
	}
	return Reply{Diagnostic: &d}
}
