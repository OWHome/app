# Shared by the read-only collector and the router worker. Never change offload.
wan_accelerated() {
 for key in flow_offloading_hw flow_offloading; do
  case "$(uci -q get "firewall.@defaults[0].$key" 2>/dev/null || :)" in
   ''|0|off|false) :;; *) return 0;;
  esac
 done
 if flows=$(nft list flowtables 2>/dev/null); then
  printf '%s\n' "$flows" | grep -qw flowtable
 else
  nft list ruleset 2>/dev/null | grep -Eq 'flowtable|flow (add|offload)'
 fi
}

# L3 can be pppoe-wan. Only trust its explicit Ethernet device. Never walk
# down to a VLAN parent or DSA conduit shared with other ports.
wan_port() {
 port=$(printf '%s\n' "$1" | jsonfilter -e '@.device' 2>/dev/null || :)
 [ -n "$port" ] || port=$2
 case "$port" in ''|[.-]*|*[!0-9a-zA-Z_.-]*) return 1;; esac
 [ "${#port}" -le 15 ] || return 1
 if [ "$port" != "$2" ]; then
  [ "$(printf '%s\n' "$1" | jsonfilter -e '@.proto' 2>/dev/null)" = pppoe ] || return 1
 fi
 net=/sys/class/net/$port
 [ "$(cat "$net/type" 2>/dev/null)" = 1 ] && [ ! -e "$net/master" ] &&
  [ ! -e "$net/bridge" ] && [ ! -e "$net/bonding" ] && [ ! -e "$net/wireless" ] &&
  [ ! -e "/proc/net/vlan/$port" ] || return 1
 for upper in "$net"/upper_*; do
  [ ! -e "$upper" ] || [ "$upper" = "$net/upper_$2" ] || return 1
 done
 port_idx=$(cat "$net/ifindex" 2>/dev/null) || return 1
 case "$port_idx" in ''|*[!0-9]*) return 1;; esac
}

# Select exactly one complete, unambiguous pair. DSA can also report CPU-side
# rx_bytes/tx_bytes alongside its port MIB. Those are not a safe fallback.
wan_pair() {
 awk -v kind="$1" '
 function take(k,d) {
  if (NF!=2 || $2!~/^[0-9]+$/ || $2+0>9007199254740991 || seen[k,d]++) bad=1
  value[k,d]=$2
 }
 kind=="mac" {
  if ($1=="eth-mac-OctetsReceivedOK:") take("mac",1)
  if ($1=="eth-mac-OctetsTransmittedOK:") take("mac",2)
  next
 }
 $1=="RxBytes:"        {take("mt7530",1)}
 $1=="TxBytes:"        {take("mt7530",2)}
 $1=="RxGoodByte:"     {take("qca8k",1)}
 $1=="TxByte:"         {take("qca8k",2)}
 $1=="in_good_octets:" {take("mv88e6xxx",1)}
 $1=="out_octets:"     {take("mv88e6xxx",2)}
 kind=="mtk" && $1=="rx_bytes:" {take("mtk",1)}
 kind=="mtk" && $1=="tx_bytes:" {take("mtk",2)}
 END {
  split("mac mt7530 qca8k mv88e6xxx mtk", names, " ")
  for (i in names) {
   k=names[i]
   if (seen[k,1] && seen[k,2]) {pair=k; n++}
  }
  if (bad || n!=1 || !(value[pair,1]+0 || value[pair,2]+0)) exit 1
  printf "%s %s %s\n", pair, value[pair,1], value[pair,2]
 }'
}

wan_ethtool() {
 if [ "$1" = mac ]; then
  stats=$(ethtool -S "$port" --groups eth-mac 2>/dev/null) || return 1
 else
  stats=$(ethtool -S "$port" 2>/dev/null) || return 1
 fi
 pair=$(printf '%s\n' "$stats" | wan_pair "$1") || return 1
 read -r profile wan_rx wan_tx <<PAIR
$pair
PAIR
}

# A selected profile is pinned for the whole measurement interval.
wan_read() {
 case "$1" in
  '') wan_ethtool mac || wan_ethtool port ||
       { ethtool -i "$port" 2>/dev/null | grep -Eq '^driver:[[:space:]]+mtk_soc_eth$' && wan_ethtool mtk; };;
  *) wan_ethtool "$1" && [ "$profile" = "$1" ];;
 esac
}

wan_probe() {
 command -v ethtool >/dev/null && wan_port "$1" "$2" && wan_read ''
}
