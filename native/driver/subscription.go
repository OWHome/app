package driver

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"
)

var errSubscription = errors.New("subscription")
var blocked = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
}
var globalV6 = netip.MustParsePrefix("2000::/3")

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Is6() && !globalV6.Contains(ip) {
		return false
	}
	for _, prefix := range blocked {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// A new transport for one confirmed request. No proxies, redirects, cookies,
// device identifier or fallback from HTTPS. Dial only the checked numeric IP.
func Fetch(raw, expectedHost string) (string, error) {
	tr := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12}, DisableKeepAlives: true, MaxResponseHeaderBytes: 32768}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil || !strings.EqualFold(host, expectedHost) {
			return nil, errSubscription
		}
		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil || len(ips) == 0 {
			return nil, errSubscription
		}
		for _, ip := range ips {
			if !public(ip) {
				return nil, errSubscription
			}
		}
		dialer := net.Dialer{Timeout: 4 * time.Second}
		for _, ip := range ips {
			if c, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port)); err == nil {
				return c, nil
			}
		}
		return nil, errSubscription
	}
	defer tr.CloseIdleConnections()
	return fetch(context.Background(), tr, raw, expectedHost)
}
func fetch(ctx context.Context, rt http.RoundTripper, raw, expectedHost string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 4096 || u.Scheme != "https" || u.User != nil || u.Fragment != "" || !endpoint(strings.ToLower(u.Hostname())) || !strings.EqualFold(u.Hostname(), expectedHost) {
		return "", errSubscription
	}
	client := http.Client{Transport: rt, Timeout: 18 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(ctx, "GET", raw, nil)
	if err != nil {
		return "", errSubscription
	}
	req.Header.Set("User-Agent", "OpenWrt-Home")
	res, err := client.Do(req)
	if err != nil {
		return "", errSubscription
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.ContentLength > maxImport {
		return "", errSubscription
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxImport+1))
	defer clear(b)
	if err != nil || len(b) == 0 || len(b) > maxImport || !utf8.Valid(b) {
		return "", errSubscription
	}
	return string(b), nil
}
