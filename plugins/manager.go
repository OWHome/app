package plugins

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"syscall"
)

var (
	ErrPublisher   = errors.New("publisher")
	ErrRouter      = errors.New("incompatible")
	ErrDependency  = errors.New("dependency")
	ErrVersion     = errors.New("version")
	ErrUnavailable = errors.New("unavailable")
	ErrDenied      = errors.New("denied")
	ErrState       = errors.New("storage")
)

type Device struct {
	Arch     string
	Firmware string
	Services []string
}
type Store struct {
	Directory string
	Device    Device
	Catalog   map[string]Manifest
}
type Change struct {
	Review    bool   `json:"review,omitempty"`
	Action    string `json:"action"`
	ID        string `json:"id,omitempty"`
	Archive   []byte `json:"archive,omitempty"`
	Approval  string `json:"approval,omitempty"`
	Threshold int    `json:"threshold,omitempty"`
}
type Item struct {
	Manifest        Manifest `json:"manifest"`
	Enabled         bool     `json:"enabled"`
	Active          bool     `json:"active"`
	Previous        string   `json:"previous,omitempty"`
	Reason          string   `json:"reason,omitempty"`
	Threshold       int      `json:"threshold,omitempty"`
	PackageRequired bool     `json:"packageRequired,omitempty"`
	Repository      string   `json:"repository,omitempty"`
}
type View struct {
	Catalog   []Item `json:"catalog"`
	Installed []Item `json:"installed"`
}
type Consent struct {
	Manifest    Manifest `json:"manifest"`
	Fingerprint string   `json:"fingerprint"`
	Token       string   `json:"token"`
}
type Result struct {
	View    View     `json:"view"`
	Consent *Consent `json:"consent,omitempty"`
	Panel   string   `json:"panel,omitempty"`
}
type receipt struct {
	Manifest Manifest
	Archive  []byte
}
type entry struct {
	Current  receipt
	Previous *receipt
	Enabled  bool
}
type state struct {
	Revision   uint64
	Entries    map[string]entry
	Trusted    map[string]string
	Thresholds map[string]int
}

// Recognize exact pre-provider receipts without shipping old panels, labels
// or manifests. They never convey rights. Existing settings remain on disk.
func retired(m Manifest) string {
	data, _ := json.Marshal(m)
	switch digest(data) {
	case "b9ab11c1f9fb884625b6e778b75d42ae6121d84719979142764665979b458bd7":
		return "detached"
	case "394370f07aef0dba053d20dc42dd2512729fa22e17f3d0585dfbf4e593e25279":
		return "detached"
	case "a517fee57d3782fe79afb0217366b1383577d795bee465d789b674e97df87bd9":
		return "removed"
	case "8fd5ad779620f91f2a1c80de3e29c1bc6796b8372072ec5bfb54b5b615cf3ea3":
		return "detached"
	case "bc571dd49299ff1d950ff6a5a60601bae20fd9dfd13a609147d542e26d438969":
		return "detached"
	case "b2927328775f1faa93b966525897e6d0ef91d7dd785853b46f4906f0786c8232":
		return "detached"
	case "b910c3f8d79226d6cc9ebdf3814b80bdc5090e0782e37cf6791ecc8e22b653b3":
		return "detached"
	case "a1c1e5e034aa40c57fde3a9b9f0b4ab0a98bc156a76e9e4b2df9299b73756c71":
		return "detached"
	}
	return ""
}

func (s Store) read() (*state, error) {
	st := &state{Entries: map[string]entry{}, Trusted: map[string]string{}, Thresholds: map[string]int{}}
	path := filepath.Join(s.Directory, "state.json")
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil || !fi.Mode().IsRegular() || fi.Mode().Perm() != 0600 || fi.Size() > 16<<20 {
		return nil, ErrState
	}
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, st) != nil || st.Entries == nil || st.Trusted == nil || st.Thresholds == nil || len(st.Entries) > 64 {
		return nil, ErrState
	}
	bundled, err := Catalog()
	if err != nil {
		return nil, ErrState
	}
	for id, item := range st.Entries {
		for _, r := range []*receipt{&item.Current, item.Previous} {
			if r == nil {
				continue
			}
			m := r.Manifest
			if id != m.ID {
				return nil, ErrState
			}
			if len(r.Archive) == 0 {
				// A cached official receipt cannot introduce a new native privilege.
				if retired(m) != "" {
					continue
				}
				known, ok := bundled[id]
				// Pre-package receipts store the old catalog label. Keep every other field pinned.
				if id == "home.adblock" && m.Name == "AdBlock" {
					m.Name = known.Name
				}
				if !ok || !reflect.DeepEqual(m, known) {
					return nil, ErrState
				}
			} else {
				pkg, err := inspect(r.Archive, true)
				if err != nil || !reflect.DeepEqual(pkg.Manifest, m) || st.Trusted[m.Publisher] != pkg.Fingerprint {
					return nil, ErrState
				}
			}
		}
	}
	for id, e := range st.Entries {
		switch retired(e.Current.Manifest) {
		case "removed":
			delete(st.Entries, id)
			continue
		case "detached":
			e.Current.Archive = nil
		}
		if e.Previous != nil && retired(e.Previous.Manifest) != "" {
			e.Previous = nil
		}
		st.Entries[id] = e
	}
	return st, nil
}

func (s Store) save(st *state) error {
	st.Revision++
	data, err := json.Marshal(st)
	if err != nil || len(data) > 16<<20 || len(st.Entries) > 64 {
		return ErrState
	}
	temp, err := os.CreateTemp(s.Directory, ".transaction-")
	if err != nil {
		return ErrState
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if err == nil {
		err = temp.Sync()
	}
	if temp.Close() != nil || err != nil {
		return ErrState
	}
	if os.Rename(temp.Name(), filepath.Join(s.Directory, "state.json")) != nil {
		return ErrState
	}
	return nil
}

// An operation is authorized against the currently installed package, its
// transitive dependencies and the router just inspected. A menu is not a grant.
func (s Store) reason(st *state, m Manifest, visiting map[string]bool) error {
	if current, seen := visiting[m.ID]; seen {
		if !current {
			return nil
		}
		return ErrDependency
	}
	visiting[m.ID] = true
	defer func() { visiting[m.ID] = false }()

	if m.ID == "home.sqm" && s.Device.Firmware != "25.12.7" {
		return ErrRouter
	}
	if (slices.Contains(m.Permissions, "service.manage") || slices.Contains(m.Permissions, "policy.route") || m.ID == "home.telegram" || m.ID == "home.mobile") && (s.Device.Arch != "aarch64" || s.Device.Firmware != "25.12.7") {
		return ErrRouter
	}
	if !m.Supports(s.Device.Firmware, s.Device.Services) {
		return ErrRouter
	}
	for _, d := range m.Dependencies {
		dep, ok := st.Entries[d.ID]
		if !ok || slices.Contains(m.Permissions, "policy.route") && !slices.Contains(dep.Current.Manifest.Permissions, "service.manage") || len(dep.Current.Archive) == 0 || !dep.Enabled || compare(dep.Current.Manifest.Version, d.Minimum) < 0 || s.reason(st, dep.Current.Manifest, visiting) != nil {
			return ErrDependency
		}
	}
	return nil
}

func (s Store) allows(st *state, id, right string) bool {
	e, ok := st.Entries[id]
	return ok && len(e.Current.Archive) > 0 && e.Enabled && slices.Contains(e.Current.Manifest.Permissions, right) && s.reason(st, e.Current.Manifest, map[string]bool{}) == nil
}
func (s Store) Allows(id, right string) bool {
	st, err := s.read()
	return err == nil && s.allows(st, id, right)
}

func (s Store) view(st *state) View {
	v := View{Catalog: []Item{}, Installed: []Item{}}
	item := func(m Manifest, enabled bool) Item {
		row := Item{Manifest: m, Enabled: enabled, Repository: OfficialSource(m.ID)}
		if err := s.reason(st, m, map[string]bool{}); err != nil {
			row.Reason = err.Error()
		} else {
			row.Active = enabled
		}
		return row
	}
	for _, m := range s.Catalog {
		v.Catalog = append(v.Catalog, item(m, false))
	}
	for id, e := range st.Entries {
		row := item(e.Current.Manifest, e.Enabled)
		if len(e.Current.Archive) == 0 {
			if retired(row.Manifest) != "" {
				row.Manifest.Contributes = []string{}
				row.Manifest.Permissions = []string{}
			}
			row.PackageRequired = true
			row.Reason = "packageRequired"
			row.Active = false
		}
		if e.Previous != nil && len(e.Previous.Archive) > 0 {
			row.Previous = e.Previous.Manifest.Version
		}
		if slices.Contains(row.Manifest.Contributes, "settings.threshold") {
			row.Threshold = st.Thresholds[id]
		}
		v.Installed = append(v.Installed, row)
		// Optional entries are discovered only by explicit local install or link.
		if _, ok := s.Catalog[id]; !ok && row.Manifest.Publisher == "home" && !row.PackageRequired {
			v.Catalog = append(v.Catalog, item(e.Current.Manifest, false))
		}
	}
	for _, rows := range [][]Item{v.Catalog, v.Installed} {
		sort.Slice(rows, func(i, j int) bool { return rows[i].Manifest.ID < rows[j].Manifest.ID })
	}
	return v
}

func (s Store) candidate(st *state, c Change) (receipt, string, error) {
	var r receipt
	var publisherKey string
	switch {
	case c.Action == "rollback":
		prev := st.Entries[c.ID].Previous
		if prev == nil || len(prev.Archive) == 0 {
			return r, "", ErrVersion
		}
		r = *prev
		publisherKey = st.Trusted[r.Manifest.Publisher]
	case len(c.Archive) > 0:
		pkg, err := Inspect(c.Archive)
		if err != nil {
			return r, "", ErrArchive
		}
		if len(pkg.Program) > 0 {
			engine, e := pkg.Open()
			if e != nil {
				return r, "", ErrArchive
			}
			engine.Close()
		}
		if c.ID != "" && c.ID != pkg.Manifest.ID {
			return r, "", ErrPublisher
		}
		r = receipt{pkg.Manifest, c.Archive}
		publisherKey = pkg.Fingerprint
		if key := st.Trusted[r.Manifest.Publisher]; key != "" && key != publisherKey {
			return r, "", ErrPublisher
		}
	default:
		// Catalog rows describe the API contract. They never convey a grant.
		return r, "", ErrDenied
	}
	m := r.Manifest
	if old, ok := st.Entries[m.ID]; ok && len(old.Current.Archive) > 0 && c.Action != "rollback" && compare(m.Version, old.Current.Manifest.Version) <= 0 {
		return r, "", ErrVersion
	}
	if err := s.reason(st, m, map[string]bool{}); err != nil {
		return r, "", err
	}
	for _, installed := range st.Entries {
		for _, d := range installed.Current.Manifest.Dependencies {
			if installed.Enabled && d.ID == m.ID && compare(m.Version, d.Minimum) < 0 {
				return r, "", ErrDependency
			}
		}
	}
	return r, publisherKey, nil
}

func (s Store) Manage(c Change) (Result, error) {
	if err := os.MkdirAll(s.Directory, 0700); err != nil {
		return Result{}, ErrState
	}
	info, err := os.Lstat(s.Directory)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return Result{}, ErrState
	}
	dir, err := os.Open(s.Directory)
	if err != nil {
		return Result{}, ErrState
	}
	defer dir.Close()
	if syscall.Flock(int(dir.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		return Result{}, ErrState
	}
	st, err := s.read()
	if err != nil {
		return Result{}, err
	}
	e, exists := st.Entries[c.ID]
	switch c.Action {
	case "panel":
		if !exists || !e.Enabled || s.reason(st, e.Current.Manifest, map[string]bool{}) != nil {
			return Result{}, ErrDenied
		}
		pkg, err := Inspect(e.Current.Archive)
		if err != nil || pkg.Panel == "" {
			return Result{}, ErrDenied
		}
		return Result{Panel: pkg.Panel}, nil
	case "list":
		return Result{View: s.view(st)}, nil
	case "install", "rollback":
		r, key, err := s.candidate(st, c)
		if err != nil {
			return Result{}, err
		}
		m := r.Manifest
		raw, _ := json.Marshal(r)
		token := digest([]byte(fmt.Sprintf("%d:%s:%s", st.Revision, c.Action, digest(raw))))
		if c.Approval == "" {
			return Result{Consent: &Consent{m, key, token}}, nil
		}
		if c.Approval != token {
			return Result{}, ErrDenied
		}
		updated := entry{Current: r, Enabled: true}
		if old, ok := st.Entries[m.ID]; ok {
			if len(old.Current.Archive) > 0 {
				updated.Previous = &old.Current
			}
			updated.Enabled = old.Enabled
		}
		if key != "" {
			st.Trusted[m.Publisher] = key
		}
		st.Entries[m.ID] = updated
	case "enable", "disable", "remove", "threshold":
		if !exists {
			return Result{}, ErrDenied
		}
		if c.Review || c.Approval != "" {
			token := digest([]byte(fmt.Sprintf("%d:%s:%s:%d", st.Revision, c.Action, c.ID, c.Threshold)))
			if c.Approval == "" {
				return Result{Consent: &Consent{Manifest: e.Current.Manifest, Token: token, Fingerprint: st.Trusted[e.Current.Manifest.Publisher]}}, nil
			}
			if c.Approval != token {
				return Result{}, ErrDenied
			}
		}

		switch c.Action {
		case "remove":
			delete(st.Entries, c.ID)
		case "threshold":
			if c.Threshold < 1 || c.Threshold > 95 || !s.allows(st, c.ID, "storage.private") || !slices.Contains(e.Current.Manifest.Contributes, "settings.threshold") {
				return Result{}, ErrDenied
			}
			st.Thresholds[c.ID] = c.Threshold
		default:
			e.Enabled = c.Action == "enable"
			if e.Enabled {
				if len(e.Current.Archive) == 0 {
					return Result{}, ErrDenied
				}
				if err := s.reason(st, e.Current.Manifest, map[string]bool{}); err != nil {
					return Result{}, err
				}
			}
			st.Entries[c.ID] = e
		}
	default:
		return Result{}, ErrDenied
	}
	if err := s.save(st); err != nil {
		return Result{}, err
	}
	return Result{View: s.view(st)}, nil
}

// Status has no filesystem side effects. A broken extension store leaves
// telemetry available but returns no grants.
func (s Store) Status() *View {
	st, err := s.read()
	if err != nil {
		return nil
	}
	v := s.view(st)
	return &v
}
