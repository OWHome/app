net_ok() {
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
 for tool in apk ip ubus jsonfilter sha256sum uci nft setsid flock nslookup readlink sync; do
  command -v "$tool" >/dev/null 2>&1 || return 1
 done
 identify && net_ok
}
resources() {
 awk '/^MemAvailable:/{ok=$2>=32768} END{exit !ok}' /proc/meminfo || return 1
 if [ -r /sys/class/thermal/thermal_zone0/temp ]; then
  awk 'NR==1 && $1+0>=85000{exit 1}' /sys/class/thermal/thermal_zone0/temp || return 1
 fi
 { head -1 /proc/stat; sleep 1; head -1 /proc/stat; } |
  awk '$1=="cpu"{n=0; for(i=2;i<=9;i++) n+=$i; idle=$5+$6}
  NR==1{prev=n; p=idle} END{exit !(NR==2 && n>prev && (idle-p)*10>n-prev)}'
}
feeds() {
 key=/etc/apk/keys/openwrt-25.12.pem
 [ "$(hash_file "$key")" = 27d61d827d64ccf2f46dce5f52aec6279404d4a00686dafb22f52f3b4ee675f8 ] || return 1
 f=/etc/apk/repositories.d/distfeeds.list
 regular "$f" || return 1
 # Use exactly two official feeds. No third-party sources or fallback keyring.
 grep -E '^https://downloads\.openwrt\.org/releases/25\.12\.7/packages/[a-zA-Z0-9_+-]+/base/packages\.adb$' "$f" || return 1
 grep -E '^https://downloads\.openwrt\.org/releases/25\.12\.7/targets/[a-zA-Z0-9_-]+/[a-zA-Z0-9_-]+/kmods/[0-9.]+-[0-9]+-[a-f0-9]{32}/packages\.adb$' "$f"
}
components() {
 command -v tc >/dev/null && apk info -e kmod-ifb kmod-sched-core kmod-sched-cake >/dev/null 2>&1
}
assess() {
 if ! compatible; then echo unsupportedSQM; return; fi
 if ! absent "$ctl" && ! private_dir "$ctl"; then echo conflict; return; fi
 for pending in /tmp/openwrt-home-*/pending; do
  if ! absent "$pending"; then echo pending; return; fi
 done
 if ! absent "$build"; then echo conflict; return; fi
 if ! absent "$root"; then
  if ! owned || [ "$(hash_file "$root/boot")" != "$expected" ] || ! components; then echo conflict; return; fi
  read -r dev d u o <"$root/settings"
  if [ "$dev" != "$wan" ]; then echo conflict; return; fi
  if ours; then mode=active
  elif vacant; then mode=inactive
  else echo conflict; return; fi
  printf '%s %s %s %s %s %s\n' "$mode" "$wan" "$d" "$u" "$o" "$(hash_file "$root/settings")"
  return
 fi
 if ! absent "$link" || ! absent /sys/class/net/owhifb || ! exclusive; then echo conflict; return; fi
 if ! offload_clear; then echo offload; return; fi
 if ! df -kP /overlay /tmp | awk '$NF=="/overlay" && $4>=3072 {a=1} $NF=="/tmp" && $4>=6144 {b=1} END{exit !(a&&b)}'; then echo space; return; fi
 if ! awk '/^MemAvailable:/{ok=$2>=32768} END{exit !ok}' /proc/meminfo; then echo resources; return; fi
 if components; then
  if ! vacant; then echo conflict; return; fi
  printf 'ready %s 0 0 0 none\n' "$wan"
 else
  if command -v tc >/dev/null 2>&1 || apk info -e tc-tiny >/dev/null 2>&1; then echo conflict; return; fi
  if ! repo=$(feeds) || [ "$(printf '%s\n' "$repo" | wc -l)" -ne 2 ]; then echo feed; return; fi
  printf 'missing %s 0 0 0 %s\n' "$wan" "$(printf '%s\n' "$repo" | sha256sum | cut -d' ' -f1)"
 fi
}
