package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"openwrt.home/native/dns"
	"openwrt.home/native/driver"
	"openwrt.home/native/service"
	"openwrt.home/native/services/mobile"
	"openwrt.home/plugins"
	"openwrt.home/policy"
)

type device struct {
	Exit string `json:"exit,omitempty"`
	MAC  string `json:"mac"`
	Mode string `json:"mode"`
	IP   string `json:"ip"`
}
type view struct {
	Full      bool     `json:"full,omitempty"`
	Uptime    string   `json:"uptime"`
	Available string   `json:"available"`
	WAN       bool     `json:"wan"`
	Service   string   `json:"service,omitempty"`
	Enabled   bool     `json:"enabled"`
	Connected bool     `json:"connected"`
	Devices   []device `json:"devices"`
	Manage    bool     `json:"manage"`
	Selected  int      `json:"selected"`
	Names     []string `json:"names"`
}
type change struct {
	owner, ticket, token, confirm string
	until                         int64
	req                           service.Request
}
type broker struct {
	dashboardPending *dashboardPlan
	job              *dashboardJob
	conf             mobile.Config
	pending          change
	collected        time.Time
	last             view
}

func execute(script string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 28*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "/bin/sh", "-s")
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.Stdin = strings.NewReader(script)
	out, e := cmd.StdoutPipe()
	if e != nil {
		return "", e
	}
	if e = cmd.Start(); e != nil {
		return "", e
	}
	limit := dns.OutputLimit(script)
	data, e := io.ReadAll(io.LimitReader(out, int64(limit+1)))
	out.Close()
	if cmd.Wait() != nil || e != nil || len(data) > limit {
		return "", errors.New("state")
	}
	return string(data), nil
}
func delegatedProvider(c mobile.Config) (plugins.Package, error) {
	if !c.Status.Manage || c.Status.Full {
		return plugins.Package{}, plugins.ErrDenied
	}
	pkg, err := plugins.Inspect(c.Provider)
	if err != nil || len(pkg.Program) == 0 || !slices.Contains(pkg.Manifest.Permissions, "service.manage") || !slices.Contains(pkg.Manifest.Permissions, "policy.protect") {
		return plugins.Package{}, plugins.ErrDenied
	}
	return pkg, nil
}
func validDelegation(c mobile.Config) bool {
	if !c.Status.Manage {
		return len(c.Provider) == 0
	}
	pkg, err := delegatedProvider(c)
	if err != nil {
		return false
	}
	engine, err := pkg.Open()
	if err != nil {
		return false
	}
	engine.Close()
	return true
}
func readService(engine *driver.Engine) (service.Status, error) {
	raw, e := execute(service.Inspect(engine.Runtime))
	if e != nil {
		return service.Status{}, e
	}
	text, e := execute(dns.Inspect())
	if e != nil {
		return service.Status{}, e
	}
	d, e := dns.Parse(text)
	if e != nil {
		return service.Status{}, e
	}
	return service.Parse(raw, d, engine)
}
func (b *broker) overview() answer {
	if time.Since(b.collected) < 8*time.Second {
		return answer{Status: 200, Data: &b.last}
	}
	v := view{Full: b.conf.Status.Full, Devices: []device{}, Names: []string{}}
	raw, e := execute(`
lan=$(ubus call network.interface.lan status | jsonfilter -e '@.l3_device')
case "$lan" in ''|[.-]*|*[!0-9a-zA-Z_.-]*) exit 1;; esac
ubus call network.interface.wan status | jsonfilter -e '@.up'
cut -d. -f1 /proc/uptime
awk '/^MemAvailable:/{print int($2/1024)}' /proc/meminfo
ip -4 neigh show dev "$lan" | awk 'NR<=128{for(i=2;i<NF;i++) if($i=="lladdr")print tolower($(i+1)),$1}'
if [ -r /tmp/dhcp.leases ];then awk 'NR<=128 && NF>=4{print tolower($2),$3}' /tmp/dhcp.leases;fi
`)
	f := strings.Split(raw, "\n")
	if e != nil || len(f) < 4 {
		return reject(503, "offline")
	}
	v.WAN = f[0] == "true"
	if n, e := strconv.ParseUint(f[1], 10, 52); e == nil {
		v.Uptime = fmt.Sprintf("%d ч %d мин", n/3600, n%3600/60)
	}
	if n, e := strconv.ParseUint(f[2], 10, 42); e == nil {
		v.Available = fmt.Sprintf("%d МиБ", n)
	}
	ids := map[string]bool{}
	if pkg, e := delegatedProvider(b.conf); e == nil {
		engine, err := pkg.Open()
		if err != nil {
			return reject(503, "offline")
		}
		defer engine.Close()
		s, err := readService(engine)
		if err == nil && s.Installed && s.Reason == "" && !s.Repair {
			v.Service = pkg.Manifest.Name
			v.Enabled = s.Enabled
			v.Connected = s.Connected
			v.Manage = b.conf.Status.Manage
			if v.Manage {
				v.Names = s.Names
				v.Selected = s.Selected
			}
			for _, row := range s.Devices {
				ids[row.MAC] = true
				d := device{MAC: row.MAC, Mode: row.Mode}
				if index, ok := s.Pins[row.MAC]; ok && v.Manage {
					d.Exit = s.Names[index]
				}
				v.Devices = append(v.Devices, d)
			}
		}
	}
	for _, line := range f[3:] {
		fields := strings.Fields(line)
		if len(fields) != 2 || !policy.ValidMAC(fields[0]) || net.ParseIP(fields[1]).To4() == nil {
			continue
		}
		mac := fields[0]
		if ids[mac] {
			for i := range v.Devices {
				if v.Devices[i].MAC == mac && v.Devices[i].IP == "" {
					v.Devices[i].IP = fields[1]
				}
			}
		} else if len(v.Devices) < 128 {
			ids[mac] = true
			v.Devices = append(v.Devices, device{MAC: mac, Mode: "direct", IP: fields[1]})
		}
	}
	b.collected = time.Now()
	b.last = v
	return answer{Status: 200, Data: &v}
}
func (b *broker) sshOK() bool {
	addr := net.JoinHostPort(b.conf.Status.IP, strconv.Itoa(b.conf.Status.SSH))
	conn, e := net.DialTimeout("tcp4", addr, 3*time.Second)
	if e != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(4 * time.Second))
	match := false
	_, _, _, _ = ssh.NewClientConn(conn, addr, &ssh.ClientConfig{User: "root", HostKeyCallback: func(_ string, _ net.Addr, pub ssh.PublicKey) error {
		match = ssh.FingerprintSHA256(pub) == b.conf.Pin
		return errors.New("stop before authentication")
	}})
	return match
}
func (b *broker) prepare(r service.Request) (service.Proposal, error) {
	if !b.conf.Status.Manage || !slices.Contains([]string{"select", "device", "start", "stop"}, r.Action) {
		return service.Proposal{}, errors.New("denied")
	}
	pkg, e := delegatedProvider(b.conf)
	if e != nil {
		return service.Proposal{}, e
	}
	engine, e := pkg.Open()
	if e != nil {
		return service.Proposal{}, e
	}
	defer engine.Close()
	s, e := readService(engine)
	if e != nil || !s.Installed || s.Repair {
		return service.Proposal{}, errors.New("denied")
	}
	if r.Action == "select" && (r.Index < 0 || r.Index >= len(s.Names)) {
		return service.Proposal{}, errors.New("denied")
	}
	if r.Action == "device" {
		if !slices.Contains([]string{"direct", "service", "guard", "strict"}, r.Mode) {
			return service.Proposal{}, errors.New("denied")
		}
		// Delegated access may strengthen a lock. Only the Mac may lower it.
		for _, row := range s.Devices {
			if row.MAC == r.MAC && ((row.Mode == "strict" && r.Mode != "strict") || (row.Mode == "guard" && r.Mode != "strict" && r.Mode != "guard")) {
				return service.Proposal{}, errors.New("protected")
			}
		}
	}
	return s.Prepare(r, service.Grants{Service: true, Protect: true})
}
func (b *broker) dispatch(q call) answer {
	now := time.Now().Unix()
	lock := access.lock()
	if lock == nil {
		return reject(503, "busy")
	}
	defer lock.Close()
	if q.Action == "pair" {
		if v, ok := access.pair(q.Code, now); ok {
			b.pending = change{}
			b.resetDashboard()
			return answer{Status: 200, Session: v}
		}
		return reject(403, "invitation")
	}
	if !access.valid(q.Auth, now) {
		return reject(401, "login")
	}
	if q.Action == "logout" {
		b.resetDashboard()
		if !access.revoke() {
			return reject(503, "busy")
		}
		return answer{Status: 200}
	}
	if q.Action == "status" {
		return b.overview()
	}
	if strings.HasPrefix(q.Action, "dashboard") {
		return b.dashboardCall(q)
	}
	if !b.conf.Status.Manage {
		return reject(403, "denied")
	}
	prev := b.pending
	switch q.Action {
	case "select", "device", "start", "stop":
		r := service.Request{Action: q.Action, Index: q.Index, MAC: q.MAC, Mode: q.Mode}
		p, e := b.prepare(r)
		if e != nil {
			if e.Error() == "protected" {
				return reject(403, "protected")
			}
			return reject(409, "stale")
		}
		summary := "Общий сервер · " + p.Selected
		switch q.Action {
		case "device":
			summary = q.MAC + " → " + map[string]string{"service": "Через службу", "direct": "Напрямую", "guard": "С защитой", "strict": "Строгая защита"}[q.Mode]
		case "start":
			summary = "Запустить службу · " + p.Selected
		case "stop":
			summary = "Выключить службу. У защищённых устройств закроется интернет, остальные выйдут напрямую."
		}
		b.pending = change{owner: digest(q.Auth), ticket: rand.Text(), req: r, until: now + 60, token: p.Token}
		return answer{Status: 200, Summary: summary, Ticket: b.pending.ticket}
	case "trial", "confirm":
		if q.Ticket == "" || q.Ticket != prev.ticket || prev.owner != digest(q.Auth) || prev.until <= now {
			return reject(409, "stale")
		}
		b.pending = change{}
		b.collected = time.Time{}
		if q.Action == "trial" {
			if prev.confirm != "" {
				return reject(409, "stale")
			}
			p, e := b.prepare(prev.req)
			if e != nil || p.Token != prev.token || p.Download || !b.sshOK() {
				return reject(409, "stale")
			}
			stage, confirm := p.Scripts()
			if result, e := execute(stage); e != nil || result != "trial\n" {
				return reject(503, "rollback")
			}
			b.pending = change{owner: prev.owner, ticket: rand.Text(), until: now + 42, confirm: confirm}
			return answer{Status: 200, Ticket: b.pending.ticket}
		}
		if prev.confirm == "" || !b.sshOK() {
			return reject(409, "rollback")
		}
		if result, e := execute(prev.confirm); e != nil || result != "confirmed\n" {
			return reject(503, "rollback")
		}
		return answer{Status: 200}
	default:
		return reject(403, "denied")
	}
}

func (b *broker) resetDashboard() {
	if b.job != nil {
		b.job.cancel()
	}
	b.dashboardPending = nil
	b.job = nil
}
