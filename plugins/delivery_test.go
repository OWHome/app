package plugins

import (
	"bytes"
	"fmt"
	"testing"
)

func TestReleaseDelivery(t *testing.T) {
	s := fixture(t)
	id := "home.adblock"
	if _, err := s.Manage(Change{Action: "install", ID: id}); err != ErrDenied {
		t.Fatal("catalog granted rights without a package")
	}
	first := official(t, s, id)
	apply(t, s, first)
	m := s.Catalog[id]
	m.Version = "1.2.3"
	updated := signed(t, m, []byte("var OWH={version:2}"))
	source := OfficialSource(id)
	get := func(url string, limit int64, asset bool) ([]byte, error) {
		if asset && url == source+"/releases/download/v1.2.3/home.adfilter.owh" && limit == MaxArchive {
			return updated.Archive, nil
		}
		if !asset && url == "https://api.github.com/repos/PerchikKirill/openwrt-home-modules/releases/latest" {
			return []byte(fmt.Sprintf(`{"tag_name":"v1.2.3","assets":[{"name":"home.sqm.owh","size":23},{"name":"home.adfilter.owh","size":%d,"digest":"sha256:%s","browser_download_url":"https://unused.invalid/path"}]}`, len(updated.Archive), digest(updated.Archive))), nil
		}
		t.Fatalf("unexpected request %s", url)
		return nil, ErrSource
	}
	archive, err := fetchRelease(source, id, get)
	if err != nil || !bytes.Equal(archive, updated.Archive) {
		t.Fatal("release resolution failed", err)
	}
	load := func(expected string) {
		t.Helper()
		result, err := s.Manage(Change{Action: "panel", ID: id})
		if err != nil || result.Panel != expected {
			t.Fatal("unexpected active code", err)
		}
	}
	proposal, err := s.Manage(updated)
	if err != nil || proposal.Consent == nil {
		t.Fatal("no approval")
	}
	load("var OWH={version:1}")
	corrupted := bytes.Replace(archive, []byte("version:2"), []byte("version:3"), 1)
	if _, err = s.Manage(Change{Action: "install", ID: id, Archive: corrupted, Approval: proposal.Consent.Token}); err != ErrArchive {
		t.Fatal("tampered panel accepted")
	}
	load("var OWH={version:1}")
	apply(t, s, Change{Action: "install", ID: id, Archive: archive})
	s.Catalog = nil // installed archive and rollback are local
	load("var OWH={version:2}")
	apply(t, s, Change{Action: "rollback", ID: id})
	load("var OWH={version:1}")
	if _, err = s.Manage(Change{Action: "disable", ID: id}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Manage(Change{Action: "panel", ID: id}); err != ErrDenied {
		t.Fatal("disabled panel loaded")
	}
}

func TestOfficialPanelCannotChangeCapabilityFamily(t *testing.T) {
	s := fixture(t)
	m := s.Catalog["home.adblock"]
	m.Permissions = append(m.Permissions, "service.manage")
	if _, err := Inspect(signed(t, m, []byte("1")).Archive); err == nil {
		t.Fatal("extra permission accepted")
	}
}

func TestReleaseRejections(t *testing.T) {
	for _, metadata := range []string{
		`{"tag_name":"v1","draft":true,"assets":[{"name":"a.owh","size":3}]}`,
		`{"tag_name":"v1","prerelease":true,"assets":[{"name":"a.owh","size":3}]}`,
		`{"tag_name":"v1","assets":[{"name":"a.owh","size":3},{"name":"b.owh","size":3}]}`,
		`{"tag_name":"v1","assets":[{"name":"a.owh","size":3,"digest":"sha256:wrong"}]}`,
	} {
		_, err := fetchRelease("https://github.com/example/example", "", func(_ string, _ int64, asset bool) ([]byte, error) {
			if asset {
				return []byte("abc"), nil
			}
			return []byte(metadata), nil
		})
		if err == nil {
			t.Fatal("invalid release", metadata)
		}
	}
}

func TestOfficialCollectionRequiresOneMatchingAsset(t *testing.T) {
	source := OfficialSource("home.adblock")
	if source == "" || OfficialSource("home.unknown") != "" || OfficialSource("home.sqm") != source {
		t.Fatal("wrong public sources")
	}
	for _, tc := range []struct{ id, assets string }{
		{"home.adblock", `{"name":"home.sqm.owh","size":3}`},
		{"home.adblock", `{"name":"home.adfilter.owh","size":3},{"name":"home.adfilter.owh","size":3}`},
		{"home.unknown", `{"name":"home.unknown.owh","size":3}`},
		{"", `{"name":"home.adfilter.owh","size":3}`},
	} {
		_, err := fetchRelease(source, tc.id, func(_ string, _ int64, asset bool) ([]byte, error) {
			if asset {
				t.Fatal("unexpected download")
			}
			return []byte(`{"tag_name":"modules-1","assets":[` + tc.assets + `]}`), nil
		})
		if err != ErrSource {
			t.Fatal(tc)
		}
	}
}
