// Command extension validates API v1 manifests and signs local packages.
package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"openwrt.home/native/driver"
	"openwrt.home/plugins"
	"os"
	"strings"
)

func pack(raw, pemKey, panel []byte, extra ...[]byte) ([]byte, error) {
	if _, err := plugins.Parse(raw, len(panel) > 0); err != nil {
		return nil, err
	}
	block, _ := pem.Decode(pemKey)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("expected a PKCS#8 private key")
	}
	defer clear(block.Bytes)
	k, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	key, ok := k.(ed25519.PrivateKey)
	if err != nil || !ok {
		return nil, errors.New("expected Ed25519")
	}
	defer clear(key)
	var runtime, program []byte
	signed := plugins.SigningBytes(raw, panel)
	if len(extra) != 0 {
		if len(extra) != 2 || len(panel) == 0 || len(extra[0]) == 0 || len(extra[1]) == 0 {
			return nil, plugins.ErrArchive
		}
		runtime, program = extra[0], extra[1]
		signed = plugins.ProviderBytes(raw, panel, runtime, program)
	}
	sig := append(key.Public().(ed25519.PublicKey), ed25519.Sign(key, signed)...)
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, file := range []struct {
		name string
		data []byte
	}{{"manifest.json", raw}, {"signature.ed25519", sig}, {"panel.js", panel}, {"runtime.json", runtime}, {"driver.wasm", program}} {
		if len(file.data) == 0 {
			continue
		}
		w, err := writer.Create(file.name)
		if err != nil {
			return nil, err
		}
		if _, err = w.Write(file.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), nil
}
func read(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("cannot open input")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil || len(b) > limit {
		return nil, plugins.ErrArchive
	}
	return b, nil
}
func run(args []string) error {
	if !(len(args) == 2 && args[0] == "check" || (len(args) == 4 || len(args) == 5 || len(args) == 7) && args[0] == "pack" && strings.HasSuffix(args[3], ".owh")) {
		return errors.New("usage: extension check <manifest.json|file.owh> OR extension pack <manifest.json> <key.pem> <file.owh> [panel.js [runtime.json driver.wasm]]")
	}
	raw, err := read(args[1], plugins.MaxArchive)
	if err != nil {
		return err
	}
	if args[0] == "check" && strings.HasSuffix(args[1], ".json") {
		m, err := plugins.Parse(raw, false)
		if err == nil {
			fmt.Println(m.ID, m.Version)
		}
		return err
	}
	if args[0] == "pack" {
		key, err := read(args[2], 4096)
		if err != nil {
			return err
		}
		defer clear(key)
		var panel []byte
		if len(args) >= 5 {
			panel, err = read(args[4], plugins.MaxPanel)
			if err != nil || len(panel) == 0 {
				return plugins.ErrArchive
			}
		}
		var extra [][]byte
		if len(args) == 7 {
			for i, limit := range []int{driver.MaxRuntime, driver.MaxProgram} {
				payload, err := read(args[5+i], limit)
				if err != nil {
					return plugins.ErrArchive
				}
				extra = append(extra, payload)
			}
		}
		raw, err = pack(raw, key, panel, extra...)
		if err != nil {
			return err
		}
	}
	pkg, err := plugins.Inspect(raw)
	if err != nil {
		return err
	}
	if len(pkg.Program) > 0 {
		engine, err := pkg.Open()
		if err != nil {
			return plugins.ErrArchive
		}
		engine.Close()
	}
	if args[0] == "pack" {
		f, err := os.OpenFile(args[3], os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
		if err != nil {
			return errors.New("choose an unused output path")
		}
		_, err = f.Write(raw)
		if f.Close() != nil || err != nil {
			os.Remove(args[3])
			return errors.New("cannot save package")
		}
	}
	fmt.Printf("%s %s\nPublisher key SHA-256 %s\nArchive SHA-256 %s\n", pkg.Manifest.ID, pkg.Manifest.Version, pkg.Fingerprint, pkg.Digest)
	return nil
}
func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
