package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"openwrt.home/native"
	"openwrt.home/plugins"
)

func TestDesktopStore(t *testing.T) {
	b := &Bridge{dir: t.TempDir()}
	req := native.Request{Target: native.Target{Host: "openwrt.lan", User: "root", Port: 22}, Pin: "key1"}
	v := b.vault(req, "login", "")
	plain := []byte("example-password")
	if err := v.save(plain); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "linux" {
		id, err := b.load("keyring-id")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := exec.Command("/usr/bin/secret-tool", "clear", "application", "owhome", "profile", string(id)).Run(); err != nil {
				t.Error("test key cleanup", err)
			}
		})
	}
	sealed, err := b.load(v.name)
	if err != nil || bytes.Contains(sealed, plain) {
		t.Fatal("expected an encrypted record", err)
	}
	got, err := v.read()
	if err != nil || !bytes.Equal(plain, got) {
		t.Fatal("vault round trip", err)
	}
	req.Pin = "key2"
	if _, err := b.vault(req, "login", "").read(); err == nil {
		t.Fatal("accepted a different host key")
	}
	store := plugins.Store{Directory: filepath.Join(b.dir, "Extensions")}
	for i := range 2 {
		if i == 1 {
			path := filepath.Join(store.Directory, "state.json")
			if err := os.WriteFile(path, []byte(`{"Entries":{},"Trusted":{},"Thresholds":{}}`), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := store.Manage(plugins.Change{Action: "list"}); err != nil {
			t.Fatal("extension store", i, err)
		}
	}
}

func TestWebViewBoundary(t *testing.T) {
	b := &Bridge{dir: t.TempDir()}
	for _, raw := range []string{
		`{"op":"connect","password":"from-js"}`,
		`{"op":"dns","action":"apply","approval":"from-js"}`,
		`{"op":"service","action":"import","text":"from-js"}`,
		`{"op":"extensions","action":"file","path":"from-js"}`,
	} {
		if b.Send(raw)["error"] != "denied" {
			t.Fatal("unexpected privileged field")
		}
	}
	data, _ := json.Marshal(present(native.Reply{SecureCopy: []byte("private"), Pin: "key", Downloaded: "secret", Invitation: "code", Raw: "sensitive"}))
	if string(data) != "{}" {
		t.Fatal("private fields exposed")
	}
}
