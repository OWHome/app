package native

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBoundedReadOnlyDiagnosis(t *testing.T) {
	raw := "true\n2 5.2\n0 -\n1 20\n"
	report, err := parseDiagnostic(raw)
	if err != nil || report.WAN == nil || !*report.WAN || report.Gateway == nil || report.Gateway.Replies != 2 || *report.Gateway.MS != 5.2 || report.Internet.MS != nil || !report.DNS.OK || *report.DNS.MS != 20 {
		t.Fatal("diagnosis", err)
	}
	report, err = parseDiagnostic("false\n- -\n0 -\n0 -\n")
	if err != nil || report.WAN == nil || *report.WAN || report.Gateway != nil || report.DNS.OK || report.DNS.MS != nil {
		t.Fatal("unknown route vs unreachable")
	}
	for _, bad := range []string{"true\n1 0\n0 -\n1 12\nextra\n", "true\n4 0\n0 -\n1 12\n", "false\n0 -\n0 0\n1 3\n", "true\n1 NaN\n0 -\n1 11\n", "yes\n1 3\n1 12\n1 23\n"} {
		if _, err := parseDiagnostic(bad); err == nil {
			t.Fatal("invalid diagnostic accepted")
		}
	}
	if _, err := parseDNS("1 30 external.example.org"); err == nil {
		t.Fatal("raw DNS reply")
	}
	data, _ := json.Marshal(report)
	if strings.Contains(string(data), "example") || strings.Contains(string(data), "1.1.1.1") {
		t.Fatal("raw destination")
	}
}
