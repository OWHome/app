package main

import (
	"fmt"
	"strings"

	"openwrt.home/native"
)

// Bind each native confirmation to the proposal returned for this operation.
// Only the trusted host copies the token into the follow-up request.
func review(r native.Request, result native.Reply, action string, preserve bool) (*string, string, string) {
	const trial = "\n\nСвязь может прерваться. Роутер отменит пробное изменение, если повторная проверка не пройдёт."
	backup := ""
	if len(result.SecureCopy) > 0 && !preserve {
		backup = "\n\nТекущие настройки заменят предыдущую автоматическую копию в профиле пользователя."
	}
	switch {
	case result.Plan != nil && r.DNS != nil:
		p := result.Plan
		if p.Action != action {
			break
		}
		title := map[string]string{"refresh": "Обновить базы DNS?", "apply": "Применить фильтр DNS?", "remove": "Удалить правила DNS и их копию с роутера?", "restore": "Восстановить предыдущие правила DNS?", "recover": "Восстановить DNS из копии на компьютере?"}[action]
		return &r.DNS.Approval, p.Token, fmt.Sprintf("%s\nЛокальных правил · %d. %s Требуется %d КиБ. Перезапуск dnsmasq затронет всю сеть.", title, p.Count, p.Details, p.Space) + backup + trial
	case result.MeterPlan != nil && r.Meter != nil:
		p := result.MeterPlan
		if p.Action != action {
			break
		}
		if p.Port != "" {
			return &r.Meter.Approval, p.Token, "Включить аппаратный учёт WAN на порту " + p.Port + "? Служба будет запускаться вместе с роутером и считать общий трафик без разбивки по устройствам. Ускорение останется без изменений." + trial
		}
		title := map[string]string{"install": "Включить учёт трафика WAN и устройств по MAC? Служба будет запускаться вместе с роутером.", "restart": "Перезапустить счётчики трафика?", "remove": "Удалить счётчики и всю накопленную статистику без возможности восстановления?"}[action]
		return &r.Meter.Approval, p.Token, title + "\nИнтерфейс · " + p.LAN + trial
	case result.SQMPlan != nil && r.SQM != nil:
		p := result.SQMPlan
		if p.Action != action {
			break
		}
		message := map[string]string{
			"install": "Установить компоненты SQM с downloads.openwrt.org? Пакеты останутся в системе после удаления SQM.",
			"apply":   fmt.Sprintf("Применить CAKE для всей сети? Приём %d Мбит/с, отдача %d Мбит/с, накладные расходы %d байт. Возможны снижение скорости и рост нагрузки на процессор.", p.Down, p.Up, p.Overhead) + trial,
			"remove":  "Удалить очереди и автозапуск SQM? Системные пакеты останутся." + trial,
		}[action]
		return &r.SQM.Approval, p.Token, message + "\n\nWAN · " + p.WAN
	case result.TelegramPlan != nil && r.Telegram != nil:
		p := result.TelegramPlan
		if p.Action != action {
			break
		}
		message := map[string]string{
			"pair":    "Установить службу и привязать бота Telegram? Токен останется на роутере. Бот проверит команду /start и будет отправлять уведомления напрямую в Telegram.",
			"restart": "Перезапустить службу уведомлений Telegram?",
			"test":    "Отправить тестовое сообщение в привязанный чат Telegram?",
			"remove":  "Удалить службу Telegram, токен и настройки с роутера? Для отзыва токена обратись к @BotFather.",
		}[action]
		if action == "apply" && p.Options != nil {
			message = fmt.Sprintf("Изменить уведомления Telegram? Данные о выбранных событиях будут отправляться в привязанный чат.\n\nСобытия · %s\nПорог трафика · %d ГБ", strings.Join(p.Options.Topics, ", "), p.Options.TrafficGB)
		}
		return &r.Telegram.Approval, p.Token, message
	case result.MobilePlan != nil && r.Mobile != nil:
		p := result.MobilePlan
		if p.Action != action || action == "install" && (p.Manage != r.Mobile.Manage || p.Full != r.Mobile.Full) {
			break
		}
		rights := "Доступны показатели сети, IP и MAC устройств без управления."
		if p.Manage {
			rights = "Телефон получит управление службой, серверами и режимами устройств."
		}
		if p.Full {
			rights = "Телефон получит полный доступ ко всем разделам, расширениям и копиям настроек на роутере."
		}
		message := map[string]string{
			"install":     "Установить панель с автозапуском и открыть HTTPS в домашней сети на порту 28443? " + rights,
			"certificate": "Сохранить корневой сертификат? Передай файл напрямую и сверь SHA-256. Доверие сертификату действует на всём телефоне.",
			"invite":      "Выдать код на пять минут? После привязки новый сеанс на 30 дней заменит предыдущий. " + rights,
			"revoke":      "Отозвать доступ телефона и выданный код?",
			"restart":     "Перезапустить панель? Телефон ненадолго потеряет связь.",
			"remove":      "Удалить панель, сеансы и данные панели с роутера? Удали также профиль сертификата на телефоне.",
		}[action]
		return &r.Mobile.Approval, p.Token, message + "\n\n" + p.URL
	case result.ServicePlan != nil && r.Service != nil:
		p, s := result.ServicePlan, r.Service
		if p.Action != action {
			break
		}
		if action == "checkGuard" {
			return &s.Approval, p.Token, "Проверить защиту " + s.MAC + "? Устройство временно потеряет доступ в интернет. После подтверждения попробуй открыть сайт на нём. Не запускай проверку во время звонка или загрузки."
		}
		title := map[string]string{
			"updateRU":  "Обновить список RU? Домены из списка могут идти напрямую при раздельной маршрутизации.",
			"builtinRU": "Вернуть встроенный список RU?",
			"import":    "Импортировать профили на роутер?", "start": "Запустить службу?", "stop": "Остановить службу?",
			"repair": "Восстановить программу службы?", "restart": "Перезапустить службу?",
			"pin": "Изменить сервер строгого режима?", "device": "Изменить режим устройства?",
			"select": "Сменить общий сервер?", "forget": "Удалить профиль?",
			"routes": "Изменить правила маршрутизации?", "restore": "Вернуть предыдущие настройки?",
			"remove":  "Удалить службу и правила с роутера? Устройства смогут выходить в сеть напрямую.",
			"recover": "Восстановить службу из копии на компьютере?",
		}[action]
		if title == "" {
			break
		}
		if s.MAC != "" {
			title += "\nУстройство · " + s.MAC + " " + s.Mode + " " + p.Pinned
		}
		if action == "routes" {
			title += fmt.Sprintf("\nПравил · %d. Раздельная маршрутизация · %t.", len(s.Routes.Rules), s.Routes.Split)
		}
		if p.Database != nil {
			title += "\nБаза доменов · " + p.Database.Date
		}
		if p.Download {
			title += fmt.Sprintf("\nЗагрузим и установим %s. Требуется %d КиБ.", p.Component, p.Space)
		}
		if action == "import" {
			title += fmt.Sprintf("\nОбновлено · %d, пропущено · %d, дубликатов · %d.", p.Updated, p.Skipped, p.Duplicates)
		}
		if action != "remove" {
			title += fmt.Sprintf("\nОбщий сервер · %s\nПрофилей · %d. Устройств с защитой · %d.", p.Selected, p.Count, p.Protected)
			if !p.Enabled {
				title += "\nСлужба выключена. Устройства с защитой потеряют доступ в интернет, остальные выйдут напрямую."
			}
		}
		return &s.Approval, p.Token, title + backup + trial
	}
	return nil, "", ""
}
