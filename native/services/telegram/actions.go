package telegram

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

type Request struct {
	Action   string   `json:"action"`
	Pair     *Pair    `json:"pair,omitempty"`
	Options  *Options `json:"options,omitempty"`
	Approval string   `json:"approval,omitempty"`
}
type Status struct {
	Installed bool    `json:"installed"`
	Running   bool    `json:"running"`
	Revision  string  `json:"revision,omitempty"`
	Options   Options `json:"options"`
	Pending   int     `json:"pending"`
	Failed    bool    `json:"failed"`
	Reason    string  `json:"reason,omitempty"`
}
type Plan struct {
	Token   string   `json:"token"`
	Action  string   `json:"action"`
	Options *Options `json:"options,omitempty"`
}

func (s Status) Prepare(r Request, now int64) (Plan, error) {
	bad := errors.New("denied")
	if s.Reason != "" {
		return Plan{}, errors.New(s.Reason)
	}
	if (r.Pair != nil) != (r.Action == "pair") || (r.Options != nil) != (r.Action == "apply") {
		return Plan{}, bad
	}
	if s.Installed != (s.Revision != "") {
		return Plan{}, bad
	}
	switch r.Action {
	case "pair":
		if s.Installed || !r.Pair.Valid(now) {
			return Plan{}, errors.New("unpaired")
		}
	case "apply":
		if !s.Installed || !r.Options.Valid() {
			return Plan{}, errors.New("topics")
		}
	case "remove", "test", "restart":
		if !s.Installed {
			return Plan{}, bad
		}
	default:
		return Plan{}, bad
	}
	r.Approval = ""
	data, _ := json.Marshal(r)
	defer clear(data)
	sum := sha256.Sum256(append(data, []byte("\n"+s.Revision)...))
	return Plan{Action: r.Action, Token: fmt.Sprintf("%x", sum), Options: r.Options}, nil
}

type Response struct {
	Status *Status `json:"status,omitempty"`
	Error  string  `json:"error,omitempty"`
}

const Owner = "OpenWrt Home alerts v1"

//go:embed init.sh
var Init string
