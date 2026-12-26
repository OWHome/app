package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"openwrt.home/native/driver"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxArchive = 384 << 10
const MaxPanel = 768 << 10

// The module key is independent from the application update key. A package
// cannot make itself official by setting its publisher or embedding a key.
var officialKey = func() ed25519.PublicKey {
	text, err := bundled.ReadFile("modules.pub")
	if err != nil {
		panic(err)
	}
	b, err := hex.DecodeString(strings.TrimSpace(string(text)))
	if err != nil || len(b) != ed25519.PublicKeySize {
		panic("invalid module key")
	}
	return b
}()

// The NUL separators are outside valid manifest JSON. Bind the exact panel
// bytes to the manifest while preserving the original data-only v1 format.
func SigningBytes(manifest, panel []byte) []byte {
	if len(panel) == 0 {
		return manifest
	}
	b := append([]byte("OpenWrt Home panel v1\x00"), manifest...)
	return append(append(b, 0), panel...)
}

// A provider uses a separate domain and four length-delimited records.
// Changing any signed byte or stripping the adapter invalidates the package.
func ProviderBytes(manifest, panel, runtime, program []byte) []byte {
	data := []byte("OpenWrt Home service v1\x00")
	for _, record := range [][]byte{manifest, panel, runtime, program} {
		data = binary.BigEndian.AppendUint32(data, uint32(len(record)))
		data = append(data, record...)
	}
	return data
}

var ErrArchive = errors.New("invalid package or signature")

type Package struct {
	Source, Runtime, Program []byte   `json:"-"`
	Panel                    string   `json:"-"`
	Manifest                 Manifest `json:"manifest"`
	Fingerprint              string   `json:"fingerprint"`
	Digest                   string   `json:"digest"`
}

func digest(raw []byte) string {
	hash := sha256.Sum256(raw)
	return hex.EncodeToString(hash[:])
}

// Never extract to disk. The returned fingerprint is a candidate for an
// independent trust decision. A self-signed package alone grants no access.
func Inspect(data []byte) (Package, error) { return inspect(data, false) }
func inspect(data []byte, allowRetired bool) (Package, error) {
	if len(data) > MaxArchive {
		return Package{}, ErrArchive
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || (len(zr.File) != 2 && len(zr.File) != 3 && len(zr.File) != 5) {
		return Package{}, ErrArchive
	}
	entries := map[string][]byte{}
	limits := map[string]uint64{"manifest.json": 32768, "signature.ed25519": 96, "panel.js": MaxPanel, "runtime.json": driver.MaxRuntime, "driver.wasm": driver.MaxProgram}
	for _, f := range zr.File {
		limit := limits[f.Name]
		if limit == 0 || entries[f.Name] != nil || !f.Mode().IsRegular() || f.Flags&1 != 0 || f.UncompressedSize64 > limit || f.UncompressedSize64 == 0 {
			return Package{}, ErrArchive
		}
		reader, err := f.Open()
		if err != nil {
			return Package{}, ErrArchive
		}
		content, err := io.ReadAll(io.LimitReader(reader, int64(limit)+1))
		reader.Close()
		if err != nil || uint64(len(content)) != f.UncompressedSize64 {
			return Package{}, ErrArchive
		}
		entries[f.Name] = content
	}
	raw := entries["manifest.json"]
	sig := entries["signature.ed25519"]
	panel := entries["panel.js"]
	official := len(panel) > 0
	runtime, program := entries["runtime.json"], entries["driver.wasm"]
	signed := SigningBytes(raw, panel)
	if len(runtime) > 0 || len(program) > 0 {
		if len(zr.File) != 5 || !official || len(runtime) == 0 || len(program) == 0 {
			return Package{}, ErrArchive
		}
		signed = ProviderBytes(raw, panel, runtime, program)
	}
	if len(sig) != 96 || !utf8.Valid(panel) || official != bytes.Equal(sig[:32], officialKey) ||
		!ed25519.Verify(sig[:32], signed, sig[32:]) {
		return Package{}, ErrArchive
	}
	m, err := Parse(raw, official)
	if allowRetired && official && len(program) == 0 {
		var old Manifest
		if json.Unmarshal(raw, &old) == nil && retired(old) != "" {
			return Package{Manifest: old, Fingerprint: digest(sig[:32]), Digest: digest(data)}, nil
		}
	}
	if err != nil {
		return Package{}, err
	}
	if retired(m) != "" {
		return Package{}, ErrArchive
	}
	if official {
		catalog, e := Catalog()
		if e != nil {
			return Package{}, ErrArchive
		}
		base, standard := catalog[m.ID]
		switch {
		case standard:
			if len(program) != 0 || compare(m.Version, base.Version) < 0 || !subset(m.Permissions, base.Permissions) || !subset(m.Contributes, base.Contributes) {
				return Package{}, ErrArchive
			}
		case len(program) > 0:
			permissions := []string{"storage.private", "service.manage", "policy.protect"}
			slots := []string{"menu.service", "card.service", "device.mode", "device.server", "check.service", "check.guard"}
			if slices.Contains(m.Contributes, "menu.routes") {
				permissions = append(permissions, "policy.route")
				slots = append(slots, "menu.routes")
			}
			if _, ok := driver.Reviewed(m.ID, runtime); !ok || !sameSet(m.Permissions, permissions) || !sameSet(m.Contributes, slots) || len(m.Dependencies) != 0 {
				return Package{}, ErrArchive
			}
		default:
			if !sameSet(m.Permissions, []string{"storage.private", "policy.route"}) || !sameSet(m.Contributes, []string{"menu.routes"}) || len(m.Dependencies) != 1 || !strings.HasPrefix(m.Dependencies[0].ID, "home.") {
				return Package{}, ErrArchive
			}
		}
	}
	return Package{Manifest: m, Fingerprint: digest(sig[:32]), Digest: digest(data), Panel: string(panel), Runtime: runtime, Program: program}, nil
}

func subset(items, allowed []string) bool {
	for _, v := range items {
		if !slices.Contains(allowed, v) {
			return false
		}
	}
	return true
}
func sameSet(a, b []string) bool { return len(a) == len(b) && subset(a, b) }
