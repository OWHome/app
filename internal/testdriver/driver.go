// Package testdriver provides a network-free codec for policy tests.
// Production code must use only signed packages verified by the store.
package testdriver

import (
	"net/url"
	"openwrt.home/native/driver"
	"strings"
)

type Codec struct{}

func (Codec) Identity() string { return "fixture" }
func (Codec) Details() driver.Runtime {
	return driver.Runtime{Table: "owh_test", Filters: "/tmp/filters.json", LegacyMode: "service", Build: "fixture", Stage: "# OWH_FILES\n"}
}
func (Codec) Compile(p driver.Profile) (driver.Compiled, error) {
	if !p.Valid() {
		return driver.Compiled{}, driver.ErrProfile
	}
	return driver.Compiled{Label: "Test", Outbound: map[string]any{"type": "fixture", "server": p.Server, "server_port": p.Port, "password": p.Password}}, nil
}
func (Codec) Import(input string) (driver.Report, error) {
	var r driver.Report
	for _, line := range strings.Split(input, "\n") {
		u, err := url.Parse(line)
		if err != nil || u.Scheme != "test" || u.User == nil {
			return driver.Report{}, driver.ErrProfile
		}
		p := driver.Profile{Name: u.Fragment, Server: u.Hostname(), SNI: u.Hostname(), Port: 443, Password: u.User.Username()}
		if !p.Valid() {
			return driver.Report{}, driver.ErrProfile
		}
		r.Entries = append(r.Entries, p)
		r.Names = append(r.Names, p.Name)
	}
	return r, nil
}
