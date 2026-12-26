package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"openwrt.home/plugins"
	"os"
	"testing"
)

func TestSigningRoundtrip(t *testing.T) {
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(private)
	source, err := os.ReadFile("../../examples/health/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	signed, err := pack(source, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(signed, private.Seed()) {
		t.Fatal("private key in artifact")
	}
	pkg, err := plugins.Inspect(signed)
	if err != nil || pkg.Manifest.ID != "example.health" {
		t.Fatal("packaged example rejected")
	}
	if _, err = pack(source, []byte("invalid key"), nil); err == nil {
		t.Fatal("accepted invalid key")
	}
}
