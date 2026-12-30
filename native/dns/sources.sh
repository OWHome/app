# Only compile domain names from the three fixed HTTPS origins. The parser,
# URLs and thresholds are part of the trusted host, never module arguments.
source_flags() {
 awk '/^# automatic true$/{on=1} /^# sources /{flags=$3} END{if(on && flags~/^[01][01][01][01]$/)print flags;else print "0000"}' "$1"
}
record_check() {
 printf '%s %s\n' "$(date +%s)" "$1" >"$ctl/check.new"
 mv -f "$ctl/check.new" "$ctl/check"
}
reject_source() {
 rm -f "$ctl/candidate" "$ctl/watch" "$ctl/fetched"
 if [ "$mode" = daily ] || [ "$mode" = refresh ]; then record_check "$1"; fi
 echo "$1"
 exit 0
}
resources() {
 # KiB. Reserve space for the old generation, resolver reload and sorting.
 awk -v need="$1" '/^MemAvailable:/{ok=$2>=need} END{exit !ok}' /proc/meminfo &&
 df -kP /tmp | awk -v need="$2" '$NF=="/tmp"{ok=$4>=need} END{exit !ok}' &&
 df -kP /overlay | awk -v need="$3" '$NF=="/overlay"{ok=$4>=need} END{exit !ok}'
}
download() {
 # Limit even chunked transfers without depending on an HTTP Content-Length.
 if command -v curl >/dev/null; then
  (ulimit -f 8192; curl -q --proto '=https' -fsS --connect-timeout 5 --max-time 23 --max-filesize 4194304 -o "$work/input" "$1")
 elif command -v uclient-fetch >/dev/null && command -v timeout >/dev/null; then
  (ulimit -f 8192; timeout 24 uclient-fetch -q -T 10 -O "$work/input" "$1")
 else return 1
 fi
}
source_list() {
 name=$1
 url=$2
 title=$3
 minimum=$4
 plain=$5
 : >"$work/old"
 : >"$work/meta"
 cache="$root/current"
 if [ "$mode" = restore ]; then cache="$root/previous"; fi
 if regular "$cache"; then
  awk -v id="$name" -v meta="$work/meta" '
   /^# list / {take=($3==id); if(take) print $4 >meta; next}
   take && /^local=\// {print substr($0,8,length($0)-8)}
   take && /^# also / {print $3}
  ' "$cache" >"$work/old"
 fi
 if [ "$mode" = restore ] || { [ "$mode" = apply ] && [ -s "$work/old" ]; }; then
  cp "$work/old" "$work/list"
 else
  resources 24576 6144 512 || reject_source space
  touch "$ctl/fetched"
  download "$url" || reject_source network
  [ "$(wc -c <"$work/input")" -le 4194304 ] || reject_source space
  awk -v plain="$plain" -v title="$title" -v min="$minimum" -v meta="$work/meta" -f "$work/parser" "$work/input" >"$work/raw" || reject_source invalid
  sort -u "$work/raw" >"$work/list"
  rm -f "$work/raw" "$work/input"
  # Reject a truncated list or a sudden wholesale replacement.
  if [ -s "$work/old" ]; then
   awk 'NR==FNR{old[$1]=1;n++;next} !($1 in old){diff++;next} {delete old[$1]}
    END{for(i in old)diff++;exit !(n && diff<=n*0.25)}' "$work/old" "$work/list" || reject_source invalid
  fi
 fi
 # Apply to subscriptions only, including cached and restored generations.
 # Match whole labels so unrelated names and explicit local rules survive.
 awk '
  /(^|[.])push[.]apple[.]com$/ {next}
  /(^|[.])courier-(sandbox-)?push-apple[.]com[.]akadns[.]net$/ {next}
  {print}
 ' "$work/list" >"$work/filtered"
 n=$(awk 'END{print NR}' "$work/filtered")
 [ "$n" -ge "$minimum" ] || reject_source invalid
 grep -Eq '^[0-9]+([.][0-9]+)+$' "$work/meta" || reject_source invalid
 printf '# list %s %s %s\n' "$name" "$(cat "$work/meta")" "$n" >>"$work/selected"
 cat "$work/filtered" >>"$work/selected"
}
build_sources() {
 flags=$(source_flags "$ctl/candidate")
 case "$flags" in 000?) return 0;; esac
 work=$(mktemp -d "$ctl/load.XXXXXX")
 trap 'rm -rf "$work"' EXIT
 case "$flags" in ??1?) resources 57344 9216 512 || reject_source space;; *) resources 24576 6144 512 || reject_source space;; esac
 cat >"$work/parser" <<'OWH_AWK'
# OWH_PARSER
OWH_AWK
 : >"$work/selected"
 case "$flags" in 1???) source_list mobile https://filters.adtidy.org/extension/chromium/filters/11.txt 'AdGuard Mobile Ads filter' 450 0;; esac
 case "$flags" in ?1??) source_list russian https://filters.adtidy.org/extension/chromium/filters/1.txt 'AdGuard Russian filter' 250 0;; esac
 case "$flags" in ??1?) source_list shadow https://raw.githubusercontent.com/ShadowWhisperer/BlockLists/master/Lists/Ads Ads 24000 1;; esac
 rows=$(wc -l <"$work/selected")
 resources "$((16384+rows))" "$((1024+rows/8))" 512 || reject_source space
 awk '
  NR==FNR {if(/^local=\//)seen[substr($0,8,length($0)-8)]=1;next}
  FNR==1 {print "# downloaded"}
  /^# list / {print;next}
  !/^[a-z0-9.-]+$/ {exit 1}
  {if(seen[$1]++)print "# also "$1;else print "local=/"$1"/"}
 ' "$ctl/candidate" "$work/selected" >"$work/extra" || reject_source invalid
 cat "$work/extra" >>"$ctl/candidate"
 rm -rf "$work"
 trap - EXIT
}
check_candidate() {
 bytes=$(wc -c <"$ctl/candidate")
 [ "$bytes" -le 8388608 ] || reject_source space
 kb=$(((bytes+1023)/1024))
 rows=$(grep -c '^local=/' "$ctl/candidate")
 old=0
 if regular "$root/current"; then old=$(wc -c <"$root/current"); fi
 resources "$((8192+kb*2+rows/2))" "$((512+kb*2))" "$((512+kb+old/1024))" || reject_source space
 # A legacy provider would silently stop syncing after this many directives.
 if [ "$rows" -gt 4608 ]; then
  for adapter in /etc/openwrt-home-*/boot; do
   [ "$adapter" != "$root/boot" ] || continue
   if regular "$adapter" && grep -qF '++count>4608' "$adapter"; then reject_source vpn; fi
  done
 fi
 dnsmasq --test -C "$ctl/candidate" >/dev/null 2>&1 || reject_source invalid
}

scheduled() {
 case "$(source_flags "$root/current")" in 000?|???0) return 1;; *) return 0;; esac
}
start_scheduler() {
 if regular "$root/current" && scheduled; then
  setsid sh "$root/boot" schedule </dev/null >/dev/null 2>&1 9>&- 8>&- &
 fi
}
due() {
 now=$(date +%s)
 [ "$now" -gt 1700000000 ] || return 1
 last=0
 result=ok
 if regular "$ctl/check"; then read -r last result <"$ctl/check"; fi
 delay=86400
 if [ "$result" != ok ]; then delay=3600; fi
 [ "$now" -lt "$last" ] || [ "$((now-last))" -ge "$delay" ]
}
daily() {
 locked
 owned && identify && regular "$root/current" && scheduled && due || exit 0
 boot_hash=$(hash_file "$root/boot")
 mode=daily
 instance=$cfg
 before=$(hash_file "$root/current")
 previous=$(hash_file "$root/previous")
 required=512
 tx="daily-$$"
 prepare_trial
 cp "$root/boot" "$ctl/watch"
 sed '/^# downloaded$/,$d' "$root/current" >"$ctl/candidate"
 after=$(hash_file "$ctl/candidate")
 start_trial
 confirm_trial
}
