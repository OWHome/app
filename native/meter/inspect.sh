network_up() {
 [ "$(ubus call network.interface.lan status | jsonfilter -e '@.up')" = true ] &&
 [ "$(ubus call network.interface.wan status | jsonfilter -e '@.up')" = true ] &&
 nslookup -type=A -retry=1 -timeout=3 localhost 127.0.0.1 2>/dev/null | grep -q '^Address: 127\.0\.0\.1$'
}
gateway_ok() {
 gw=$(ip -4 route show default 2>/dev/null | awk '$2=="via"{print $3;exit}')
 case "$gw" in ''|*[!0-9.]*) return 1;; esac
 ping -c 1 -W 2 "$gw" >/dev/null 2>&1
}
compatible() {
 [ "$(id -u)" = 0 ] && [ "$(ubus call system board | jsonfilter -e '@.release.version')" = 25.12.7 ] || return 1
 for tool in nft awk uci flock setsid readlink sha256sum ubus jsonfilter nslookup tail cut sync; do
  command -v "$tool" >/dev/null 2>&1 || return 1
 done
 identify && network_up
}
installed() {
 owned || return 1
 installed_hash=$(hash_file "$root/boot") || return 1
 case "$installed_hash" in
  "$hardware_hash") :;;
  "$standard_hash"|"$legacy_hash") our_table || vacant || return 1;;
  *) return 1;;
 esac
}
offer() {
 suffix=
 if [ "$action" != remove ] && { [ "$1" = off ] || [ "$action" = restart ]; }; then
  if [ "${installed_hash:-}" = "$hardware_hash" ] || wan_accelerated; then
   command -v ethtool >/dev/null || { echo ethtool; return; }
   hardware_sample || { echo offload; return; }
   suffix=" $port $profile"
  elif [ "$1" = off ] && ! make_table -c; then
   echo unsupportedMeter
   return
  fi
 fi
 printf '%s %s %s%s\n' "$1" "$lan" "$2" "$suffix"
}
assess() {
 if ! absent "$ctl" && ! private_dir "$ctl"; then echo conflict; return; fi
 for pending in /tmp/openwrt-home-*/pending; do
  if ! absent "$pending"; then echo pending; return; fi
 done
 if ! absent "$build"; then echo conflict; return; fi
 if ! compatible; then echo unsupportedMeter; return; fi
 if ! absent "$root"; then
  if ! installed; then echo conflict; return; fi
  offer on "$(hash_file "$root/id")"
  return
 fi
 if ! absent "$link" || ! vacant; then echo conflict; return; fi
 if [ "$action" = verify ]; then echo removed; return; fi
 if [ "$(date +%s)" -lt 1700000000 ]; then echo clock; return; fi
 if ! df -kP /overlay /tmp | awk '$NF=="/overlay" && $4>=512 {a=1} $NF=="/tmp" && $4>=2048 {b=1} END{exit !(a&&b)}' ||
    ! awk '/^MemAvailable:/{ok=$2>=16384} END{exit !ok}' /proc/meminfo; then echo space; return; fi
 offer off none
}
