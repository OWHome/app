lock
[ "$(assess)" = "$before" ] || exit 31
tmp=$(mktemp -d "$ctl/deps.XXXXXX")
trap 'rm -rf "$tmp"' EXIT
mkdir "$tmp/keys" "$tmp/cache"
feeds >"$tmp/sources"
[ "$(hash_file "$tmp/sources")" = "${before##* }" ] || exit 31
cp /etc/apk/keys/openwrt-25.12.pem "$tmp/keys/"
[ "$(hash_file "$tmp/keys/openwrt-25.12.pem")" = 27d61d827d64ccf2f46dce5f52aec6279404d4a00686dafb22f52f3b4ee675f8 ] || exit 31
packages='tc-tiny kmod-sched-core kmod-sched-cake kmod-ifb'
ap() {
 apk --no-progress --timeout 12 --keys-dir "$tmp/keys" --repositories-file "$tmp/sources" --cache-dir "$tmp/cache" --cache-max-age 120 "$@"
}
ap update >/dev/null 2>&1 && ap add --simulate $packages >"$tmp/plan" 2>&1 || { echo feed; exit 0; }
awk '/^OK:/ {ok=1; next}
 /^\([0-9]+\/[0-9]+\) Installing (tc-tiny|kmod-sched-core|kmod-sched-cake|kmod-ifb) \([0-9A-Za-z._~-]+\)$/ {n++;next}
 {bad=1}
 END{exit !(ok && !bad && n>=1 && n<=4)}' "$tmp/plan" || { echo conflict; exit 0; }
[ "$(assess)" = "$before" ] || exit 31
ap --cache-predownload add $packages >/dev/null 2>&1 && components || exit 32
echo installed
