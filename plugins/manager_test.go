package plugins

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func official(t *testing.T, s Store, id string) Change {
	t.Helper()
	return signed(t, s.Catalog[id], []byte("var OWH={version:1}"))
}

func signed(t *testing.T, m Manifest, panel []byte) Change {
	t.Helper()
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{123}, ed25519.SeedSize))
	old := officialKey
	officialKey = key.Public().(ed25519.PublicKey)
	t.Cleanup(func() { officialKey = old })
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	sig := append(key.Public().(ed25519.PublicKey), ed25519.Sign(key, SigningBytes(raw, panel))...)
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for name, b := range map[string][]byte{"manifest.json": raw, "signature.ed25519": sig, "panel.js": panel} {
		h := &zip.FileHeader{Name: name, Method: zip.Store}
		w, err := writer.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(b); err != nil {
			t.Fatal(err)
		}
	}
	if writer.Close() != nil {
		t.Fatal("zip")
	}
	return Change{Action: "install", ID: m.ID, Archive: buf.Bytes()}
}
func fixture(t *testing.T) Store {
	t.Helper()
	catalog, err := Catalog()
	if err != nil {
		t.Fatal(err)
	}
	return Store{Directory: filepath.Join(t.TempDir(), "private"), Device: Device{Arch: "aarch64", Firmware: "25.12.7", Services: []string{"fw4", "nft", "dnsmasq"}}, Catalog: catalog}
}
func apply(t *testing.T, s Store, r Change) View {
	t.Helper()
	proposal, err := s.Manage(r)
	if err != nil {
		t.Fatalf("prepare %s: %v", r.Action, err)
	}
	if proposal.Consent == nil {
		t.Fatal("missing explicit consent")
	}
	r.Approval = proposal.Consent.Token
	res, err := s.Manage(r)
	if err != nil || res.Consent != nil {
		t.Fatalf("apply %s: %v", r.Action, err)
	}
	return res.View
}
func TestCoreAndPermissions(t *testing.T) {
	s := fixture(t)
	res, err := s.Manage(Change{Action: "list"})
	if err != nil || len(res.View.Installed) != 0 || s.Allows("home.adblock", "dns.block") {
		t.Fatal("permissions must start closed")
	}
	install := official(t, s, "home.adblock")
	_, err = s.Manage(install)
	if err != nil || s.Allows(install.ID, "dns.block") {
		t.Fatal("preview installed a plugin")
	}
	apply(t, s, install)
	if !s.Allows(install.ID, "dns.block") || s.Allows(install.ID, "service.manage") {
		t.Fatal("incorrect grant")
	}
	if _, err = s.Manage(Change{Action: "disable", ID: install.ID}); err != nil || s.Allows(install.ID, "dns.block") {
		t.Fatal("disable did not revoke")
	}
	if _, err = s.Manage(Change{Action: "enable", ID: install.ID}); err != nil || !s.Allows(install.ID, "dns.block") {
		t.Fatal("re-enable")
	}
	if _, err = s.Manage(Change{Action: "remove", ID: install.ID}); err != nil || s.Allows(install.ID, "dns.block") {
		t.Fatal("removed plugin can still write")
	}
	s.Device.Services = nil
	if _, err = s.Manage(install); !errors.Is(err, ErrRouter) {
		t.Fatal("accepted missing DNS service")
	}
}
func TestUpdateFailureRollbackAndStorage(t *testing.T) {
	s := fixture(t)
	_, private, _ := ed25519.GenerateKey(rand.Reader)
	_, outsider, _ := ed25519.GenerateKey(rand.Reader)
	data := example(t)
	v1 := bytes.ReplaceAll(data, []byte(`, "storage.private"`), nil)
	v1 = bytes.ReplaceAll(v1, []byte(`, "settings.threshold"`), nil)
	v2 := bytes.Replace(data, []byte("1.0.0"), []byte("1.1.0"), 1)
	action := func(key ed25519.PrivateKey, body []byte) Change {
		return Change{Action: "install", Archive: makeArchive(t, body, key, "manifest.json", 0600, false)}
	}
	id := "example.health"
	apply(t, s, action(private, v1))
	if s.Allows(id, "storage.private") {
		t.Fatal("storage grant fabricated")
	}
	if _, err := s.Manage(action(outsider, v2)); !errors.Is(err, ErrPublisher) {
		t.Fatal("publisher replaced")
	}
	change := action(private, v2)
	preview, err := s.Manage(change)
	if err != nil || preview.Consent == nil || s.Allows(id, "storage.private") {
		t.Fatal("no reconsent for storage")
	}
	change.Approval = "wrong"
	if _, err = s.Manage(change); err == nil {
		t.Fatal("stale authorization")
	}
	change.Approval = ""
	bad := change
	bad.Archive = append([]byte(nil), change.Archive...)
	bad.Archive[55] ^= 1
	if _, err = s.Manage(bad); err == nil || s.Allows(id, "storage.private") {
		t.Fatal("failed update damaged grants")
	}
	apply(t, s, change)
	if _, err = s.Manage(Change{Action: "threshold", ID: id, Threshold: 22}); err != nil {
		t.Fatal(err)
	}
	s.Catalog = nil
	rollback := apply(t, s, Change{Action: "rollback", ID: id})
	if rollback.Installed[0].Manifest.Version != "1.0.0" || s.Allows(id, "storage.private") {
		t.Fatal("rollback retained extra rights")
	}
	if _, err = s.Manage(Change{Action: "remove", ID: id}); err != nil {
		t.Fatal(err)
	}
	reinstalled := apply(t, s, change)
	if reinstalled.Installed[0].Threshold != 22 {
		t.Fatal("settings lost")
	}
	if _, err = s.Manage(Change{Action: "threshold", ID: "example.other", Threshold: 30}); err == nil {
		t.Fatal("no isolated storage")
	}
}
func TestDependenciesAreRechecked(t *testing.T) {
	s := fixture(t)
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	raw := bytes.Replace(example(t), []byte(`"dependencies": []`), []byte(`"dependencies": [{"id":"home.adblock","minimum":"1.0.0"}]`), 1)
	dep := Change{Action: "install", Archive: makeArchive(t, raw, key, "manifest.json", 0600, false)}
	if _, err := s.Manage(dep); !errors.Is(err, ErrDependency) {
		t.Fatal("missing dependency")
	}
	apply(t, s, official(t, s, "home.adblock"))
	apply(t, s, dep)
	if !s.Allows("example.health", "metrics.read") {
		t.Fatal("valid dependency ignored")
	}
	s.Manage(Change{Action: "disable", ID: "home.adblock"})
	if s.Allows("example.health", "metrics.read") {
		t.Fatal("inactive dependency")
	}
}
func TestCorruptStateFailsClosed(t *testing.T) {
	s := fixture(t)
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.Directory, "state.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Manage(Change{Action: "list"}); err == nil || s.Allows("home.adblock", "dns.block") {
		t.Fatal("corrupt store accepted")
	}
}

func TestLegacyFilterLabel(t *testing.T) {
	s := fixture(t)
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		t.Fatal(err)
	}
	m := s.Catalog["home.adblock"]
	m.Name = "AdBlock"
	st, err := s.read()
	if err != nil {
		t.Fatal(err)
	}
	st.Entries[m.ID] = entry{Current: receipt{Manifest: m}, Enabled: true}
	if err := s.save(st); err != nil {
		t.Fatal(err)
	}
	view := s.Status()
	if view == nil || len(view.Installed) != 1 || !view.Installed[0].PackageRequired || s.Allows(m.ID, "dns.block") {
		t.Fatal("legacy label must allow recovery without granting permissions")
	}
	m.Permissions = append(m.Permissions, "service.manage")
	st.Entries[m.ID] = entry{Current: receipt{Manifest: m}, Enabled: true}
	if err := s.save(st); err != nil {
		t.Fatal(err)
	}
	if _, err := s.read(); err != ErrState {
		t.Fatal("legacy label must not allow altered permissions")
	}
}
