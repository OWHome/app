package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

type Access struct{ dir, tmp string }
type proof struct {
	Hash          string
	Issued, Until int64
	Tries         int
}

func digest(raw string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(raw))) }
func save(path string, v any) bool {
	data, e := json.Marshal(v)
	if e != nil {
		return false
	}
	defer clear(data)
	f, e := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if e != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	ok := e == nil && f.Sync() == nil
	if f.Close() != nil || !ok || os.Rename(f.Name(), path) != nil {
		return false
	}
	d, e := os.Open(filepath.Dir(path))
	if e != nil {
		return false
	}
	defer d.Close()
	return d.Sync() == nil
}

const maxConfig = 768 << 10

func load(path string, v any) bool {
	limit := int64(16384)
	if path == root+"/config" {
		limit = maxConfig
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() > limit {
		return false
	}
	b, e := os.ReadFile(path)
	defer clear(b)
	return e == nil && json.Unmarshal(b, v) == nil
}
func (a Access) lock() *os.File {
	f, e := os.OpenFile(a.tmp+"/auth.lock", os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return nil
	}
	return f
}

var codePattern = regexp.MustCompile("^[A-Z0-9]{12}$")

func (a Access) invite(code string, now int64) bool {
	if !codePattern.MatchString(code) {
		return false
	}
	return save(a.tmp+"/invite", proof{Hash: digest(code), Issued: now, Until: now + 300})
}
func (a Access) pair(code string, now int64) (string, bool) {
	name := a.tmp + "/invite"
	var p proof
	if !load(name, &p) || p.Tries >= 5 || p.Issued > now || p.Until <= now {
		return "", false
	}
	code = strings.ToUpper(strings.TrimSpace(code))
	if !codePattern.MatchString(code) || subtle.ConstantTimeCompare([]byte(p.Hash), []byte(digest(code))) != 1 {
		p.Tries++
		if p.Tries >= 5 || !save(name, p) {
			os.Remove(name)
		}
		return "", false
	}
	if os.Remove(name) != nil {
		return "", false
	}
	t := rand.Text() + rand.Text()
	if !save(a.dir+"/session", proof{Hash: digest(t), Issued: now, Until: now + 30*86400}) {
		return "", false
	}
	return t, true
}
func (a Access) valid(token string, now int64) bool {
	var p proof
	return len(token) == 52 && load(a.dir+"/session", &p) && p.Issued <= now && now < p.Until && subtle.ConstantTimeCompare([]byte(p.Hash), []byte(digest(token))) == 1
}
func (a Access) revoke() bool {
	for _, file := range []string{a.dir + "/session", a.tmp + "/invite"} {
		if e := os.Remove(file); e != nil && !os.IsNotExist(e) {
			return false
		}
	}
	return true
}
