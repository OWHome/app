root=/etc/openwrt-home-meter
ctl=/tmp/openwrt-home-meter
link=/etc/rc.d/S96openwrt-home-meter
status() { printf 'meter\t%s\n' "$1"; exit 0; }
if [ -L "$ctl" ] || [ -L "$root" ]; then status conflict; fi
if [ -f "$ctl/pending" ]; then status pending; fi
if [ ! -e "$root" ] && [ ! -e "$link" ] && [ ! -L "$link" ]; then status off; fi
[ -d "$root" ] && [ -f "$root/owner" ] && [ ! -L "$root/owner" ] &&
 [ "$(cat "$root/owner")" = 'OpenWrt Home meter v1' ] && [ -f "$root/boot" ] && [ ! -L "$root/boot" ] &&
 [ "$(sha256sum "$root/boot" | cut -d' ' -f1)" = "$expected" ] &&
 [ "$(readlink "$link")" = "$root/boot" ] || status conflict
[ -f "$ctl/counts" ] && [ ! -L "$ctl/counts" ] && [ -f "$ctl/wanted" ] &&
 nft list chain netdev owh_meter owh_meter_v1 >/dev/null || status inactive
now=$(date +%s)
awk -v now="$now" -v day="$(date +%Y%m%d)" '
 NR==1 {
  if($1!="M1" || NF!=7 || $2!=day || now<$3 || now-$3>90)exit 1
  print "period\t" $2 " " $3 " " $4 " " $7 " " now
  next
 }
 NR<=514 && NF==7 && ($1=="WAN" || (length($1)==17 && $1~/^[0-9a-f:]+$/)) {
  for(i=4;i<=7;i++)if($i!~/^[0-9]+$/)exit 1
  print "usage\t" $1 " " $4 " " $5 " " $6 " " $7
 }
' "$ctl/counts" || status inactive
if [ -f "$ctl/history" ] && [ ! -L "$ctl/history" ]; then
 awk 'NR<=121 && NF==4 && $0~/^[0-9 ]+$/ {print "trend\t"$0}' "$ctl/history"
fi
status active
