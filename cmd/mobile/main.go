package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"

	"openwrt.home/native/services/mobile"
)

const root = "/etc/openwrt-home-mobile"
const tmp = "/tmp/openwrt-home-mobile"
const mobileInitPath = "/etc/init.d/openwrt-home-mobile"
const link = "/etc/rc.d/S98openwrt-home-mobile"

var access = Access{dir: root, tmp: tmp}

func secureTmp() bool {
	if os.MkdirAll(tmp, 0700) != nil {
		return false
	}
	d, e := os.Lstat(tmp)
	return e == nil && d.IsDir() && d.Mode().Perm() == 0700 && d.Sys().(*syscall.Stat_t).Uid == 0
}
func create(path string, data []byte, mode os.FileMode) bool {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if e != nil {
		return false
	}
	_, e = f.Write(data)
	ok := e == nil && f.Sync() == nil
	if f.Close() != nil || !ok {
		os.Remove(path)
		return false
	}
	return true
}
func initAction(action string) bool {
	cmd := exec.Command(mobileInitPath, action)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	return cmd.Run() == nil
}
func ready() bool {
	var pid int
	if !load(tmp+"/pid", &pid) || pid <= 1 {
		return false
	}
	path, e := os.Readlink("/proc/" + strconv.Itoa(pid) + "/exe")
	return e == nil && path == root+"/panel"
}
func restart() bool {
	os.Remove(tmp + "/pid")
	if !initAction("restart") {
		return false
	}
	for range 45 {
		if ready() {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
func cleanup() {
	for _, path := range []string{root + "/empty", root + "/panel", root + "/config", root + "/owner", root, tmp + "/pid"} {
		os.Remove(path)
	}
}
func install(c mobile.Config) bool {
	if c.Status.Full && (!hasDashboard() || !phoneState(true)) {
		return false
	}
	if os.Mkdir(root, 0700) != nil {
		return false
	}
	var ok, started, linked bool
	defer func() {
		if ok {
			return
		}
		if linked {
			os.Remove(link)
		}
		if started {
			os.Remove(mobileInitPath)
		}
		cleanup()
	}()
	binary, e := os.ReadFile("/proc/self/exe")
	if e != nil || len(binary) > 14<<20 || os.Mkdir(root+"/empty", 0700) != nil {
		return false
	}
	if !create(root+"/panel", binary, 0700) || !save(root+"/config", c) || !create(root+"/owner", []byte(mobile.Owner), 0600) || !create(mobileInitPath, []byte(mobile.Init), 0700) {
		return false
	}
	started = true
	if os.Symlink(mobileInitPath, link) != nil {
		return false
	}
	linked = true
	if !restart() {
		initAction("stop")
		return false
	}
	ok = true
	return true
}
func admin() (mobile.Status, bool) {
	var q mobile.Command
	r := json.NewDecoder(io.LimitReader(os.Stdin, maxConfig))
	r.DisallowUnknownFields()
	if r.Decode(&q) != nil || r.Decode(&struct{}{}) != io.EOF {
		return mobile.Status{}, false
	}
	lock := access.lock()
	if lock == nil {
		return mobile.Status{}, false
	}
	defer lock.Close()
	var c mobile.Config
	var empty mobile.Status
	if q.Request.Action == "install" {
		if q.Config == nil || q.Config.Status.Manage != q.Request.Manage || q.Config.Status.Full != q.Request.Full || q.Config.Status.Installed || !validDelegation(*q.Config) || !install(*q.Config) {
			return empty, false
		}
		c = *q.Config
	} else if !load(root+"/config", &c) {
		return empty, false
	}
	s := c.Status
	s.Installed = true
	now := time.Now().Unix()
	switch q.Request.Action {
	case "install", "status":
	case "invite":
		if !ready() || !access.invite(q.Code, now) {
			return empty, false
		}
	case "restart":
		if !restart() {
			return empty, false
		}
	case "revoke":
		if !access.revoke() {
			return empty, false
		}
	case "remove":
		if !access.revoke() || !initAction("stop") {
			return empty, false
		}
		os.Remove(link)
		os.Remove(mobileInitPath)
		cleanup()
		return empty, true
	default:
		return empty, false
	}
	var session proof
	s.Paired = load(root+"/session", &session) && session.Issued <= now && now < session.Until
	s.Running = ready()
	return s, true
}
func network(s mobile.Status) bool {
	dev, e := net.InterfaceByName(s.LAN)
	if e != nil || dev.Flags&net.FlagUp == 0 || dev.Flags&net.FlagLoopback != 0 {
		return false
	}
	a, e := dev.Addrs()
	if e != nil {
		return false
	}
	for _, addr := range a {
		if addr.String() == fmt.Sprintf("%s/%d", s.IP, s.Prefix) {
			return true
		}
	}
	return false
}
func serve() {
	var c mobile.Config
	if !load(root+"/config", &c) || !validDelegation(c) {
		return
	}
	s := c.Status
	for i := 0; i < 45 && !network(s); i++ {
		time.Sleep(time.Second)
	}
	if !network(s) {
		return
	}
	lc := net.ListenConfig{Control: bind(s.LAN)}
	host := net.JoinHostPort(s.IP, mobile.Port)
	l, e := lc.Listen(context.Background(), "tcp4", host)
	if e != nil {
		return
	}
	file, e := l.(*net.TCPListener).File()
	l.Close()
	if e != nil {
		return
	}
	cmd := exec.Command(root+"/panel", "web")
	cmd.ExtraFiles = []*os.File{file}
	cmd.Env = []string{"GOMAXPROCS=1", "GOMEMLIMIT=16MiB", "PATH=/nonexistent"}
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if cmd.Start() != nil {
		file.Close()
		return
	}
	file.Close()
	defer func() { stdin.Close(); cmd.Process.Kill(); cmd.Wait(); os.Remove(tmp + "/pid") }()
	send := json.NewEncoder(stdin)
	if send.Encode(webConfig{Full: s.Full, Host: host, Network: fmt.Sprintf("%s/%d", s.IP, s.Prefix), Leaf: c.Leaf}) != nil {
		return
	}
	recv := bufio.NewScanner(stdout)
	recv.Buffer(make([]byte, 4096), maxRequest+4096)
	if !recv.Scan() || recv.Text() != "true" || !save(tmp+"/pid", cmd.Process.Pid) {
		return
	}
	b := broker{conf: c}
	for recv.Scan() {
		var q call
		parser := json.NewDecoder(bytes.NewReader(recv.Bytes()))
		parser.DisallowUnknownFields()
		if parser.Decode(&q) != nil || parser.Decode(&struct{}{}) != io.EOF || !network(s) {
			return
		}
		if send.Encode(b.dispatch(q)) != nil {
			return
		}
	}
}
func main() {
	syscall.Umask(0077)
	if len(os.Args) != 2 || os.Geteuid() != 0 {
		return
	}
	if os.Args[1] == "web" {
		web()
		return
	}
	if !secureTmp() {
		return
	}
	switch os.Args[1] {
	case "serve":
		serve()
	case "admin":
		if s, ok := admin(); ok {
			json.NewEncoder(os.Stdout).Encode(s)
		}
	}
}
