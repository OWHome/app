// Package telegram is shared by the official extension and its ARM64 worker.
// No API URL, free-form notification, recipient or credential comes from a page.
package telegram

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"time"
)

type Options struct {
	Topics    []string `json:"topics"`
	TrafficGB int      `json:"trafficGB"`
	Expires   int64    `json:"expires"`
}

var topics = []string{"pppoe", "wan", "dns", "servicedown", "serviceup", "serviceoff", "cpu", "temp", "ram", "device", "boot", "traffic", "soon", "expired"}

func (o Options) Has(k string) bool { return slices.Contains(o.Topics, k) }
func (o Options) Valid() bool {
	if len(o.Topics) > len(topics) || o.TrafficGB < 0 || o.TrafficGB > 100000 || o.Expires < 0 || o.Expires > 4102444800 {
		return false
	}
	for i, topic := range o.Topics {
		if !slices.Contains(topics, topic) || slices.Contains(o.Topics[:i], topic) {
			return false
		}
	}
	return (!o.Has("traffic") || o.TrafficGB > 0) && (!(o.Has("soon") || o.Has("expired")) || o.Expires >= 1700000000)
}

type Pair struct {
	Token  string `json:"token"`
	Code   string `json:"code"`
	Issued int64  `json:"issued"`
}

var botToken = regexp.MustCompile(`^[0-9]{5,14}:[A-Za-z0-9_-]{30,100}$`)
var code = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (p Pair) Valid(now int64) bool {
	return botToken.MatchString(p.Token) && code.MatchString(p.Code) && p.Issued > 1700000000 && now >= p.Issued-30 && now <= p.Issued+300
}
func ValidToken(token string) bool { return botToken.MatchString(token) }

type Client struct{ transport http.RoundTripper }

var unavailable = errors.New("telegram")
var unpaired = errors.New("unpaired")
var hooked = errors.New("webhook")

type result struct {
	OK         bool            `json:"ok"`
	Result     json.RawMessage `json:"result"`
	Parameters struct {
		Retry int `json:"retry_after"`
	} `json:"parameters"`
}

func (c Client) call(token, method string, form any) (json.RawMessage, int, error) {
	if !ValidToken(token) || !slices.Contains([]string{"getWebhookInfo", "getUpdates", "sendMessage"}, method) {
		return nil, 0, unavailable
	}
	body, err := json.Marshal(form)
	if err != nil {
		return nil, 0, unavailable
	}
	transport := c.transport
	if transport == nil {
		transport = &http.Transport{DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 16384}
	}
	client := http.Client{Transport: transport, Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Post("https://api.telegram.org/bot"+token+"/"+method, "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, 0, unavailable
	}
	defer res.Body.Close()
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	defer clear(data)
	var decoded result
	if err != nil || len(data) > limit || json.Unmarshal(data, &decoded) != nil {
		return nil, 0, unavailable
	}
	if res.StatusCode != 200 || !decoded.OK || len(decoded.Result) == 0 {
		return nil, min(86400, max(0, decoded.Parameters.Retry)), unavailable
	}
	return decoded.Result, 0, nil
}
func (c Client) Bind(p Pair, now int64) (int64, error) {
	if !p.Valid(now) {
		return 0, unpaired
	}
	data, _, err := c.call(p.Token, "getWebhookInfo", struct{}{})
	if err != nil {
		return 0, err
	}
	var info struct {
		URL *string `json:"url"`
	}
	if json.Unmarshal(data, &info) != nil || info.URL == nil {
		return 0, unavailable
	}
	if *info.URL != "" {
		return 0, hooked
	}
	// Omitting offset neither acknowledges unrelated messages nor removes a webhook.
	data, _, err = c.call(p.Token, "getUpdates", map[string]int{"limit": 100, "timeout": 2})
	if err != nil {
		return 0, err
	}
	defer clear(data)
	var updates []struct {
		Message struct {
			Date int64
			Text string
			Chat struct {
				ID   int64
				Type string
			}
			From struct {
				ID  int64
				Bot bool `json:"is_bot"`
			}
			Forward json.RawMessage `json:"forward_origin"`
		}
	}
	if json.Unmarshal(data, &updates) != nil || len(updates) > 100 {
		return 0, unpaired
	}
	var id int64
	for _, u := range updates {
		m := u.Message
		if m.Chat.Type != "private" || m.Chat.ID <= 0 || m.From.ID != m.Chat.ID || m.From.Bot || len(m.Forward) != 0 || m.Date < p.Issued-15 || m.Date > now+30 || m.Text != "/start "+p.Code {
			continue
		}
		if id != 0 && m.Chat.ID != id {
			return 0, unpaired
		}
		id = m.Chat.ID
	}
	if id == 0 {
		return 0, unpaired
	}
	return id, nil
}
func (c Client) Send(token string, chat int64, text string) (int, error) {
	if chat <= 0 || len(text) == 0 || len([]rune(text)) > 3500 {
		return 0, unavailable
	}
	data, retry, err := c.call(token, "sendMessage", map[string]any{"chat_id": chat, "text": text, "protect_content": true})
	defer clear(data)
	if err == nil {
		var sent struct {
			Chat struct {
				ID   int64
				Type string
			}
		}
		if json.Unmarshal(data, &sent) != nil || sent.Chat.ID != chat || sent.Chat.Type != "private" {
			err = unavailable
		}
	}
	return retry, err
}
