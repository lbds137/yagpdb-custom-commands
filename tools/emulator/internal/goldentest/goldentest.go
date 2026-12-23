// Package goldentest checks Go values against golden files recorded from the real discordgo
// and dstate packages: each entry holds a value's %T, its msgpack encoding (hex) and its
// json.Marshal output, so a test pins what the emulator's types encode to.
package goldentest

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/vmihailenco/msgpack"
)

// Entry is one value in a golden file.
type Entry struct {
	Type    string `json:"type"`
	Msgpack string `json:"msgpack"`
	JSON    string `json:"json"`
}

// Load reads the golden file at path, failing t if it can't be read or parsed.
func Load(t testing.TB, path string) map[string]Entry {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden %s: %v", path, err)
	}
	var golden map[string]Entry
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("parse golden %s: %v", path, err)
	}
	return golden
}

// Check compares a value's type, msgpack and json with the entry named name.
func Check(t testing.TB, golden map[string]Entry, name string, v interface{}) {
	t.Helper()
	want, ok := golden[name]
	if !ok {
		t.Fatalf("%s: no golden entry", name)
	}
	if got := fmt.Sprintf("%T", v); got != want.Type {
		t.Errorf("%s: type %q, want %q", name, got, want.Type)
	}
	var buf bytes.Buffer
	if err := msgpack.NewEncoder(&buf).Encode(v); err != nil {
		t.Fatalf("%s: msgpack: %v", name, err)
	}
	if got := hex.EncodeToString(buf.Bytes()); got != want.Msgpack {
		t.Errorf("%s: msgpack\n got %s\nwant %s", name, got, want.Msgpack)
	}
	j, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("%s: json: %v", name, err)
	}
	if string(j) != want.JSON {
		t.Errorf("%s: json\n got %s\nwant %s", name, j, want.JSON)
	}
}
