package plugins

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var ErrSource = errors.New("source")
var ghRepo = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,99})/?$`)
var assetName = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,120}\.owh$`)
var tag = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9._-]{0,100}$`)

const officialRepo = "PerchikKirill/openwrt-home-modules"

// Only modules in the public collection have an implicit GitHub source.
func OfficialSource(id string) string {
	switch id {
	case "home.adblock", "home.sqm", "home.mobile", "home.telegram":
		return "https://github.com/" + officialRepo
	}
	return ""
}

func repository(source string) (string, error) {
	m := ghRepo.FindStringSubmatch(source)
	if len(m) != 2 {
		return "", ErrSource
	}
	return m[1], nil
}
func allowedRedirect(u *url.URL) bool {
	return u.Scheme == "https" && u.User == nil && u.Host == "release-assets.githubusercontent.com"
}

func githubResource(address string, limit int64, allowAsset bool) ([]byte, error) {
	client := http.Client{Timeout: 12 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if !allowAsset || len(via) > 1 || !allowedRedirect(req.URL) {
			return ErrSource
		}
		req.Header.Del("Referer")
		return nil
	}}
	response, err := client.Get(address)
	if err != nil {
		return nil, ErrSource
	}
	defer response.Body.Close()
	if response.StatusCode != 200 || response.ContentLength > limit {
		return nil, ErrSource
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, ErrSource
	}
	return data, nil
}

// Select an official asset by ID. Other releases must contain a single package. Construct both
// URLs locally. Never follow a URL supplied inside a release or plugin.
func Fetch(source, id string) ([]byte, error) { return fetchRelease(source, id, githubResource) }

func fetchRelease(source, id string, get func(string, int64, bool) ([]byte, error)) ([]byte, error) {
	repo, err := repository(source)
	if err != nil {
		return nil, err
	}
	expected := ""
	if strings.EqualFold(repo, officialRepo) {
		if OfficialSource(id) == "" {
			return nil, ErrSource
		}
		expected = id + ".owh"
		// Keep the signed package ID stable across the filter's rename.
		if id == "home.adblock" {
			expected = "home.adfilter.owh"
		}
	}
	data, err := get("https://api.github.com/repos/"+repo+"/releases/latest", 512<<10, false)
	if err != nil {
		return nil, err
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool
		Prerelease bool
		Assets     []struct {
			Name   string
			Size   int
			Digest string
		}
	}
	if json.Unmarshal(data, &release) != nil || release.Draft || release.Prerelease || !tag.MatchString(release.Tag) {
		return nil, ErrSource
	}
	name, hash := "", ""
	for _, a := range release.Assets {
		if !assetName.MatchString(a.Name) || (expected != "" && a.Name != expected) {
			continue
		}
		if name != "" || a.Size <= 0 || a.Size > MaxArchive {
			return nil, ErrSource
		}
		name, hash = a.Name, a.Digest
	}
	if name == "" {
		return nil, ErrSource
	}
	content, err := get("https://github.com/"+repo+"/releases/download/"+release.Tag+"/"+name, MaxArchive, true)
	if err != nil || (hash != "" && !strings.EqualFold(hash, "sha256:"+digest(content))) {
		return nil, ErrSource
	}
	return content, nil
}
