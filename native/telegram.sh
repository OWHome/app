set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C GOMEMLIMIT=20MiB GOMAXPROCS=1
root=/etc/openwrt-home-telegram
ctl=/tmp/openwrt-home-telegram
service=/etc/init.d/openwrt-home-telegram
link=/etc/rc.d/S98openwrt-home-telegram
absent() { [ ! -e "$1" ] && [ ! -L "$1" ]; }
regular() { [ -f "$1" ] && [ ! -L "$1" ]; }
private_dir() {
 [ -d "$1" ] && [ ! -L "$1" ] &&
 [ "$(ls -nd "$1" | awk '{print $1 ":" $3}')" = drwx------:0 ]
}
hash_file() { regular "$1" && sha256sum "$1" | cut -d' ' -f1; }
ours() {
 private_dir "$root" && regular "$root/owner" && [ "$(cat "$root/owner")" = 'OpenWrt Home alerts v1' ] &&
 [ -z "$(ls -A "$root" | grep -Ev '^(notify|config|owner)$' || :)" ] &&
 [ -L "$link" ] && [ "$(readlink "$link")" = "$service" ] &&
 [ "$(hash_file "$service")" = "$startup" ] && [ "$(hash_file "$root/notify")" = "$expected" ] &&
 regular "$root/config" && [ "$(ls -nd "$root/config" | awk '{print $1 ":" $3}')" = -rw-------:0 ]
}
check() {
 if [ "$(id -u)" != 0 ] || [ "$(uname -m)" != aarch64 ] ||
    [ "$(ubus call system board | jsonfilter -e '@.release.version')" != 25.12.7 ]; then echo unsupportedTelegram; return; fi
 if ! absent "$ctl" && ! private_dir "$ctl"; then echo conflict; return; fi
 if ! absent "$root"; then
  if ours; then echo installed
  elif ! private_dir "$root" || ! regular "$root/owner" || [ "$(cat "$root/owner")" != 'OpenWrt Home alerts v1' ]; then echo notifierOwner
  elif [ ! -L "$link" ] || [ "$(readlink "$link")" != "$service" ] || [ "$(hash_file "$service")" != "$startup" ]; then echo notifierStartup
  elif [ "$(hash_file "$root/notify")" != "$expected" ]; then echo notifierVersion
  else echo notifierFile; fi
  return
 fi
 if ! absent "$link" || ! absent "$service"; then echo conflict; return; fi
 for tool in sha256sum gzip flock mktemp setsid; do
  if ! command -v "$tool" >/dev/null; then echo unsupportedTelegram; return; fi
 done
 if [ ! -s /etc/ssl/certs/ca-certificates.crt ] || [ ! -x /sbin/procd ]; then echo unsupportedTelegram; return; fi
 if ! df -kP /overlay /tmp | awk '$NF=="/overlay" && $4>=12288 {a=1} $NF=="/tmp" && $4>=12288 {b=1} END{exit !(a&&b)}' ||
    ! awk '/^MemAvailable:/{ok=$2>=49152} END{exit !ok}' /proc/meminfo; then echo space; return; fi
 echo available
}
