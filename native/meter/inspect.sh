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
assess() {
 if ! absent "$ctl" && ! private_dir "$ctl"; then echo conflict; return; fi
 for pending in /tmp/openwrt-home-*/pending; do
  if ! absent "$pending"; then echo pending; return; fi
 done
 if ! absent "$build"; then echo conflict; return; fi
 if ! compatible; then echo unsupportedMeter; return; fi
 if ! absent "$root"; then
  if ! owned || [ "$(hash_file "$root/boot")" != "$expected" ] || ! (our_table || vacant); then echo conflict; return; fi
  printf 'on %s %s\n' "$lan" "$(hash_file "$root/id")"
  return
 fi
 if ! absent "$link" || ! vacant; then echo conflict; return; fi
 if [ "$(date +%s)" -lt 1700000000 ]; then echo clock; return; fi
 for key in flow_offloading_hw flow_offloading; do
  case "$(uci -q get "firewall.@defaults[0].$key" || :)" in ''|0|off|false) :;; *) echo offload; return;; esac
 done
 if nft list ruleset | grep -Eq 'flowtable|flow (add|offload)'; then echo offload; return; fi
 if ! df -kP /overlay /tmp | awk '$NF=="/overlay" && $4>=512 {a=1} $NF=="/tmp" && $4>=2048 {b=1} END{exit !(a&&b)}' ||
    ! awk '/^MemAvailable:/{ok=$2>=16384} END{exit !ok}' /proc/meminfo; then echo space; return; fi
 if ! make_table -c; then echo unsupportedMeter; return; fi
 printf 'off %s none\n' "$lan"
}
