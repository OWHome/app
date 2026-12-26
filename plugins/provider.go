package plugins

import (
	"openwrt.home/native/driver"
	"slices"
)

// Never expose engine bytes or router scripts via extensions:panel.
func (p Package) Open() (*driver.Engine, error) {
	return driver.Open(p.Manifest.ID, p.Runtime, p.Program, p.Digest)
}

func (s Store) Provider() (Package, error) {
	st, err := s.read()
	if err != nil {
		return Package{}, err
	}
	for id := range st.Entries {
		if s.allows(st, id, "service.manage") {
			pkg, err := Inspect(st.Entries[id].Current.Archive)
			if err != nil || len(pkg.Program) == 0 {
				return Package{}, ErrArchive
			}
			pkg.Source = st.Entries[id].Current.Archive
			return pkg, nil
		}
	}
	return Package{}, ErrDenied
}

func (s Store) HasPermission(right string) bool {
	st, err := s.read()
	if err != nil {
		return false
	}
	for id, item := range st.Entries {
		if slices.Contains(item.Current.Manifest.Permissions, right) && s.allows(st, id, right) {
			return true
		}
	}
	return false
}

// RecoveryScope preserves the storage namespace of existing encrypted copies.
// It can only come from the pinned adapter, never a UI field or a file name.
func (s Store) RecoveryScope() string {
	st, err := s.read()
	if err != nil {
		return ""
	}
	for _, entry := range st.Entries {
		m := entry.Current.Manifest
		if len(entry.Current.Archive) == 0 || !slices.Contains(m.Permissions, "service.manage") {
			continue
		}
		pkg, err := Inspect(entry.Current.Archive)
		if err != nil {
			return ""
		}
		r, ok := driver.Reviewed(m.ID, pkg.Runtime)
		if ok && servicePattern.MatchString(r.LegacyMode) && r.LegacyMode != "dns" && r.LegacyMode != "login" {
			return r.LegacyMode
		}
	}
	return ""
}
