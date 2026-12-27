package native

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

func (req Request) agentResource(name, expected string) []byte {
	if name != "notify" && name != "panel" {
		return nil
	}
	agents := req.agents
	if agents == nil {
		exe, err := os.Executable()
		if err != nil {
			return nil
		}
		exe, err = filepath.EvalSymlinks(exe)
		if err != nil {
			return nil
		}
		agents = os.DirFS(filepath.Join(filepath.Dir(exe), "..", "Resources", "Agents"))
	}
	f, err := agents.Open(name + ".gz")
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 8<<20))
	if err != nil || len(data) == 0 || len(data) >= 8<<20 {
		return nil
	}
	r, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	defer r.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(r, 14<<20))
	if err != nil || size >= 14<<20 || fmt.Sprintf("%x", hash.Sum(nil)) != expected {
		return nil
	}
	return data
}
func pipeCommand(client routerSession, script string, input []byte) (string, error) {
	return client.exec(script, bytes.NewReader(input))
}

func uploadAgent(client routerSession, header, tx string, data []byte) bool {
	script := header + "tx=" + tx + "\n" + `
[ "$(check)" = available ] || exit 31
if absent "$ctl"; then mkdir -m 700 "$ctl"; fi
private_dir "$ctl" && absent "$ctl/$tx" || exit 31
target="$ctl/$tx"
trap 'rm -f "$target"' EXIT
gzip -dc >"$target"
[ "$(hash_file "$target")" = "$expected" ] || exit 32
chmod 700 "$target"
setsid sh -c 'sleep 100; rm -f "$1"' cleanup "$target" </dev/null >/dev/null 2>&1 &
trap - EXIT
echo verified
`
	result, err := pipeCommand(client, script, data)
	return err == nil && result == "verified\n"
}
