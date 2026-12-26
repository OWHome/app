#!/bin/sh /etc/rc.common
START=98
USE_PROCD=1
start_service() {
 procd_open_instance
 procd_set_param command /etc/openwrt-home-telegram/notify watch
 procd_set_param env GOMEMLIMIT=20MiB GOMAXPROCS=1
 procd_set_param respawn 3600 10 5
 procd_set_param stdout 0
 procd_set_param stderr 0
 procd_close_instance
}
