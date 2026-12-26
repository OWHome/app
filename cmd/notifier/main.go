// The Linux companion is started by procd. No credentials in argv, terminal
// output or system logs. Its only network API is the Telegram Bot API.
package main

import (
	"crypto/rand"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	bot "openwrt.home/native/services/telegram"
)

const root = "/etc/openwrt-home-telegram"
const ctl = "/tmp/openwrt-home-telegram"
const configPath = root + "/config"
const service = "/etc/init.d/openwrt-home-telegram"
const link = "/etc/rc.d/S98openwrt-home-telegram"

type config struct {
	Token    string
	Chat     int64
	Revision string
	Options  bot.Options
}
type health struct {
	Last   int64
	Count  int
	Failed bool
}

func atomic(name string, data []byte, mode os.FileMode) bool {
	f, err := os.CreateTemp(filepath.Dir(name), ".write-")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	ok := err == nil && f.Chmod(mode) == nil && f.Sync() == nil
	return f.Close() == nil && ok && os.Rename(f.Name(), name) == nil
}
func save(path string, v any) bool {
	b, e := json.Marshal(v)
	if e != nil {
		return false
	}
	defer clear(b)
	return atomic(path, b, 0600)
}
func load() (config, bool) {
	var c config
	raw := read(configPath, 8192)
	ok := json.Unmarshal([]byte(raw), &c) == nil && bot.ValidToken(c.Token) && c.Chat > 0 && len(c.Revision) == 26 && c.Options.Valid()
	return c, ok
}
func heartbeat() health {
	var h health
	json.Unmarshal([]byte(read(ctl+"/heartbeat", 1024)), &h)
	return h
}
func status(c config) bot.Status {
	h := heartbeat()
	age := time.Now().Unix() - h.Last
	return bot.Status{Installed: true, Running: h.Last > 0 && age >= 0 && age < 90, Pending: h.Count, Failed: h.Failed, Revision: c.Revision, Options: c.Options}
}
func runService(action string) bool {
	cmd := exec.Command(service, action)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	return cmd.Run() == nil
}
func restart() bool {
	os.Remove(ctl + "/heartbeat")
	if !runService("restart") {
		return false
	}
	for range 30 {
		if heartbeat().Last > 0 {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	return false
}
func cleanData() {
	for _, file := range []string{root + "/config", root + "/notify", root + "/owner", root, ctl + "/heartbeat", ctl + "/rate"} {
		os.Remove(file)
	}
}
func purge() { os.Remove(link); os.Remove(service); cleanData() }
func install(c config) bool {
	if os.Mkdir(root, 0700) != nil {
		return false
	}
	var ok, createdService, createdLink bool
	defer func() {
		if ok {
			return
		}
		if createdLink {
			os.Remove(link)
		}
		if createdService {
			os.Remove(service)
		}
		cleanData()
	}()
	binary, err := os.ReadFile("/proc/self/exe")
	if err != nil || len(binary) > 10<<20 {
		return false
	}
	if !atomic(root+"/notify", binary, 0700) || !save(configPath, c) || !atomic(root+"/owner", []byte(bot.Owner), 0600) {
		return false
	}
	// Never replace another init script, even if it appeared during pairing.
	f, err := os.OpenFile(service, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0700)
	if err != nil {
		return false
	}
	createdService = true
	_, err = f.WriteString(bot.Init)
	syncErr := f.Sync()
	if f.Close() != nil || syncErr != nil || err != nil || os.Symlink(service, link) != nil {
		return false
	}
	createdLink = true
	if !restart() {
		runService("stop")
		return false
	}
	ok = true
	return true
}

// Rate control covers test messages, recovery bursts and procd respawns.
func writeRate(t int64) bool { return atomic(ctl+"/rate", []byte(strconv.FormatInt(t, 10)), 0600) }
func send(c config, text string) string {
	now := time.Now().Unix()
	wait := number(read(ctl+"/rate", 64))
	if wait > now && wait <= now+86400 {
		return "limited"
	}
	if !writeRate(now + 60) {
		return "storage"
	}
	retry, err := (bot.Client{}).Send(c.Token, c.Chat, text)
	if err == nil {
		return ""
	}
	writeRate(now + int64(max(120, retry)))
	return "telegram"
}

func dispatch(r bot.Request) bot.Response {
	now := time.Now().Unix()
	var s bot.Status
	var c config
	if r.Action != "pair" {
		var ok bool
		c, ok = load()
		if !ok {
			return failed("conflict")
		}
		s = status(c)
		if r.Action == "status" {
			return bot.Response{Status: &s}
		}
	}
	offer, e := s.Prepare(r, now)
	if e != nil || offer.Token != r.Approval {
		return failed("stale")
	}
	switch r.Action {
	case "pair":
		id, e := (bot.Client{}).Bind(*r.Pair, now)
		if e != nil {
			return failed(e.Error())
		}
		c = config{Token: r.Pair.Token, Chat: id, Revision: rand.Text(), Options: bot.Options{Topics: []string{}}}
		if !install(c) {
			return failed("storage")
		}
	case "apply":
		c.Options = *r.Options
		c.Revision = rand.Text()
		if !save(configPath, c) {
			return failed("storage")
		}
	case "test":
		if reason := send(c, "🔔 OWHome · тестовое уведомление"); reason != "" {
			return failed(reason)
		}
	case "restart":
		if !restart() {
			return failed("uncertain")
		}
	case "remove":
		if !runService("stop") {
			return failed("uncertain")
		}
		purge()
		return bot.Response{Status: &bot.Status{Options: bot.Options{Topics: []string{}}}}
	default:
		return failed("denied")
	}
	s = status(c)
	return bot.Response{Status: &s}
}
func failed(reason string) bot.Response { return bot.Response{Error: reason} }
func lock() *os.File {
	f, e := os.OpenFile(ctl+"/operation", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return nil
	}
	return f
}
func control() bot.Response {
	d := json.NewDecoder(io.LimitReader(os.Stdin, 8192))
	d.DisallowUnknownFields()
	var req bot.Request
	if d.Decode(&req) != nil || d.Decode(&struct{}{}) != io.EOF {
		return failed("denied")
	}
	f := lock()
	if f == nil {
		return failed("storage")
	}
	defer f.Close()
	return dispatch(req)
}
func wanReady() bool {
	out, ok := command("ubus", "call", "network.interface.wan", "status")
	var state struct{ Up bool }
	return ok && json.Unmarshal([]byte(out), &state) == nil && state.Up
}
func watch() {
	if os.MkdirAll(ctl, 0700) != nil {
		return
	}
	dir, e := os.Lstat(ctl)
	if e != nil || !dir.IsDir() || dir.Mode().Perm() != 0700 || dir.Sys().(*syscall.Stat_t).Uid != 0 {
		return
	}
	var m bot.Monitor
	var cpu cpuTime
	var failedDelivery bool
	save(ctl+"/heartbeat", health{Last: time.Now().Unix()})
	for {
		c, ok := load()
		if !ok {
			return
		}
		now := time.Now()
		if len(c.Options.Topics) > 0 && now.Unix() >= 1700000000 {
			s := sample(c.Options, &cpu, now)
			m.Observe(c.Options, s)
			if len(m.Queue) > 0 && wanReady() {
				f := lock()
				if f == nil {
					return
				}
				current, ok := load()
				if ok && c.Revision == current.Revision {
					switch send(c, m.Message()) {
					case "":
						m.Delivered()
						failedDelivery = false
					case "limited":
					default:
						failedDelivery = true
					}
				}
				f.Close()
			}
		} else {
			m = bot.Monitor{}
			cpu = cpuTime{}
			failedDelivery = false
		}
		save(ctl+"/heartbeat", health{Last: time.Now().Unix(), Count: len(m.Queue), Failed: failedDelivery})
		time.Sleep(30 * time.Second)
	}
}
func main() {
	syscall.Umask(0077)
	if len(os.Args) != 2 || os.Geteuid() != 0 {
		return
	}
	if os.Args[1] == "watch" {
		watch()
		return
	}
	if os.Args[1] == "control" {
		json.NewEncoder(os.Stdout).Encode(control())
	}
}
