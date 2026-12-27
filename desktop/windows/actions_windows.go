package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"openwrt.home/native"
	"openwrt.home/native/dns"
	"openwrt.home/native/meter"
	"openwrt.home/native/service"
	"openwrt.home/native/services/mobile"
	"openwrt.home/native/services/sqm"
	bot "openwrt.home/native/services/telegram"
)

func (o *operation) change(c command, saved []byte, preserve bool) reply {
	r := o.req
	r.Op = c.Op
	if c.Action == "recover" && len(saved) == 0 {
		return fail("denied")
	}
	switch c.Op {
	case "dns":
		r.DNS = &dns.Request{Action: c.Action, Saved: saved}
		switch c.Action {
		case "status", "restore", "remove", "recover":
		case "apply":
			if c.Config == nil || len(c.Config.Personal) > 512 || len(c.Config.Feed) > 4096 ||
				len(strings.Join(c.Config.Personal, ""))+len(strings.Join(c.Config.Feed, "")) > 98304 {
				return fail("domain")
			}
			r.DNS.Config = *c.Config
		default:
			return fail("denied")
		}
	case "meter":
		if c.Action != "install" && c.Action != "restart" && c.Action != "remove" {
			return fail("denied")
		}
		r.Meter = &meter.Request{Action: c.Action}
	case "mobile":
		r.Mobile = &mobile.Request{Action: c.Action}
		switch c.Action {
		case "status", "certificate", "invite", "revoke", "restart", "remove":
		case "install":
			if c.Manage == nil {
				return fail("denied")
			}
			r.Mobile.Manage = *c.Manage
			r.Mobile.Full = c.Full != nil && *c.Full
			if r.Mobile.Full && r.Mobile.Manage {
				return fail("denied")
			}
		default:
			return fail("denied")
		}
	case "telegram":
		r.Telegram = &bot.Request{Action: c.Action}
		switch c.Action {
		case "status", "test", "restart", "remove":
		case "apply":
			if c.Options == nil || !c.Options.Valid() {
				return fail("topics")
			}
			r.Telegram.Options = c.Options
		case "pair":
			pair := &bot.Pair{Issued: time.Now().Unix()}
			var nonce [16]byte
			rand.Read(nonce[:])
			pair.Code = fmt.Sprintf("%x", nonce)
			notice("Отправь личным сообщением своему боту команду ниже в течение пяти минут. Ctrl+C копирует текст окна. Никому не передавай токен.\n\n/start " + pair.Code)
			pair.Token, _ = secret("Вставь токен отдельного бота от @BotFather. После подтверждения роутер проверит одноразовый код в сообщениях бота.", "")
			pair.Token = strings.TrimSpace(pair.Token)
			if pair.Token == "" {
				return fail("cancelled")
			}
			if !pair.Valid(time.Now().Unix()) {
				return fail("unpaired")
			}
			r.Telegram.Pair = pair
		default:
			return fail("denied")
		}
	case "sqm":
		r.SQM = &sqm.Request{Action: c.Action}
		switch c.Action {
		case "status", "install", "remove":
		case "apply":
			if c.Down < 5 || c.Down > 1000 || c.Up < 5 || c.Up > 1000 || c.Overhead < 0 || c.Overhead > 128 {
				return fail("rates")
			}
			r.SQM.Down, r.SQM.Up, r.SQM.Overhead = c.Down, c.Up, c.Overhead
		default:
			return fail("denied")
		}
	case "service":
		r.Service = &service.Request{Action: c.Action, Saved: saved}
		if err := o.prepareService(r, c); err != "" {
			return fail(err)
		}
	default:
		return fail("denied")
	}
	result := o.call(r)
	if result.Error != "" || c.Action == "status" || c.Action == "predict" {
		return present(result)
	}
	defer clear(result.SecureCopy)
	approval, token, message := review(r, result, c.Action, preserve)
	if approval == nil || token == "" || message == "" {
		return fail("denied")
	}
	if !o.approve(message) {
		return fail("cancelled")
	}
	if err := o.savePrevious(r, result, preserve); err != "" {
		return fail(err)
	}
	*approval = token
	final := o.call(r)
	if final.Error != "" {
		return fail(final.Error)
	}
	if c.Op == "mobile" {
		switch c.Action {
		case "certificate":
			if _, err := x509.ParseCertificate(final.Certificate); err != nil || final.Mobile == nil || fmt.Sprintf("%x", sha256.Sum256(final.Certificate)) != final.Mobile.CA {
				return fail("certificate")
			}
			if export := o.export("OWHome.cer", final.Certificate); export["error"] != nil {
				return export
			}
		case "invite":
			if !regexp.MustCompile("^[A-Z0-9]{12}$").MatchString(final.Invitation) {
				return fail("uncertain")
			}
			notice("Открой на телефоне через домашний Wi-Fi после проверки сертификата\n" + result.MobilePlan.URL + "\n\nДобавь панель на экран «Домой» и открой её с новой иконки. Код действует пять минут. Никому его не передавай.\n\n" + final.Invitation)
		}
	}
	return present(final)
}

func (o *operation) prepareService(r native.Request, c command) string {
	s := r.Service
	switch c.Action {
	case "status", "repair", "restart", "remove", "restore", "recover", "start", "stop", "builtinRU":
	case "predict":
		if len(c.MAC) != 17 || len(c.Domain) < 1 || len(c.Domain) > 253 {
			return "denied"
		}
		s.MAC, s.Domain = c.MAC, c.Domain
	case "select", "forget", "pin":
		if c.Index == nil || *c.Index >= 32 || *c.Index < 0 && (c.Action != "pin" || *c.Index != -1) {
			return "denied"
		}
		s.Index = *c.Index
		if c.Action == "pin" {
			s.MAC = c.MAC
		}
	case "checkGuard", "device":
		if len(c.MAC) != 17 {
			return "denied"
		}
		s.MAC = c.MAC
		if c.Action == "device" {
			s.Mode = c.Mode
		}
	case "routes":
		if c.Routes == nil || len(c.Routes.Rules) > 128 {
			return "denied"
		}
		s.Routes = *c.Routes
	case "updateRU":
		if !o.approve("Загрузить с raw.githubusercontent.com список доменов RU и проверить его SHA-256? Для применения потребуется отдельное подтверждение.") {
			return "cancelled"
		}
		r.Service = &service.Request{Action: "fetchRU"}
		res := o.call(r)
		if res.Error != "" {
			return res.Error
		}
		if len(res.ReviewedList) == 0 || len(res.ReviewedList) > 49152 {
			return "routeCatalog"
		}
		s.Saved = res.ReviewedList
	case "import":
		switch c.Source {
		case "file":
			path, err := runtime.OpenFileDialog(o.ctx, runtime.OpenDialogOptions{Title: "Выбери текстовый список профилей"})
			if err != nil || path == "" || !o.active() {
				return "cancelled"
			}
			info, err := os.Lstat(path)
			if err != nil || !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > 524288 {
				return "profile"
			}
			f, err := os.Open(path)
			if err != nil {
				return "profile"
			}
			defer f.Close()
			data, err := io.ReadAll(io.LimitReader(f, 524289))
			defer clear(data)
			if err != nil || int64(len(data)) != info.Size() || !utf8.Valid(data) {
				return "profile"
			}
			s.Text = string(data)
		case "key", "subscription":
			message, option := "Вставь ключ подключения. Профиль будет записан на роутер только после подтверждения плана.", ""
			if c.Source == "subscription" {
				message = "Вставь HTTPS-ссылку на подписку. Ссылка не сохранится. Перед загрузкой проверь адрес сервиса."
				option = "Обновить профили с совпадающими названиями"
			}
			value, refresh := secret(message, option)
			s.Text = strings.TrimSpace(value)
			if s.Text == "" {
				return "cancelled"
			}
			if len(s.Text) > 4096 {
				return "profile"
			}
			if c.Source == "subscription" {
				u, err := url.Parse(s.Text)
				if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
					return "subscription"
				}
				if !o.approve("Загрузить подписку с " + u.Host + "? Сервис увидит IP компьютера и может занять слот подписки. Переходов по перенаправлениям не будет.") {
					return "cancelled"
				}
				r.Service = &service.Request{Action: "subscription", Text: s.Text, ExpectedHost: u.Hostname()}
				res := o.call(r)
				if res.Error != "" {
					return res.Error
				}
				if res.Downloaded == "" {
					return "subscription"
				}
				s.Text, s.Refresh = res.Downloaded, refresh
			}
		default:
			return "denied"
		}
	default:
		return "denied"
	}
	return ""
}
