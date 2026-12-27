package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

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
