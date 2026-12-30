package driver

import (
	"context"
	"encoding/base64"
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrProfile = errors.New("profile")

const maxImport = 512 << 10
const MaxProfiles = 32

// Profile is secret. Only a public Report or a list of labels can cross the
// native bridge. The full value lives on the router in the private generation.
type Profile struct {
	Name     string
	Server   string
	Port     int
	SNI      string
	Password string
	Obfs     string
	Kind     string `json:"Kind,omitempty"`
	Extra    string `json:"Extra,omitempty"`
}
type Report struct {
	Names      []string  `json:"names"`
	Duplicates int       `json:"duplicates"`
	Skipped    int       `json:"skipped"`
	Entries    []Profile `json:"-"`
}

var label = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var numeric = regexp.MustCompile(`^[0-9.]+$`)

func safeText(s string, max int) bool {
	return s != "" && len(s) <= max && utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool {
		return unicode.IsControl(r) || unicode.In(r, unicode.Cf, unicode.Zl, unicode.Zp)
	}) < 0
}
func endpoint(host string) bool {
	if a, err := netip.ParseAddr(host); err == nil {
		return a.Is4() && a.IsGlobalUnicast() && !a.IsPrivate() && !a.IsLoopback()
	}
	if len(host) > 253 || !strings.Contains(host, ".") || numeric.MatchString(host) {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	for _, suffix := range []string{".lan", ".local", ".localhost", ".internal", ".arpa", ".onion"} {
		if strings.HasSuffix(host, suffix) {
			return false
		}
	}
	return true
}
func (p Profile) publicText(value string) bool {
	if strings.Contains(value, "://") {
		return false
	}
	for _, secret := range []string{p.Password, p.Obfs, p.Extra} {
		if secret != "" && (value == secret || len(secret) >= 5 && strings.Contains(value, secret)) {
			return false
		}
	}
	return true
}

func (p Profile) Valid() bool {
	return safeText(p.Name, 256) && utf8.RuneCountInString(p.Name) <= 80 && p.publicText(p.Name) &&
		(p.Kind == "" || token.MatchString(p.Kind)) && (p.Extra == "" || safeText(p.Extra, 2048)) &&
		endpoint(p.Server) && endpoint(p.SNI) && p.Port > 0 && p.Port <= 65535 && safeText(p.Password, 512) &&
		(p.Obfs == "" || safeText(p.Obfs, 256))
}

type Compiled struct {
	Label    string
	Outbound map[string]any
}

var token = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,30}$`)

func (e *Engine) transform(ctx context.Context, p Profile, extra []string) (Profile, Compiled, error) {
	fields := []string{"kind", p.Kind, "host", p.Server, "sni", p.SNI, "secret", p.Password, "aux", p.Obfs, "extra", p.Extra}
	fields = append(fields, extra...)
	values, err := e.run(ctx, "process", fields)
	bad := func() (Profile, Compiled, error) { return Profile{}, Compiled{}, ErrProfile }
	if err != nil || len(values) < 9 || len(values) > 39 || len(values)%2 == 0 {
		return bad()
	}
	label, kind := values[0], values[1]
	if !safeText(label, 48) || strings.Contains(label, "://") || !token.MatchString(kind) || slices.Contains([]string{"direct", "block", "selector", "urltest", "dns", "group"}, kind) {
		return bad()
	}
	if p.Name == "" {
		p.Name = label
	}
	p.Kind, p.SNI, p.Password, p.Obfs, p.Extra = values[2], strings.ToLower(values[3]), values[4], values[5], values[6]
	if !p.Valid() || !p.publicText(label) {
		return bad()
	}
	// Keep destination, TLS verification, tags and resolver under host control.
	// Never merge arbitrary objects from the codec into the network policy.
	tls := map[string]any{"enabled": true, "server_name": p.SNI}
	opts := map[string]any{"type": kind, "server": p.Server, "server_port": p.Port, "tls": tls}
	var client clientTLS
	used := map[string]bool{}
	credential := false
	for i := 7; i < len(values); i += 2 {
		k, v := values[i], values[i+1]
		if used[k] || !safeText(v, 512) {
			return bad()
		}
		used[k] = true
		switch k {
		case "password", "uuid", "token", "auth_str":
			if v != p.Password || credential {
				return bad()
			}
			credential = true
			opts[k] = v
		case "flow", "method", "username", "packet_encoding", "congestion_control":
			opts[k] = v
		case "tls.utls.fingerprint":
			client.fingerprint = v
		case "tls.reality.public_key":
			client.publicKey = v
		case "tls.reality.short_id":
			client.shortID = v
		case "obfs.type", "obfs.password":
			if k == "obfs.password" && v != p.Obfs || k == "obfs.type" && !token.MatchString(v) {
				return bad()
			}
			if opts["obfs"] == nil {
				opts["obfs"] = map[string]string{}
			}
			opts["obfs"].(map[string]string)[strings.TrimPrefix(k, "obfs.")] = v
		default:
			return bad()
		}
	}
	if !credential || used["obfs.type"] != used["obfs.password"] || used["obfs.type"] != (p.Obfs != "") {
		return bad()
	}
	if client != (clientTLS{}) && (!used["uuid"] || p.Obfs != "" || !client.apply(tls, p, label)) {
		return bad()
	}
	return p, Compiled{Label: label, Outbound: opts}, nil
}

func (e *Engine) Compile(p Profile) (Compiled, error) {
	return e.compile(context.Background(), p)
}
func (e *Engine) compile(ctx context.Context, p Profile) (Compiled, error) {
	if !p.Valid() {
		return Compiled{}, ErrProfile
	}
	updated, out, err := e.transform(ctx, p, []string{"action", "compile"})
	if err != nil || updated != p {
		return Compiled{}, ErrProfile
	}
	return out, nil
}
func (e *Engine) parse(ctx context.Context, s string) (Profile, bool) {
	var p Profile
	if len(s) > 4096 || strings.ContainsAny(s, "\t\r\n\\") {
		return p, false
	}
	// A provider may opt into its own record syntax (including opaque keys)
	// instead of the standard URI helper. It still cannot bypass compilation,
	// destination checks, redaction, policy or TLS verification.
	if e.program.ExportedFunctions()["decode"] != nil {
		fields, err := e.run(ctx, "decode", []string{"record", s})
		if err != nil || len(fields) != 8 {
			return p, false
		}
		port, err := strconv.Atoi(fields[2])
		if err != nil {
			return p, false
		}
		p = Profile{Name: fields[0], Server: strings.ToLower(fields[1]), Port: port, Kind: fields[3], SNI: strings.ToLower(fields[4]), Password: fields[5], Obfs: fields[6], Extra: fields[7]}
		_, err = e.compile(ctx, p)
		return p, err == nil
	}
	u, err := url.Parse(s)
	if err != nil || u.User == nil || u.User.Username() == "" || (u.Path != "" && u.Path != "/") || !token.MatchString(u.Scheme) {
		return p, false
	}
	p.Server = strings.ToLower(u.Hostname())
	p.Port = 443
	if u.Port() != "" {
		p.Port, err = strconv.Atoi(u.Port())
		if err != nil {
			return p, false
		}
	} else if strings.HasSuffix(u.Host, ":") {
		return p, false
	}
	p.Password = u.User.Username()
	if extra, ok := u.User.Password(); ok {
		p.Password += ":" + extra
	}
	p.Name = u.Fragment
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(q) > 32 {
		return p, false
	}
	args := []string{"action", "parse", "scheme", u.Scheme}
	for k, values := range q {
		if len(values) != 1 || !safeText(k, 64) || (values[0] == "" && k != "sid" && k != "flow") {
			return p, false
		}
		args = append(args, "q."+k, values[0])
	}
	p, _, err = e.transform(ctx, p, args)
	return p, err == nil
}

func (e *Engine) Import(text string) (Report, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if len(text) > maxImport {
		return Report{}, ErrProfile
	}
	text = strings.TrimSpace(text)
	if e.program.ExportedFunctions()["decode"] == nil && !strings.Contains(text, "://") {
		norm := strings.NewReplacer("-", "+", "_", "/").Replace(strings.TrimRight(text, "="))
		b, err := base64.RawStdEncoding.DecodeString(norm)
		if err != nil || !utf8.Valid(b) {
			return Report{}, ErrProfile
		}
		text = string(b)
		clear(b)
	}
	var out Report
	seen := map[Profile]bool{}
	for i, line := range strings.Split(text, "\n") {
		if i > 4096 || ctx.Err() != nil {
			return Report{}, ErrProfile
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		p, ok := e.parse(ctx, line)
		if !ok {
			out.Skipped++
			continue
		}
		if seen[p] {
			out.Duplicates++
			continue
		}
		if len(out.Entries) >= MaxProfiles {
			out.Skipped++
			continue
		}
		seen[p] = true
		out.Names = append(out.Names, p.Name)
		out.Entries = append(out.Entries, p)
	}
	if ctx.Err() != nil || len(out.Entries) == 0 {
		return Report{}, ErrProfile
	}
	return out, nil
}
