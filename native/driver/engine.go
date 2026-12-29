// Package driver runs signed, import-free service codecs. A codec receives
// only one record at a time. It cannot provide commands, listeners, routing
// rules, filenames, downloads or approval tokens.
package driver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

const MaxProgram = 128 << 10
const MaxRuntime = 64 << 10

// Independently pin every byte of the audited router adapter. A new protocol
// only changes driver.wasm. Changes to privileged scripts require host review.
const reviewedRuntime = "8cfaa7cca67a8dc1c84c3c5aa0ad4a8bc295379f160e1efefbc2865905657c4d"

const reviewedRuntimeWithList = "eee90585950a31e466baad299952e54725aa15031669855b0c1376c537a8abee"

type Runtime struct {
	ListURL                                   string
	ID, LegacyMode, Table, Filters            string
	Build, Binary, URL, ArchiveSHA, BinarySHA string
	ArchiveSize                               int
	Boot, Inspect, Stage, Confirm, Probe      string
}

func Reviewed(id string, data []byte) (Runtime, bool) {
	var r Runtime
	if len(data) > MaxRuntime {
		return Runtime{}, false
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if (digest != reviewedRuntime && digest != reviewedRuntimeWithList) || json.Unmarshal(data, &r) != nil || r.ID != id {
		return Runtime{}, false
	}
	r.Boot = strings.ReplaceAll(r.Boot, "OWH_BINARY_SHA", r.BinarySHA)
	largeDNS(&r)
	return r, true
}

// Engine lives only for the current host operation. The interpreter avoids
// persistent executable caches and the memory cost of compiling native code.
type Engine struct {
	Runtime
	Digest  string
	rt      wazero.Runtime
	program wazero.CompiledModule
}

func correct(f api.FunctionDefinition, count int, result api.ValueType) bool {
	if f == nil || len(f.ParamTypes()) != count || len(f.ResultTypes()) != 1 || f.ResultTypes()[0] != result {
		return false
	}
	for _, t := range f.ParamTypes() {
		if t != api.ValueTypeI32 {
			return false
		}
	}
	return true
}

func Open(id string, data, code []byte, digest string) (*Engine, error) {
	r, ok := Reviewed(id, data)
	if !ok {
		return nil, ErrProfile
	}
	return load(r, code, digest)
}
func load(r Runtime, code []byte, digest string) (*Engine, error) {
	if len(code) == 0 || len(code) > MaxProgram {
		return nil, ErrProfile
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	rt := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(16).WithCloseOnContextDone(true).WithDebugInfoEnabled(false))
	program, err := rt.CompileModule(ctx, code)
	if err != nil || len(program.ImportedFunctions()) != 0 || len(program.ImportedMemories()) != 0 || program.ExportedMemories()["memory"] == nil ||
		!correct(program.ExportedFunctions()["allocate"], 1, api.ValueTypeI32) || !correct(program.ExportedFunctions()["process"], 2, api.ValueTypeI64) ||
		(program.ExportedFunctions()["decode"] != nil && !correct(program.ExportedFunctions()["decode"], 2, api.ValueTypeI64)) {
		rt.Close(ctx)
		return nil, ErrProfile
	}
	// Reject unresolved imports, impossible memory declarations or a trapping
	// initialization before offering a package for installation.
	probe, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	mod, err := rt.InstantiateModule(probe, program, instanceConfig())
	if err != nil {
		rt.Close(ctx)
		return nil, ErrProfile
	}
	mod.Close(probe)
	return &Engine{Runtime: r, Digest: digest, rt: rt, program: program}, nil
}

func (e *Engine) Close() {
	if e.rt != nil {
		e.rt.Close(context.Background())
	}
}

// Each action gets a new module with zero shared state, even in a batch.
func instanceConfig() wazero.ModuleConfig {
	return wazero.NewModuleConfig().WithName("").WithStartFunctions()
}

func (e *Engine) run(parent context.Context, method string, fields []string) ([]string, error) {
	for _, s := range fields {
		if strings.ContainsRune(s, 0) || !utf8.ValidString(s) {
			return nil, ErrProfile
		}
	}
	payload := strings.Join(fields, "\x00")
	if len(payload) > 16384 {
		return nil, ErrProfile
	}
	ctx, cancel := context.WithTimeout(parent, 100*time.Millisecond)
	defer cancel()
	mod, err := e.rt.InstantiateModule(ctx, e.program, instanceConfig())
	if err != nil {
		return nil, ErrProfile
	}
	defer mod.Close(context.Background())
	size := uint64(len(payload))
	ptr, err := mod.ExportedFunction("allocate").Call(ctx, size)
	if err != nil || !mod.Memory().WriteString(uint32(ptr[0]), payload) {
		return nil, ErrProfile
	}
	result, err := mod.ExportedFunction(method).Call(ctx, ptr[0], size)
	if err != nil || result[0] == 0 || result[0]>>32 > 16384 {
		return nil, ErrProfile
	}
	data, ok := mod.Memory().Read(uint32(result[0]), uint32(result[0]>>32))
	if !ok || !utf8.Valid(data) {
		return nil, ErrProfile
	}
	return strings.Split(string(data), "\x00"), nil
}

// Codec is the complete boundary between the network policy and a signed
// implementation. Only Engine is supplied by the production broker.
type Codec interface {
	Details() Runtime
	Identity() string
	Import(string) (Report, error)
	Compile(Profile) (Compiled, error)
}

func (e *Engine) Details() Runtime { return e.Runtime }
func (e *Engine) Identity() string { return e.Digest }
