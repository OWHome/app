package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOriginBoundAndHttpOnly(t *testing.T) {
	hits := 0
	h := handler("192.0.2.1:28443", "192.0.2.0/24", func(q call) answer {
		hits++
		return answer{Status: 200, Session: strings.Repeat("x", 52)}
	})
	for _, test := range []struct {
		host, ip, body string
		status         int
	}{
		{"192.0.2.1:28443", "192.0.2.2", `{"action":"pair"}`, 200},
		{"192.0.2.1:28443", "192.0.3.2", `{"action":"pair"}`, 403},
		{"attacker.test", "192.0.2.2", `{"action":"pair"}`, 403},
		{"192.0.2.1:28443", "192.0.2.2", `{"action":"pair","Auth":"fake"}`, 400},
	} {
		r := httptest.NewRequest("POST", "https://"+test.host+"/api", strings.NewReader(test.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://"+test.host)
		r.RemoteAddr = test.ip + ":1234"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != test.status {
			t.Fatal("status", w.Code)
		}
		if w.Code == 200 {
			c := w.Result().Cookies()
			if len(c) != 1 || !c[0].Secure || !c[0].HttpOnly || c[0].SameSite != http.SameSiteStrictMode || strings.Contains(w.Body.String(), "xxxx") {
				t.Fatal("session leak")
			}
		}
	}
	if hits != 1 {
		t.Fatal("unexpected privileged action")
	}
}
