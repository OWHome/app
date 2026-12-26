package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	bot "openwrt.home/native/services/telegram"
)

func read(name string, limit int64) string {
	file, e := os.Open(name)
	if e != nil {
		return ""
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, limit+1))
	if e != nil || len(raw) > int(limit) {
		return ""
	}
	return string(raw)
}
func number(s string) int64 {
	n, e := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	if e != nil {
		return -1
	}
	return n
}

type cpuTime struct{ total, idle int64 }

func times(line string) cpuTime {
	fields := strings.Fields(line)
	var t cpuTime
	if len(fields) < 9 || fields[0] != "cpu" {
		return t
	}
	for i, s := range fields[1:9] {
		n := number(s)
		if n < 0 || math.MaxInt64-t.total < n {
			return cpuTime{}
		}
		t.total += n
		if i == 3 || i == 4 {
			t.idle += n
		}
	}
	return t
}
func percent(prev, next cpuTime) float64 {
	total := next.total - prev.total
	idle := next.idle - prev.idle
	if prev.total <= 0 || total <= 0 || idle < 0 || idle > total {
		return -1
	}
	return 100 * float64(total-idle) / float64(total)
}
func monthly(raw string, now time.Time) uint64 {
	lines := strings.Split(raw, "\n")
	meta := strings.Fields(lines[0])
	if len(meta) != 7 || meta[0] != "M1" || meta[1] != now.Format("20060102") {
		return 0
	}
	stamp := number(meta[2])
	if stamp > now.Unix() || stamp < now.Unix()-100 {
		return 0
	}
	for _, line := range lines[1:] {
		parts := strings.Fields(line)
		if len(parts) == 7 && parts[0] == "WAN" {
			a, errA := strconv.ParseUint(parts[5], 10, 64)
			b, errB := strconv.ParseUint(parts[6], 10, 64)
			if errA != nil || errB != nil || math.MaxUint64-a < b {
				return 0
			}
			return a + b
		}
	}
	return 0
}

func command(program string, args ...string) (string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	pipe, e := cmd.StdoutPipe()
	if e != nil || cmd.Start() != nil {
		return "", false
	}
	b, e := io.ReadAll(io.LimitReader(pipe, 65537))
	pipe.Close()
	if cmd.Wait() != nil || e != nil || len(b) > 65536 {
		return "", false
	}
	return string(b), true
}
func reach(ok bool) string {
	if ok {
		return "up"
	}
	return "down"
}

var serviceID = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)

func serviceHealth(now int64) string {
	matches, err := filepath.Glob("/etc/openwrt-home-*/active")
	if err != nil || len(matches) != 1 {
		return ""
	}
	base := filepath.Dir(matches[0]) + "/"
	id := strings.TrimPrefix(filepath.Base(filepath.Dir(matches[0])), "openwrt-home-")
	if !serviceID.MatchString(id) || strings.TrimSpace(read(base+"owner", 128)) != "OpenWrt Home "+strings.ToUpper(id)+" v1" {
		return ""
	}
	slot := strings.TrimSpace(read(base+"active", 16))
	if slot != "a" && slot != "b" {
		return ""
	}
	enabled := strings.TrimSpace(read(base+slot+"/enabled", 16))
	if enabled == "off" {
		return "off"
	}
	if enabled != "on" {
		return ""
	}
	t := number(read("/tmp/openwrt-home-"+id+"/healthy", 32))
	if t < 0 || t > now || now-t >= 40 {
		return "down"
	}
	_, ok := command("nft", "list", "chain", "inet", "owh_"+id, "owh_owned_v1")
	return reach(ok)
}
func devices() []string {
	var found []string
	remember := func(mac string) {
		address, err := net.ParseMAC(mac)
		if err != nil || len(address) != 6 || len(found) >= 512 {
			return
		}
		found = append(found, fmt.Sprintf("%x", sha256.Sum256(address)))
	}
	leases := read("/tmp/dhcp.leases", 128*1024)
	if leases != "" {
		found = []string{}
	}
	for _, line := range strings.Split(leases, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 1 {
			remember(fields[1])
		}
	}
	if out, ok := command("iw", "dev"); ok {
		n := 0
		for _, line := range strings.Split(out, "\n") {
			fields := strings.Fields(line)
			if len(fields) != 2 || fields[0] != "Interface" || len(fields[1]) > 15 || n >= 16 {
				continue
			}
			n++
			entries, ok := command("iw", "dev", fields[1], "station", "dump")
			if ok {
				for _, item := range strings.Split(entries, "\n") {
					v := strings.Fields(item)
					if len(v) > 1 && v[0] == "Station" {
						remember(v[1])
					}
				}
			}
		}
	}
	return found
}
func sample(o bot.Options, prev *cpuTime, now time.Time) bot.Sample {
	s := bot.Sample{Time: now.Unix(), CPU: -1, Temp: -1, MemoryMB: -1}
	if o.Has("cpu") {
		t := times(strings.SplitN(read("/proc/stat", 128*1024), "\n", 2)[0])
		s.CPU = percent(*prev, t)
		*prev = t
	}
	if o.Has("temp") {
		if t := number(read("/sys/class/thermal/thermal_zone0/temp", 32)); t >= 0 {
			s.Temp = float64(t) / 1000
		}
	}
	if o.Has("ram") {
		for _, line := range strings.Split(read("/proc/meminfo", 16384), "\n") {
			parts := strings.Fields(line)
			if len(parts) >= 2 && parts[0] == "MemAvailable:" && number(parts[1]) >= 0 {
				s.MemoryMB = float64(number(parts[1])) / 1024
				break
			}
		}
	}
	if o.Has("device") {
		s.Devices = devices()
	}
	if o.Has("pppoe") || o.Has("wan") || o.Has("dns") {
		if out, ok := command("ubus", "call", "network.interface.wan", "status"); ok {
			var link struct{ Up *bool }
			if json.Unmarshal([]byte(out), &link) == nil && link.Up != nil {
				s.Link = reach(*link.Up)
			}
		}
	}
	if s.Link == "up" && (o.Has("wan") || o.Has("dns")) {
		_, ok := command("ping", "-c", "1", "-W", "2", "1.1.1.1")
		s.IP = reach(ok)
		if ok && o.Has("dns") {
			out, ok := command("nslookup", "-type=A", "-retry=1", "-timeout=3", "example.com", "127.0.0.1")
			s.DNS = reach(ok && strings.Contains(out, "Name:"))
		}
	}
	if o.Has("servicedown") || o.Has("serviceup") || o.Has("serviceoff") {
		t, _, _ := strings.Cut(read("/proc/uptime", 96), ".")
		s.Service = serviceHealth(number(t))
	}
	if o.Has("traffic") {
		s.Month = now.Year()*100 + int(now.Month())
		s.Bytes = monthly(read("/tmp/openwrt-home-meter/counts", 128*1024), now)
	}
	return s
}
