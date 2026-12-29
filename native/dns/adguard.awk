# AdGuard browser lists -> a conservative DNS subset. Never evaluate filter code.
# Accept only bare ||domain^ rules. Drop parents of exceptions as well.
function valid(n, labels,k,i) {
 if (n ~ /[.](lan|local|localhost|arpa|internal|invalid|home|onion)$/ || length(n)>253 || n !~ /[.][a-z]+$/ || n ~ /[.][a-z]$/) return 0
 k=split(n,labels,".")
 for (i=1;i<=k;i++) if (length(labels[i])>63 || labels[i] !~ /^[a-z0-9-]+$/ || labels[i] ~ /^-|-$/) return 0
 return 1
}
function protect(n) {
 exceptions[n]=1
 do {parents[n]=1} while(sub(/^[^.]+[.]/,"",n))
}
function safe(n) {
 if (n in parents) return 0
 do {if (n in exceptions) return 0} while(sub(/^[^.]+[.]/,"",n))
 return 1
}
BEGIN {
 split("example.com apple.com icloud.com habr.com habrastorage.org yandex.ru yandex.com ya.ru yastatic.net github.com githubusercontent.com raw.githubusercontent.com filters.adtidy.org openwrt.org telegram.org google.com vk.com gstatic.com com.ru net.ru org.ru co.uk com.au co.jp",keep," ")
 for (i in keep) parents[keep[i]]=1
}
{
 sub(/\r$/,"")
 if (plain) {
  if (NR<=10 && $0 ~ /^# +File: Ads$/) header=1
  if (NR<=10 && $2=="Domains:") {expected=$3; gsub(/,/,"",expected)}
  if (NR<=10 && $2=="Updated:" && $3 ~ /^[0-9][0-9]\/[0-9][0-9]\/20[0-9][0-9]$/) {
   split($3,date,"/"); version=date[3]"."date[1]"."date[2]
  }
  if ($0 ~ /^#/ || $0=="") next
  if ($0 !~ /^[a-z0-9.-]+$/) {bad=1; next}
  lines++
  if (valid($0) && !($0 in parents) && $0 !~ /^(co|com|net|org|gov|edu|ac)\.[a-z][a-z]$/) {
   print $0; count++
  }
  next
 }
 if (NR<=16 && $0=="! Title: "title) header=1
 if (NR<=16 && /^! Version: [0-9]+[.][0-9.]+$/) version=$3
 if (substr($0,1,4)=="@@||") {
  h=tolower(substr($0,5)); sub(/[\^\/$?#|:].*$/,"",h)
  if (valid(h)) protect(h)
 } else if (substr($0,1,2)=="||" && substr($0,length($0))=="^") {
  h=tolower(substr($0,3,length($0)-3))
  if (valid(h) && h !~ /^(co|com|net|org|gov|edu|ac)\.[a-z][a-z]$/) names[h]=1
 }
}
END {
 if (!header || version !~ /^[0-9]+([.][0-9]+)+$/ || length(version)>32) exit 1
 if (plain && (bad || lines!=expected || count<lines*0.98)) exit 1
 # Mobile Ads blocks adfox.ru but exempts paths at ads.adfox.ru.
 # DNS cannot express those paths. Keep only the disjoint banner host.
 if ("adfox.ru" in names && !safe("adfox.ru") && !("adfox.ru" in exceptions))
  names["banners.adfox.ru"]=1
 for (h in names) if (safe(h)) {print h; count++}
 if (count<min) exit 1
 print version > meta
}
