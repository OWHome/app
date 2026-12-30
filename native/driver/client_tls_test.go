package driver

import (
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

func TestClientTLSOptions(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	const fp = "tls.utls.fingerprint"
	const pk = "tls.reality.public_key"
	const sid = "tls.reality.short_id"
	profile := Profile{Name: "Example", Server: "edge.test", Port: 443, SNI: "safe.test", Kind: "stream", Password: "private-value", Extra: "opaque"}
	compile := func(t *testing.T, p Profile, credential string, fields ...string) (Compiled, error) {
		t.Helper()
		record := []string{"Example", p.Kind, p.Kind, p.SNI, p.Password, "", p.Extra, credential, p.Password}
		engine, err := load(Runtime{}, fixtureWASM(append(record, fields...), nil, false, 1), "test")
		if err != nil {
			t.Fatal(err)
		}
		defer engine.Close()
		return engine.Compile(p)
	}
	for _, tc := range []struct {
		name string
		fp   string
		key  string
		id   string
		flow string
	}{
		{"plain", "", "", "", ""},
		{"flow", "", "", "", "xtls-rprx-vision"},
		{"fingerprint", "firefox", "", "", ""},
		{"public key", "chrome", key, "", ""},
		{"public key with flow", "edge", key, "0123456789abcdef", "xtls-rprx-vision"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tls := map[string]any{"enabled": true, "server_name": profile.SNI}
			var fields []string
			if tc.key != "" {
				fields = append(fields, pk, tc.key)
				tls["reality"] = map[string]any{"enabled": true, "public_key": key, "short_id": tc.id}
			}
			if tc.id != "" {
				fields = append(fields, sid, tc.id)
			}
			if tc.fp != "" {
				fields = append(fields, fp, tc.fp)
				tls["utls"] = map[string]any{"enabled": true, "fingerprint": tc.fp}
			}
			if tc.flow != "" {
				fields = append(fields, "flow", tc.flow)
			}
			got, err := compile(t, profile, "uuid", fields...)
			if err != nil || !reflect.DeepEqual(got.Outbound["tls"], tls) || got.Outbound["uuid"] != profile.Password {
				t.Fatal("incorrect TLS options", err)
			}
			if flow, ok := got.Outbound["flow"]; ok != (tc.flow != "") || ok && flow != tc.flow {
				t.Fatal("incorrect flow")
			}
		})
	}
	for i, fields := range [][]string{
		{pk, key}, {fp, "unknown"}, {fp, "chrome", fp, "edge"}, {fp, "chrome", sid, "aa"},
		{fp, "chrome", pk, "bad"}, {fp, "chrome", pk, strings.Repeat("A", 43)},
		{fp, "chrome", pk, key, sid, "a"}, {fp, "chrome", pk, key, sid, "gg"},
		{fp, "chrome", pk, key, sid, strings.Repeat("ab", 9)},
		{fp, "chrome", pk, key, "tls.insecure", "true"}, {fp, "chrome", "tls.server_name", "other.test"},
	} {
		if _, err := compile(t, profile, "uuid", fields...); err == nil {
			t.Errorf("accepted invalid option set %d", i)
		}
	}
	if _, err := compile(t, profile, "password", fp, "chrome", pk, key); err == nil {
		t.Fatal("accepted incompatible credential")
	}
	profile.Name = "Example " + key
	if _, err := compile(t, profile, "uuid", fp, "chrome", pk, key); err == nil {
		t.Fatal("key in public name")
	}
}
