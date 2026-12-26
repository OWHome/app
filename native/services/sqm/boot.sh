#!/bin/sh
# OpenWrt Home SQM v1. The hotplug entry is sourced, this file runs in its own shell.
set -eu
umask 077
export PATH=/usr/sbin:/usr/bin:/sbin:/bin LC_ALL=C
root=/etc/openwrt-home-sqm
ctl=/tmp/openwrt-home-sqm
link=/etc/hotplug.d/iface/99-openwrt-home-sqm
build=/etc/.openwrt-home-sqm.install
marker='OpenWrt Home SQM v1'
hook='if [ "$INTERFACE" = wan ] && [ "$ACTION" = ifup ]; then /bin/sh /etc/openwrt-home-sqm/boot uplink </dev/null >/dev/null 2>&1 & fi'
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
 regular "$root/boot" && regular "$root/hook" && [ "$(cat "$root/hook")" = "$hook" ] &&
 [ -L "$link" ] && [ "$(readlink "$link")" = "$root/hook" ] &&
 [ -z "$(ls -A "$root" | grep -Ev '^(owner|boot|hook|settings|\.next)$' || :)" ] &&
 (absent "$root/.next" || regular "$root/.next") && regular "$root/settings" &&
 awk 'NR!=1||NF!=4||$1!~/^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$/||length($1)>15 {exit 1}
 {for(i=2;i<=4;i++)if($i!~/^[0-9]+$/||$i>1000)exit 1; if($2<5||$3<5||$4>128)exit 1}
 END{if(NR!=1)exit 1}' "$root/settings"
}
identify() {
 wan=$(ubus call network.interface.wan status | jsonfilter -e '@.l3_device')
 lan=$(ubus call network.interface.lan status | jsonfilter -e '@.l3_device')
 case "$wan" in ''|[.-]*|*[!0-9a-zA-Z_.-]*|lo|owhifb) return 1;; esac
 [ -n "$lan" ] && [ "$wan" != "$lan" ] && [ -r "/sys/class/net/$wan/ifindex" ] &&
 [ ! -e "/sys/class/net/$wan/bridge" ] && [ ! -e "/sys/class/net/$wan/master" ]
}
exclusive() {
 absent /etc/init.d/sqm && absent /etc/init.d/qos && absent /etc/init.d/qosify && absent /etc/config/sqm
}
offload_clear() {
 for key in flow_offloading_hw flow_offloading; do
  case "$(uci -q get "firewall.@defaults[0].$key" || :)" in ''|0|off|false) :;; *) return 1;; esac
 done
 rules=$(nft list ruleset) || return 1
 ! printf '%s\n' "$rules" | grep -Eq 'flowtable|flow (add|offload)'
}
free_wan() {
 tc qdisc show dev "$wan" | awk 'NR!=1 || $1!="qdisc" || $2!~/^(fq_codel|noqueue|pfifo_fast)$/ || $3!="0:" || $4!="root"{exit 1} END{if(NR!=1)exit 1}'
}
vacant() { absent /sys/class/net/owhifb && free_wan; }
signature() {
 # Exclude mutable statistics. Include the kernel device IDs to detect replacement.
 { cat /sys/class/net/owhifb/ifindex "/sys/class/net/$wan/ifindex"
   tc qdisc show dev "$wan"; tc qdisc show dev owhifb; tc filter show dev "$wan" parent ffff:
 } | sed 's/refcnt [0-9]* //g' | sha256sum | cut -d' ' -f1
}
ours() {
 regular "$ctl/attached" && [ "$(cat /sys/class/net/owhifb/ifalias 2>/dev/null || :)" = "$marker" ] &&
 [ "$(cat "$ctl/attached")" = "$(signature)" ] &&
 tc qdisc show dev "$wan" | grep -q '^qdisc cake 7474: .*diffserv4 dual-srchost nat' &&
 tc qdisc show dev owhifb | grep -q '^qdisc cake 7475: .*besteffort dual-dsthost nat' &&
 tc filter show dev "$wan" parent ffff: | grep -q 'Redirect to device owhifb)'
}
detach() {
 if vacant; then rm -f "$ctl/attached"; return 0; fi
 ours || return 1
 tc qdisc del dev "$wan" ingress && tc qdisc del dev "$wan" root handle 7474: &&
 ip link del owhifb && rm -f "$ctl/attached" && vacant
}
attach() {
 vacant && exclusive && offload_clear || return 1
 # Remove only objects created by this invocation if an intermediate command fails.
 ip link add owhifb type ifb || return 1
 created_up=no; created_in=no
 if echo "$marker" >/sys/class/net/owhifb/ifalias &&
    ip link set owhifb up &&
    tc qdisc add dev owhifb root handle 7475: cake bandwidth "${1}mbit" besteffort nat dual-dsthost ingress overhead "$3" memlimit 4mb &&
    tc qdisc add dev "$wan" root handle 7474: cake bandwidth "${2}mbit" diffserv4 nat dual-srchost overhead "$3" memlimit 4mb &&
    created_up=yes && tc qdisc add dev "$wan" handle ffff: ingress &&
    created_in=yes && tc filter add dev "$wan" parent ffff: protocol all pref 31744 u32 match u32 0 0 action mirred egress redirect dev owhifb &&
    signature >"$ctl/attached" && ours; then return 0; fi
 if [ "$created_in" = yes ]; then tc qdisc del dev "$wan" ingress || :; fi
 if [ "$created_up" = yes ]; then tc qdisc del dev "$wan" root handle 7474: || :; fi
 ip link del owhifb || :
 rm -f "$ctl/attached"
 return 1
}
restore() {
 owned && identify || return 1
 read -r dev d u o <"$root/settings"
 [ "$dev" = "$wan" ] || return 1
 if ours; then return 0; fi
 # PPPoE recreates its netdev on reconnect. Only reclaim a surviving IFB
 # when its owner, original ifindex and the now-vacant WAN can be verified.
 if free_wan && regular "$ctl/ifb" && [ "$(cat /sys/class/net/owhifb/ifalias 2>/dev/null || :)" = "$marker" ] &&
    [ "$(cat /sys/class/net/owhifb/ifindex)" = "$(cat "$ctl/ifb")" ] &&
    tc qdisc show dev owhifb | grep -q '^qdisc cake 7475:'; then
  ip link del owhifb || return 1
 fi
 attach "$d" "$u" "$o" && cat /sys/class/net/owhifb/ifindex >"$ctl/ifb"
}
finish() { rm -f "$ctl/trial" "$ctl/armed" "$ctl/pending" "$ctl/gateway" "$ctl/was_active" "$ctl/done"; }
case "${1:-}" in
 change)
  # This child retains the exclusive lock until the whole operation is done.
  [ "$(cat "$ctl/pending")" = "$2" ] || exit 1
  wan=$3
  detach || exit 1
  if [ "$4" = apply ]; then attach "$5" "$6" "$7" || exit 1; fi
  printf '%s\n' "$2" >"$ctl/done"
  exit 0;;
 uplink)
  lock
  absent "$ctl/pending" && restore
  exit 0;;
 watch)
  printf '%s\n' "$2" >"$ctl/armed"
  sleep 35
  lock
  [ "$(cat "$ctl/pending" 2>/dev/null || :)" = "$2" ] || exit 0
  wan=$3
  detach || exit 1
  if regular "$ctl/was_active"; then restore || exit 1; fi
  finish
  exit 0;;
esac
