// The bundled helper accepts one request over anonymous pipes. No CLI credentials,
// user SSH configuration, shell commands from the WebView, or remote stderr.
package native

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"openwrt.home/native/dns"
	"openwrt.home/native/meter"
	"openwrt.home/native/service"
	"openwrt.home/native/services/mobile"
	"openwrt.home/native/services/sqm"
	bot "openwrt.home/native/services/telegram"
	"openwrt.home/plugins"
	"openwrt.home/policy"
)

type Request struct {
	agents       fs.FS
	local        *localRequest
	Mobile       *mobile.Request  `json:"mobile,omitempty"`
	Telegram     *bot.Request     `json:"telegram,omitempty"`
	SQM          *sqm.Request     `json:"sqm,omitempty"`
	CheckService bool             `json:"checkService,omitempty"`
	Meter        *meter.Request   `json:"meter,omitempty"`
	Service      *service.Request `json:"service,omitempty"`
	DNS          *dns.Request     `json:"dns,omitempty"`
	Facts        string           `json:"facts,omitempty"`
	Change       *plugins.Change  `json:"change,omitempty"`
	Repository   string           `json:"repository,omitempty"`
	Op           string           `json:"op"`
	Target       Target           `json:"target"`
	Pin          string           `json:"pin"`
	Password     string           `json:"password"`
}

type Reply struct {
	RecoveryScope string            `json:"recoveryScope,omitempty"`
	Panel         string            `json:"panel,omitempty"`
	Available     *plugins.Manifest `json:"available,omitempty"`
	Mobile        *mobile.Status    `json:"mobile,omitempty"`
	MobilePlan    *mobile.Plan      `json:"mobilePlan,omitempty"`
	Certificate   []byte            `json:"certificate,omitempty"`
	Invitation    string            `json:"invitation,omitempty"`
	Telegram      *bot.Status       `json:"telegram,omitempty"`
	TelegramPlan  *bot.Plan         `json:"telegramPlan,omitempty"`
	SQM           *sqm.Status       `json:"sqm,omitempty"`
	SQMPlan       *sqm.Plan         `json:"sqmPlan,omitempty"`
	ReviewedList  []byte            `json:"reviewedList,omitempty"`
	SecureCopy    []byte            `json:"secureCopy,omitempty"`
	Diagnostic    *Diagnostic       `json:"diagnostic,omitempty"`
	MeterPlan     *meter.Plan       `json:"meterPlan,omitempty"`
	MeterUpdated  bool              `json:"meterUpdated,omitempty"`
	Prediction    *policy.Decision  `json:"prediction,omitempty"`
	Downloaded    string            `json:"downloaded,omitempty"`
	Service       *service.Status   `json:"service,omitempty"`
	ServicePlan   *service.Proposal `json:"servicePlan,omitempty"`
	DNS           *dns.Status       `json:"dns,omitempty"`
	Plan          *dns.Proposal     `json:"plan,omitempty"`
	Approval      *plugins.Consent  `json:"approval,omitempty"`
	Extensions    *plugins.View     `json:"extensions,omitempty"`
	Archive       []byte            `json:"archive,omitempty"`
	Error         string            `json:"error,omitempty"`
	Pin           string            `json:"pin,omitempty"`
	Algorithm     string            `json:"algorithm,omitempty"`
	Raw           string            `json:"raw,omitempty"`
}

func fail(code string) Reply { return Reply{Error: code} }

func process(r io.Reader) Reply {
	const limit = 5 << 20
	input, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil || len(input) > limit {
		return fail("invalid")
	}
	defer clear(input)
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	var req Request
	if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF {
		return fail("invalid")
	}
	if len(input) > 1<<20 && (req.Op != "dns" || req.DNS == nil || req.DNS.Action != "recover") {
		return fail("invalid")
	}
	return handle(req)
}

// Serve accepts exactly one request from the trusted desktop helper pipe.
func Serve(input io.Reader, output io.Writer) {
	json.NewEncoder(output).Encode(process(input))
}

// RunDesktop accepts only requests constructed by the trusted desktop host.
// Its embedded agent resources are separate from the web assets.
func (r Request) RunDesktop(agents fs.FS) Reply {
	r.agents = agents
	return handle(r)
}
