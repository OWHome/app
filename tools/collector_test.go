package tools

import (
	"os/exec"
	"strings"
	"testing"
)

func TestRadioDriverOutputStaysInLiveScope(t *testing.T) {
	base := strings.Index(aggregate, "# Compare active")
	end := strings.Index(aggregate, "cpu()")
	if base < 0 || end <= base {
		t.Fatal("missing radio collection")
	}
	driver := `
set -eu
iw(){
 case "$*" in
 'dev') printf 'Interface radio0\n type AP\nInterface radio1\n type AP\n';;
 'dev radio0 info'|'dev radio1 info') echo ' channel 36 (5180 MHz), width: 80 MHz';;
 'dev radio0 station dump')
 cat <<'DATA'
Station 02:00:00:00:01:02 (on radio0)
  signal:   -51 dBm
  rx bitrate:   433.3 MBit/s
  tx bitrate:   866.7 MBit/s
DATA
 ;;
 'dev radio0 scan dump')
 printf 'BSS 02:00:00:00:00:04\n freq: 5200\n SSID: PrivateName\nBSS 02:00:00:00:00:06\n freq: 5200\n';;
 'dev radio1 station dump') printf 'Station 02:00:00:00:01:04 (on radio1)\n signal: -71 dBm\n';;
 'dev radio1 scan dump') :;;
 *'scan'*)echo 'ACTIVE_SCAN' >&2;exit 1;;
 esac
}
`
	for _, live := range []string{"0", "1"} {
		cmd := exec.Command("sh", "-s")
		cmd.Stdin = strings.NewReader(driver + "\nlive=" + live + "\n" + aggregate[base:end])
		raw, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		if strings.Contains(s, "ACTIVE_SCAN") || strings.Contains(s, "PrivateName") || strings.Contains(s, "02:00:00:00:00:04") {
			t.Fatal("active scan or neighbour identity")
		}
		if live == "0" && len(raw) > 0 {
			t.Fatal("snapshot includes stations")
		}
		if live == "1" && (!strings.Contains(s, "channel\t0 5200 2\n") || !strings.Contains(s, "station\t02:00:00:00:01:02 5180 -51 433.3 866.7 0\n") || !strings.Contains(s, "station\t02:00:00:00:01:04 5180 -71 - - 1\n")) {
			t.Fatal("missing station, bitrate or cached counts")
		}
	}
}
