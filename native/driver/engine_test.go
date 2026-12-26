package driver

import (
	"context"
	"encoding/binary"
	"slices"
	"strings"
	"testing"
	"time"
)

// A self-contained, no-import WASM fixture. The functions return constant
// records at known memory offsets, without relying on a compiler or publisher.
func fixtureWASM(process, decoded []string, spin bool, pages byte) []byte {
	b := []byte("\x00asm\x01\x00\x00\x00")
	add := func(id byte, content []byte) {
		b = binary.AppendUvarint(append(b, id), uint64(len(content)))
		b = append(b, content...)
	}
	add(1, []byte{2, 0x60, 1, 0x7f, 1, 0x7f, 0x60, 2, 0x7f, 0x7f, 1, 0x7e})
	add(3, []byte{3, 0, 1, 1})
	add(5, []byte{1, 0, pages})
	exports := []byte{4}
	for i, name := range []string{"allocate", "process", "decode", "memory"} {
		exports = append(exports, byte(len(name)))
		exports = append(exports, name...)
		if name == "memory" {
			exports = append(exports, 2, 0)
		} else {
			exports = append(exports, 0, byte(i))
		}
	}
	add(7, exports)
	// Input occupies bytes [0,16384), output lies outside that range.
	code := []byte{3, 4, 0, 0x41, 0, 0x0b}
	data := []byte{2}
	for i, record := range [][]string{process, decoded} {
		text := strings.Join(record, "\x00")
		ptr := uint64(20000 + i*8192)
		body := []byte{0}
		if spin && i == 0 {
			body = append(body, 0x03, 0x40, 0x0c, 0, 0x0b)
		}
		body = binary.AppendUvarint(append(body, 0x42), uint64(len(text))<<32|ptr)
		body = append(body, 0x0b)
		code = append(append(code, byte(len(body))), body...)
		data = binary.AppendUvarint(append(data, 0, 0x41), ptr)
		data = binary.AppendUvarint(append(data, 0x0b), uint64(len(text)))
		data = append(data, text...)
	}
	add(10, code)
	add(11, data)
	return b
}

var validRecord = []string{"Example", "future", "opaque", "safe.test", "private-value", "", "", "password", "private-value"}
var validSource = []string{"Optional profile", "safe.test", "443", "opaque", "safe.test", "private-value", "", ""}

func TestIndependentOpaqueFormat(t *testing.T) {
	engine, err := load(Runtime{}, fixtureWASM(validRecord, validSource, false, 1), "test")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	result, err := engine.Import("not-a-standard-url")
	if err != nil || len(result.Entries) != 1 {
		t.Fatal("opaque record", err)
	}
	out, err := engine.Compile(result.Entries[0])
	if err != nil || out.Label != "Example" || out.Outbound["type"] != "future" || out.Outbound["tls"].(map[string]any)["enabled"] != true {
		t.Fatal("unrecognized extension protocol")
	}
	if _, err := engine.Import("zero\x00delimiter"); err == nil {
		t.Fatal("accepted delimiter")
	}
}
func TestProviderCannotControlHostPolicy(t *testing.T) {
	for i, extra := range [][]string{
		{"server", "other.test"}, {"server_port", "8080"}, {"tls.insecure", "true"}, {"domain_resolver", "user"},
		{"tag", "provider"}, {"password", "duplicate"}, {"uuid", "other"}, {"obfs.type", "unpaired"},
		{"transport.path", "/tmp/file"}, {"route", "direct"}, {"network", "udp"}, {"exec", "echo"},
	} {
		output := append(slices.Clone(validRecord), extra...)
		engine, err := load(Runtime{}, fixtureWASM(output, validSource, false, 1), "test")
		if err != nil {
			t.Fatal(err)
		}
		_, err = engine.Import("opaque")
		engine.Close()
		if err == nil {
			t.Errorf("unvalidated operation %d", i)
		}
	}
	for _, idx := range []int{0, 1, 2, 3, 7, 8} {
		output := slices.Clone(validRecord)
		output[idx] = map[int]string{0: "private-value", 1: "direct", 2: "empty", 3: "127.0.0.1", 7: "unknown", 8: "another-secret"}[idx]
		engine, err := load(Runtime{}, fixtureWASM(output, validSource, false, 1), "test")
		if err != nil {
			t.Fatal(err)
		}
		_, err = engine.Import("opaque")
		engine.Close()
		if err == nil {
			t.Errorf("invalid output accepted at %d", idx)
		}
	}
}
func TestProviderResourceLimits(t *testing.T) {
	for _, code := range [][]byte{nil, []byte("malformed"), make([]byte, MaxProgram+1), fixtureWASM(validRecord, validSource, false, 17)} {
		if _, err := load(Runtime{}, code, "test"); err == nil {
			t.Fatal("invalid module")
		}
	}
	code := fixtureWASM(validRecord, validSource, true, 1)
	if _, err := Open("home.test", []byte("{}"), code, "test"); err == nil {
		t.Fatal("unreviewed adapter")
	}
	engine, err := load(Runtime{}, code, "test")
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()
	started := time.Now()
	if _, err := engine.run(context.Background(), "process", []string{"action", "compile"}); err == nil || time.Since(started) > 2*time.Second {
		t.Fatal("unbounded codec")
	}
}
