package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"os"
	"os/exec"
	"time"

	"golang.org/x/sys/unix"
)

// Store only the profile key in Secret Service. Router backups can be larger
// than a keyring item. The random lookup ID is public and contains no secret.
func (b *Bridge) profileKey(create bool) ([]byte, error) {
	if err := os.MkdirAll(b.dir, 0700); err != nil {
		return nil, err
	}
	dir, err := os.Open(b.dir)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if err := unix.Flock(int(dir.Fd()), unix.LOCK_EX); err != nil {
		return nil, err
	}

	const name = "keyring-id"
	const tool = "/usr/bin/secret-tool"
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	id, err := b.load(name)
	if os.IsNotExist(err) && create {
		id = []byte(rand.Text())
		key := make([]byte, 32)
		rand.Read(key)
		defer clear(key)
		secret := make([]byte, hex.EncodedLen(len(key)))
		defer clear(secret)
		hex.Encode(secret, key)
		cmd := exec.CommandContext(ctx, tool, "store", "--label=OWHome", "application", "owhome", "profile", string(id))
		cmd.Stdin = bytes.NewReader(secret)
		if err := cmd.Run(); err != nil {
			return nil, err
		}
		if err := b.store(name, id); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	if len(id) < 26 || len(id) > 128 || bytes.IndexByte(id, 0) >= 0 {
		return nil, os.ErrInvalid
	}
	out, err := exec.CommandContext(ctx, tool, "lookup", "application", "owhome", "profile", string(id)).Output()
	defer clear(out)
	if err != nil {
		return nil, err
	}
	encoded := bytes.TrimSpace(out)
	if len(encoded) != 64 {
		return nil, os.ErrInvalid
	}
	key := make([]byte, 32)
	if _, err := hex.Decode(key, encoded); err != nil {
		clear(key)
		return nil, err
	}
	return key, nil
}

func (v vault) crypt(data []byte, seal bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 160<<10 {
		return nil, os.ErrInvalid
	}
	key, err := v.bridge.profileKey(seal)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	if seal {
		return aead.Seal(nil, nil, data, []byte(v.binding)), nil
	}
	return aead.Open(nil, nil, data, []byte(v.binding))
}
