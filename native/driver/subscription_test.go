package driver

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestSubscriptionBoundary(t *testing.T) {
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "10.0.0.2", "::1", "fc00::1", "100.64.0.1", "::ffff:10.0.0.2", "fe80::1", "224.0.0.8", "64:ff9b::a00:1"} {
		if public(netip.MustParseAddr(ip)) {
			t.Fatal("nonpublic destination")
		}
	}
	n := 0
	rt := roundTrip(func(req *http.Request) (*http.Response, error) {
		n++
		if req.Header.Get("Authorization") != "" || req.Header.Get("X-HWID") != "" || req.Header.Get("Cookie") != "" {
			t.Fatal("unexpected access")
		}
		code := 200
		if req.URL.Path == "/redirect" {
			code = 302
		}
		response := "synthetic test body"
		if req.URL.Path == "/big" {
			response = strings.Repeat("x", maxImport+1)
		}
		return &http.Response{StatusCode: code, Header: http.Header{"Location": {"https://elsewhere.test"}}, Body: io.NopCloser(strings.NewReader(response)), Request: req}, nil
	})
	for _, raw := range []string{"http://test.example.org/", "https://user@test.example.org", "https://wrong.example.org", "https://test.example.org/#secret", "file:///tmp/foo"} {
		if _, err := fetch(context.Background(), rt, raw, "test.example.org"); err == nil {
			t.Fatal("invalid address")
		}
	}
	if n != 0 {
		t.Fatal("consent mismatch reached network")
	}
	for _, path := range []string{"/redirect", "/big"} {
		if _, err := fetch(context.Background(), rt, "https://test.example.org"+path, "test.example.org"); err == nil {
			t.Fatal("expected download refusal")
		}
	}
	if n != 2 {
		t.Fatal("unexpected redirect or retry")
	}
	if _, err := fetch(context.Background(), rt, "https://test.example.org/", "test.example.org"); err != nil {
		t.Fatal(err)
	}
}
