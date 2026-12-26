lock
[ "$(cat "$ctl/pending")" = "$tx" ] && [ "$(hash_file "$ctl/trial")" = "$expected" ] || exit 31
compatible && (absent "$ctl/gateway" || gateway_ok) || exit 31
[ "$(echo "$before" | cut -d' ' -f2)" = "$wan" ] || exit 31
case "$before" in
 "ready "*) absent "$root" && absent "$build" && absent "$link" || exit 31;;
 *) owned && [ "$(hash_file "$root/boot")" = "$expected" ] && [ "$(hash_file "$root/settings")" = "${before##* }" ] || exit 31;;
esac
if [ "$action" = remove ]; then
 vacant || exit 31
 rm -f "$link" "$root/owner" "$root/hook" "$root/settings" "$root/.next" "$root/boot" "$ctl/ifb"
 rmdir "$root"
else
 ours && offload_clear || exit 31
 cat /sys/class/net/owhifb/ifindex >"$ctl/ifb"
 dest="$root"
 if absent "$root"; then
  dest="$build"
  mkdir -m 700 "$dest"
  printf '%s\n' "$marker" >"$dest/owner"
  printf '%s\n' "$hook" >"$dest/hook"
  cp "$ctl/trial" "$dest/boot"
  chmod 700 "$dest/boot" "$dest/hook"
 fi
 printf '%s %s %s %s\n' "$wan" "$down" "$up" "$overhead" >"$dest/.next"
 sync
 mv "$dest/.next" "$dest/settings"
 if [ "$dest" = "$build" ]; then
  mv "$build" "$root"
  ln -s "$root/hook" "$link"
 fi
fi
sync
finish
echo confirmed
