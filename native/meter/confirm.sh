lock
[ "$(cat "$ctl/pending")" = "$tx" ] && [ "$(hash_file "$ctl/trial")" = "$expected" ] || exit 31
compatible && (absent "$ctl/gateway" || gateway_ok) || exit 31
if [ "$action" = install ]; then
 [ "$before" = "off $lan none" ] && absent "$root" && absent "$link" && absent "$build" && our_table && regular "$ctl/counts" || exit 31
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
 owned && [ "$(hash_file "$root/boot")" = "$expected" ] && [ "$before" = "on $lan $(hash_file "$root/id")" ] || exit 31
 if [ "$action" = remove ]; then
  if our_table; then nft delete table netdev owh_meter; else vacant || exit 31; fi
  clear_data
  rm -f "$link" "$root/boot" "$root/owner" "$root/id" "$root/counts" "$root/.next"
  rmdir "$root"
 else
  start_worker
 fi
fi
sync
finish_trial
printf '%s\n' committed >"$ctl/result"
echo confirmed
