package plugins

import (
	"net/url"
	"testing"
)

func TestGitHubOnly(t *testing.T) {
	for _, s := range []string{"http://github.com/x/y", "https://github.com@evil.example/x/y", "https://github.com:443/x/y", "https://github.com/x/y?token=xx", "https://github.com/../y", "https://github.com/x/y/tree/main", "https://git.example/x/y"} {
		if _, err := repository(s); err == nil {
			t.Errorf("accepted %q", s)
		}
	}
	if v, err := repository("https://github.com/example/metrics/"); err != nil || v != "example/metrics" {
		t.Fatal("valid repo URL rejected")
	}
	for _, s := range []string{"http://release-assets.githubusercontent.com/a", "https://localhost/a", "https://dns.example/a", "https://release-assets.githubusercontent.com:81/a"} {
		u, _ := url.Parse(s)
		if allowedRedirect(u) {
			t.Fatal("redirect escaped GitHub")
		}
	}
}
