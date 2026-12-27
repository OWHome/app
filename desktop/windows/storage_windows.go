package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"openwrt.home/native"
)

func hash(s string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(s))) }

func hostID(t native.Target) string {
	return hash(fmt.Sprintf("%s|%d", strings.ToLower(t.Host), t.Port))
}
func account(t native.Target) string { return hash(hostID(t) + "|" + t.User) }

func (b *Bridge) store(name string, data []byte) error {
	if err := os.MkdirAll(b.dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(b.dir, ".write-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), filepath.Join(b.dir, name))
}

func (b *Bridge) load(name string) ([]byte, error) {
	path := filepath.Join(b.dir, name)
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 160<<10 {
		return nil, os.ErrInvalid
	}
	return os.ReadFile(path)
}

func (b *Bridge) forget(name string) error {
	err := os.Remove(filepath.Join(b.dir, name))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

type vault struct {
	bridge        *Bridge
	name, binding string
}

func (b *Bridge) vault(req native.Request, kind, scope string) vault {
	key := "OWHome/v1/" + account(req.Target) + "/" + kind + "/" + scope
	return vault{b, hash(key) + ".dat", key + "/" + req.Pin}
}

// DPAPI protects each record for the current Windows user. The extra entropy
// binds it to the router's verified key, account, purpose and extension scope.
func (v vault) crypt(data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 160<<10 {
		return nil, os.ErrInvalid
	}
	context := sha256.Sum256([]byte(v.binding))
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	entropy := windows.DataBlob{Size: uint32(len(context)), Data: &context[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, &entropy, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	defer clear(buf)
	return bytes.Clone(buf), nil
}

func (v vault) read() ([]byte, error) {
	data, err := v.bridge.load(v.name)
	if err != nil {
		return nil, err
	}
	return v.crypt(data, false)
}

func (v vault) save(data []byte) error {
	if len(data) > 96<<10 {
		return os.ErrInvalid
	}
	sealed, err := v.crypt(data, true)
	if err != nil {
		return err
	}
	check, err := v.crypt(sealed, false)
	defer clear(check)
	if err != nil || !bytes.Equal(check, data) {
		return os.ErrInvalid
	}
	return v.bridge.store(v.name, sealed)
}
