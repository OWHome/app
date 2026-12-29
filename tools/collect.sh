#!/bin/sh
# Read-only OpenWrt collector. Snapshots are aggregate-only. Authenticated live mode adds stations.
set -eu
command -v ubus >/dev/null && command -v jsonfilter >/dev/null || exit 10
board=$(ubus call system board)
wan=$(ubus call network.interface.wan status 2>/dev/null || echo '{}')
if [ "$wan" = '{}' ] && command -v ip >/dev/null; then
 default_dev=$(ip -4 route show default 2>/dev/null | awk 'NR==1 {for(i=1;i<NF;i++) if ($i=="dev") print $(i+1)}')
 case "$default_dev" in ''|*[!0-9a-zA-Z_.-]*) ;; *)
  wan=$(ubus call network.interface dump 2>/dev/null | jsonfilter -e "@.interface[@.l3_device='$default_dev']" 2>/dev/null | head -n 1 || :)
  ;;
 esac
fi
field() {
 printf '%s\n' "$2" | jsonfilter -e "$1" 2>/dev/null | head -n 1
}
printf 'model\t%s\n' "$(field '@.model' "$board")"
printf 'firmware\t%s\n' "$(field '@.release.version' "$board")"
printf 'target\t%s\n' "$(field '@.release.target' "$board")"
printf 'wan\t%s\n' "$(field '@.up' "$wan")"
printf 'protocol\t%s\n' "$(field '@.proto' "$wan")"
dev=$(field '@.l3_device' "$wan")
case "$dev" in ''|.|..|*[!0-9a-zA-Z_.-]*) dev='';; esac

if [ "${live:-0}" = 1 ]; then
 [ -z "$dev" ] || printf 'uplink\t%s\n' "$dev"
 if command -v iw >/dev/null; then
  printf 'source\tiw\n'
 fi
fi
# Compare active and busy counter deltas on the same frequency. No active scan.
survey() {
 iw dev "$1" survey dump 2>/dev/null | awk -v freq="$2" '
  $1=="frequency:" {selected=($2==freq && /in use/)}
  selected && $1=="noise:" {noise=$2}
  selected && $1=="channel" && $2=="active" {active=$4}
  selected && $1=="channel" && $2=="busy" {busy=$4}
  END{print (active!=""?active:"-"), (busy!=""?busy:"-"), (noise!=""?noise:"-")}'
}
# Keep interface names, SSIDs and neighbouring BSSIDs local. FD 3 only emits live records.
radios=""
if command -v iw >/dev/null; then
 exec 3>&1
 slot=0
 radios=$(iw dev 2>/dev/null | awk '$1=="Interface"{iface=$2} $1=="type" && $2=="AP" && iface{print iface}' |
 while read -r ap; do
  case "$ap" in (''|[.-]*|*[!0-9a-zA-Z_.-]*) continue;; esac
  [ "$slot" -lt 32 ] || break
  info=$(iw dev "$ap" info 2>/dev/null | awk '$1=="channel"{
   gsub(/[^0-9]/,"",$3); w=($5=="width:" ? $6+0 : 0)
   if ($3>=2000 && $3<=7500) print $3,$2+0,w
  }')
  [ -n "$info" ] || continue
  if stations=$(iw dev "$ap" station dump 2>/dev/null); then
   if [ "${live:-0}" = 1 ]; then
    printf '%s\n' "$stations" | awk -v freq="${info%% *}" -v slot="$slot" '
     function emit(){
      if(mac!="" && ++n<=512) print "station\t" mac " " freq " " (signal?signal:"-") " " (rx?rx:"-") " " (tx?tx:"-") " " slot
     }
     $1=="Station"{emit();mac=$2;signal=rx=tx=""}
     $1=="signal:" {signal=$2}
     $1=="rx" && $2=="bitrate:" && $4=="MBit/s" {rx=$3}
     $1=="tx" && $2=="bitrate:" && $4=="MBit/s" {tx=$3}
     END{emit()}' >&3
   fi
   values=$(printf '%s\n' "$stations" | awk '
    $1=="Station" {n++}
    $1=="signal:" && $2<0 {sum+=$2; k++}
    END{print n+0,k ? int(sum/k) : "-"}')
  else values="- -"; fi
  if [ "${live:-0}" = 1 ]; then
   # Only ask for a dump of existing results. Never initiate a scan.
   iw dev "$ap" scan dump 2>/dev/null | awk -v slot="$slot" '
    $1=="freq:" && $2~/^[0-9]+$/ && $2>=2000 && $2<=7500 {channels[$2]++}
    END{for(f in channels)if(++n<=128)print "channel\t" slot " " f " " channels[f]}' >&3
  fi
  slot=$((slot+1))
  printf '%s %s %s %s\n' "$ap" "$info" "$values" "$(survey "$ap" "${info%% *}")"
 done)
 exec 3>&-
fi

cpu() { awk '/^cpu /{for(i=2;i<=9;i++)t+=$i; printf "%.0f %.0f\n",t,$5+$6; exit}' /proc/stat; }
printf 'cpu\t%s\n' "$(cpu)"
limit=15
[ "${live:-0}" != 1 ] || limit=1
# The app and snapshot CLI prepend the same wan.sh as the router worker.
if [ -z "${use_hw:-}" ] && command -v wan_accelerated >/dev/null && wan_accelerated; then use_hw=1; fi
source_id=system
if [ "${use_hw:-0}" = 1 ]; then
 if ! command -v ethtool >/dev/null; then source_id=missing
 elif [ -n "$dev" ] && wan_probe "$wan" "$dev"; then source_id="hw:$port:$profile:$port_idx"
 else source_id=unavailable
 fi
fi
if [ "${live:-0}" = 1 ]; then printf 'wanSource\t%s\n' "$source_id"; fi
i=0
while :; do
 base=/sys/class/net/$dev/statistics
 if [ "${source_id#hw:}" != "$source_id" ]; then
  # The probe is sample zero. Never switch sources halfway through a delta.
  if [ "$i" -gt 0 ]; then
   [ "$(cat "$net/ifindex" 2>/dev/null)" = "$port_idx" ] && wan_read "$profile" || break
  fi
 elif [ "$source_id" != system ] && [ "${live:-0}" != 1 ]; then
  # The anonymous snapshot schema has no way to mark approximate rates.
  break
 elif [ -n "$dev" ] && [ -r "$base/rx_bytes" ] && [ -r "$base/tx_bytes" ]; then
  read -r wan_rx <"$base/rx_bytes" && read -r wan_tx <"$base/tx_bytes" || break
 else break
 fi
 read -r t rest </proc/uptime
 printf 'counter\t%s %s %s\n' "$t" "$wan_rx" "$wan_tx"
 [ "$i" -lt "$limit" ] || break
 i=$((i+1))
 sleep 1
done
printf 'cpu\t%s\n' "$(cpu)"
if [ -n "$radios" ]; then
 printf '%s\n' "$radios" | while read -r ap freq channel width clients signal active busy noise; do
  after=$(survey "$ap" "$freq")
  printf '%s %s %s %s\n' "$active" "$busy" "$noise" "$after" | awk -v info="$freq $channel $width $clients $signal" '
   { usage="-"; noise="-"
     if ($1~/^[0-9]+$/ && $2~/^[0-9]+$/ && $4~/^[0-9]+$/ && $5~/^[0-9]+$/ && $4>$1 && $5>=$2 && $5-$2<=$4-$1)
       usage=int(100*($5-$2)/($4-$1)+0.5)
     if ($6~/^-[0-9]+$/ && $6>=-150 && $6<0) noise=$6
     printf "radio\t%s %s %s\n",info,usage,noise
   }'
 done
fi
awk '{printf "uptime\t%d\n",$1}' /proc/uptime
awk '/^MemTotal:/{print "memory\t"$2} /^MemAvailable:/{print "available\t"$2}' /proc/meminfo
for zone in /sys/class/thermal/thermal_zone*; do
 [ -r "$zone/type" ] && [ -r "$zone/temp" ] || continue
 read -r kind <"$zone/type" || continue
 case "$kind" in *cpu*|*CPU*|*soc*|*SoC*)
   read -r temp <"$zone/temp" || continue
   printf 'temp\t%s\n' "$temp"
   break;;
 esac
done
echo done
