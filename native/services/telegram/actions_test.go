package telegram

import (
	"crypto/rand"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestConsentBindsPairAndOptionsWithoutExposingEitherSecret(t *testing.T) {
	now := time.Now().Unix()
	p := Pair{Token: "123456:" + rand.Text() + rand.Text(), Code: strings.Repeat("a", 32), Issued: now - 5}
	s := Status{}
	req := Request{Action: "pair", Pair: &p}
	offer, e := s.Prepare(req, now)
	if e != nil {
		t.Fatal(e)
	}
	pub, _ := json.Marshal(offer)
	if strings.Contains(string(pub), p.Token) || strings.Contains(string(pub), p.Code) {
		t.Fatal("exposed credentials")
	}
	p.Token += "a"
	next, e := s.Prepare(req, now)
	if e != nil || next.Token == offer.Token {
		t.Fatal("stale authorization")
	}
	if _, e = s.Prepare(req, now+400); e == nil {
		t.Fatal("expired")
	}
	s.Installed = true
	s.Revision = rand.Text()
	if _, e = s.Prepare(req, now); e == nil {
		t.Fatal("cannot replace bot")
	}
	for _, bad := range []Request{{Action: "apply"}, {Action: "test", Pair: &p}, {Action: "pair"}, {Action: "shell"}, {Action: "apply", Options: &Options{Topics: []string{"invalid"}}}} {
		if _, e = s.Prepare(bad, now); e == nil {
			t.Fatal("request boundary")
		}
	}
}
