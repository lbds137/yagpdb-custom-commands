package dstate

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
	"github.com/vmihailenco/msgpack"
)

// goldenEntry is one value in ../discordgo/testdata/golden.json, recorded from the real
// discordgo and dstate packages.
type goldenEntry struct {
	Type    string `json:"type"`
	Msgpack string `json:"msgpack"`
	JSON    string `json:"json"`
}

func TestGoldenMemberState(t *testing.T) {
	raw, err := os.ReadFile("../discordgo/testdata/golden.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var golden map[string]goldenEntry
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	want, ok := golden["memberstate"]
	if !ok {
		t.Fatal("no memberstate golden entry")
	}

	u := &discordgo.User{ID: 5, Username: "Mock", Globalname: "G", Avatar: "a", Discriminator: "0",
		Bot: true, PublicFlags: 64,
		PrimaryGuild: &discordgo.UserPrimaryGuild{IdentityGuildID: 1, Tag: "T"}}
	v := &MemberState{User: *u, GuildID: 1,
		Member: &MemberFields{JoinedAt: "j", Roles: []int64{7}, Nick: "N"}}

	if got := fmt.Sprintf("%T", v); got != want.Type {
		t.Errorf("type %q, want %q", got, want.Type)
	}
	var buf bytes.Buffer
	if err := msgpack.NewEncoder(&buf).Encode(v); err != nil {
		t.Fatalf("msgpack: %v", err)
	}
	if got := hex.EncodeToString(buf.Bytes()); got != want.Msgpack {
		t.Errorf("msgpack\n got %s\nwant %s", got, want.Msgpack)
	}
	j, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	if string(j) != want.JSON {
		t.Errorf("json\n got %s\nwant %s", j, want.JSON)
	}
}
