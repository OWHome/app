package service

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"openwrt.home/native/driver"
	"os"
	"path/filepath"
	"time"
)

var errSource = errors.New("source")

func Verify(r driver.Runtime, b []byte) bool {
	return len(b) == r.ArchiveSize && fmt.Sprintf("%x", sha256.Sum256(b)) == r.ArchiveSHA
}
func allowedHost(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.User == nil && (u.Host == "github.com" || u.Host == "release-assets.githubusercontent.com" || u.Host == "objects.githubusercontent.com")
}
func Package(r driver.Runtime) ([]byte, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return nil, errSource
	}
	return PackageContext(r, context.Background(), filepath.Join(dir, "OpenWrt Home", "Components"))
}
func PackageContext(r driver.Runtime, ctx context.Context, dir string) ([]byte, error) {
	path := filepath.Join(dir, r.Build+".tar.gz")
	if dir != "" {
		if info, e := os.Lstat(path); e == nil && info.Mode().IsRegular() && info.Size() == int64(r.ArchiveSize) {
			if b, e := os.ReadFile(path); e == nil && Verify(r, b) {
				return b, nil
			}
		}
	}
	client := http.Client{Timeout: 100 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || !allowedHost(r.URL.String()) {
			return errSource
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL, nil)
	if err != nil {
		return nil, errSource
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, errSource
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, errSource
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(r.ArchiveSize)+1))
	if err != nil || !Verify(r, b) {
		return nil, errSource
	}
	if dir != "" && os.MkdirAll(dir, 0700) == nil {
		if f, e := os.CreateTemp(dir, ".verified-"); e == nil {
			defer os.Remove(f.Name())
			_, e = f.Write(b)
			if f.Close() == nil && e == nil {
				_ = os.Rename(f.Name(), path)
			}
		}
	}
	return b, nil
}
