package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"openwrt.home/native"
	"openwrt.home/native/dns"
	"openwrt.home/native/meter"
	"openwrt.home/native/service"
	"openwrt.home/native/services/sqm"
	bot "openwrt.home/native/services/telegram"
	"openwrt.home/plugins"
	"openwrt.home/policy"
)

const maxRequest = 768 << 10
const dashboardHome = "/etc/openwrt-home-phone-state"

type dashboardCommand struct {
	Op           string           `json:"op"`
	DNS          *dns.Request     `json:"dns,omitempty"`
	Service      *service.Request `json:"service,omitempty"`
	SQM          *sqm.Request     `json:"sqm,omitempty"`
	Telegram     *bot.Request     `json:"telegram,omitempty"`
	Meter        *meter.Request   `json:"meter,omitempty"`
	Extension    *plugins.Change  `json:"extension,omitempty"`
	Repository   string           `json:"repository,omitempty"`
	Backup       *backupCommand   `json:"backup,omitempty"`
	CheckService bool             `json:"checkService,omitempty"`
}

type dashboardReply struct {
	Panel        string             `json:"panel,omitempty"`
	Available    *plugins.Manifest  `json:"available,omitempty"`
	Raw          string             `json:"raw,omitempty"`
	Scope        string             `json:"scope,omitempty"`
	DNS          *dns.Status        `json:"dns,omitempty"`
	Service      *service.Status    `json:"service,omitempty"`
	SQM          *sqm.Status        `json:"sqm,omitempty"`
	Telegram     *bot.Status        `json:"telegram,omitempty"`
	Diagnostic   *native.Diagnostic `json:"diagnostic,omitempty"`
	Prediction   *policy.Decision   `json:"prediction,omitempty"`
	Extensions   *plugins.View      `json:"extensions,omitempty"`
	Copies       map[string]int64   `json:"copies,omitempty"`
	MeterUpdated bool               `json:"meterUpdated,omitempty"`
	Error        string             `json:"error,omitempty"`
}

type dashboardPlan struct {
	owner, ticket          string
	until                  time.Time
	request                native.Request
	backup                 *backupCommand
	backupHash, backupName string
}

type dashboardJob struct {
	owner, ticket string
	cancel        context.CancelFunc
	confirm       chan struct{}
	lock          sync.Mutex
	phase         string
	result        dashboardReply
	expire        time.Time
}

func (j *dashboardJob) state() (string, dashboardReply) {
	j.lock.Lock()
	defer j.lock.Unlock()
	return j.phase, j.result
}
func (j *dashboardJob) trial(ctx context.Context) bool {
	j.lock.Lock()
	j.phase = "trial"
	j.lock.Unlock()
	timer := time.NewTimer(26 * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	case <-j.confirm:
		return true
	}
}

func dashboardPublic(r native.Reply) dashboardReply {
	return dashboardReply{Panel: r.Panel, Available: r.Available, Raw: r.Raw, Scope: "router", DNS: r.DNS, Service: r.Service, SQM: r.SQM, Telegram: r.Telegram,
		Diagnostic: r.Diagnostic, Prediction: r.Prediction, Extensions: r.Extensions, MeterUpdated: r.MeterUpdated, Error: r.Error}
}

func (b *broker) dashboardHost(auth string) native.LocalHost {
	return native.LocalHost{
		Extensions: filepath.Join(dashboardHome, "extensions"),
		Verify:     func() bool { return access.valid(auth, time.Now().Unix()) && network(b.conf.Status) && b.sshOK() },
		Notifier:   packedNotifier, NotifierHash: notifierDigest,
	}
}

func (c dashboardCommand) request() (native.Request, string, error) {
	r := native.Request{Op: c.Op}
	deny := errors.New("denied")
	fields := 0
	for _, b := range []bool{c.DNS != nil, c.Service != nil, c.SQM != nil, c.Telegram != nil, c.Meter != nil, c.Extension != nil, c.Backup != nil} {
		if b {
			fields++
		}
	}
	if (c.Op == "read" || c.Op == "diagnose") && fields != 0 ||
		c.Op != "read" && c.Op != "diagnose" && fields != 1 ||
		c.Repository != "" && c.Op != "extensions" || c.CheckService && c.Op != "diagnose" {
		return r, "", deny
	}
	switch c.Op {
	case "read":
		return r, "status", nil
	case "diagnose":
		r.CheckService = c.CheckService
		return r, "status", nil
	case "dns":
		t := c.DNS
		if t != nil && t.Approval == "" && len(t.Saved) == 0 && slices.Contains([]string{"status", "apply", "restore", "remove", "refresh"}, t.Action) {
			r.DNS = t
			return r, t.Action, nil
		}
	case "service":
		t := c.Service
		if t != nil && t.Approval == "" && len(t.Saved) == 0 && t.ExpectedHost == "" &&
			slices.Contains([]string{"status", "start", "stop", "restart", "repair", "restore", "remove", "import", "subscription", "select", "forget", "pin", "device", "checkGuard", "routes", "predict", "updateRU", "builtinRU"}, t.Action) {
			if t.Action != "import" && t.Action != "subscription" && (t.Text != "" || t.Refresh) {
				return r, "", deny
			}
			r.Service = t
			return r, t.Action, nil
		}
	case "sqm":
		t := c.SQM
		if t != nil && t.Approval == "" && slices.Contains([]string{"status", "install", "apply", "remove"}, t.Action) {
			r.SQM = t
			return r, t.Action, nil
		}
	case "telegram":
		t := c.Telegram
		if t != nil && t.Approval == "" && slices.Contains([]string{"status", "apply", "pair", "test", "restart", "remove"}, t.Action) {
			if t.Action != "pair" && t.Pair != nil {
				return r, "", deny
			}
			r.Telegram = t
			return r, t.Action, nil
		}
	case "meter":
		t := c.Meter
		if t != nil && t.Approval == "" && slices.Contains([]string{"install", "restart", "remove"}, t.Action) {
			r.Meter = t
			return r, t.Action, nil
		}
	case "extensions":
		t := c.Extension
		if t != nil && t.Approval == "" && !t.Review && slices.Contains([]string{"list", "check", "panel", "install", "rollback", "enable", "disable", "remove", "threshold"}, t.Action) {
			if t.ID == "home.mobile" && slices.Contains([]string{"disable", "remove", "rollback"}, t.Action) {
				return r, "", deny
			}
			if t.Action != "install" && (c.Repository != "" || len(t.Archive) > 0) {
				return r, "", deny
			}
			t.Review = t.Action != "panel" && t.Action != "check" && t.Action != "list" && t.Action != "install" && t.Action != "rollback"
			r.Change = t
			r.Repository = c.Repository
			return r, t.Action, nil
		}
	case "backups":
		if c.Backup != nil && c.Backup.valid() {
			return r, c.Backup.Action, nil
		}
	}
	return r, "", deny
}

func prepareDashboard(ctx context.Context, host native.LocalHost, r native.Request, action string) (native.Request, native.Reply) {
	if r.Op == "service" {
		switch action {
		case "subscription":
			resolved, err := url.Parse(r.Service.Text)
			if err != nil || resolved.Scheme != "https" || resolved.Hostname() == "" {
				return r, native.Reply{Error: "subscription"}
			}
			call := *r.Service
			call.ExpectedHost = resolved.Hostname()
			network := r
			network.Service = &call
			result := host.Run(ctx, network)
			if result.Error != "" {
				return r, result
			}
			r.Service = &service.Request{Action: "import", Text: result.Downloaded, Refresh: call.Refresh}
		case "updateRU":
			result := host.Run(ctx, native.Request{Op: "service", Service: &service.Request{Action: "fetchRU"}})
			if result.Error != "" {
				return r, result
			}
			r.Service = &service.Request{Action: "updateRU", Saved: result.ReviewedList}
		}
	}
	return r, host.Run(ctx, r)
}

func dashboardOffer(req *native.Request, r native.Reply) string {
	switch {
	case r.Plan != nil && req.DNS != nil:
		req.DNS.Approval = r.Plan.Token
		return "Правила DNS · " + translateAction(r.Plan.Action) + ". Локальных правил · " + strconv.Itoa(r.Plan.Count) + ". " + r.Plan.Details
	case r.ServicePlan != nil && req.Service != nil:
		p := r.ServicePlan
		var extra []string
		if p.Selected != "" {
			extra = append(extra, "Общий сервер · "+p.Selected)
		}
		if p.Pinned != "" {
			extra = append(extra, "Отдельный сервер · "+p.Pinned)
		}
		if req.Service.MAC != "" {
			extra = append(extra, "Устройство · "+req.Service.MAC)
		}
		if p.Action == "device" {
			labels := map[string]string{
				"direct": "Напрямую", "service": "Через службу", "guard": "С защитой",
				"strict": "Строгая защита",
			}
			extra = append(extra, "Новый режим · "+labels[req.Service.Mode])
			if req.Service.Mode == "direct" || req.Service.Mode == "service" {
				extra = append(extra, "Этот режим допускает прямой выход в интернет")
			}
		}
		if p.Action == "routes" {
			extra = append(extra, "Правил · "+strconv.Itoa(len(req.Service.Routes.Rules)))
			if req.Service.Routes.Split {
				extra = append(extra, "Включатся правила по списку доменов RU")
			}
		}
		if len(p.Names) > 0 {
			extra = append(extra, "Профили · "+strings.Join(p.Names, " • "))
		}
		if p.Download {
			extra = append(extra, "Роутер загрузит проверенный компонент "+p.Component+" с GitHub")
		}
		if p.Action == "stop" {
			extra = append(extra, "Интернет на защищённых устройствах закроется")
		}
		req.Service.Approval = p.Token
		return strings.Join(append([]string{"Служба · " + translateAction(p.Action)}, extra...), "\n")
	case r.SQMPlan != nil && req.SQM != nil:
		p := r.SQMPlan
		req.SQM.Approval = p.Token
		switch p.Action {
		case "apply":
			return "Очередь CAKE · " + p.WAN + "\nПриём · " + strconv.Itoa(p.Down) + " Мбит/с. Отдача · " + strconv.Itoa(p.Up) + " Мбит/с. Накладные расходы · " + strconv.Itoa(p.Overhead) + " байт на пакет. Настройки действуют для всей сети."
		case "install":
			return "Установить подписанные системные пакеты OpenWrt для SQM. Пакеты сохраняются после отключения SQM."
		default:
			return "Снять ограничения скорости и удалить очередь SQM."
		}
	case r.TelegramPlan != nil && req.Telegram != nil:
		req.Telegram.Approval = r.TelegramPlan.Token
		if r.TelegramPlan.Action == "test" {
			return "Отправить одно тестовое сообщение в привязанный чат Telegram?"
		}
		return "Telegram · " + translateAction(r.TelegramPlan.Action) + "."
	case r.MeterPlan != nil && req.Meter != nil:
		req.Meter.Approval = r.MeterPlan.Token
		if port := r.MeterPlan.Port; port != "" {
			return "Аппаратный учёт WAN · " + port + ". Только общий трафик без разбивки по устройствам. Ускорение останется без изменений."
		}
		return "Учёт трафика · " + translateAction(r.MeterPlan.Action) + "."
	case r.Approval != nil && req.Change != nil:
		plan := r.Approval
		req.Change.Approval = plan.Token
		req.Change.Archive = r.Archive
		req.Repository = ""
		rights := strings.Join(plan.Manifest.Permissions, ", ")
		summary := translateAction(req.Change.Action) + " · " + plan.Manifest.Name + " " + plan.Manifest.Version
		if rights != "" {
			summary += "\nРазрешения · " + rights
		}
		if plan.Fingerprint != "" {
			summary += "\nОтпечаток ключа издателя · " + plan.Fingerprint
		}
		return summary
	}
	return ""
}

func translateAction(action string) string {
	switch action {
	case "refresh":
		return "обновить базы"
	case "apply", "routes":
		return "применить изменения"
	case "restore", "recover":
		return "восстановить настройки"
	case "install":
		return "установить"
	case "remove":
		return "удалить"
	case "disable", "stop":
		return "выключить"
	case "enable", "start":
		return "включить"
	case "import":
		return "импортировать профили"
	case "forget":
		return "удалить профиль"
	case "select":
		return "сменить общий сервер"
	case "pin":
		return "изменить закреплённый сервер"
	case "device":
		return "изменить режим устройства"
	case "checkGuard":
		return "проверить защиту. Интернет для устройства прервётся на 12 секунд"
	case "restart":
		return "перезапустить"
	case "updateRU", "builtinRU":
		return "обновить список российских сервисов"
	case "repair":
		return "восстановить компонент"
	case "rollback":
		return "вернуть предыдущую версию"
	case "threshold":
		return "изменить порог"
	case "pair":
		return "привязать Telegram-бота"
	default:
		return "изменить настройки"
	}
}

func (b *broker) dashboardCall(q call) answer {
	if !b.conf.Status.Full || !phoneState(false) {
		return reject(403, "denied")
	}
	owner := digest(q.Auth)
	current := b.job
	if current != nil && (time.Now().After(current.expire) || current.owner != owner) {
		current.cancel()
		b.job = nil
		current = nil
	}
	if q.Action == "dashboard-status" || q.Action == "dashboard-confirm" {
		if current == nil || q.Ticket != current.ticket {
			return reject(409, "stale")
		}
		phase, result := current.state()
		if q.Action == "dashboard-confirm" && phase == "trial" {
			select {
			case current.confirm <- struct{}{}:
			default:
			}
		}
		response := answer{Status: 200, Phase: phase, Dashboard: &result}
		if phase == "done" {
			b.job = nil
		}
		return response
	}
	if current != nil {
		phase, _ := current.state()
		if phase != "done" {
			return reject(409, "busy")
		}
		b.job = nil
	}
	if q.Action == "dashboard-apply" {
		p := b.dashboardPending
		if p == nil || p.owner != owner || p.ticket != q.Ticket || !time.Now().Before(p.until) {
			return reject(409, "stale")
		}
		b.dashboardPending = nil
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		task := &dashboardJob{owner: owner, ticket: rand.Text(), cancel: cancel, confirm: make(chan struct{}, 1), phase: "running", expire: time.Now().Add(4 * time.Minute)}
		b.job = task
		host := b.dashboardHost(q.Auth)
		host.WaitForClient = task.trial
		go func() {
			defer cancel()
			var done dashboardReply
			if p.backup != nil {
				done = dashboardBackupApply(ctx, host, p)
			} else {
				if p.request.Service != nil && p.request.Service.Action == "remove" || p.request.DNS != nil && p.request.DNS.Action == "remove" {
					if err := savePrevious(ctx, host, p.request.Op); err != "" {
						task.lock.Lock()
						task.result = dashboardReply{Error: err}
						task.phase = "done"
						task.lock.Unlock()
						return
					}
				}
				done = dashboardPublic(host.Run(ctx, p.request))
			}
			task.lock.Lock()
			task.result = done
			task.phase = "done"
			task.lock.Unlock()
		}()
		return answer{Status: 200, Phase: "running", Ticket: task.ticket}
	}
	if q.Action != "dashboard" || q.Dashboard == nil {
		return reject(403, "denied")
	}
	req, action, err := q.Dashboard.request()
	if err != nil {
		return reject(403, "denied")
	}
	host := b.dashboardHost(q.Auth)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	p := &dashboardPlan{owner: owner, ticket: rand.Text()}
	var summary string
	if req.Op == "backups" {
		plan, immediate := dashboardBackupPlan(ctx, host, q.Dashboard.Backup, p)
		if plan == "" {
			return answer{Status: 200, Dashboard: &immediate}
		}
		summary = plan
	} else {
		planned, state := prepareDashboard(ctx, host, req, action)
		if state.Error != "" {
			return answer{Status: 200, Dashboard: &dashboardReply{Error: state.Error}}
		}
		p.request = planned
		summary = dashboardOffer(&p.request, state)
		if summary == "" {
			result := dashboardPublic(state)
			return answer{Status: 200, Dashboard: &result}
		}
	}
	p.until = time.Now().Add(2 * time.Minute)
	b.dashboardPending = p
	return answer{Status: 200, Ticket: p.ticket, Summary: summary}
}
