package policy

import (
	"os"
	"strings"
	"testing"
)

func TestListRemainsBelowRulesAndProtection(t *testing.T) {
	c := sampleService()
	c.Database = []byte("unverified")
	if _, err := CompileService(c, "br-lan", DNS{}); err == nil {
		t.Fatal("unreviewed data")
	}
	path := os.Getenv("OWH_TEST_RULES")
	if path == "" {
		t.Skip("requires the pinned public test fixture")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("fixture unavailable")
	}
	c.Database = data
	p, err := CompileService(c, "br-lan", DNS{})
	if err != nil || !strings.Contains(p.Box, "2gis.am") {
		t.Fatal("missing verified route", err)
	}
	host := "news.2gis.am"
	for _, tc := range []struct {
		index   int
		healthy bool
		want    string
	}{{0, true, "service"}, {0, false, "block"}, {1, true, "direct"}, {1, false, "direct"}} {
		result, err := Predict(c, DNS{}, c.Devices[tc.index].MAC, host, tc.healthy)
		if err != nil || result.Action != tc.want {
			t.Fatal("wrong outcome", result)
		}
	}
	c.Routes.Rules = append(c.Routes.Rules, Rule{Domain: "2gis.am", Action: "service"})
	r, err := Predict(c, DNS{}, c.Devices[1].MAC, host, false)
	if err != nil || r.Action != "block" {
		t.Fatal("database overrode explicit route")
	}
}
