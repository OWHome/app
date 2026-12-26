package main

import (
	"strings"
	"testing"
	"time"
)

func TestInvitationOneUseAndExpiry(t *testing.T) {
	store := Access{dir: t.TempDir(), tmp: t.TempDir()}
	now := time.Now().Unix()
	code := "ABCD12345678"
	if !store.invite(code, now) {
		t.Fatal("issue")
	}
	if _, ok := store.pair(code, now+301); ok {
		t.Fatal("expired")
	}
	store.invite(code, now)
	for i := 0; i < 5; i++ {
		if _, ok := store.pair("incorrect", now); ok {
			t.Fatal("wrong")
		}
	}
	if _, ok := store.pair(code, now); ok {
		t.Fatal("lockout")
	}
	store.invite(code, now)
	token, ok := store.pair(code, now)
	if !ok || !store.valid(token, now+1) || store.valid(token, now+31*86400) || store.valid(strings.Repeat("x", 52), now) {
		t.Fatal("session")
	}
	if _, ok := store.pair(code, now); ok {
		t.Fatal("replayed")
	}
	store.revoke()
	if store.valid(token, now) {
		t.Fatal("revocation")
	}
}
