lock
[ "$(assess)" = "$before" ] || exit 31
identify || exit 31
rm -f "$ctl/gateway" "$ctl/armed" "$ctl/result"
#OWH_TRIAL
[ "$(hash_file "$ctl/trial")" = "$expected" ] || exit 31
if gateway_ok; then touch "$ctl/gateway"; fi
setsid sh "$ctl/trial" watch "$tx" "$action" </dev/null >/dev/null 2>&1 9>&- &
sleep 1
[ "$(cat "$ctl/armed" 2>/dev/null || :)" = "$tx" ] || exit 32
printf '%s\n' "$tx" >"$ctl/pending"
if [ "$action" = install ]; then
 clear_data
 vacant && make_table && sample || exit 32
fi
echo trial
