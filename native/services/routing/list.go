// Package routing accepts only a reviewed upstream snapshot. It never follows
// links outside the host-pinned runtime.
package routing

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

const Checksum = "b7315ca2d38ea255ae19638e0e184b986a0bec06048f8f5910c48678cb72882a"
const date = "2026-12-26"
const limit = 48 * 1024

// Keep prior approved checksums here to revalidate persisted policies and
// encrypted backups offline. Only the current pin is eligible for an update.
var approved = map[string]string{Checksum: date}

func acceptedDate(pins map[string]string, digest string, updating bool) string {
	if updating && digest != Checksum {
		return ""
	}
	return pins[digest]
}

var ErrCatalog = errors.New("routeCatalog")

type Version struct {
	Date     string `json:"date"`
	Checksum string `json:"checksum"`
	Suffix   int    `json:"suffix"`
	Exact    int    `json:"exact"`
}
type List struct {
	Suffix, Exact  []string
	date, checksum string
}

func (l List) Version() *Version { return &Version{l.date, l.checksum, len(l.Suffix), len(l.Exact)} }
func (l List) Matches(host string) bool {
	if slices.Contains(l.Exact, host) {
		return true
	}
	return slices.ContainsFunc(l.Suffix, func(d string) bool { return host == d || strings.HasSuffix(host, "."+d) })
}
func Fetch(endpoint string) ([]byte, error) {
	if !strings.HasPrefix(endpoint, "https://raw.githubusercontent.com/") {
		return nil, ErrCatalog
	}
	client := http.Client{Timeout: 14 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return ErrCatalog }}
	res, err := client.Get(endpoint)
	if err != nil {
		return nil, ErrCatalog
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK || res.ContentLength > limit {
		return nil, ErrCatalog
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, ErrCatalog
	}
	if _, err := Update(data); err != nil {
		return nil, err
	}
	return data, nil
}
func Verified(data []byte) (List, error) { return verify(data, false) }
func Update(data []byte) (List, error)   { return verify(data, true) }
func verify(data []byte, updating bool) (List, error) {
	if len(data) > limit {
		return List{}, ErrCatalog
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	when := acceptedDate(approved, digest, updating)
	if when == "" {
		return List{}, ErrCatalog
	}
	l, err := parse(data)
	if err != nil || len(l.Suffix) < 400 || !slices.Contains(l.Suffix, "vk.com") || !slices.Contains(l.Suffix, "yandex.com") {
		return List{}, ErrCatalog
	}
	l.date, l.checksum = when, digest
	return l, nil
}

var label = regexp.MustCompile("^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$")
var tld = regexp.MustCompile("^([a-z]{2,}|xn--[a-z0-9-]+)$")
var protected = []string{"apple.com", "icloud.com", "github.com", "githubusercontent.com", "google.com", "googlevideo.com", "googleusercontent.com", "youtube.com", "gstatic.com", "microsoft.com", "openai.com", "chatgpt.com", "telegram.org", "t.me", "cloudflare.com", "cloudflare-dns.com", "ipify.org", "instagram.com", "facebook.com", "whatsapp.com", "discord.com", "netflix.com", "twitter.com", "x.com", "amazonaws.com", "ru.com", "ru.net", "workers.dev", "pages.dev", "cloudfront.net", "akamaized.net", "fastly.net", "azurewebsites.net", "vercel.app", "netlify.app", "blogspot.com", "appspot.com", "duckdns.org", "wordpress.com"}

func parse(data []byte) (List, error) {
	var l List
	lines := strings.Split(string(data), "\n")
	if len(lines) > 6000 {
		return l, ErrCatalog
	}
	for _, line := range lines {
		if line == "" {
			continue
		}
		d, suffix := strings.CutPrefix(strings.ToLower(strings.TrimSuffix(line, "\r")), "+.")
		labels := strings.Split(d, ".")
		if len(d) > 253 || !tld.MatchString(labels[len(labels)-1]) {
			return List{}, ErrCatalog
		}
		for _, part := range labels {
			if !label.MatchString(part) {
				return List{}, ErrCatalog
			}
		}
		if len(labels) < 2 {
			continue
		}
		ps, icann := publicsuffix.PublicSuffix(d)
		if !icann || ps == d || slices.ContainsFunc(protected, func(x string) bool { return d == x || strings.HasSuffix(d, "."+x) }) {
			continue
		}
		if suffix {
			l.Suffix = append(l.Suffix, d)
		} else {
			l.Exact = append(l.Exact, d)
		}
	}
	slices.Sort(l.Suffix)
	slices.Sort(l.Exact)
	l.Suffix = slices.Compact(l.Suffix)
	l.Exact = slices.Compact(l.Exact)
	return l, nil
}
