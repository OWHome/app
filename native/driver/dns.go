package driver

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// Both pinned adapters predate router-managed blocklists. Adapt only their
// reviewed DNS reader, after package verification. Existing installations are
// upgraded atomically on the next approved service change, before activation.
func largeDNS(r *Runtime) {
	const legacy = " || ++count>4608"
	if !strings.Contains(r.Boot, legacy) {
		return
	}
	previous := fmt.Sprintf("%x", sha256.Sum256([]byte(r.Boot)))
	r.Boot = strings.Replace(r.Boot, legacy, " || (bytes+=length($0)+1)>8388608", 1)
	r.Inspect = strings.Replace(r.Inspect, `[ "$(hash_file "$root/boot")" != "$boot_hash" ]`,
		`{ [ "$(hash_file "$root/boot")" != "$boot_hash" ] && [ "$(hash_file "$root/boot")" != "`+previous+`" ]; }`, 1)
	const arm = `printf '%s\n' "$tx" >"$ctl/pending"`
	upgrade := `
if [ "$before" != none ] && [ "$after" != none ] && [ "$(hash_file "$root/boot")" != "$boot_hash" ]; then
 [ "$(hash_file "$root/boot")" = "` + previous + `" ] || exit 37
 cp "$ctl/watch" "$root/.next"
 chmod 700 "$root/.next"
 [ "$(hash_file "$root/.next")" = "$boot_hash" ] || exit 37
 mv -f "$root/.next" "$root/boot"
 sync
fi`
	r.Stage = strings.Replace(r.Stage, arm, arm+upgrade, 1)
	// Removal can still be confirmed without writing another boot script.
	r.Confirm = strings.Replace(r.Confirm, `[ "$(hash_file "$root/boot")" = "$boot_hash" ]`,
		`{ [ "$(hash_file "$root/boot")" = "$boot_hash" ] || { [ "$after" = none ] && [ "$(hash_file "$root/boot")" = "`+previous+`" ]; }; }`, 1)
}
