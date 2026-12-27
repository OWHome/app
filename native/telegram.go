package native

import (
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	bot "openwrt.home/native/services/telegram"
)

//go:embed telegram.sh
var alertCheck string
var notifierHash string
var digestPattern = regexp.MustCompile("^[a-f0-9]{64}$")

func alertHeader(hash string) string {
	return alertCheck + fmt.Sprintf("\nexpected=%s\nstartup=%x\n", hash, sha256.Sum256([]byte(bot.Init)))
}

func alertCommand(client routerSession, r bot.Request, tx, header string) bot.Response {
	script := header
	if r.Action == "pair" {
		script += "tx=" + tx + "\n" + `
[ "$(check)" = available ] && private_dir "$ctl" && [ "$(hash_file "$ctl/$tx")" = "$expected" ] || exit 31
trap 'rm -f "$ctl/$tx"' EXIT
"$ctl/$tx" control
`
	} else {
		script += `
[ "$(check)" = installed ] || exit 31
"$root/notify" control
`
	}
	// Flush directory entries as well as file contents before acknowledging a durable change.
	if r.Action == "pair" || r.Action == "apply" || r.Action == "remove" {
		script += "sync\n"
	}
	data, err := json.Marshal(r)
	if err != nil {
		return bot.Response{Error: "denied"}
	}
	defer clear(data)
	raw, err := pipeCommand(client, script, data)
	var result bot.Response
	if err != nil || len(raw) > 4096 || json.Unmarshal([]byte(raw), &result) != nil {
		return bot.Response{Error: "uncertain"}
	}
	if result.Error != "" {
		switch result.Error {
		case "limited", "storage", "conflict", "stale", "unpaired", "telegram", "webhook", "denied":
			return bot.Response{Error: result.Error}
		default:
			return bot.Response{Error: "uncertain"}
		}
	}
	if result.Status == nil || !result.Status.Options.Valid() || result.Status.Reason != "" || result.Status.Pending < 0 || result.Status.Pending > 24 {
		return bot.Response{Error: "conflict"}
	}
	return result
}
func publicAlerts(state bot.Status) Reply {
	state.Revision = ""
	if state.Options.Topics == nil {
		state.Options.Topics = []string{}
	}
	return Reply{Telegram: &state}
}
func telegramOperation(r Request) Reply {
	hash := notifierHash
	if r.local != nil {
		hash = r.local.host.NotifierHash
	}
	if r.Telegram == nil || !digestPattern.MatchString(hash) {
		return fail("denied")
	}
	req := *r.Telegram
	header := alertHeader(hash)
	client, res := r.connect()
	if client == nil {
		return res
	}
	defer client.Close()
	caps, err := run(client, "ubus call system board | jsonfilter -e '@.release.version'\nuname -m\n")
	if err != nil || caps != "25.12.7\naarch64\n" {
		return fail("unsupportedTelegram")
	}
	r.Facts = "firmware\t25.12.7\narch\taarch64"
	store, storageErr := r.store()
	allowed := func() bool { return storageErr == nil && store.Allows("home.telegram", "notifications.telegram") }
	if !allowed() {
		return fail("denied")
	}
	raw, err := run(client, header+"check\n")
	if err != nil {
		return fail("offline")
	}
	var s bot.Status
	switch raw {
	case "installed\n":
		response := alertCommand(client, bot.Request{Action: "status"}, "", header)
		if response.Error != "" {
			return fail(response.Error)
		}
		s = *response.Status
		if !s.Installed {
			return fail("conflict")
		}
	case "available\n":
	case "space\n", "unsupportedTelegram\n", "conflict\n", "notifierOwner\n", "notifierStartup\n", "notifierVersion\n", "notifierFile\n":
		s.Reason = strings.TrimSpace(raw)
	default:
		return fail("conflict")
	}
	if req.Action == "status" {
		return publicAlerts(s)
	}
	offer, err := s.Prepare(req, time.Now().Unix())
	if err != nil {
		return fail(err.Error())
	}
	if req.Approval == "" {
		return Reply{TelegramPlan: &offer}
	}
	if req.Approval != offer.Token {
		return fail("stale")
	}
	if !allowed() {
		return fail("denied")
	}
	tx := rand.Text()
	if req.Action == "pair" {
		var data []byte
		if r.local != nil {
			if r.local.host.Notifier != nil {
				data = r.local.host.Notifier()
			}
		} else {
			data = r.agentResource("notify", hash)
		}
		if len(data) == 0 {
			return fail("agent")
		}
		if !uploadAgent(client, header, tx, data) {
			return fail("upload")
		}
	}
	// No token has reached the guest yet. Recheck the host key and the grant
	// before delivering it through a fresh, anonymous SSH input stream.
	client.Close()
	other, _ := r.connect()
	if other == nil || !allowed() {
		if other != nil {
			other.Close()
		}
		return fail("offline")
	}
	defer other.Close()
	result := alertCommand(other, req, tx, header)
	if result.Error != "" {
		return fail(result.Error)
	}
	raw, err = run(other, header+"check\n")
	if err != nil || req.Action == "remove" && raw != "available\n" || req.Action != "remove" && raw != "installed\n" {
		return fail("uncertain")
	}
	return publicAlerts(*result.Status)
}
