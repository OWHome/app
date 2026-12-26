package native

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"openwrt.home/plugins"
	"os"
	"testing"
)

func TestNativeManager(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	req := Request{Op: "extensions", Target: Target{"router.example", 22, "root"}, Pin: "SHA256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", Facts: "firmware\t25.12.7\nservice\tdnsmasq\n", Change: &plugins.Change{Action: "install", ID: "home.adblock"}}
	raw, err := os.ReadFile("../examples/health/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for name, b := range map[string][]byte{"manifest.json": raw, "signature.ed25519": append(pub, ed25519.Sign(priv, raw)...)} {
		f, _ := w.Create(name)
		f.Write(b)
	}
	w.Close()
	req.Change.ID = "example.health"
	req.Change.Archive = data.Bytes()
	result := handle(req)
	if result.Approval == nil || result.Error != "" {
		t.Fatal("no approval prompt", result.Error)
	}
	req.Change.Approval = result.Approval.Token
	if got := handle(req); got.Extensions == nil || len(got.Extensions.Installed) != 1 {
		t.Fatal("installation failed")
	}
	req.Change = &plugins.Change{Action: "list"}
	req.Target.Port++
	if got := handle(req); got.Extensions == nil || len(got.Extensions.Installed) != 0 {
		t.Fatal("router scopes mixed")
	}
	req.Pin = ""
	if got := handle(req); got.Error == "" {
		t.Fatal("unscoped request")
	}
}
