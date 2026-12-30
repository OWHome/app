package driver

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// The codec supplies only individual values. The host owns the TLS structure,
// including the verification mode, server name and feature switches.
type clientTLS struct {
	fingerprint string
	publicKey   string
	shortID     string
}

func (c clientTLS) apply(tls map[string]any, p Profile, label string) bool {
	switch c.fingerprint {
	case "chrome", "firefox", "edge", "safari", "ios", "android", "360", "qq", "random", "randomized":
	default:
		return false
	}
	if c.publicKey != "" {
		key, err := base64.RawURLEncoding.Strict().DecodeString(c.publicKey)
		if err != nil || len(key) != 32 || [32]byte(key) == [32]byte{} || numeric.MatchString(p.SNI) {
			return false
		}
		if len(c.shortID) > 16 {
			return false
		}
		if _, err := hex.DecodeString(c.shortID); err != nil {
			return false
		}
		for _, field := range []string{c.publicKey, c.shortID} {
			if len(field) >= 5 && (strings.Contains(p.Name, field) || strings.Contains(label, field)) {
				return false
			}
		}
		tls["reality"] = map[string]any{"enabled": true, "public_key": c.publicKey, "short_id": c.shortID}
	} else if c.shortID != "" {
		return false
	}
	tls["utls"] = map[string]any{"enabled": true, "fingerprint": c.fingerprint}
	return true
}
