root=/etc/openwrt-home-meter
worker_hash=
if [ ! -L "$root" ] && [ -f "$root/boot" ] && [ ! -L "$root/boot" ]; then
 worker_hash=$(sha256sum "$root/boot" 2>/dev/null | cut -d' ' -f1)
fi
use_hw=0
if [ "$worker_hash" = "$hardware_hash" ] || wan_accelerated; then use_hw=1; fi
(
ctl=/tmp/openwrt-home-meter
link=/etc/rc.d/S96openwrt-home-meter
status() { printf 'meter\t%s\n' "$1"; exit 0; }
if [ -L "$ctl" ] || [ -L "$root" ]; then status conflict; fi
if [ -f "$ctl/pending" ]; then status pending; fi
if [ ! -e "$root" ] && [ ! -e "$link" ] && [ ! -L "$link" ]; then status off; fi
[ -d "$root" ] && [ -f "$root/owner" ] && [ ! -L "$root/owner" ] &&
 [ "$(cat "$root/owner")" = 'OpenWrt Home meter v1' ] &&
 [ "$(readlink "$link")" = "$root/boot" ] || status conflict
case "$worker_hash" in
 "$hardware_hash") :;;
 "$standard_hash"|"$legacy_hash")
  [ "$use_hw" = 0 ] && nft list chain netdev owh_meter owh_meter_v1 >/dev/null || status inactive;;
 *) status conflict;;
esac
[ -f "$ctl/counts" ] && [ ! -L "$ctl/counts" ] && [ -f "$ctl/wanted" ] || status inactive
now=$(date +%s)
awk -v now="$now" -v day="$(date +%Y%m%d)" -v hw="$use_hw" '
 NR==1 {
  if($1!="M1" || NF!=7 || $2!=day || now<$3 || now-$3>90)exit 1
  if(hw) {
   if($6!~/^hw:[A-Za-z0-9_.-]+:[a-z0-9]+:[0-9]+$/)exit 1
   print "meterSource\t" $6
  }
  print "period\t" $2 " " $3 " " $4 " " $7 " " now
  next
 }
 NR<=514 && NF==7 && ($1=="WAN" || (length($1)==17 && $1~/^[0-9a-f:]+$/)) {
  if(hw && $1!="WAN")next
  for(i=4;i<=7;i++)if($i!~/^[0-9]+$/)exit 1
  print "usage\t" $1 " " $4 " " $5 " " $6 " " $7
 }
' "$ctl/counts" || status inactive
if [ -f "$ctl/history" ] && [ ! -L "$ctl/history" ]; then
 awk 'NR<=121 && NF==4 && $0~/^[0-9 ]+$/ {print "trend\t"$0}' "$ctl/history"
fi
status active
) 2>/dev/null || printf 'meter\tinactive\n'
