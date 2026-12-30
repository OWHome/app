#!/bin/sh
# OpenWrt Home DNS v1. The committed generation is the only one read at boot.
# Trials and watchdog records are deliberately kept in tmpfs.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
root=/etc/openwrt-home-dns
link=/etc/rc.d/S18openwrt-home-dns
ctl=/tmp/openwrt-home-dns
marker='OpenWrt Home DNS v1'

private_dir() {
 [ -d "$1" ] && [ ! -L "$1" ] && [ "$(ls -nd "$1" | awk '{print $1 ":" $3}')" = drwx------:0 ]
}
regular() { [ -f "$1" ] && [ ! -L "$1" ]; }
absent() { [ ! -e "$1" ] && [ ! -L "$1" ]; }
hash_file() {
 if absent "$1"; then echo none
 elif regular "$1"; then sha256sum "$1" | awk '{print $1}'
 else echo foreign; fi
}
identify() {
 cfg=$(uci -q -X show dhcp | awk -F'[.=]' '$1=="dhcp" && NF==3 && $3=="dnsmasq"{print $2}')
 case "$cfg" in ''|*[!0-9A-Za-z_]*) return 1;; esac
 [ -z "$(uci -q get "dhcp.$cfg.confdir" || :)" ] || return 1
 dir="/tmp/dnsmasq.$cfg.d"
 live="$dir/90-openwrt-home.conf"
 main="/var/etc/dnsmasq.conf.$cfg"
 [ ! -L "$dir" ] && [ ! -L "$live" ]
}
owned() {
 private_dir "$root" && regular "$root/owner" && [ "$(cat "$root/owner")" = "$marker" ] &&
 regular "$root/boot" && [ -L "$link" ] && [ "$(readlink "$link")" = "$root/boot" ]
}
locked() {
 if absent "$ctl"; then mkdir -m 700 "$ctl"; fi
 private_dir "$ctl" || exit 32
 exec 9>"$ctl/lock"
 flock -x 9
}
place() {
 if [ -f "$1" ]; then
  regular "$1" || return 1
  cp "$1" "$ctl/fragment"
  chmod 600 "$ctl/fragment"
  mv -f "$ctl/fragment" "$live"
 else
  rm -f "$live"
 fi
}
restart_dns() {
 /etc/init.d/dnsmasq restart </dev/null >/dev/null 2>&1 9>&-
}
clear_trial() {
 rm -f "$ctl/fetched" "$ctl/pending" "$ctl/candidate" "$ctl/armed" "$ctl/staged" "$ctl/ping" "$ctl/watch"
}
# Only named files owned by this version are removed. A foreign file is never swept.
uninstall() {
 owned || return 1
 rm -f "$ctl/check"
 rm -f "$link" "$root/current" "$root/previous" "$root/boot" "$root/owner" "$root/.next" "$root/.backup"
 rmdir "$root"
}
rollback() {
 [ "$(cat "$ctl/pending" 2>/dev/null || :)" = "$1" ] || return 0
 (absent "$root" || owned) && identify || return 1
 now=$(hash_file "$live")
 [ "$now" = "$(hash_file "$ctl/candidate")" ] || [ "$now" = "$(hash_file "$root/current")" ] || return 1
 place "$root/current"
 restart_dns
 clear_trial
 if owned && absent "$root/current"; then uninstall; fi
 printf '%s\n' reverted >"$ctl/result"
}
# OWH_INSPECT
# OWH_SOURCES
# OWH_STAGE
# OWH_CONFIRM
case "${1:-}" in
 boot|start)
  owned && identify || exit 1
  locked
  if absent "$root/current"; then uninstall; exit 0; fi
  regular "$root/current" && absent "$live" || exit 1
  if absent "$dir"; then mkdir -m 755 "$dir"; fi
  dnsmasq --test -C "$root/current" >/dev/null 2>&1
  place "$root/current"
  start_scheduler
  exit 0;;
 schedule)
  private_dir "$ctl" || exit 1
  # A sleeping scheduler from an older boot script still holds its own lock.
  generation=$(hash_file "$root/boot")
  exec 8>"$ctl/scheduler.$generation.lock"
  flock -n 8 || exit 0
  while owned && regular "$root/current" && scheduled && [ "$(hash_file "$root/boot")" = "$generation" ]; do
   if due; then sh "$root/boot" daily 8>&- || record_check verify; fi
   sleep 300
  done
  exit 0;;
 daily) daily; exit 0;;
 watch)
  private_dir "$ctl" || exit 1
  printf '%s\n' "$2" >"$ctl/armed"
  sleep 40
  locked
  rollback "$2"
  exit 0;;
esac
