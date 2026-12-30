# A second independently authenticated SSH connection runs this step.
confirm_trial() {
[ "$(cat "$ctl/pending" 2>/dev/null || :)" = "$tx" ] || exit 36
after=$(cat "$ctl/staged")
identify && [ "$cfg" = "$instance" ] || exit 36
[ "$(hash_file "$live")" = "$after" ] && [ "$(hash_file "$ctl/candidate")" = "$after" ] || exit 36
[ "$(hash_file "$root/current")" = "$before" ] && [ "$(hash_file "$root/previous")" = "$previous" ] || exit 36
if [ "$before" = none ]; then
 absent "$root" && absent "$link" || exit 36
else
 owned && known_boot || exit 36
fi
# Check the resolver of each managed generation before committing a DNS change.
services_synced() {
 for path in /etc/openwrt-home-*; do
  case "$path" in */openwrt-home-dns|*/openwrt-home-mobile|*/openwrt-home-sqm|*/openwrt-home-meter|*/openwrt-home-telegram|*/openwrt-home-notify|*/openwrt-home-phone-state) continue;; esac
  absent "$path" && continue
  private_dir "$path" && regular "$path/active" && regular "$path/owner" && regular "$path/boot" || return 1
  slot=$(cat "$path/active")
  case "$slot" in a|b) :;; *) return 1;; esac
  private_dir "$path/$slot" && regular "$path/$slot/enabled" || return 1
  case "$(cat "$path/$slot/enabled")" in off) continue;; on) :;; *) return 1;; esac
  canary="owh-$(echo "$after" | cut -c1-32).invalid"
  nslookup -type=A -retry=1 -timeout=1 "$canary" 127.0.0.1:21010 2>/dev/null | grep -q NXDOMAIN || return 1
 done
 return 0
}
verified() {
 services_synced || return 1
 healthy || return 1
 if [ -f "$ctl/ping" ]; then verify_gateway || return 1; fi
 if [ "$after" != none ]; then
  nslookup owh-check.invalid 127.0.0.1 2>/dev/null | grep -q '^Address: 192\.0\.2\.253$' || return 1
 fi
}
i=0
until verified; do
 i=$((i+1))
 if [ "$i" -ge 9 ]; then rollback "$tx"; exit 38; fi
 sleep 1
done
if [ "$after" = none ]; then
 uninstall
else
 if [ "$before" = none ]; then
  [ "$(hash_file "$ctl/watch")" = "$boot_hash" ] || exit 36
  temp=$(mktemp -d /etc/.owh-dns.XXXXXX)
  printf '%s\n' "$marker" >"$temp/owner"
  cp "$ctl/watch" "$temp/boot"
  chmod 700 "$temp/boot"
  cp "$ctl/candidate" "$temp/current"
  [ "$(hash_file "$temp/current")" = "$after" ] || exit 36
  sync
  mv "$temp" "$root"
  ln -s "$root/boot" "$link" || { rm -f "$root/boot" "$root/current" "$root/owner"; rmdir "$root"; exit 36; }
 else
  if [ "$(hash_file "$root/boot")" != "$boot_hash" ]; then
   [ "$(hash_file "$ctl/watch")" = "$boot_hash" ] || exit 36
   cp "$ctl/watch" "$root/.next"
   chmod 700 "$root/.next"
   mv -f "$root/.next" "$root/boot"
  fi
  # A script-only upgrade must not replace the previous rules with a duplicate.
  if [ "$after" != "$before" ]; then
   cp "$ctl/candidate" "$root/.next"
   cp "$root/current" "$root/.backup"
   [ "$(hash_file "$root/.next")" = "$after" ] && [ "$(hash_file "$root/.backup")" = "$before" ] || exit 36
   sync
   mv -f "$root/.backup" "$root/previous"
   mv -f "$root/.next" "$root/current"
  fi
 fi
fi
# Commit only after the new contents, renames and boot link are durable.
sync
if [ "$after" != none ]; then
 if [ "$mode" != apply ] || regular "$ctl/fetched" || ! regular "$ctl/check" || [ "$before" = none ]; then record_check ok; fi
 if [ "$mode" != daily ]; then start_scheduler; fi
fi
clear_trial
printf '%s\n' committed >"$ctl/result"
echo confirmed
}
