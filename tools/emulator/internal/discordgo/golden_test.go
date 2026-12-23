package discordgo

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/vmihailenco/msgpack"
)

// goldenEntry is one value in testdata/golden.json, recorded from the real discordgo
// library: its %T, its msgpack encoding (hex) and its json.Marshal output.
type goldenEntry struct {
	Type    string `json:"type"`
	Msgpack string `json:"msgpack"`
	JSON    string `json:"json"`
}

func loadGolden(t *testing.T) map[string]goldenEntry {
	t.Helper()
	raw, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	var golden map[string]goldenEntry
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	return golden
}

// checkGolden compares a value's type, msgpack and json with the golden entry.
func checkGolden(t *testing.T, golden map[string]goldenEntry, name string, v interface{}) {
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

func TestGolden(t *testing.T) {
	golden := loadGolden(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	u := &User{ID: 5, Username: "Mock", Globalname: "G", Avatar: "a", Discriminator: "0", Bot: true,
		PublicFlags: 64, PrimaryGuild: &UserPrimaryGuild{IdentityGuildID: 1, Tag: "T"}}

	checkGolden(t, golden, "user", u)
	checkGolden(t, golden, "member", &Member{GuildID: 1,
		JoinedAt: "2026-01-02T03:04:05.000000+00:00", Nick: "N", User: u,
		Roles: []int64{7, 8}, PremiumSince: &at, Flags: 2, Pending: true})
	checkGolden(t, golden, "role", &Role{ID: 1, Name: "r", Color: 3,
		Colors: &Colors{PrimaryColor: 3}, Position: 2, Permissions: 8, Icon: "i"})
	checkGolden(t, golden, "emoji", &Emoji{ID: 4, Name: "e", Animated: true})
	checkGolden(t, golden, "reaction", &MessageReaction{UserID: 5, MessageID: 9,
		Emoji: Emoji{Name: "x"}, ChannelID: 2, GuildID: 1})
	checkGolden(t, golden, "embed", &MessageEmbed{URL: "u", Type: "rich", Title: "T <b>", Description: "D",
		Timestamp: "2026-01-02T03:04:05Z", Color: 255, Footer: &MessageEmbedFooter{Text: "f"},
		Image: &MessageEmbedImage{URL: "i"}, Author: &MessageEmbedAuthor{Name: "A"},
		Fields: []*MessageEmbedField{{Name: "n", Value: "v", Inline: true}}})
	checkGolden(t, golden, "embed_empty", &MessageEmbed{})
	checkGolden(t, golden, "embed_marshalnil", (&MessageEmbed{Title: "T"}).MarshalNil(true))
}
