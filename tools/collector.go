// Package tools bundles the same read-only telemetry used by the snapshot CLI.
// Only an authenticated live session requests the additional device inventory.
package tools

import (
	_ "embed"
	"openwrt.home/native/meter"
)

//go:embed collect.sh
var aggregate string

//go:embed inspect.sh
var inspect string

func Live() string { return inspect + "\n" + meter.Snapshot() + aggregate }

func Capabilities() string {
	return inspect + "\nprintf 'firmware\\t%s\\n' \"$(ubus call system board | jsonfilter -e '@.release.version')\"\n"
}
