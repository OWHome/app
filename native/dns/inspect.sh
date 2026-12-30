# Read-only capability and ownership checks, repeated with a lock at staging.
healthy() {
 [ "$(ubus call network.interface.lan status 2>/dev/null | jsonfilter -e '@.up')" = true ] &&
 [ "$(ubus call network.interface.wan status 2>/dev/null | jsonfilter -e '@.up')" = true ] &&
 pidof dnsmasq >/dev/null &&
 nslookup localhost 127.0.0.1 2>/dev/null | grep -q '^Address: 127\.0\.0\.1$'
}
verify_gateway() {
 gw=$(ip -4 route show default 2>/dev/null | awk '$2=="via"{print $3;exit}')
 case "$gw" in ''|*[!0-9.]*) return 1;; esac
 ping -c 1 -W 2 "$gw" >/dev/null 2>&1
}
compatible() {
 [ "$(id -u)" = 0 ] || return 1
 for bin in awk sync flock setsid dnsmasq mktemp readlink nslookup sha256sum uci ubus jsonfilter; do
  command -v "$bin" >/dev/null || return 1
 done
 [ -x /etc/rc.d/S19dnsmasq ] && [ -x /etc/init.d/dnsmasq ] || return 1
 identify && [ -d "$dir" ] && grep -Fxq "conf-dir=$dir" "$main" || return 1
 # One procd instance can have both resolver and DHCP helper processes.
 [ "$(ubus call service list '{"name":"dnsmasq"}' | jsonfilter -e '@.dnsmasq.instances.*.running')" = true ] || return 1
 healthy
}
known_boot() {
 # Exact SHA-256 of the 0.3.6 and 0.3.7–0.3.10 boot scripts.
 case "$(hash_file "$root/boot")" in
  "$boot_hash"|7665db6fe733a544bced8d589432cdd2c15b3ed871dd93024cf10fe2307049f6) return 0;;
  0cc3b2f7d2f8d75471ad61c15ee78f9ae42dc2002c14aff6971966a2f7136fce) return 0;;
  *) return 1;;
 esac
}
foreign() {
 # Treat variants of third-party filtering, resolver and route managers as
 # potential owners as well. Never start, stop or source their init scripts.
 for script in /etc/init.d/*; do
  [ -x "$script" ] || continue
  case "${script##*/}" in
   adblock*|smartdns*|unbound*|https-dns-proxy*|podkop*|*-box|nosok|homenet|openclash*|passwall*|mosdns*|banip*) return 0;;
  esac
 done
 if grep -Eq '^[[:space:]]*(address|conf-dir|conf-file|local|server|addn-hosts)=' /etc/dnsmasq.conf 2>/dev/null; then return 0; fi
 [ -z "$(ls -A "$dir" | grep -vx '90-openwrt-home.conf' || :)" ] || return 0
 if absent "$root"; then
  absent "$link" && absent "$live" || return 0
 else
  owned && known_boot || return 0
  regular "$root/current" && [ "$(hash_file "$live")" = "$(hash_file "$root/current")" ] || return 0
  if ! absent "$root/previous"; then regular "$root/previous" || return 0; fi
  [ -z "$(ls -A "$root" | grep -Ev '^(owner|boot|current|previous)$' || :)" ] || return 0
 fi
 return 1
}
assess() {
 reason=ok
 if ! absent "$ctl" && ! private_dir "$ctl"; then reason=conflict
 elif [ -f "$ctl/pending" ]; then reason=pending
 elif ! compatible; then reason=unsupportedDNS
 elif foreign; then reason=conflict
 fi
}
report() {
 assess
 printf 'reason\t%s\n' "$reason"
 printf 'firmware\t%s\n' "$(ubus call system board | jsonfilter -e '@.release.version')"
 for fs in /overlay /tmp; do
  df -kP "$fs" 2>/dev/null | awk -v key="${fs#/}" 'NR==2 && $NF==("/" key) {print key "\t" $4}'
 done
 awk '/^MemAvailable:/{print "ram\t"$2}' /proc/meminfo
 if private_dir "$ctl" && regular "$ctl/result"; then printf 'result\t%s\n' "$(cat "$ctl/result")"; fi
 if [ "$reason" = ok ]; then
  printf 'id\t%s\n' "$cfg"
  if regular "$ctl/check"; then awk 'NF==2{print "checked\t"$1"\nissue\t"$2}' "$ctl/check"; fi
  if regular "$root/previous"; then printf 'previous\t%s\n' "$(hash_file "$root/previous")"; fi
  if regular "$root/current"; then printf 'current\t%s\n' "$(hash_file "$root/current")"; cat "$root/current"; fi
 fi
 echo done
}
