package telegram

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(json string) *http.Response {
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(json))}
}
func TestOnlyFreshUniquePrivateChallenge(t *testing.T) {
	now := time.Now().Unix()
	code := strings.Repeat("a", 32)
	token := "123456:" + rand.Text() + rand.Text()
	pair := Pair{Token: token, Code: code, Issued: now - 5}
	for _, tc := range []struct {
		kind, text       string
		chat, from, date int64
		want             bool
	}{
		{"private", "/start " + code, 45, 45, now, true},
		{"group", "/start " + code, 45, 45, now, false},
		{"private", "/start " + code, 45, 46, now, false},
		{"private", "/start " + code, 45, 45, now - 600, false},
		{"private", "/start other", 45, 45, now, false},
	} {
		c := Client{transport(func(r *http.Request) (*http.Response, error) {
			if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.Host != "api.telegram.org" || r.URL.RawQuery != "" {
				t.Fatal("unapproved request")
			}
			if strings.HasSuffix(r.URL.Path, "/getWebhookInfo") {
				return response(`{"ok":true,"result":{"url":""}}`), nil
			}
			if !strings.HasSuffix(r.URL.Path, "/getUpdates") {
				t.Fatal("unexpected method")
			}
			return response(fmt.Sprintf(`{"ok":true,"result":[{"message":{"date":%d,"chat":{"type":%q,"id":%d},"from":{"id":%d,"is_bot":false},"text":%q}}]}`, tc.date, tc.kind, tc.chat, tc.from, tc.text)), nil
		})}
		id, e := c.Bind(pair, now)
		if (e == nil) != tc.want || (tc.want && id != 45) {
			t.Fatal("wrong pairing")
		}
	}
}
func TestRejectWebhookAndRedirectWithoutAnotherRequest(t *testing.T) {
	token := "123456:" + rand.Text() + rand.Text()
	p := Pair{Token: token, Code: strings.Repeat("a", 32), Issued: time.Now().Unix()}
	for _, redir := range []bool{false, true} {
		calls := 0
		c := Client{transport(func(r *http.Request) (*http.Response, error) {
			calls++
			if !strings.HasSuffix(r.URL.Path, "/getWebhookInfo") {
				t.Fatal("followed redirect or replaced webhook")
			}
			res := response(`{"ok":true,"result":{"url":"https://example.test/"}}`)
			if redir {
				res.StatusCode = 302
				res.Header = http.Header{"Location": {"https://elsewhere.test"}}
			}
			return res, nil
		})}
		if _, e := c.Bind(p, p.Issued); e == nil || calls != 1 || strings.Contains(e.Error(), token) {
			t.Fatal("unsafe binding")
		}
	}
}
func TestPreferences(t *testing.T) {
	for _, p := range []Options{{Topics: []string{"shell"}}, {Topics: []string{"cpu", "cpu"}}, {Topics: []string{"soon"}}, {Topics: []string{"traffic"}}, {TrafficGB: 999999}, {Expires: -1}} {
		if p.Valid() {
			t.Fatal("invalid option")
		}
	}
	if !(Options{Topics: []string{"serviceup", "temp", "traffic"}, TrafficGB: 128}).Valid() {
		t.Fatal("options")
	}
}
func TestResourceDurationRecoveryAndQuietPeriod(t *testing.T) {
	m := Monitor{}
	prefs := Options{Topics: []string{"cpu", "temp", "ram"}}
	for n := int64(0); n <= 300; n += 30 {
		m.Observe(prefs, Sample{Time: 1000 + n, CPU: 93, Temp: 90, MemoryMB: 17})
		if n < 180 && len(m.Queue) > 0 || n == 180 && len(m.Queue) != 2 || n == 300 && len(m.Queue) != 3 {
			t.Fatal("duration", n)
		}
	}
	m.Delivered()
	for n := int64(0); n <= 180; n += 30 {
		m.Observe(prefs, Sample{Time: 1330 + n, CPU: 70, Temp: 70, MemoryMB: 40})
	}
	if len(m.Queue) != 3 || !strings.Contains(m.Message(), "✅") {
		t.Fatal("recovery")
	}
	m.Delivered()
	for n := int64(0); n <= 360; n += 30 {
		m.Observe(prefs, Sample{Time: 1540 + n, CPU: 100, Temp: 99, MemoryMB: 2})
	}
	if len(m.Queue) != 0 {
		t.Fatal("rate limit")
	}
}
func TestNoAlertsAcrossGapsOrDisabledTopics(t *testing.T) {
	m := Monitor{}
	p := Options{Topics: []string{"ram", "device", "dns", "servicedown", "traffic", "soon"}, TrafficGB: 5, Expires: 1800000000}
	t0 := int64(1799999000)
	s := Sample{Time: t0, MemoryMB: 9, Devices: []string{"a"}, Service: "up", DNS: "up"}
	m.Observe(p, s)
	s.Time += 500
	s.Devices = append(s.Devices, "b")
	s.Month = 202612
	s.Bytes = 6000000000
	s.Service = "down"
	s.DNS = "down"
	m.Observe(p, s)
	if len(m.Queue) != 3 {
		t.Fatal("missing or premature alert", len(m.Queue))
	}
	s.Time += 30
	m.Observe(p, s)
	if len(m.Queue) != 5 {
		t.Fatal("missing sustained alert")
	}
	m.Observe(Options{}, s)
	if len(m.Queue) > 0 {
		t.Fatal("queued messages after disabling")
	}
	b, _ := json.Marshal(p)
	if strings.Contains(string(b), "token") {
		t.Fatal("secret in options")
	}
}
