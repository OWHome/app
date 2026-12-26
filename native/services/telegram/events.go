package telegram

import (
	"fmt"
	"slices"
	"strings"
)

type Sample struct {
	Time                   int64
	CPU, Temp, MemoryMB    float64 // Negative values indicate missing readings.
	Link, IP, DNS, Service string
	Devices                []string
	Month                  int
	Bytes                  uint64
}
type alarm struct {
	since, quiet int64
	active       bool
}

func (a *alarm) observe(now int64, continuous, valid, bad, good bool, delay int64) int {
	if !continuous {
		a.since = 0
	}
	if !valid || (!a.active && !bad) || (a.active && !good) {
		a.since = 0
		return 0
	}
	if a.since == 0 {
		a.since = now
	}
	if a.active && now-a.since >= 180 {
		a.active = false
		a.since = 0
		a.quiet = now + 1800
		return -1
	}
	if !a.active && now-a.since >= delay && now >= a.quiet {
		a.active = true
		a.since = 0
		return 1
	}
	return 0
}

type state struct{ value, last string }

func (s *state) observe(value string, continuous bool) bool {
	if value == "" {
		s.last = ""
		return false
	}
	if s.value == "" {
		s.value = value
	}
	if !continuous {
		s.last = ""
	}
	changed := value != s.value && value == s.last
	if changed {
		s.value = value
	}
	s.last = value
	return changed
}

type notice struct {
	topic, text string
	queued      int64
}
type Monitor struct {
	Queue                  []notice
	cpu, temp, ram         alarm
	link, ip, dns, service state
	seen                   map[string]bool
	last                   int64
	month                  int
	soon, expired          int64
}

func (m *Monitor) Message() string {
	var lines []string
	for _, n := range m.Queue {
		lines = append(lines, n.text)
	}
	return strings.Join(lines, "\n")
}
func (m *Monitor) Delivered() { m.Queue = nil }
func (m *Monitor) Observe(p Options, s Sample) {
	now := s.Time
	continuous := m.last > 0 && now > m.last && now-m.last <= 75
	m.Queue = slices.DeleteFunc(m.Queue, func(n notice) bool { return !p.Has(n.topic) || n.queued > now || now-n.queued > 86400 })
	add := func(k, text string) {
		if !p.Has(k) {
			return
		}
		// Coalesce flapping and keep only bounded, fixed templates in memory.
		if len(m.Queue) > 0 && m.Queue[len(m.Queue)-1].text == text {
			return
		}
		if len(m.Queue) >= 24 {
			m.Queue = m.Queue[1:]
		}
		m.Queue = append(m.Queue, notice{k, text, now})
	}
	if m.last == 0 {
		add("boot", "📡 Мониторинг OWHome запущен.")
	}
	m.last = now
	for _, item := range []struct {
		key              string
		a                *alarm
		valid, bad, good bool
		delay            int64
		alert, normal    string
	}{
		{"cpu", &m.cpu, s.CPU >= 0 && s.CPU <= 100, s.CPU >= 90, s.CPU <= 75, 300, "⏱️ Процессор загружен минимум на 90% уже 5 минут.", "✅ Нагрузка на процессор снизилась."},
		{"temp", &m.temp, s.Temp >= 0 && s.Temp <= 150, s.Temp >= 85, s.Temp <= 75, 180, "🌡️ Температура не ниже 85 °C уже 3 минуты.", "✅ Температура снизилась."},
		{"ram", &m.ram, s.MemoryMB >= 0, s.MemoryMB < 20, s.MemoryMB >= 35, 180, "🧠 Доступно менее 20 МиБ памяти уже 3 минуты.", "✅ Доступная память восстановилась."},
	} {
		if !p.Has(item.key) {
			*item.a = alarm{}
			continue
		}
		switch item.a.observe(now, continuous, item.valid, item.bad, item.good, item.delay) {
		case 1:
			add(item.key, item.alert)
		case -1:
			add(item.key, item.normal)
		}
	}
	for _, item := range []struct {
		k, value string
		st       *state
		down, up string
	}{
		{"pppoe", s.Link, &m.link, "🔌 Соединение WAN потеряно.", "✅ Соединение WAN восстановлено."},
		{"wan", s.IP, &m.ip, "🌐 Две проверки внешнего адреса без ответа.", "✅ Внешний адрес снова отвечает."},
		{"dns", s.DNS, &m.dns, "🔎 Две проверки DNS без ответа.", "✅ DNS снова отвечает."},
	} {
		if item.st.observe(item.value, continuous) {
			if item.value == "down" {
				add(item.k, item.down)
			} else if item.value == "up" {
				add(item.k, item.up)
			}
		}
	}
	if m.service.observe(s.Service, continuous) {
		switch s.Service {
		case "up":
			add("serviceup", "🟢 Проверка службы проходит.")
		case "down":
			add("servicedown", "🔴 Проверка службы дважды не прошла.")
		case "off":
			add("serviceoff", "⏸️ Служба выключена.")
		}
	}
	if p.Has("device") && s.Devices != nil {
		known := m.seen != nil
		if !known {
			m.seen = map[string]bool{}
		}
		fresh := false
		for _, id := range s.Devices {
			if len(m.seen) < 512 && !m.seen[id] {
				m.seen[id] = true
				fresh = true
			}
		}
		if known && fresh {
			add("device", "📱 Замечено новое устройство. Проверь список на Mac.")
		}
	} else if !p.Has("device") {
		m.seen = nil
	}
	if p.Has("traffic") && s.Month > 0 && s.Month != m.month && s.Bytes >= uint64(p.TrafficGB)*1000000000 {
		add("traffic", fmt.Sprintf("📊 За месяц через WAN прошло не менее %d ГБ.", p.TrafficGB))
		m.month = s.Month
	}
	if p.Expires > 0 {
		if now >= p.Expires && p.Has("expired") && m.expired != p.Expires {
			add("expired", "⌛ Наступила указанная дата окончания подписки.")
			m.expired = p.Expires
		} else if now < p.Expires && p.Expires-now <= 3*86400 && p.Has("soon") && m.soon != p.Expires {
			add("soon", "📅 До указанной даты окончания подписки не больше трёх дней.")
			m.soon = p.Expires
		}
	}
}
