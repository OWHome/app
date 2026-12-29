lock
[ "$(cat "$ctl/pending")" = "$tx" ] && [ "$(hash_file "$ctl/trial")" = "$expected" ] || exit 31
compatible && (absent "$ctl/gateway" || gateway_ok) || exit 31
if [ "$action" = install ]; then
 absent "$root" && absent "$link" && absent "$build" && regular "$ctl/counts" || exit 31
 if [ "$hardware" = 1 ]; then
  hardware_sample && [ "$before" = "off $lan none $port $profile" ] && vacant || exit 31
  awk -v id="$idx" -v rx="$wan_rx" -v tx="$wan_tx" '
   NR==1 && $6==id {same=1}
   NR==2 && $1=="WAN" && $2+0<=rx+0 && $3+0<=tx+0 {ok=1}
   END {exit !(same && ok)}
  ' "$ctl/counts" || exit 31
 else
  [ "$before" = "off $lan none" ] && our_table && ! wan_accelerated || exit 31
 fi
 mkdir -m 700 "$build"
 printf '%s\n' "$marker" >"$build/owner"
 printf '%s\n' "$tx" >"$build/id"
 cp "$ctl/counts" "$build/counts"
 cp "$ctl/trial" "$build/boot"
 chmod 700 "$build/boot"
 sync
 mv "$build" "$root"
 ln -s "$root/boot" "$link"
 start_worker
else
 installed && [ "$before" = "$(offer on "$(hash_file "$root/id")")" ] || exit 31
 if [ "$action" = remove ]; then
  if [ "$installed_hash" != "$hardware_hash" ] && our_table; then nft delete table netdev owh_meter; fi
  clear_data
  rm -f "$link" "$root/boot" "$root/owner" "$root/id" "$root/counts" "$root/.next"
  rmdir "$root"
 else
  if [ "$installed_hash" != "$expected" ]; then
   cp "$ctl/trial" "$root/.next"
   chmod 700 "$root/.next"
   if [ "$hardware" = 1 ] && our_table; then nft delete table netdev owh_meter; fi
   mv -f "$root/.next" "$root/boot"
  fi
  start_worker
 fi
fi
sync
finish_trial
printf '%s\n' committed >"$ctl/result"
echo confirmed
