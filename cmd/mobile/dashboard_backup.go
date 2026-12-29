package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"openwrt.home/native"
	"openwrt.home/native/dns"
	"openwrt.home/native/service"
	"openwrt.home/plugins"
	"openwrt.home/policy"
)

const maxBackup = policy.MaxDNSConfig
const stateMarker = "OpenWrt Home phone state v1\n"

type backupCommand struct {
	Action string `json:"action"`
	Copy   string `json:"copy,omitempty"`
}

func (q backupCommand) valid() bool {
	if q.Action == "status" {
		return q.Copy == ""
	}
	switch q.Copy {
	case "dns", "service", "previousDNS", "previousService":
	default:
		return false
	}
	switch q.Action {
	case "save":
		return q.Copy == "dns" || q.Copy == "service"
	case "recover", "delete":
		return true
	default:
		return false
	}
}

func backupKind(name string) string {
	if name == "dns" || name == "previousDNS" {
		return "dns"
	}
	return "service"
}

func privateFile(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	si, err := f.Stat()
	if err != nil || !si.Mode().IsRegular() || si.Mode().Perm() != 0600 || si.Sys().(*syscall.Stat_t).Uid != 0 || si.Size() > limit {
		return nil, errors.New("invalid storage")
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}

func phoneState(createDir bool) bool {
	if createDir {
		if err := os.Mkdir(dashboardHome, 0700); err == nil {
			if !create(filepath.Join(dashboardHome, "owner"), []byte(stateMarker), 0600) {
				os.Remove(dashboardHome)
				return false
			}
		}
	}
	si, err := os.Lstat(dashboardHome)
	if err != nil || !si.IsDir() || si.Mode().Perm() != 0700 || si.Sys().(*syscall.Stat_t).Uid != 0 {
		return false
	}
	marker, err := privateFile(filepath.Join(dashboardHome, "owner"), 256)
	return err == nil && string(marker) == stateMarker
}

func backupCipher(createKey bool) (cipher.AEAD, error) {
	path := filepath.Join(dashboardHome, "backup.key")
	key, err := privateFile(path, 32)
	if createKey && os.IsNotExist(err) {
		generated := make([]byte, 32)
		defer clear(generated)
		if _, err := rand.Read(generated); err != nil {
			return nil, err
		}
		if !create(path, generated, 0600) {
			return nil, errors.New("backup key")
		}
		key, err = privateFile(path, 32)
	}
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("backup key")
	}
	c, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(c)
}

func backupPath(name string) string { return filepath.Join(dashboardHome, "backup-"+name) }

// Keep the original file name and AES-GCM context after upgrading the host.
func recoveryNames(host native.LocalHost) map[string]string {
	names := map[string]string{"dns": "dns", "previousDNS": "previousDNS"}
	if scope := (plugins.Store{Directory: host.Extensions}).RecoveryScope(); scope != "" {
		names["service"] = scope
		names["previousService"] = "previous" + strings.ToUpper(scope)
	}
	return names
}
func backupTimes(names map[string]string) map[string]int64 {
	copies := map[string]int64{}
	for key, name := range names {
		fi, err := os.Lstat(backupPath(name))
		if err == nil && fi.Mode().IsRegular() && fi.Mode().Perm() == 0600 && fi.Size() <= maxBackup+64 {
			copies[key] = fi.ModTime().UnixMilli()
		}
	}
	return copies
}
func backupBytes(host native.LocalHost, ctx context.Context, kind string) ([]byte, string) {
	req := native.Request{Op: kind}
	if kind == "dns" {
		req.DNS = &dns.Request{Action: "backup"}
	} else {
		req.Service = &service.Request{Action: "backup"}
	}
	r := host.Run(ctx, req)
	if r.Error != "" {
		return nil, r.Error
	}
	if len(r.SecureCopy) == 0 || len(r.SecureCopy) > maxBackup {
		return nil, "noConfig"
	}
	return r.SecureCopy, ""
}
func writeBackup(name string, data []byte) bool {
	a, err := backupCipher(true)
	if err != nil {
		return false
	}
	path := backupPath(name)
	sealed := a.Seal(nil, nil, data, []byte(name))
	f, err := os.CreateTemp(dashboardHome, ".backup-")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(sealed)
	ok := err == nil && f.Sync() == nil
	if f.Close() != nil || !ok || os.Rename(f.Name(), path) != nil {
		return false
	}
	dir, err := os.Open(dashboardHome)
	if err != nil {
		return false
	}
	defer dir.Close()
	return dir.Sync() == nil
}

func savePrevious(ctx context.Context, host native.LocalHost, kind string) string {
	data, e := backupBytes(host, ctx, kind)
	defer clear(data)
	if e != "" {
		return e
	}
	name := "previousDNS"
	if kind == "service" {
		name = recoveryNames(host)["previousService"]
		if name == "" {
			return "denied"
		}
	}
	if !writeBackup(name, data) {
		return "backupStorage"
	}
	return ""
}

func dashboardBackupPlan(ctx context.Context, host native.LocalHost, q *backupCommand, p *dashboardPlan) (string, dashboardReply) {
	if !phoneState(false) || !host.Verify() {
		return "", dashboardReply{Error: "backupStorage"}
	}
	names := recoveryNames(host)
	if q.Action == "status" {
		return "", dashboardReply{Copies: backupTimes(names)}
	}
	name := names[q.Copy]
	if name == "" {
		return "", dashboardReply{Error: "denied"}
	}
	raw, err := privateFile(backupPath(name), maxBackup+64)
	if err != nil && !os.IsNotExist(err) {
		return "", dashboardReply{Error: "backupInvalid"}
	}
	expected := digest(string(raw))
	if q.Action != "save" && len(raw) == 0 {
		return "", dashboardReply{Error: "noConfig"}
	}
	var details string
	if q.Action == "recover" {
		a, err := backupCipher(false)
		if err != nil {
			return "", dashboardReply{Error: "backupInvalid"}
		}
		data, err := a.Open(nil, nil, raw, []byte(name))
		defer clear(data)
		if err != nil || len(data) == 0 {
			return "", dashboardReply{Error: "backupInvalid"}
		}
		kind := backupKind(q.Copy)
		req := native.Request{Op: kind}
		if kind == "dns" {
			req.DNS = &dns.Request{Action: "recover", Saved: data}
		} else {
			req.Service = &service.Request{Action: "recover", Saved: data}
		}
		reviewed := host.Run(ctx, req)
		if reviewed.Error != "" {
			return "", dashboardReply{Error: reviewed.Error}
		}
		details = dashboardOffer(&req, reviewed)
		if details == "" {
			return "", dashboardReply{Error: "uncertain"}
		}
		if req.DNS != nil {
			req.DNS.Saved = nil
		} else {
			req.Service.Saved = nil
		}
		p.request = req
	}
	p.backup = q
	p.backupHash = expected
	p.backupName = name
	verb := "Сохранить зашифрованную копию"
	if q.Action == "recover" {
		verb = "Восстановить настройки из копии"
	}
	if q.Action == "delete" {
		verb = "Удалить копию с роутера"
	}
	summary := verb + " · " + map[string]string{"dns": "DNS", "service": "Настройки службы"}[backupKind(q.Copy)] + "?"
	if details != "" {
		summary += "\n" + details
	}
	return summary, dashboardReply{}
}
func dashboardBackupApply(ctx context.Context, host native.LocalHost, p *dashboardPlan) dashboardReply {
	if !host.Verify() || !phoneState(false) {
		return dashboardReply{Error: "backupStorage"}
	}
	q := p.backup
	names := recoveryNames(host)
	name := names[q.Copy]
	if name == "" || name != p.backupName {
		return dashboardReply{Error: "stale"}
	}
	path := backupPath(name)
	raw, err := privateFile(path, maxBackup+64)
	if err != nil && !os.IsNotExist(err) || digest(string(raw)) != p.backupHash {
		return dashboardReply{Error: "stale"}
	}
	switch q.Action {
	case "save":
		data, e := backupBytes(host, ctx, backupKind(q.Copy))
		defer clear(data)
		if e != "" {
			return dashboardReply{Error: e}
		}
		if !writeBackup(name, data) {
			return dashboardReply{Error: "backupStorage"}
		}
	case "delete":
		if os.Remove(path) != nil {
			return dashboardReply{Error: "backupStorage"}
		}
	case "recover":
		a, err := backupCipher(false)
		if err != nil {
			return dashboardReply{Error: "backupInvalid"}
		}
		data, err := a.Open(nil, nil, raw, []byte(name))
		defer clear(data)
		if err != nil || len(data) == 0 {
			return dashboardReply{Error: "backupInvalid"}
		}
		req := p.request
		if req.DNS != nil {
			req.DNS.Saved = data
		} else {
			req.Service.Saved = data
		}
		if !strings.HasPrefix(q.Copy, "previous") {
			if e := savePrevious(ctx, host, req.Op); e != "" && e != "noConfig" {
				return dashboardReply{Error: e}
			}
		}
		r := host.Run(ctx, req)
		if r.Error != "" {
			return dashboardReply{Error: r.Error}
		}
	default:
		return dashboardReply{Error: "denied"}
	}
	return dashboardReply{Copies: backupTimes(names)}
}
