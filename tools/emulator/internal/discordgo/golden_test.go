package discordgo

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/goldentest"
)

// loadGolden reads testdata/golden.json, the values recorded from the real discordgo library.
func loadGolden(t *testing.T) map[string]goldentest.Entry {
	t.Helper()
	return goldentest.Load(t, "testdata/golden.json")
}

func TestGolden(t *testing.T) {
	golden := loadGolden(t)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	u := &User{ID: 5, Username: "Mock", Globalname: "G", Avatar: "a", Discriminator: "0", Bot: true,
		PublicFlags: 64, PrimaryGuild: &UserPrimaryGuild{IdentityGuildID: 1, Tag: "T"}}

	goldentest.Check(t, golden, "user", u)
	goldentest.Check(t, golden, "member", &Member{GuildID: 1,
		JoinedAt: "2026-01-02T03:04:05.000000+00:00", Nick: "N", User: u,
		Roles: []int64{7, 8}, PremiumSince: &at, Flags: 2, Pending: true})
	goldentest.Check(t, golden, "role", &Role{ID: 1, Name: "r", Color: 3,
		Colors: &Colors{PrimaryColor: 3}, Position: 2, Permissions: 8, Icon: "i"})
	goldentest.Check(t, golden, "emoji", &Emoji{ID: 4, Name: "e", Animated: true})
	goldentest.Check(t, golden, "reaction", &MessageReaction{UserID: 5, MessageID: 9,
		Emoji: Emoji{Name: "x"}, ChannelID: 2, GuildID: 1})
	goldentest.Check(t, golden, "embed", &MessageEmbed{URL: "u", Type: "rich", Title: "T <b>", Description: "D",
		Timestamp: "2026-01-02T03:04:05Z", Color: 255, Footer: &MessageEmbedFooter{Text: "f"},
		Image: &MessageEmbedImage{URL: "i"}, Author: &MessageEmbedAuthor{Name: "A"},
		Fields: []*MessageEmbedField{{Name: "n", Value: "v", Inline: true}}})
	goldentest.Check(t, golden, "embed_empty", &MessageEmbed{})
	goldentest.Check(t, golden, "embed_marshalnil", (&MessageEmbed{Title: "T"}).MarshalNil(true))

	one := 1
	button := &Button{Label: "B <b>", Emoji: &ComponentEmoji{Name: "x", ID: 4}, CustomID: "c"}
	menu := &SelectMenu{MenuType: ChannelSelectMenu, CustomID: "m", MinValues: &one, MaxValues: 2,
		DefaultValues: []SelectMenuDefaultValue{{ID: "9", Type: SelectMenuDefaultValueChannel}},
		ChannelTypes:  []ChannelType{ChannelTypeGuildText, ChannelTypeGuildForum}}
	input := &TextInput{CustomID: "t", Label: "T", Style: TextInputShort, Value: "v", MaxLength: 9}
	goldentest.Check(t, golden, "button", button)
	goldentest.Check(t, golden, "channel_menu", menu)
	goldentest.Check(t, golden, "string_menu", &SelectMenu{MenuType: StringSelectMenu, CustomID: "s",
		Options: []SelectMenuOption{{Label: "L", Value: "v", Default: true}}})
	goldentest.Check(t, golden, "text_input", input)
	goldentest.Check(t, golden, "actions_row", &ActionsRow{Components: []InteractiveComponent{button, menu}})
	goldentest.Check(t, golden, "label", &Label{Label: "L", Description: "D", Component: input})

	mock := &User{ID: 5, Username: "Mock"}
	goldentest.Check(t, golden, "message_empty", &Message{})
	goldentest.Check(t, golden, "message", &Message{ID: 7, ChannelID: 2, GuildID: 1, Content: "hi <@5>",
		Timestamp: "2026-01-02T03:04:05.000000+00:00", MentionRoles: []int64{8}, Author: mock,
		Attachments: []*MessageAttachment{{ID: "3", Filename: "f.txt", URL: "u", Size: 4}},
		Components:  []TopLevelComponent{&ActionsRow{Components: []InteractiveComponent{button}}},
		Embeds:      []*MessageEmbed{{Title: "T"}}, Mentions: []*User{mock},
		Type: MessageTypeReply, Member: &Member{GuildID: 1, Nick: "N"},
		MessageReference: &MessageReference{MessageID: 6, ChannelID: 2, GuildID: 1}})
}

// TestMessageMethods pins the methods a template reaches on a message: the mention
// replacement, the link, the reference and the system check on the type.
func TestMessageMethods(t *testing.T) {
	mock := &User{ID: 5, Username: "Mock"}
	msg := &Message{ID: 7, ChannelID: 2, GuildID: 1, Content: "hi <@5>", Mentions: []*User{mock},
		Type: MessageTypeReply, MessageReference: &MessageReference{MessageID: 6, ChannelID: 2, GuildID: 1}}
	if got := msg.ContentWithMentionsReplaced(); got != "hi @Mock" {
		t.Errorf("ContentWithMentionsReplaced: %q, want %q", got, "hi @Mock")
	}
	if got := msg.Link(); got != "https://discord.com/channels/1/2/7" {
		t.Errorf("Link: %q", got)
	}
	if ref := msg.Reference(); ref == nil || ref.MessageID != 6 {
		t.Errorf("Reference: %+v, want the message reference to 6", ref)
	}
	if MessageTypeReply.IsSystem() || !MessageTypeChannelPinnedMessage.IsSystem() {
		t.Errorf("IsSystem: a reply is not a system message and a pin is")
	}
}

// TestMessageDecodesComponents pins that a message's components decode to their own types
// when the message is unmarshalled from JSON.
func TestMessageDecodesComponents(t *testing.T) {
	var msg Message
	raw := `{"id":"7","channel_id":"2","components":[{"type":1,"components":[{"type":2,"label":"L"}]}]}`
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatal(err)
	}
	if len(msg.Components) != 1 {
		t.Fatalf("components: %d, want 1", len(msg.Components))
	}
	if _, ok := msg.Components[0].(*ActionsRow); !ok {
		t.Errorf("component is %T, want *ActionsRow", msg.Components[0])
	}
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

	// a label with no component panics on a nil interface when it is decoded, as
	// discordgo's decoder does
	func() {
		defer func() {
			r := recover()
			want := "interface conversion: interface is nil, not discordgo.InteractiveComponent"
			if r == nil || !strings.Contains(fmt.Sprint(r), want) {
				t.Errorf("a label with no component: recovered %v, want a panic containing %q", r, want)
			}
		}()
		_, _ = MessageComponentFromJSON([]byte(`{"type":18,"label":"L"}`))
	}()
	// and a label inside an action row is refused with an error
	label := `{"type":1,"components":[{"type":18,"label":"L",` +
		`"component":{"type":4,"custom_id":"t","style":1}}]}`
	if _, err := MessageComponentFromJSON([]byte(label)); err == nil ||
		!strings.Contains(err.Error(), "non interactive component passed to actions row") {
		t.Errorf("a label in an action row: %v", err)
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
