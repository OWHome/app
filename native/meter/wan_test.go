package meter

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHardwareCounterPairs(t *testing.T) {
	for _, tc := range []struct{ name, kind, stats, want string }{
		{"NX32U MT7531", "port", "rx_bytes: 1024\ntx_bytes: 32\n TxBytes: 8000000000\n RxBytes: 30000000001", "mt7530 30000000001 8000000000"},
		{"MAC", "mac", "eth-mac-OctetsTransmittedOK: 500\neth-mac-OctetsReceivedOK: 400", "mac 400 500"},
		{"QCA", "port", "RxGoodByte: 40\nRxBadByte: 24\nTxByte: 50", "qca8k 40 50"},
		{"Marvell", "port", "out_octets: 1\nin_good_octets: 22", "mv88e6xxx 22 1"},
		{"MTK GMAC", "mtk", "rx_bytes: 8\ntx_bytes: 6", "mtk 8 6"},
		{"software only", "port", "rx_bytes: 1\ntx_bytes: 2", ""},
		{"mixed", "port", "RxBytes: 42\nTxByte: 43", ""},
		{"multiple", "port", "RxBytes: 9\nTxBytes: 10\nRxGoodByte: 9\nTxByte: 10", ""},
		{"duplicate", "port", "RxBytes: 9\nRxBytes: 10\nTxBytes: 11", ""},
		{"negative", "port", "RxBytes: -1\nTxBytes: 1", ""},
		{"overflow", "port", "RxBytes: 18446744073709551615\nTxBytes: 1", ""},
		{"inactive", "port", "RxBytes: 0\nTxBytes: 0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.Command("sh", "-c", wan+"\nwan_pair "+tc.kind)
			cmd.Stdin = strings.NewReader(tc.stats + "\n")
			out, err := cmd.CombinedOutput()
			if (err != nil) != (tc.want == "") || strings.TrimSpace(string(out)) != tc.want {
				t.Fatalf("got %q (%v), want %q", out, err, tc.want)
			}
		})
	}
}

func TestPPPoEUsesDedicatedDeviceAndPinsCounterFamily(t *testing.T) {
	base := t.TempDir()
	dir := filepath.Join(base, "wan")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{"type": "1\n", "ifindex": "5\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	script := strings.ReplaceAll(wan, "/sys/class/net", "$base") + `
jsonfilter() {
 case "$2" in
  @.device) echo "$device";;
  @.proto) echo pppoe;;
 esac
}
ethtool() {
 [ "$*" = "-S wan" ] || return 1
 printf 'rx_bytes: 30\ntx_bytes: 4\nRxBytes: 30000\nTxBytes: 4000\n'
}
device=wan
wan_probe '{}' pppoe-wan
[ "$port:$port_idx:$profile:$wan_rx:$wan_tx" = "wan:5:mt7530:30000:4000" ]
wan_read "$profile"
if wan_read qca8k; then exit 1; fi
mkdir "$base/wan/upper_iptv"
if wan_probe '{}' pppoe-wan; then exit 1; fi
device='../wan'
if wan_probe '{}' pppoe-wan; then exit 1; fi
`
	cmd := exec.Command("sh", "-eu", "-c", script)
	cmd.Env = append(os.Environ(), "base="+base)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
}
