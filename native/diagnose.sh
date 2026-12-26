#!/bin/sh
# Invoked only by the explicit diagnostic action. No caller-supplied targets.
set -eu
export LC_ALL=C PATH=/usr/sbin:/usr/bin:/sbin:/bin
dns_time() {
 read -r start more </proc/uptime
 if nslookup -type=A -retry=1 -timeout=3 example.com "$1" 2>/dev/null |
  awk '/^Name:/{found=1} found && /^Address: [0-9]+[.][0-9]+[.][0-9]+[.][0-9]+$/{ok=1} END{exit !ok}'; then
  read -r end more </proc/uptime
  awk -v a="$start" -v b="$end" 'BEGIN{printf "1 %.0f\n",1000*(b-a)}'
 else echo '0 -'; fi
}
ping_three() {
 ping -c 3 -W 1 -w 5 "$1" 2>/dev/null |
  awk '/time[=<]/{sub(/^.*time[=<]/,""); if ($1~/^[0-9]+([.][0-9]+)?$/ && n<3){n++;sum+=$1}}
       END{if(n)printf "%d %.2f\n",n,sum/n; else print "0 -"}'
}
if [ "$check_service" = 1 ]; then
 dns_time 127.0.0.1:21009
 exit 0
fi
command -v nslookup >/dev/null && command -v ping >/dev/null && command -v ip >/dev/null || exit 1
wan=$(ubus call network.interface.wan status 2>/dev/null || echo '{}')
up=$(printf '%s\n' "$wan" | jsonfilter -e '@.up' 2>/dev/null || :)
case "$up" in true|false) echo "$up";; *) echo unknown;; esac
gw=$(ip -4 route show default 2>/dev/null | awk '$2=="via"{print $3;exit}')
if [ -z "$gw" ]; then
 dev=$(printf '%s\n' "$wan" | jsonfilter -e '@.l3_device' 2>/dev/null || :)
 case "$dev" in ''|[.-]*|*[!0-9A-Za-z_.-]*) :;; *)
 gw=$(ip -4 addr show dev "$dev" 2>/dev/null | awk '/peer/{for(i=1;i<NF;i++) if($i=="peer"){split($(i+1),p,"/");print p[1];exit}}')
 ;; esac
fi
case "$gw" in ''|*[!0-9.]*) echo '- -';; *) ping_three "$gw";; esac
ping_three 1.1.1.1
dns_time 127.0.0.1
