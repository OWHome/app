#!/bin/sh
# Live only. Never include these records in exported snapshots.
set -eu
export LC_ALL=C
command -v ubus >/dev/null && command -v jsonfilter >/dev/null || exit 10
live=1
printf 'arch\t%s\n' "$(uname -m)"
for fs in /overlay /tmp; do
 df -kP "$fs" 2>/dev/null | awk -v key="${fs#/}" 'NR==2 && $NF==("/" key) && $4~/^[0-9]+$/ {print key "\t" $4}'
done
manager=none
if command -v apk >/dev/null; then
 manager=apk
 cat /etc/apk/repositories /etc/apk/repositories.d/*.list 2>/dev/null |
  awk '/^https:\/\//{n++} END{print "feeds\t" n+0}'
elif command -v opkg >/dev/null; then
 manager=opkg
 awk '$2!="" && $3~/^https:\/\//{n++} END{print "feeds\t" n+0}' /etc/opkg/*.conf 2>/dev/null || :
fi
printf 'manager\t%s\n' "$manager"
# Inventory system components from the actual router. Do not seed the
# dashboard with the names of optional engines or applications.
for script in /etc/init.d/*; do
 [ -x "$script" ] && [ -f "$script" ] || continue
 svc=${script##*/}
 case "$svc" in ''|*[!0-9A-Za-z._-]*) continue;; esac
 case "$svc" in
  dnsmasq|odhcpd|firewall) :;;
  boot|bootcount|cron|done|dropbear|fstab|gpio_switch|led|log|network|packet_steering|rpcd|sysctl|sysfixtime|sysntpd|system|ubootenv|ucitrack|uhttpd|umount|urandom_seed|urngd|wpad) continue;;
  *) printf 'conflict\t%s\n' "$svc";;
 esac
 printf 'service\t%s\n' "$svc"
done
for bin in nft fw4 iw ip; do
 if command -v "$bin" >/dev/null; then printf 'service\t%s\n' "$bin"; fi
done
if [ "$manager" = apk ]; then
 apk list -I 2>/dev/null | awk '/^(dnsmasq(-full)?|firewall4|sqm-scripts|nftables[^ ]*)-[0-9]/{print "package\t" $1}'
elif [ "$manager" = opkg ]; then
 opkg list-installed 2>/dev/null | awk '$1~/^(dnsmasq(-full)?|firewall4|sqm-scripts|nftables.*)$/{print "package\t" $1 " " $3}'
fi
grep -q . /proc/net/if_inet6 2>/dev/null && printf 'ipv6\tenabled\n'
if pidof dnsmasq >/dev/null 2>&1; then printf 'dns\tdnsmasq\n'; fi
if command -v uci >/dev/null; then
 uci -q show firewall 2>/dev/null | awk -F= '
  $2=="zone" {zones[$1]=1}
  $1~/[.]name$/ {sub(/[.]name$/,"",$1); if ($1 in zones) print "zone\t" substr($2,2,length($2)-2)}' | head -32
fi
lan=$(ubus call network.interface.lan status 2>/dev/null | jsonfilter -e '@.l3_device' 2>/dev/null || :)
case "$lan" in ''|*[!0-9a-zA-Z_.-]*) lan='';; *) printf 'lan\t%s\n' "$lan";; esac
if [ -r /tmp/dhcp.leases ]; then
 printf 'source\tdhcp\n'
 awk 'NF>=4 && NR<=1024 {print "lease\t" $2 " " $3 " " $4}' /tmp/dhcp.leases
fi
if [ -n "$lan" ] && command -v ip >/dev/null; then
 printf 'source\tneighbor\n'
 ip neigh show dev "$lan" 2>/dev/null | awk 'NR<=1024 {for(i=2;i<NF;i++) if($i=="lladdr") print "neighbor\t" $(i+1) " " $1 " " $NF}'
fi
