package native

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"openwrt.home/plugins"
)

func (r Request) store() (plugins.Store, error) {
	if r.local == nil && (!r.Target.valid() || !fingerprint.MatchString(r.Pin)) {
		return plugins.Store{}, plugins.ErrDenied
	}
	var directory string
	if r.local != nil {
		directory = r.local.host.Extensions
	} else {
		dir, err := os.UserConfigDir()
		if err != nil {
			return plugins.Store{}, plugins.ErrState
		}
		hash := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%s|%s", strings.ToLower(r.Target.Host), r.Target.Port, r.Target.User, r.Pin)))
		directory = filepath.Join(dir, "OpenWrt Home", "Extensions", fmt.Sprintf("%x", hash))
	}
	catalog, err := plugins.Catalog()
	if err != nil {
		return plugins.Store{}, plugins.ErrState
	}
	device := plugins.Device{}
	for _, line := range strings.Split(r.Facts, "\n") {
		key, value, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		switch key {
		case "arch":
			device.Arch = value
		case "firmware":
			device.Firmware = value
		case "service":
			device.Services = append(device.Services, value)
		}
	}
	return plugins.Store{Directory: directory, Catalog: catalog, Device: device}, nil
}

func extensions(r Request) Reply {
	store, err := r.store()
	if err != nil || r.Change == nil {
		return fail("denied")
	}
	c := *r.Change
	// Only a known entry or a previously installed official module can cause
	// an implicit GitHub lookup. Installing from a user-supplied link is explicit.
	official := func() string {
		if _, ok := store.Catalog[c.ID]; ok {
			return plugins.OfficialSource(c.ID)
		}
		if view := store.Status(); view != nil {
			for _, item := range view.Installed {
				if item.Manifest.ID == c.ID && item.Manifest.Publisher == "home" && !item.PackageRequired {
					return plugins.OfficialSource(c.ID)
				}
			}
		}
		return ""
	}
	if c.Action == "check" {
		source := official()
		if source == "" || len(c.Archive) > 0 || c.Approval != "" || r.Repository != "" {
			return fail("denied")
		}
		data, err := plugins.Fetch(source, c.ID)
		if err != nil {
			return fail("source")
		}
		pkg, err := plugins.Inspect(data)
		if err != nil || pkg.Manifest.ID != c.ID {
			return fail("archive")
		}
		return Reply{Available: &pkg.Manifest}
	}
	if c.Action == "install" && len(c.Archive) == 0 && r.Repository == "" && c.Approval == "" {
		source := official()
		if source == "" {
			return fail("denied")
		}
		r.Repository = source
	}
	if r.Repository != "" {
		if c.Action != "install" || c.Approval != "" || len(c.Archive) > 0 {
			return fail("denied")
		}
		c.Archive, err = plugins.Fetch(r.Repository, c.ID)
		if err != nil {
			return fail("source")
		}
	}
	result, err := store.Manage(c)
	if err == plugins.ErrArchive {
		return fail("archive")
	}
	if err != nil {
		return fail(err.Error())
	}
	if result.Consent != nil {
		return Reply{Approval: result.Consent, Archive: c.Archive}
	}
	if result.Panel != "" {
		return Reply{Panel: result.Panel}
	}
	out := Reply{Extensions: &result.View}
	if c.Action == "list" {
		out.RecoveryScope = store.RecoveryScope()
	}
	return out
}
