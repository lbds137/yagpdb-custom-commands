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

	one := 1
	button := &Button{Label: "B <b>", Emoji: &ComponentEmoji{Name: "x", ID: 4}, CustomID: "c"}
	menu := &SelectMenu{MenuType: ChannelSelectMenu, CustomID: "m", MinValues: &one, MaxValues: 2,
		DefaultValues: []SelectMenuDefaultValue{{ID: "9", Type: SelectMenuDefaultValueChannel}},
		ChannelTypes:  []ChannelType{ChannelTypeGuildText, ChannelTypeGuildForum}}
	input := &TextInput{CustomID: "t", Label: "T", Style: TextInputShort, Value: "v", MaxLength: 9}
	checkGolden(t, golden, "button", button)
	checkGolden(t, golden, "channel_menu", menu)
	checkGolden(t, golden, "string_menu", &SelectMenu{MenuType: StringSelectMenu, CustomID: "s",
		Options: []SelectMenuOption{{Label: "L", Value: "v", Default: true}}})
	checkGolden(t, golden, "text_input", input)
	checkGolden(t, golden, "actions_row", &ActionsRow{Components: []InteractiveComponent{button, menu}})
	checkGolden(t, golden, "label", &Label{Label: "L", Description: "D", Component: input})
}

// TestComponentsDecode pins the decoder: a component's JSON comes back as its own type with the
// same JSON, and an unknown type decodes to an UnknownComponent without an error.
func TestComponentsDecode(t *testing.T) {
	golden := loadGolden(t)
	for _, name := range []string{"actions_row", "label"} {
		want := golden[name]
		got, err := MessageComponentFromJSON([]byte(want.JSON))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if g := fmt.Sprintf("%T", got); g != want.Type {
			t.Errorf("%s: decoded as %s, want %s", name, g, want.Type)
		}
		if j, err := json.Marshal(got); err != nil || string(j) != want.JSON {
			t.Errorf("%s: json %s (%v), want %s", name, j, err, want.JSON)
		}
	}
	got, err := MessageComponentFromJSON([]byte(`{"type":99}`))
	if _, ok := got.(*UnknownComponent); !ok || err != nil {
		t.Errorf("an unknown type: %T, %v; want an UnknownComponent and no error", got, err)
	}
}

// TestValidateComplexMessageEmbeds pins the validation a message's embeds go through
// (ValidateComplexMessageEmbeds): empty embeds are dropped, a set Type becomes "rich", and an
// embed with MarshalNil set isn't empty, so it is kept.
func TestValidateComplexMessageEmbeds(t *testing.T) {
	image := &MessageEmbed{Title: "T", Type: "image"}
	untyped := &MessageEmbed{Title: "T"}
	emptyFields := &MessageEmbed{Fields: []*MessageEmbedField{}}
	flagged := (&MessageEmbed{}).MarshalNil(true)

	if kept := ValidateComplexMessageEmbeds([]*MessageEmbed{image}); len(kept) != 1 ||
		kept[0] != image || image.Type != "rich" {
		t.Errorf("a typed embed: want the same pointer with Type rich, got %v (Type %q)", kept, image.Type)
	}
	cases := []struct {
		name    string
		in      []*MessageEmbed
		wantNil bool
		wantLen int
	}{
		{"nil slice", nil, false, 0},
		{"only nils and empties", []*MessageEmbed{nil, {}}, true, 0},
		{"a typed embed", []*MessageEmbed{image}, false, 1},
		{"an untyped embed", []*MessageEmbed{untyped}, false, 1},
		{"empty non-nil fields", []*MessageEmbed{emptyFields}, false, 1},
		{"a nil beside an embed", []*MessageEmbed{untyped, nil}, false, 1},
		{"MarshalNil on an empty embed", []*MessageEmbed{flagged}, false, 1},
	}
	for _, c := range cases {
		got := ValidateComplexMessageEmbeds(c.in)
		if (got == nil) != c.wantNil || len(got) != c.wantLen {
			t.Errorf("%s: got %v, want nil=%v with %d embed(s)", c.name, got, c.wantNil, c.wantLen)
		}
	}
	if untyped.Type != "" {
		t.Errorf("an embed with no Type: Type became %q", untyped.Type)
	}
}
