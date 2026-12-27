package main

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"openwrt.home/native"
	"openwrt.home/native/dns"
	"openwrt.home/native/service"
	"openwrt.home/plugins"
)

func (o *operation) extensions(c command) reply {
	r := o.req
	r.Op, r.Password = "extensions", ""
	change := &plugins.Change{Action: c.Action, ID: c.ID}
	r.Change = change
	switch c.Action {
	case "install", "panel", "check", "enable", "rollback":
	case "file":
		if len(c.Archive) == 0 || len(c.Archive) > 524288 {
			return fail("archive")
		}
		data, err := base64.StdEncoding.DecodeString(c.Archive)
		if err != nil || len(data) == 0 || len(data) > 393216 {
			return fail("archive")
		}
		change.Action, change.Archive = "install", data
	case "github":
		if len(c.Repository) == 0 || len(c.Repository) > 180 {
			return fail("source")
		}
		change.Action, r.Repository = "install", c.Repository
	case "threshold":
		if c.Threshold < 1 || c.Threshold > 95 {
			return fail("invalid")
		}
		change.Threshold = c.Threshold
	case "disable", "remove":
		verb := map[string]string{"disable": "Отключить", "remove": "Удалить"}[c.Action]
		if !o.approve(verb + " расширение " + c.ID + " на компьютере? Уже применённые настройки роутера продолжат действовать.") {
			return fail("cancelled")
		}
	default:
		return fail("denied")
	}
	result := o.call(r)
	if p := result.Approval; p != nil {
		m := p.Manifest
		verb := "Установить"
		if c.Action == "rollback" {
			verb = "Вернуть предыдущую версию"
		}
		if !o.approve(fmt.Sprintf("%s %s %s (%s)?\n\nИздатель · %s\nОтпечаток · %s\n\nРазрешения\n%s\n\nПродолжай, только если доверяешь издателю и указанным разрешениям.", verb, m.Name, m.Version, m.ID, m.Publisher, p.Fingerprint, strings.Join(m.Permissions, "\n"))) {
			return fail("cancelled")
		}
		r.Repository = ""
		change.Approval, change.Archive = p.Token, result.Archive
		result = o.call(r)
	}
	return present(result)
}

func (o *operation) backups(c command) reply {
	list := o.req
	list.Op, list.Password, list.Change = "extensions", "", &plugins.Change{Action: "list"}
	info := o.call(list)
	if info.Error != "" {
		return fail("backupStorage")
	}
	stores := map[string]vault{}
	for _, key := range []string{"dns", "previousDNS", "service", "previousService"} {
		scope := ""
		if key == "service" || key == "previousService" {
			scope = info.RecoveryScope
			if scope == "" {
				continue
			}
		}
		stores[key] = o.vault(o.req, key, scope)
	}
	inventory := func() reply {
		copies := map[string]int64{}
		for key, store := range stores {
			fi, err := os.Lstat(filepath.Join(o.dir, store.name))
			if err == nil && fi.Mode().IsRegular() {
				copies[key] = fi.ModTime().UnixMilli()
			}
		}
		return reply{"copies": copies}
	}
	if c.Action == "status" {
		return inventory()
	}
	store, ok := stores[c.Copy]
	if !ok {
		return fail("denied")
	}
	auto := strings.HasPrefix(c.Copy, "previous")
	isService := c.Copy == "service" || c.Copy == "previousService"
	group, label := "dns", "фильтра DNS"
	if isService {
		group, label = "service", "службы с профилями и ключами"
	}
	switch c.Action {
	case "recover":
		data, err := store.read()
		if err != nil {
			return fail("backupInvalid")
		}
		defer clear(data)
		result := o.change(command{Op: group, Action: "recover"}, data, auto)
		if result["error"] != nil {
			return result
		}
	case "delete":
		kind := "ручную"
		if auto {
			kind = "автоматическую"
		}
		if !o.approve("Безвозвратно удалить " + kind + " копию " + label + " с компьютера? Роутер не изменится.") {
			return fail("cancelled")
		}
		if o.forget(store.name) != nil {
			return fail("backupStorage")
		}
	case "save":
		if auto {
			return fail("denied")
		}
		if !o.approve("Сохранить зашифрованную копию " + label + " в профиле пользователя? Предыдущая ручная копия будет заменена.") {
			return fail("cancelled")
		}
		r := o.req
		r.Op = group
		if isService {
			r.Service = &service.Request{Action: "backup"}
		} else {
			r.DNS = &dns.Request{Action: "backup"}
		}
		result := o.call(r)
		defer clear(result.SecureCopy)
		if result.Error != "" {
			return fail(result.Error)
		}
		if len(result.SecureCopy) == 0 {
			return fail("noConfig")
		}
		if store.save(result.SecureCopy) != nil {
			return fail("backupStorage")
		}
	default:
		return fail("denied")
	}
	return inventory()
}

// Preserve the source when restoring an automatic backup.
func (o *operation) savePrevious(r native.Request, result native.Reply, preserve bool) string {
	defer clear(result.SecureCopy)
	if preserve {
		return ""
	}
	kind, scope := "previousDNS", ""
	if p := result.ServicePlan; p != nil {
		if p.Action != "remove" && (p.Action != "recover" || p.Download) {
			return ""
		}
		kind, scope = "previousService", p.RecoveryScope
		if scope == "" {
			return "backupStorage"
		}
	} else if p := result.Plan; p == nil || p.Action != "remove" && len(result.SecureCopy) == 0 {
		return ""
	}
	if len(result.SecureCopy) == 0 {
		return "noConfig"
	}
	if o.vault(r, kind, scope).save(result.SecureCopy) != nil {
		return "backupStorage"
	}
	return ""
}
