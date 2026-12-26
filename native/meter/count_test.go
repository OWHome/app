package meter

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const sampleMAC = "02:00:00:00:01:02"

func sample(t *testing.T, old, day, boot string, now, idx, rx, tx, down, up int) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "prev")
	if err := os.WriteFile(file, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf("WAN %d %d\n", rx, tx)
	if down >= 0 {
		input += fmt.Sprintf("set up {\n elements = { %s counter packets 2 bytes %d, 02:00:00:00:01:04 counter packets 1 bytes 8 }\n}\nset down {\n elements = { %s counter packets 3 bytes %d }\n}\n", sampleMAC, up, sampleMAC, down)
	}
	cmd := exec.Command("awk", "-v", "day="+day, "-v", fmt.Sprint("now=", now), "-v", "boot="+boot, "-v", fmt.Sprint("idx=", idx), "-f", "count.awk", file, "-")
	cmd.Stdin = strings.NewReader(input)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	return string(out)
}
func row(t *testing.T, out, key, expected string) {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, key+" ") {
			fields := strings.Fields(line)
			if len(fields) < 7 || strings.Join(fields[3:7], " ") != expected {
				t.Errorf("%s: expected %q, got %q", key, expected, line)
			}
			return
		}
	}
	t.Fatalf("no row for %s", key)
}
func TestSamplingCalendarAndReset(t *testing.T) {
	start := sample(t, "", "20270130", "aaa", 100, 11, 1000000000, 6000, 70, 30)
	row(t, start, "WAN", "0 0 0 0")
	row(t, start, sampleMAC, "70 30 70 30")
	next := sample(t, start, "20270130", "aaa", 130, 11, 1000000450, 6100, 100, 50)
	row(t, next, "WAN", "450 100 450 100")
	row(t, next, sampleMAC, "100 50 100 50")
	row(t, next, "02:00:00:00:01:04", "0 8 0 8")
	day := sample(t, next, "20270131", "aaa", 160, 11, 1000000480, 6120, 105, 55)
	row(t, day, "WAN", "30 20 480 120")
	row(t, day, sampleMAC, "5 5 105 55")
	reset := sample(t, day, "20270131", "aaa", 190, 12, 100, 23, 2, 1)
	row(t, reset, "WAN", "130 43 580 143")
	row(t, reset, sampleMAC, "7 6 107 56")
	restart := sample(t, reset, "20270131", "bbb", 220, 12, 120, 40, -1, 0)
	row(t, restart, "WAN", "250 83 700 183")
	row(t, restart, sampleMAC, "7 6 107 56")
	month := sample(t, restart, "20270201", "bbb", 250, 12, 124, 43, 15, 12)
	row(t, month, "WAN", "4 3 4 3")
	row(t, month, sampleMAC, "15 12 15 12")
}
func TestLargeCountersDoNotLosePrecision(t *testing.T) {
	raw := sample(t, "", "20270101", "a", 50, 4, 2700000000000, 2600000000000, 1800999888777, 1099000001234)
	next := sample(t, raw, "20270101", "a", 80, 4, 2700000000301, 2600000000008, 1800999888779, 1099000001237)
	row(t, next, "WAN", "301 8 301 8")
	row(t, next, sampleMAC, "1800999888779 1099000001237 1800999888779 1099000001237")
}
