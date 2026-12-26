package routing

import (
	"os"
	"strings"
	"testing"
)

func TestStrictFormatAndSeparateMatches(t *testing.T) {
	list, err := parse([]byte("+.vk.com\n+.yandex.com\n+.ru\n+.co.uk\n+.workers.dev\n+.example.net\nname.example.org\n+.tools.github.com\n"))
	if err != nil || len(list.Suffix) != 3 || len(list.Exact) != 1 || !list.Matches("sub.example.net") || !list.Matches("name.example.org") || list.Matches("x.name.example.org") || list.Matches("tools.github.com") || list.Matches("com") || list.Matches("x.workers.dev") {
		t.Fatal("unsafe or inaccurate rules", err)
	}
	for _, bad := range []string{"# arbitrary", "a; echo", "bad_thing.net", "*.sample.org", "name.example.org/path", "https://example.net", strings.Repeat("x", 70) + ".net"} {
		if _, err := parse([]byte("+.vk.com\n+.yandex.com\n" + bad)); err == nil {
			t.Fatal("malformed feed")
		}
	}
}
func TestUnknownReleaseCannotAffectRoutes(t *testing.T) {
	if _, err := Verified([]byte("+.vk.com\n+.yandex.com\n")); err == nil {
		t.Fatal("unreviewed data accepted")
	}
}
func TestReviewedCatalog(t *testing.T) {
	path := os.Getenv("OWH_TEST_RULES")
	if path == "" {
		t.Skip("requires the pinned public test fixture")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal("fixture unavailable")
	}
	list, err := Verified(data)
	if err != nil || len(list.Suffix) < 400 || !list.Matches("vk.com") || !list.Matches("yandex.com") || !list.Matches("2gis.am") || list.Matches("github.com") {
		t.Fatal("catalog mismatch", err)
	}
	t.Logf("verified suffixes %d, exact %d", len(list.Suffix), len(list.Exact))
	data[len(data)-1] ^= 1
	if _, err := Verified(data); err == nil {
		t.Fatal("changed byte accepted")
	}
}

func TestPinnedDownload(t *testing.T) {
	endpoint := os.Getenv("OWH_TEST_DOWNLOAD_URL")
	if endpoint == "" {
		t.Skip("requires explicit upstream check")
	}
	if _, err := Fetch(endpoint); err != nil {
		t.Fatal(err)
	}
}

func TestOnlyNewestRevisionCanBeDownloaded(t *testing.T) {
	// Older pins remain usable offline when re-reading an existing router or encrypted recovery copy.
	old := strings.Repeat("0", 64)
	pins := map[string]string{old: "2025-01-02", Checksum: date}
	if acceptedDate(pins, old, false) != "2025-01-02" || acceptedDate(pins, old, true) != "" || acceptedDate(pins, Checksum, true) != date || acceptedDate(pins, "not-pinned", false) != "" {
		t.Fatal("incorrect revision selection")
	}
}
