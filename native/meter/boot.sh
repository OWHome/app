#!/bin/sh
# OpenWrt Home meter v1. The table counts only. No verdicts or site data.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
root=/etc/openwrt-home-meter
ctl=/tmp/openwrt-home-meter
link=/etc/rc.d/S96openwrt-home-meter
build=/etc/.openwrt-home-meter.install
marker='OpenWrt Home meter v1'
hardware=0
#OWH_WAN
absent() { [ ! -e "$1" ] && [ ! -L "$1" ]; }
regular() { [ -f "$1" ] && [ ! -L "$1" ]; }
private_dir() {
 [ -d "$1" ] && [ ! -L "$1" ] &&
 [ "$(ls -nd "$1" | awk '{print $1 ":" $3}')" = drwx------:0 ]
}
hash_file() { regular "$1" && sha256sum "$1" | cut -d' ' -f1; }
lock() {
 if absent "$ctl"; then mkdir -m 700 "$ctl"; fi
 private_dir "$ctl" || exit 32
 exec 9>"$ctl/lock"
 flock -x 9
}
owned() {
 private_dir "$root" && regular "$root/owner" && [ "$(cat "$root/owner")" = "$marker" ] &&
 regular "$root/boot" && regular "$root/id" && [ -L "$link" ] && [ "$(readlink "$link")" = "$root/boot" ] &&
 [ -z "$(ls -A "$root" | grep -Ev '^(owner|id|boot|counts|\.next)$' || :)" ] &&
 (absent "$root/counts" || regular "$root/counts") && (absent "$root/.next" || regular "$root/.next")
}
identify() {
 lan=$(ubus call network.interface.lan status | jsonfilter -e '@.l3_device') || return 1
 wan_status=$(ubus call network.interface.wan status) || return 1
 wan=$(printf '%s\n' "$wan_status" | jsonfilter -e '@.l3_device') || return 1
 for dev in "$lan" "$wan"; do
  case "$dev" in ''|[.-]*|*[!0-9a-zA-Z_.-]*) return 1;; esac
  [ -r "/sys/class/net/$dev/ifindex" ] || return 1
 done
 [ "$lan" != "$wan" ] && [ -e "/sys/class/net/$lan/bridge" ]
}
hardware_sample() {
 wan_probe "$wan_status" "$wan" && [ "$port" != "$lan" ] || return 1
 # Never splice absolute values from different counters together.
 idx="hw:$port:$profile:$port_idx"
}
our_table() { nft list chain netdev owh_meter owh_meter_v1 >/dev/null 2>&1; }
vacant() { ! nft list table netdev owh_meter >/dev/null 2>&1; }
make_table() {
 nft "$@" -f - <<RULES
create table netdev owh_meter
table netdev owh_meter {
 chain owh_meter_v1 {}
 set up { type ether_addr; flags dynamic; size 512; counter; }
 set down { type ether_addr; flags dynamic; size 512; counter; }
 chain upload {
  type filter hook ingress device "$lan" priority 0; policy accept;
  ether type { ip, ip6 } ether daddr & 01:00:00:00:00:00 == 00:00:00:00:00:00 update @up { ether saddr counter }
 }
 chain download {
  type filter hook egress device "$lan" priority 0; policy accept;
  ether type { ip, ip6 } ether daddr & 01:00:00:00:00:00 == 00:00:00:00:00:00 update @down { ether daddr counter }
 }
}
RULES
}
checkpoint() {
 regular "$ctl/counts" && (absent "$root/.next" || regular "$root/.next") || return 1
 cp "$ctl/counts" "$root/.next" && mv -f "$root/.next" "$root/counts" || return 1
}
sample() {
 identify || return 1
 now=$(date +%s)
 [ "$now" -gt 1700000000 ] || return 1
 day=$(date +%Y%m%d)
 boot=$(cat /proc/sys/kernel/random/boot_id)
 if [ "$hardware" = 1 ]; then
  hardware_sample || return 1
  history_idx=$port_idx
 else
  if wan_accelerated; then return 1; fi
  our_table || return 1
  idx=$(cat "/sys/class/net/$wan/ifindex") || return 1
  history_idx=$idx
  base=/sys/class/net/$wan/statistics
  read -r wan_rx <"$base/rx_bytes" && read -r wan_tx <"$base/tx_bytes" || return 1
 fi
 old=/dev/null
 if regular "$ctl/counts"; then old="$ctl/counts"
 elif regular "$root/counts"; then old="$root/counts"; fi
 printf 'WAN %s %s\n' "$wan_rx" "$wan_tx" >"$ctl/raw" || return 1
 if [ "$hardware" = 0 ]; then
  nft list set netdev owh_meter up >>"$ctl/raw" && nft list set netdev owh_meter down >>"$ctl/raw" || return 1
 elif [ -f "$ctl/history" ] && [ "$(awk 'NR==1 {print $6; exit}' "$old")" != "$idx" ]; then
  : >"$ctl/history" || return 1
 fi
 awk -v day="$day" -v now="$now" -v boot="$boot" -v idx="$idx" '
#OWH_COUNT
 ' "$old" "$ctl/raw" >"$ctl/next" || return 1
 mv -f "$ctl/next" "$ctl/counts" || return 1
 # Keep one hour of WAN samples in RAM. The first field is wall time on the router.
 printf '%s %s %s %s\n' "$now" "$history_idx" "$wan_rx" "$wan_tx" >>"$ctl/history" || return 1
 tail -n 121 "$ctl/history" >"$ctl/short" && mv -f "$ctl/short" "$ctl/history"
}
tick() {
 if [ "$hardware" = 0 ] && ! our_table; then vacant && identify && make_table || return 1; fi
 sample || return 1
 saved=0
 if regular "$root/counts"; then saved=$(awk 'NR==1 && $1=="M1" {print $3; exit}' "$root/counts"); fi
 case "$saved" in ''|*[!0-9]*) return 1;; esac
 if [ "$((now-saved))" -ge 21600 ]; then checkpoint; fi
}
start_worker() {
 id=$(cat /proc/sys/kernel/random/uuid)
 printf '%s\n' "$id" >"$ctl/wanted"
 setsid sh "$root/boot" run "$id" </dev/null >/dev/null 2>&1 9>&- &
}
finish_trial() {
 rm -f "$ctl/trial" "$ctl/armed" "$ctl/pending" "$ctl/gateway"
}
clear_data() {
 rm -f "$ctl/raw" "$ctl/next" "$ctl/counts" "$ctl/history" "$ctl/short" "$ctl/wanted"
}
case "${1:-}" in
 boot|start)
  owned || exit 1
  lock
  start_worker
  exit 0;;
 run)
  while :; do
   lock
   regular "$ctl/wanted" && [ "$(cat "$ctl/wanted")" = "$2" ] && owned || exit 0
   tick || :
   exec 9>&-
   sleep 30
  done;;
 watch)
  private_dir "$ctl" || exit 1
  printf '%s\n' "$2" >"$ctl/armed"
  sleep 35
  lock
  [ "$(cat "$ctl/pending" 2>/dev/null || :)" = "$2" ] || exit 0
  if [ "$3" = install ] && absent "$root"; then
   if [ "$hardware" = 0 ] && our_table; then nft delete table netdev owh_meter; fi
   clear_data
  fi
  finish_trial
  printf '%s\n' reverted >"$ctl/result"
  exit 0;;
esac
