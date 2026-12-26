set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C GOMAXPROCS=1 GOMEMLIMIT=24MiB
root=/etc/openwrt-home-mobile
ctl=/tmp/openwrt-home-mobile
service=/etc/init.d/openwrt-home-mobile
link=/etc/rc.d/S98openwrt-home-mobile
absent() { [ ! -e "$1" ] && [ ! -L "$1" ]; }
regular() { [ -f "$1" ] && [ ! -L "$1" ]; }
private_dir() {
 [ -d "$1" ] && [ ! -L "$1" ] &&
 [ "$(ls -nd "$1" | awk '{print $1 ":" $3}')" = drwx------:0 ]
}
hash_file() { regular "$1" && sha256sum "$1" | cut -d' ' -f1; }
ours() {
 private_dir "$root" && regular "$root/owner" && [ "$(cat "$root/owner")" = 'OpenWrt Home mobile v1' ] &&
 [ -z "$(ls -A "$root" | grep -Ev '^(panel|config|owner|empty|session)$' || :)" ] &&
 private_dir "$root/empty" && [ -z "$(ls -A "$root/empty")" ] &&
 [ -L "$link" ] && [ "$(readlink "$link")" = "$service" ] &&
 [ "$(hash_file "$service")" = "$startup" ] && [ "$(hash_file "$root/panel")" = "$expected" ] &&
 regular "$root/config" && [ "$(ls -nd "$root/config" | awk '{print $1 ":" $3}')" = -rw-------:0 ]
}
check() {
 if [ "$(id -u)" != 0 ] || [ "$(uname -m)" != aarch64 ] ||
    [ "$(ubus call system board | jsonfilter -e '@.release.version')" != 25.12.7 ]; then echo unsupportedMobile; return; fi
 if ! absent "$ctl" && ! private_dir "$ctl"; then echo conflict; return; fi
 if ! absent "$root"; then
  if ours; then echo installed; else echo conflict; fi
  return
 fi
 if ! absent "$link" || ! absent "$service" || ! absent /etc/init.d/netcenter; then echo conflict; return; fi
 for tool in sha256sum gzip flock setsid ip; do
  if ! command -v "$tool" >/dev/null; then echo unsupportedMobile; return; fi
 done
 if [ ! -x /sbin/procd ]; then echo unsupportedMobile; return; fi
 if ! df -kP /overlay /tmp | awk '$NF=="/overlay" && $4>=16384 {a=1} $NF=="/tmp" && $4>=16384 {b=1} END{exit !(a&&b)}' ||
    ! awk '/^MemAvailable:/{ok=$2>=65536} END{exit !ok}' /proc/meminfo; then echo space; return; fi
 if awk '$2 ~ /:6F1B$/ && $4=="0A"{used=1} END{exit !used}' /proc/net/tcp /proc/net/tcp6 2>/dev/null; then echo conflict; return; fi
 echo available
}
location() {
 lan=$(ubus call network.interface.lan status | jsonfilter -e '@.l3_device')
 wan=$(ubus call network.interface.wan status | jsonfilter -e '@.l3_device')
 case "$lan" in ''|[.-]*|*[!0-9a-zA-Z_.-]*) return 1;; esac
 [ -n "$wan" ] && [ "$wan" != "$lan" ] && [ -d "/sys/class/net/$lan/bridge" ] || return 1
 prefix=$(ip -4 addr show dev "$lan" | awk '$1=="inet" {addr=$2;n++} END{if(n==1)print addr}')
 port=$(printf '%s\n' "${SSH_CONNECTION:-}" | awk 'NF==4{print $4}')
 printf 'ok %s %s %s\n' "$lan" "$prefix" "$port"
}
