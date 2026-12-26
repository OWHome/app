// Package plugins is the native admission boundary for API v1. A third party
// supplies signed data, never a library, command or WebView asset.
package plugins

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

//go:embed catalog/*.json modules.pub
var bundled embed.FS

type Requirement struct {
	ID      string `json:"id"`
	Minimum string `json:"minimum"`
}
type Router struct {
	Minimum  string   `json:"minimum"`
	Services []string `json:"services"`
}
type Manifest struct {
	API          int           `json:"api"`
	ID           string        `json:"id"`
	Publisher    string        `json:"publisher"`
	Version      string        `json:"version"`
	Name         string        `json:"name"`
	Description  string        `json:"description"`
	Router       Router        `json:"router"`
	Dependencies []Requirement `json:"dependencies"`
	Permissions  []string      `json:"permissions"`
	Contributes  []string      `json:"contributes"`
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,30}\.[a-z][a-z0-9-]{1,30}$`)
var servicePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,30}$`)
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})\.(0|[1-9][0-9]{0,3})$`)
var firmwarePattern = regexp.MustCompile(`^[0-9]{1,4}\.[0-9]{1,4}\.[0-9]{1,4}$`)
var ErrInvalid = errors.New("invalid manifest")
var required = map[string]string{
	"card.cpu": "metrics.read", "card.memory": "metrics.read", "card.uptime": "metrics.read", "check.memory": "metrics.read", "settings.threshold": "storage.private",
	"menu.adblock": "dns.block", "menu.service": "service.manage", "menu.routes": "policy.route", "card.service": "service.manage", "device.server": "service.manage", "device.mode": "policy.protect", "check.service": "service.manage", "check.guard": "policy.protect", "settings.telegram": "notifications.telegram", "settings.sqm": "sqm.manage", "settings.mobile": "mobile.manage",
}

func compare(a, b string) int {
	x := strings.Split(a, ".")
	y := strings.Split(b, ".")
	if len(x) != 3 || len(y) != 3 {
		return -1
	}
	for i, s := range x {
		v, _ := strconv.Atoi(s)
		w, _ := strconv.Atoi(y[i])
		if v != w {
			return v - w
		}
	}
	return 0
}

func (m Manifest) Supports(firmware string, services []string) bool {
	if !firmwarePattern.MatchString(firmware) || compare(firmware, m.Router.Minimum) < 0 {
		return false
	}
	for _, s := range m.Router.Services {
		if !slices.Contains(services, s) {
			return false
		}
	}
	return true
}
func stringList(s []string, n int) bool {
	if s == nil || len(s) > n {
		return false
	}
	for i, key := range s {
		if slices.Contains(s[:i], key) {
			return false
		}
	}
	return true
}
func label(s string, n int) bool {
	return strings.TrimSpace(s) != "" && utf8.RuneCountInString(s) <= n && !strings.ContainsAny(s, "<>") && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) == -1
}

// Reject duplicate object members before decoding. The standard library alone
// would otherwise accept aliases for field names and silently keep the last.
func uniqueJSON(d *json.Decoder, depth int) bool {
	if depth > 8 {
		return false
	}
	t, err := d.Token()
	if err != nil {
		return false
	}
	delim, nested := t.(json.Delim)
	if !nested {
		return true
	}
	keys := map[string]bool{}
	for d.More() {
		if delim == '{' {
			token, err := d.Token()
			key, ok := token.(string)
			if err != nil || !ok || keys[key] {
				return false
			}
			keys[key] = true
		}
		if !uniqueJSON(d, depth+1) {
			return false
		}
	}
	_, err = d.Token()
	return err == nil
}

func Parse(raw []byte, official bool) (Manifest, error) {
	var m Manifest
	if len(raw) > 32768 || !utf8.Valid(raw) || !uniqueJSON(json.NewDecoder(bytes.NewReader(raw)), 0) || json.Unmarshal(raw, &m) != nil {
		return Manifest{}, ErrInvalid
	}
	var original, normalized any
	canonical, _ := json.Marshal(m)
	if json.Unmarshal(raw, &original) != nil || json.Unmarshal(canonical, &normalized) != nil || !reflect.DeepEqual(original, normalized) {
		return Manifest{}, ErrInvalid
	}
	if m.API != 1 || !idPattern.MatchString(m.ID) || strings.Split(m.ID, ".")[0] != m.Publisher || (m.Publisher == "home") != official ||
		!versionPattern.MatchString(m.Version) || !label(m.Name, 64) || !label(m.Description, 240) ||
		!versionPattern.MatchString(m.Router.Minimum) || !stringList(m.Router.Services, 16) ||
		m.Dependencies == nil || len(m.Dependencies) > 12 || !stringList(m.Permissions, 12) || !stringList(m.Contributes, 16) || len(m.Contributes) == 0 {
		return Manifest{}, ErrInvalid
	}
	for _, s := range m.Router.Services {
		if !servicePattern.MatchString(s) {
			return Manifest{}, ErrInvalid
		}
	}
	seen := map[string]bool{m.ID: true}
	for _, d := range m.Dependencies {
		if !idPattern.MatchString(d.ID) || seen[d.ID] || !versionPattern.MatchString(d.Minimum) {
			return Manifest{}, ErrInvalid
		}
		seen[d.ID] = true
	}
	for _, p := range m.Permissions {
		if p == "storage.private" || p == "metrics.read" {
			continue
		}
		if !official {
			return Manifest{}, ErrInvalid
		}
		known := false
		for _, allow := range required {
			if allow == p {
				known = true
			}
		}
		if !known {
			return Manifest{}, ErrInvalid
		}
	}
	for _, slot := range m.Contributes {
		if required[slot] == "" || !slices.Contains(m.Permissions, required[slot]) {
			return Manifest{}, ErrInvalid
		}
	}
	return m, nil
}

func Catalog() (map[string]Manifest, error) {
	paths, err := fs.Glob(bundled, "catalog/*.json")
	if err != nil {
		return nil, err
	}
	items := map[string]Manifest{}
	for _, p := range paths {
		data, err := bundled.ReadFile(p)
		if err != nil {
			return nil, err
		}
		m, err := Parse(data, true)
		if err != nil || m.ID != "home."+strings.TrimSuffix(strings.TrimPrefix(p, "catalog/"), ".json") {
			return nil, fmt.Errorf("%s: %w", p, ErrInvalid)
		}
		items[m.ID] = m
	}
	return items, nil
}
