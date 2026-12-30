prepare_trial() {
for pending in /tmp/openwrt-home-*/pending; do absent "$pending" || exit 36; done
assess
[ "$reason" = ok ] && [ "$cfg" = "$instance" ] || exit 36
[ "$(hash_file "$root/current")" = "$before" ] || exit 36
[ "$(hash_file "$root/previous")" = "$previous" ] || exit 36
[ "$(df -kP /overlay | awk 'NR==2 && $NF=="/overlay"{print $4}')" -ge "$required" ] || exit 37
rm -f "$ctl/fetched" "$ctl/candidate" "$ctl/armed" "$ctl/ping" "$ctl/result"
}
start_trial() {
[ "$(hash_file "$ctl/watch")" = "$boot_hash" ] || exit 36
[ "$(hash_file "$ctl/candidate")" = "$after" ] || exit 36
if [ "$after" != none ]; then
 # Restore starts from the validated local part and rebuilds subscriptions offline.
 build_sources
 if [ "$mode" = restore ]; then [ "$(hash_file "$root/previous")" = "$previous" ] || exit 36; fi
 after=$(hash_file "$ctl/candidate")
 if [ "$after" = "$before" ] && [ "$(hash_file "$root/boot")" = "$boot_hash" ]; then
  record_check ok
  clear_trial
  echo same
  exit 0
 fi
 check_candidate
fi
# Recheck competing operations after the downloads and before arming.
for pending in /tmp/openwrt-home-*/pending; do absent "$pending" || exit 36; done
printf '%s\n' "$after" >"$ctl/staged"
if verify_gateway; then touch "$ctl/ping"; fi
# Detached before the first change to the live resolver. No inherited SSH fds.
setsid sh "$ctl/watch" watch "$tx" </dev/null >/dev/null 2>&1 9>&- &
sleep 1
[ "$(cat "$ctl/armed" 2>/dev/null || :)" = "$tx" ] || exit 38
printf '%s\n' "$tx" > "$ctl/pending"
place "$ctl/candidate"
if ! dnsmasq --test -C "$main" >/dev/null 2>&1 || ! restart_dns; then
 rollback "$tx"
 exit 38
fi
echo trial
}
