package runtime

import (
	"strings"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// A message read back holds discordgo-shaped embeds; YAGPDB's send functions take those
// as they are (*discordgo.MessageEmbed, []*discordgo.MessageEmbed; CreateEmbed returns one
// unchanged), so a template can send a read embed again.
func embedMsgCtx() *ExecutionContext {
	ctx := newCtx(true, true)
	ctx.Messages = []types.CtxMessage{{ID: 7, ChannelID: ctx.ChannelID, Author: botUser,
		Embeds: []*types.MessageEmbed{{Title: "Quoted", Author: &types.MessageEmbedAuthor{Name: "Bot"}}}}}
	return ctx
}

func TestReadEmbedsCanBeSentAgain(t *testing.T) {
	read := `{{$m := getMessage nil 7}}{{$e := index $m.Embeds 0}}`
	for name, src := range map[string]string{
		"sendMessage an embed":        read + `{{sendMessage nil $e}}`,
		"sendMessage the embeds":      read + `{{sendMessage nil $m.Embeds}}`,
		"complexMessage":              read + `{{sendMessage nil (complexMessage "content" "x" "embed" $e)}}`,
		"complexMessage the embeds":   read + `{{sendMessage nil (complexMessage "embed" $m.Embeds)}}`,
		"cembed returns it unchanged": read + `{{sendMessage nil (cembed $e)}}`,
		"editMessage":                 read + `{{editMessage nil 7 $e}}{{sendMessage nil (index (getMessage nil 7).Embeds 0)}}`,
	} {
		ctx := embedMsgCtx()
		if _, err := run(t, ctx, src); err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		last := ctx.SentMessages[len(ctx.SentMessages)-1]
		if len(last.Embeds) != 1 {
			t.Fatalf("%s: embeds = %#v", name, last.Embeds)
		}
		if last.Embeds[0].Title != "Quoted" {
			t.Errorf("%s: sent %#v", name, last.Embeds[0])
		}
	}
}

// discordgo's three methods are all an embed has: the emulator adds none, so a template
// can't call one that YAGPDB lacks
func TestReadEmbedsHaveNoExtraMethods(t *testing.T) {
	for _, src := range []string{`{{(index (getMessage nil 7).Embeds 0).Map}}`} {
		if _, err := run(t, embedMsgCtx(), src); err == nil {
			t.Errorf("%s should fail as in YAGPDB", src)
		}
	}
}

// discordgo drops empty embeds before sending, so a message read back has none
func TestEmptyEmbedsAreNotStored(t *testing.T) {
	ctx := newCtx(true, true)
	out, err := run(t, ctx, `{{$id := sendMessageRetID nil (complexMessage "content" "x" "embed" (cslice (cembed) (cembed "title" "T")))}}{{len (getMessage nil $id).Embeds}}`)
	if err != nil || !strings.HasSuffix(out, "1") {
		t.Errorf("want 1 stored embed: %q %v", out, err)
	}
	if len(ctx.SentMessages[0].Embeds) != 1 {
		t.Errorf("the sent message holds %d embeds, want 1", len(ctx.SentMessages[0].Embeds))
	}
}

// A template sees the same embed value as in YAGPDB: cembed is CreateEmbed, which returns a
// *discordgo.MessageEmbed and passes an embed through as the same pointer.
func TestCembedIsDiscordgos(t *testing.T) {
	cases := []struct{ src, want string }{
		{`{{printf "%T" (cembed "title" "x")}}`, "*discordgo.MessageEmbed"},
		{`{{(cembed "title" "x").Title}}`, "x"},
		{`{{(cembed "footer" (sdict "text" "f")).Footer.Text}}`, "f"},
		{`{{json (cembed "title" "x" "color" 5 "nope" 1)}}`, `{"title":"x","color":5}`},
		{`{{if cembed}}yes{{end}}`, "yes"},
		{`{{$e := cembed "title" "x"}}{{$f := cembed $e}}{{$_ := $f.MarshalNil true}}{{$e.GetMarshalNil}}`, "true"},
	}
	for _, c := range cases {
		out, err := run(t, newCtx(true, true), c.src)
		if err != nil || out != c.want {
			t.Errorf("%s = %q, %v; want %q", c.src, out, err, c.want)
		}
	}
}

// discordgo sends an embed as it was when the send ran: a template that changes its own
// embed afterwards (MarshalNil hides it) doesn't change the message already sent.
func TestSentEmbedIsACopy(t *testing.T) {
	ctx := newCtx(true, true)
	src := `{{$e := cembed "title" "T"}}{{sendMessage nil $e}}{{$e = $e.MarshalNil true}}` +
		`{{sendMessage nil (complexMessage "content" "x" "embed" $e)}}`
	if _, err := run(t, ctx, src); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 2 {
		t.Fatalf("sent %d messages, want 2", len(ctx.SentMessages))
	}
	first := ctx.SentMessages[0].Embeds
	if len(first) != 1 || first[0].GetMarshalNil() {
		t.Errorf("the first message's embed changed: %#v", first)
	}
	if n := len(ctx.SentMessages[1].Embeds); n != 0 {
		t.Errorf("the hidden embed was sent: %d embeds", n)
	}
}
