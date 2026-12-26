package main

import (
	"crypto/tls"
	"crypto/x509"
	"embed"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/netutil"
	"openwrt.home/native/services/mobile"
)

//go:embed web/*
var assets embed.FS

type action struct {
	Dashboard *dashboardCommand `json:"dashboard,omitempty"`
	Action    string            `json:"action"`
	Code      string            `json:"code,omitempty"`
	MAC       string            `json:"mac,omitempty"`
	Mode      string            `json:"mode,omitempty"`
	Index     int               `json:"index,omitempty"`
	Ticket    string            `json:"ticket,omitempty"`
}
type call struct {
	action
	Auth string
}
type answer struct {
	Dashboard *dashboardReply `json:"dashboard,omitempty"`
	Phase     string          `json:"phase,omitempty"`
	Status    int             `json:"status"`
	Session   string          `json:"session,omitempty"`
	Issue     string          `json:"issue,omitempty"`
	Data      *view           `json:"data,omitempty"`
	Ticket    string          `json:"ticket,omitempty"`
	Summary   string          `json:"summary,omitempty"`
}

func reject(status int, reason string) answer { return answer{Status: status, Issue: reason} }

const cookie = "__Host-owh"

func handler(host, network string, ask func(call) answer) http.Handler {
	return phoneHandler(host, network, false, ask)
}
func phoneHandler(host, network string, full bool, ask func(call) answer) http.Handler {
	prefix := netip.MustParsePrefix(network)
	allowed := map[string]string{"index.html": "text/html; charset=utf-8", "app.js": "text/javascript", "app.css": "text/css", "app.webmanifest": "application/manifest+json", "mark.svg": "image/svg+xml"}
	gate := make(chan struct{}, 2)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "private, no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; object-src 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		remote, e := netip.ParseAddrPort(r.RemoteAddr)
		if e != nil || !prefix.Contains(remote.Addr()) || r.Host != host || r.URL.RawQuery != "" || r.TLS == nil {
			w.WriteHeader(403)
			return
		}
		if r.Method == "GET" {
			if strings.HasPrefix(r.URL.Path, "/dashboard/") && full {
				serveDashboard(w, r)
				return
			}
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			mime, ok := allowed[name]
			if !ok {
				w.WriteHeader(404)
				return
			}
			data, e := assets.ReadFile("web/" + name)
			if e != nil {
				w.WriteHeader(404)
				return
			}
			h.Set("Content-Type", mime)
			w.Write(data)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("Origin") != "https://"+host || r.Header.Get("Content-Type") != "application/json" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			w.WriteHeader(403)
			return
		}
		select {
		case gate <- struct{}{}:
			defer func() { <-gate }()
		default:
			w.WriteHeader(429)
			return
		}
		var a action
		limit := int64(1024)
		if full && (r.ContentLength == -1 || r.ContentLength > limit) {
			limit = maxRequest
		}
		reader := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
		reader.DisallowUnknownFields()
		if reader.Decode(&a) != nil || reader.Decode(&struct{}{}) != io.EOF {
			w.WriteHeader(400)
			return
		}
		if a.Dashboard != nil && (!full || a.Action != "dashboard") || r.ContentLength > 1024 && a.Dashboard == nil {
			w.WriteHeader(400)
			return
		}
		q := call{action: a}
		if c, e := r.Cookie(cookie); e == nil && len(c.Value) == 52 {
			q.Auth = c.Value
		}
		result := ask(q)
		if result.Session != "" || result.Status == 401 || a.Action == "logout" {
			ttl := 30 * 86400
			if result.Session == "" {
				ttl = -1
			}
			http.SetCookie(w, &http.Cookie{Name: cookie, Value: result.Session, Path: "/", MaxAge: ttl, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
			result.Session = ""
		}
		if a.Action == "trial" || a.Action == "dashboard-status" && result.Phase == "trial" {
			h.Set("Connection", "close")
		}
		h.Set("Content-Type", "application/json")
		w.WriteHeader(result.Status)
		json.NewEncoder(w).Encode(result)
	})
}

type webConfig struct {
	Full          bool
	Host, Network string
	Leaf          mobile.TLS
}

func web() {
	file := os.NewFile(3, "lan")
	listener, err := net.FileListener(file)
	file.Close()
	if err != nil || !restrict() {
		return
	}
	defer listener.Close()
	input := json.NewDecoder(os.Stdin)
	output := json.NewEncoder(os.Stdout)
	var config webConfig
	if input.Decode(&config) != nil {
		return
	}
	key, err := x509.ParsePKCS8PrivateKey(config.Leaf.Key)
	if err != nil {
		return
	}
	cert := tls.Certificate{Certificate: [][]byte{config.Leaf.Cert}, PrivateKey: key}
	// procd supervises the broker. Its exit closes stdin even if no request
	// is in flight. Drop the LAN socket before a successor tries to bind.
	replies := make(chan answer)
	go func() {
		for {
			var a answer
			if input.Decode(&a) != nil {
				os.Exit(1)
			}
			replies <- a
		}
	}()
	var mu sync.Mutex
	ask := func(q call) answer {
		mu.Lock()
		defer mu.Unlock()
		if output.Encode(q) != nil {
			os.Exit(1)
		}
		return <-replies
	}
	srv := http.Server{Handler: phoneHandler(config.Host, config.Network, config.Full, ask), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 8 * time.Second, WriteTimeout: 40 * time.Second, IdleTimeout: 10 * time.Second, MaxHeaderBytes: 8192, ErrorLog: log.New(io.Discard, "", 0)}
	if output.Encode(true) != nil {
		return
	}
	srv.Serve(tls.NewListener(netutil.LimitListener(listener, 12), &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{cert}}))
}
