// Package mobile implements typed administrative operations. Only the Mac
// generates the short-lived CA. Its signing key is never written to disk.
package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"time"
)

//go:embed init.sh
var Init string

const Owner = "OpenWrt Home mobile v1"
const Port = "28443"

type Request struct {
	Action   string `json:"action"`
	Full     bool   `json:"full,omitempty"`
	Manage   bool   `json:"manage,omitempty"`
	Approval string `json:"approval,omitempty"`
}
type Plan struct {
	Action string `json:"action"`
	Full   bool   `json:"full,omitempty"`
	Token  string `json:"token"`
	URL    string `json:"url"`
	Manage bool   `json:"manage"`
}
type Status struct {
	Installed bool   `json:"installed"`
	Full      bool   `json:"full,omitempty"`
	Running   bool   `json:"running"`
	Paired    bool   `json:"paired"`
	Manage    bool   `json:"manage"`
	IP        string `json:"ip"`
	LAN       string `json:"lan"`
	Prefix    int    `json:"prefix"`
	SSH       int    `json:"ssh"`
	CA        string `json:"ca"`
	Expires   int64  `json:"expires"`
	Reason    string `json:"reason,omitempty"`
}
type TLS struct{ Cert, Key []byte }

// Only a restricted delegation receives an approved copy of its provider.
// A full dashboard installs its own signed packages in the router store.
type Config struct {
	Provider []byte `json:"provider,omitempty"`
	Status   Status
	Leaf     TLS
	Pin      string
}
type Command struct {
	Request Request
	Config  *Config
	Code    string
}

var lan = regexp.MustCompile(`^ok ([a-zA-Z0-9_][a-zA-Z0-9_.-]{0,14}) ([.0-9]+/[0-9]+) ([0-9]{1,5})\n$`)
var lab = netip.MustParsePrefix("192.0.2.0/24")

func Inspect(raw string) (Status, error) {
	var s Status
	m := lan.FindStringSubmatch(raw)
	if m == nil || m[1] == "lo" {
		return s, errors.New("lan")
	}
	p, err := netip.ParsePrefix(m[2])
	port, _ := strconv.Atoi(m[3])
	if err != nil || !p.Addr().Is4() || (!p.Addr().IsPrivate() && !lab.Contains(p.Addr())) || p.Bits() < 16 || p.Bits() > 30 || port < 1 || port > 65535 {
		return s, errors.New("lan")
	}
	s.LAN = m[1]
	s.IP = p.Addr().String()
	s.Prefix = p.Bits()
	s.SSH = port
	return s, nil
}
func (s Status) URL() string { return "https://" + s.IP + ":" + Port }
func (s Status) Prepare(r Request, granted bool) (Plan, error) {
	bad := errors.New("denied")
	if s.Reason != "" {
		return Plan{}, errors.New(s.Reason)
	}
	switch r.Action {
	case "install":
		if s.Installed || r.Manage && (!granted || r.Full) {
			return Plan{}, bad
		}
	case "invite", "certificate", "revoke", "restart", "remove":
		if !s.Installed || r.Manage || r.Full || r.Action == "invite" && (!s.Running || s.Manage && !granted) {
			return Plan{}, bad
		}
	default:
		return Plan{}, bad
	}
	r.Approval = ""
	b, _ := json.Marshal([]any{r, s})
	return Plan{Action: r.Action, Full: r.Full || s.Full, URL: s.URL(), Token: fmt.Sprintf("%x", sha256.Sum256(b)), Manage: r.Manage || s.Manage}, nil
}

func Certificate(ip string) ([]byte, TLS, error) {
	now := time.Now()
	var data TLS
	caKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return nil, data, e
	}
	serial := func() *big.Int { return new(big.Int).SetBytes([]byte(rand.Text())[:16]) }
	root := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "OWHome " + rand.Text()[:8]}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(1, 0, 0), IsCA: true, MaxPathLenZero: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign}
	pub, e := x509.CreateCertificate(rand.Reader, root, root, &caKey.PublicKey, caKey)
	if e != nil {
		return nil, data, e
	}
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		return nil, data, e
	}
	leaf := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: ip}, IPAddresses: []net.IP{net.ParseIP(ip)}, NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(0, 0, 360), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true}
	data.Cert, e = x509.CreateCertificate(rand.Reader, leaf, root, &key.PublicKey, caKey)
	if e != nil {
		return nil, data, e
	}
	data.Key, e = x509.MarshalPKCS8PrivateKey(key)
	return pub, data, e
}
