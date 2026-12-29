# The first file is our most recent checkpoint. The second stream contains
# the WAN byte pair and two bounded sets of per-MAC byte counters only.
function address(a) {
  return length(a)==17 && a ~ /^[0-9a-f][02468ace]:[0-9a-f][0-9a-f]:[0-9a-f][0-9a-f]:[0-9a-f][0-9a-f]:[0-9a-f][0-9a-f]:[0-9a-f][0-9a-f]$/ && a!="00:00:00:00:00:00"
}
BEGIN { hardware=(idx~/^hw:/) }
function invalid(){ bad=1; exit 1 }
function remember(a) {
  if (a in seen) return 1
  if (a!="WAN" && ++n>512) {partial=1;return 0}
  seen[a]=1
  return 1
}
FILENAME==ARGV[1] {
  if (FNR==1) {
    if ($1!="M1" || NF!=7 || $2 !~ /^[0-9]+$/ || $2>day || $3>now || $4>$3) invalid()
    oldday=$2; last=$3; start=$4; restart=($5!=boot); changed=($6!=idx)
    same=substr(oldday,1,6)==substr(day,1,6)
    partial=(same && $7==1) || restart || now-last>90
    next
  }
  k=$1
  if (NF!=7 || (k!="WAN" && !address(k)) || (k in seen) || !remember(k)) invalid()
  for(i=2;i<=7;i++) if($i!~/^[0-9]+$/) invalid()
  if(!restart && (k!="WAN" || !changed)){a[k]=$2+0; b[k]=$3+0}
  if(oldday==day){dr[k]=$4;dt[k]=$5}
  if(same){mr[k]=$6;mt[k]=$7}
  next
}
$1=="WAN" {
  if (NF!=3 || $2!~/^[0-9]+$/ || $3!~/^[0-9]+$/ || found) invalid()
  found=1
  remember("WAN")
  rx["WAN"]=$2+0; tx["WAN"]=$3+0
  next
}
$1=="set" {dir=$2;next}
$1=="}" {dir="";next}
dir=="up" || dir=="down" {
  for(i=1;i<=NF-5;i++){
    k=$i
    if(!address(k) || $(i+1)!="counter" || $(i+4)!="bytes")continue
    value=$(i+5)
    sub(/,$/,"",value)
    if(value!~/^[0-9]+$/) invalid()
    if(remember(k)){
      if(dir=="down")rx[k]=value+0
      else tx[k]=value+0
    }
    i+=5
  }
}
END{
  if (bad || !found) exit 1
  if(!last){start=now; a["WAN"]=rx["WAN"]; b["WAN"]=tx["WAN"]}
  for(k in seen) {
    # Port counters can survive a soft reboot. Baseline both directions
    # after a port, driver, worker mode or boot change, or a counter reset.
    if(hardware && k=="WAN" && (restart || changed || rx[k]<a[k] || tx[k]<b[k])) {
      a[k]=rx[k]; b[k]=tx[k]; partial=1
    }
    if(k!="WAN" && !same && !(k in rx) && !(k in tx))continue
    if(!(k in rx))rx[k]=a[k]
    if(!(k in tx))tx[k]=b[k]
    if(rx[k]<a[k]){a[k]=0;partial=1}
    if(tx[k]<b[k]){b[k]=0;partial=1}
    r=rx[k]-a[k]; t=tx[k]-b[k]
    rows[k]=sprintf("%s %.0f %.0f %.0f %.0f %.0f %.0f", k,rx[k],tx[k],dr[k]+r,dt[k]+t,mr[k]+r,mt[k]+t)
  }
  printf "M1 %s %.0f %.0f %s %s %d\n",day,now,start,boot,idx,(n>=512 || partial || changed)
  print rows["WAN"]
  for(k in rows)if(k!="WAN")print rows[k]
}
