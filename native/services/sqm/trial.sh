lock
[ "$(assess)" = "$before" ] && identify || exit 31
if [ "$action" = apply ]; then
 exclusive || { echo conflict; exit 0; }
 offload_clear || { echo offload; exit 0; }
 resources || { echo resources; exit 0; }
fi
finish
#OWH_TRIAL
[ "$(hash_file "$ctl/trial")" = "$expected" ] || exit 31
if gateway_ok; then touch "$ctl/gateway"; fi
case "$before" in "active "*) touch "$ctl/was_active";; esac
setsid sh "$ctl/trial" watch "$tx" "$wan" </dev/null >/dev/null 2>&1 9>&- &
sleep 1
[ "$(cat "$ctl/armed" 2>/dev/null || :)" = "$tx" ] || exit 32
printf '%s\n' "$tx" >"$ctl/pending"
setsid sh "$ctl/trial" change "$tx" "$wan" "$action" "$down" "$up" "$overhead" </dev/null >/dev/null 2>&1 &
wait "$!"
[ "$(cat "$ctl/done" 2>/dev/null || :)" = "$tx" ] || exit 32
echo trial
