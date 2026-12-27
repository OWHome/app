package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"openwrt.home/native"
	bot "openwrt.home/native/services/telegram"
	"openwrt.home/policy"
)

// The only Wails binding accepts UI intents. Passwords, host keys, plans,
// approvals, saved profiles and bot credentials are never decoded from JS.
type command struct {
	Op, Action, ID, Kind, Copy, Source, Repository, Archive string
	Host, User                                              string
	Port                                                    int
	Replace, CheckService                                   bool
	Threshold                                               int
	Down, Up, Overhead                                      int
	Manage, Full                                            *bool
	Options                                                 *bot.Options
	Config                                                  *policy.DNS
	Index                                                   *int
	MAC, Domain, Mode                                       string
	Routes                                                  *policy.Routes
}

type reply = map[string]any

func fail(code string) reply { return reply{"error": code} }

type Bridge struct {
	ctx        context.Context
	dir        string
	agents     fs.FS
	mu         sync.Mutex
	busy       bool
	generation uint64
	session    native.Request
}

type operation struct {
	*Bridge
	ticket uint64
	req    native.Request
}

func (o *operation) active() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.generation == o.ticket
}

func (o *operation) update(session native.Request) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.generation == o.ticket {
		o.session = session
	}
}

func (o *operation) call(req native.Request) native.Reply {
	if !o.active() {
		return native.Reply{Error: "cancelled"}
	}
	result := req.RunDesktop(o.agents)
	if !o.active() {
		return native.Reply{Error: "cancelled"}
	}
	return result
}

func (o *operation) approve(message string) bool {
	t := o.req.Target
	return o.active() && confirm(fmt.Sprintf("%s@%s · SSH %d\n\n%s", t.User, t.Host, t.Port, message)) && o.active()
}

func (b *Bridge) Send(raw string) reply {
	if len(raw) > 1<<20 {
		return fail("invalid")
	}
	var c command
	d := json.NewDecoder(strings.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(&c) != nil || d.Decode(new(any)) != io.EOF {
		return fail("denied")
	}
	b.mu.Lock()
	if c.Op == "disconnect" {
		b.generation++
		b.session = native.Request{}
		b.mu.Unlock()
		return reply{}
	}
	if b.busy {
		b.mu.Unlock()
		return fail("busy")
	}
	b.busy = true
	if c.Op == "connect" {
		b.session = native.Request{}
	}
	o := operation{b, b.generation, b.session}
	b.mu.Unlock()
	defer func() { b.mu.Lock(); b.busy = false; b.mu.Unlock() }()
	result := o.perform(c)
	if !o.active() {
		return fail("cancelled")
	}
	return result
}

func (o *operation) perform(c command) reply {
	t := native.Target{Host: c.Host, Port: c.Port, User: c.User}
	switch c.Op {
	case "last":
		data, _ := o.load("last.json")
		var last native.Target
		if json.Unmarshal(data, &last) != nil {
			return reply{}
		}
		return reply{"host": last.Host, "port": last.Port, "user": last.User}
	case "guide":
		name := map[string]string{"agent": "OWHome-AGENTS.md", "example": "manifest.json", "pack": "pack.mjs"}[c.Kind]
		if name == "" {
			return fail("denied")
		}
		data, err := bundle.ReadFile("dist/guide/" + name)
		if err != nil {
			return fail("storage")
		}
		return o.export(name, data)
	case "connect":
		return o.connect(t, c.Replace)
	case "forget":
		if o.req.Target == t {
			o.update(native.Request{})
		}
		if o.forget(o.vault(native.Request{Target: t}, "login", "").name) != nil {
			return fail("storage")
		}
		return reply{}
	}
	if o.req.Pin == "" {
		return fail("disconnected")
	}
	switch c.Op {
	case "refresh":
		return o.read()
	case "extensions":
		return o.extensions(c)
	case "backups":
		return o.backups(c)
	case "diagnose":
		if !o.approve("Проверить связь с роутера? Отправим ping на шлюз и 1.1.1.1 и проверим DNS на example.com. Провайдер увидит контрольный трафик.") {
			return fail("cancelled")
		}
		r := o.req
		r.Op, r.CheckService = "diagnose", c.CheckService
		return present(o.call(r))
	case "dns", "service", "sqm", "meter", "telegram", "mobile":
		return o.change(c, nil, false)
	}
	return fail("denied")
}

func (o *operation) export(name string, data []byte) reply {
	path, err := runtime.SaveFileDialog(o.ctx, runtime.SaveDialogOptions{DefaultFilename: name, Title: "Сохранить файл"})
	if err != nil {
		return fail("storage")
	}
	if path == "" || !o.active() {
		return fail("cancelled")
	}
	if os.WriteFile(path, data, 0600) != nil {
		return fail("storage")
	}
	return reply{}
}

func (o *operation) connect(t native.Target, replace bool) reply {
	o.req = native.Request{Target: t, Op: "probe"}
	probe := o.call(o.req)
	if probe.Error != "" {
		return fail(probe.Error)
	}
	if probe.Pin == "" {
		return fail("offline")
	}
	key := "host-" + hostID(t)
	trusted, err := o.load(key)
	if os.IsNotExist(err) {
		if !o.approve("Доверять ключу SSH? Сверь отпечаток с данными роутера перед входом.\n\n" + probe.Algorithm + "\n" + probe.Pin) {
			return fail("cancelled")
		}
		if o.store(key, []byte(probe.Pin)) != nil {
			return fail("storage")
		}
	} else if err != nil {
		return fail("storage")
	} else if string(trusted) != probe.Pin {
		return fail("changed")
	}
	o.req.Pin = probe.Pin
	login := o.vault(o.req, "login", "")
	if !replace {
		saved, _ := login.read()
		o.req.Password = string(saved)
		clear(saved)
	}
	remember := false
	if o.req.Password == "" {
		o.req.Password, remember = secret(fmt.Sprintf("Пароль SSH для %s@%s · порт %d\n\nОтпечаток ключа проверен. Пароль не передаётся странице.", t.User, t.Host, t.Port), "Сохранить пароль в профиле пользователя")
		if o.req.Password == "" {
			return fail("cancelled")
		}
	}
	result := o.read()
	if result["error"] != nil || !o.active() {
		return result
	}
	last, _ := json.Marshal(t)
	if o.store("last.json", last) != nil {
		result["warning"] = "storage"
	}
	if remember {
		if login.save([]byte(o.req.Password)) != nil {
			result["warning"] = "storage"
		}
	} else if replace && o.forget(login.name) != nil {
		result["warning"] = "storage"
	}
	return result
}

func (o *operation) read() reply {
	o.req.Op = "read"
	result := o.call(o.req)
	if result.Error != "" {
		if result.Error == "auth" || result.Error == "changed" {
			o.update(native.Request{})
		}
		return fail(result.Error)
	}
	var facts []string
	for line := range strings.SplitSeq(result.Raw, "\n") {
		if strings.HasPrefix(line, "arch\t") || strings.HasPrefix(line, "firmware\t") || strings.HasPrefix(line, "service\t") {
			facts = append(facts, line)
		}
	}
	o.req.Facts = strings.Join(facts, "\n")
	o.update(o.req)
	out := present(result)
	out["raw"], out["scope"] = result.Raw, account(o.req.Target)
	return out
}

func present(r native.Reply) reply {
	if r.Error != "" {
		return fail(r.Error)
	}
	out := reply{}
	if r.Extensions != nil {
		out["extensions"] = r.Extensions
	}
	if r.Available != nil {
		out["available"] = r.Available
	}
	if r.Panel != "" {
		out["panel"] = r.Panel
	}
	if r.Diagnostic != nil {
		out["diagnostic"] = r.Diagnostic
	}
	if r.MeterUpdated {
		out["meterUpdated"] = true
	}
	if r.DNS != nil {
		out["dns"] = r.DNS
	}
	if r.Service != nil {
		out["service"] = r.Service
	}
	if r.Prediction != nil {
		out["prediction"] = r.Prediction
	}
	if r.Mobile != nil {
		out["mobile"] = r.Mobile
	}
	if r.SQM != nil {
		out["sqm"] = r.SQM
	}
	if r.Telegram != nil {
		out["telegram"] = r.Telegram
	}
	return out
}
