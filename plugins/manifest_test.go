package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"os"
	"strings"
	"testing"
)

func example(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../examples/health/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func makeArchive(t *testing.T, data []byte, key ed25519.PrivateKey, path string, mode os.FileMode, tamper bool) []byte {
	t.Helper()
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	signature := append(key.Public().(ed25519.PublicKey), ed25519.Sign(key, data)...)
	if tamper {
		signature[50] ^= 1
	}
	h := &zip.FileHeader{Name: path, Method: zip.Deflate}
	h.SetMode(mode)
	w, err := writer.CreateHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(data)
	sig, _ := writer.Create("signature.ed25519")
	sig.Write(signature)
	if err = writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}
func TestArchive(t *testing.T) {
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	data := example(t)
	good := makeArchive(t, data, key, "manifest.json", 0600, false)
	pkg, err := Inspect(good)
	if err != nil || pkg.Manifest.ID != "example.health" || len(pkg.Fingerprint) != 64 {
		t.Fatalf("valid sample rejected: %v", err)
	}
	for _, bad := range [][]byte{
		good[:len(good)-10],
		makeArchive(t, data, key, "manifest.json", 0600, true),
		makeArchive(t, data, key, "../manifest.json", 0600, false),
		makeArchive(t, data, key, "manifest.json", os.ModeSymlink|0777, false),
		makeArchive(t, append(data, bytes.Repeat([]byte(" "), 33000)...), key, "manifest.json", 0600, false),
		makeArchive(t, bytes.ReplaceAll(data, []byte("example"), []byte("home")), key, "manifest.json", 0600, false),
		makeArchive(t, bytes.ReplaceAll(data, []byte("metrics.read"), []byte("dns.block")), key, "manifest.json", 0600, false),
	} {
		if _, err := Inspect(bad); err == nil {
			t.Fatal("unsafe or corrupted package accepted")
		}
	}
}
func TestManifestClosed(t *testing.T) {
	for _, field := range []string{`"api":2,`, `"API":1,`, `"exec":"foo",`, `"network":["*"],`} {
		raw := strings.Replace(string(example(t)), "{", "{"+field, 1)
		if _, err := Parse([]byte(raw), false); err == nil {
			t.Errorf("accepted %s", field)
		}
	}
}
func TestBundled(t *testing.T) {
	catalog, err := Catalog()
	if err != nil || len(catalog) != 4 {
		t.Fatalf("catalog: %v", err)
	}
	ad := catalog["home.adblock"]
	if !ad.Supports("25.12.7", []string{"dnsmasq"}) || ad.Supports("25.12.7", nil) || ad.Supports("23.05.0", []string{"dnsmasq"}) {
		t.Fatal("capability gate")
	}
}
