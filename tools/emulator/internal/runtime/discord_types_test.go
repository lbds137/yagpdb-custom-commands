package runtime

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// discordTypesCtx is a context for the discord type checks: user 42 triggers the run, user
// 5 is another member, role 20 is declared, the guild is 777, and the channel is declared
// with no permission overwrites.
func discordTypesCtx() *ExecutionContext {
	ctx := newCtx(false, true)
	ctx.UserID = 42
	ctx.GuildID = 777
	ctx.Members = []int64{ctx.UserID, 5}
	ctx.AvailableRoles[20] = types.CtxRole{ID: 20, Name: "Mod", Position: 5}
	ctx.Channels[ctx.ChannelID] = ctx.ChannelName
	ctx.ChannelOrder = []int64{ctx.ChannelID}
	ctx.MessageContent = "hi <@5>"
	return ctx
}

// TestDiscordValuesAreDiscordgos pins that a template sees discordgo's own types, method
// sets and JSON for users, members, roles, emoji, reactions and timestamps. Each row runs
// on a fresh context.
func TestDiscordValuesAreDiscordgos(t *testing.T) {
	const userJSON = `{"id":"42","username":"TestUser","global_name":"","avatar":"","banner":"",` +
		`"banner_color":"","locale":"","discriminator":"0001","bot":false,"flags":0,` +
		`"public_flags":0}`
	cases := []struct {
		src, want string
	}{
		{`{{printf "%T" .User}}`, "*discordgo.User"},
		{`{{printf "%T" .user}}`, "*discordgo.User"},
		{`{{printf "%T" .BotUser}}`, "*discordgo.User"},
		{`{{printf "%T" .Member.User}}`, "*discordgo.User"},
		{`{{printf "%T" .Message.Author}}`, "*discordgo.User"},
		{`{{printf "%T" .Message}}`, "*discordgo.Message"},
		{`{{.Message.Member.User.ID}}`, "42"},
		{`{{.Message.Type}}|{{.Message.TTS}}`, "0|false"},
		{`{{.Message.ContentWithMentionsReplaced}}`, "hi <@5>"},
		{`{{printf "%T" (userArg 5)}}`, "*discordgo.User"},
		{`{{printf "%T" .Member}}`, "*discordgo.Member"},
		{`{{printf "%T" (getMember 5)}}`, "*discordgo.Member"},
		{`{{printf "%T" .Member.JoinedAt}}`, "discordgo.Timestamp"},
		{`{{printf "%T" .Member.Roles}}`, "discordgo.IDSlice"},
		{`{{printf "%T" (getRole 20)}}`, "*discordgo.Role"},
		{`{{printf "%T" (index .Guild.Roles 0)}}`, "discordgo.Role"},
		{`{{.Message.Author.Mention}}`, "<@42>"},
		{`{{.BotUser.Mention}}`, fmt.Sprintf("<@%d>", BotUserID)},
		{`{{(getRole 20).Mention}}`, "<@&20>"},
		{`{{.User.BannerURL ""}}|{{(getRole 20).IconURL ""}}`, "|"},
		{`{{.Member.GuildID}}`, "777"},
		{`{{(getMember 5).AvatarURL "64"}}`, "https://cdn.discordapp.com/embed/avatars/0.png?size=64"},
		{`{{(getMember 999).AvatarURL ""}}`, "Member not found"},
		{`{{json .User}}`, userJSON},
		{`{{dbSet 5 "k" "v"}}{{(dbGet 5 "k").User.Mention}}`, "<@5>"},
		{`{{dbSet 5 "k" "v"}}{{if getMember (dbGet 5 "k").User}}found{{else}}none{{end}}`, "none"},
		{`{{(getMember .Message.Author).User.ID}}`, "42"},
		{`{{.Reaction.Emoji.MessageFormat}}`, "<:e:4>"},
		{`{{printf "%T" .Reaction}}`, "*discordgo.MessageReaction"},
		{`{{json (index .Guild.Channels 0).PermissionOverwrites}}`, "[]"},
	}
	for _, tc := range cases {
		ctx := discordTypesCtx()
		if strings.Contains(tc.src, ".Reaction") {
			// Only there: a reaction run's .Message is the message reacted to
			ctx.Reaction = &types.CtxReaction{UserID: 5, MessageID: 9, ChannelID: ctx.ChannelID,
				GuildID: 777, Emoji: types.CtxEmoji{ID: 4, Name: "e"}}
		}
		out, err := run(t, ctx, tc.src)
		if err != nil {
			t.Errorf("%s: error %v", tc.src, err)
			continue
		}
		if out != tc.want {
			t.Errorf("%s = %q, want %q", tc.src, out, tc.want)
		}
	}
}

// .User and .Member.User are one pointer, as in YAGPDB: the member's user is the user itself,
// not a copy, so a change through one shows through the other.
func TestMemberUserIsTheUserPointer(t *testing.T) {
	data := discordTypesCtx().BuildTemplateData()
	member := data["Member"].(*types.CtxMember)
	if data["User"] != interface{}(member.User) {
		t.Errorf(".User and .Member.User are different pointers")
	}
}

// TestDiscordTargetMemberIsDstateMemberState pins that .TargetMember after a user context
// menu is dstate's MemberState, as YAGPDB's is.
func TestDiscordTargetMemberIsDstateMemberState(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.UserID = 42
	ctx.Members = []int64{42, 5}
	user := Trigger{Type: "User Context Menu", Text: " View avatar "}
	if err := ctx.SetInteractionContextMenu(user, ContextMenuTarget{UserID: 5}, DeferModeNone); err != nil {
		t.Fatal(err)
	}
	data := ctx.BuildTemplateData()
	if got := fmt.Sprintf("%T", data["TargetMember"]); got != "*dstate.MemberState" {
		t.Errorf("TargetMember is %s, want *dstate.MemberState", got)
	}
}

// TestMessageKeepsItsContentAfterAnEdit pins that .Message is the message as it was when the
// run began: an updateMessage in the same run changes the message's content, and the
// template's .Message still reads the old content.
func TestMessageKeepsItsContentAfterAnEdit(t *testing.T) {
	ctx := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeNone)
	out, err := run(t, ctx, `{{$r := updateMessage "page 2"}}[{{.Message.Content}}]`)
	if err != nil {
		t.Fatal(err)
	}
	if out != "[page 1]" {
		t.Errorf("output %q, want %q", out, "[page 1]")
	}
	if ctx.Interaction.Message == nil || ctx.Interaction.Message.Content != "page 2" {
		t.Errorf("the update did not change the clicked message")
	}
}

// execChildSrc runs the child command 7 that withChild sets up.
const execChildSrc = "{{execCC 7 nil 0 nil}}"

// withChild gives ctx a child command 7 whose template is childSrc, for an execCC call.
func withChild(t *testing.T, ctx *ExecutionContext, childSrc string) *ExecutionContext {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", childSrc)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	return ctx
}

// runChild runs execChildSrc and returns the child's own response: the last message it sent
// to the channel. execCC returns nothing, so that is the only output a child has.
func runChild(t *testing.T, ctx *ExecutionContext) (string, error) {
	t.Helper()
	out, err := run(t, ctx, execChildSrc)
	if err == nil && len(ctx.SentMessages) > 0 {
		out = ctx.SentMessages[len(ctx.SentMessages)-1].Content
	}
	return out, err
}

// messageCtx is a run triggered by a message: the default message, with its trigger text.
func messageCtx(t *testing.T) *ExecutionContext {
	t.Helper()
	ctx := newCtx(false, true)
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "db"}, "-db x"); err != nil {
		t.Fatal(err)
	}
	return ctx
}

// reactionCtx is a reaction run: the user 987654321 (the default) reacts to message 9, which
// the test declares in the channel.
func reactionCtx() *ExecutionContext {
	ctx := newCtx(false, true)
	ctx.Reaction = &types.CtxReaction{UserID: 5, MessageID: 9, ChannelID: ctx.ChannelID,
		GuildID: ctx.GuildID, Emoji: types.CtxEmoji{ID: 4, Name: "e"}}
	ctx.Messages = []types.CtxMessage{{ID: 9, ChannelID: ctx.ChannelID, GuildID: ctx.GuildID, Author: botUser}}
	return ctx
}

// messageMenuCtx is a message context menu run on message 7, quoted by user 6.
func messageMenuCtx(t *testing.T) *ExecutionContext {
	t.Helper()
	ctx := newCtx(false, true)
	ctx.UserID = 42
	ctx.Members = []int64{42, 5}
	ctx.Messages = append(ctx.Messages, types.CtxMessage{ID: 7, ChannelID: ctx.ChannelID,
		Author: &types.DiscordUser{ID: 6, Username: "Gone"}, Content: "quote me"})
	msgMenu := Trigger{Type: "Message Context Menu", Text: "Quote Message"}
	if err := ctx.SetInteractionContextMenu(msgMenu, ContextMenuTarget{MessageID: 7}, DeferModeMessage); err != nil {
		t.Fatal(err)
	}
	return ctx
}

// msgLink is the link discordgo's Message.Link gives for a message in a guild's channel.
func msgLink(guild, channel, id int64) string {
	return fmt.Sprintf("https://discord.com/channels/%d/%d/%d", guild, channel, id)
}

// TestEveryMessageIsDiscordgos pins that .Message is discordgo's Message, a pointer with its
// methods, in each kind of run that has one; the same holds for getMessage, for a component
// click's .Interaction.Message, and for an execCC child's .Message.
func TestEveryMessageIsDiscordgos(t *testing.T) {
	const (
		tmpl    = `{{printf "%T" .Message}} {{.Message.Link}}`
		getTmpl = `{{printf "%%T" (getMessage nil %d)}} {{(getMessage nil %d).Link}}`
		comp    = "^pg:"
	)
	click := func() *ExecutionContext {
		return componentCtx(t, Trigger{Type: "Component", Text: comp}, "pg:1", DeferModeNone)
	}
	runs := []struct {
		name  string
		ctx   func() *ExecutionContext
		src   string
		id    int64 // the message the link names
		known bool  // getMessage finds it
		child bool  // the row is an execCC child: its output is the child's response (runChild)
	}{
		{"a message trigger", func() *ExecutionContext { return messageCtx(t) }, tmpl, 234567890, true, false},
		{"a reaction", reactionCtx, tmpl, 9, true, false},
		{"a component click", click, tmpl, 7, true, false},
		{"a component click's .Interaction.Message", click,
			`{{printf "%T" .Interaction.Message}} {{.Interaction.Message.Link}}`, 7, false, false},
		{"a modal submission from a message", func() *ExecutionContext { return modalCtx(t, true, DeferModeNone) },
			tmpl, 7, true, false},
		{"a slash command", func() *ExecutionContext { return slashCtxNoOptions(t, DeferModeNone) }, tmpl, 0, false, false},
		{"a message context menu", func() *ExecutionContext { return messageMenuCtx(t) }, tmpl, 7, true, false},
		{"an execCC child", func() *ExecutionContext { return withChild(t, messageCtx(t), tmpl) },
			execChildSrc, 234567890, false, true},
	}
	for _, r := range runs {
		ctx := r.ctx()
		var out string
		var err error
		if r.child {
			out, err = runChild(t, ctx)
		} else {
			out, err = run(t, ctx, r.src)
		}
		if want := "*discordgo.Message " + msgLink(ctx.GuildID, ctx.ChannelID, r.id); err != nil || out != want {
			t.Errorf("%s: %q, %v; want %q", r.name, out, err, want)
		}
		if !r.known {
			continue
		}
		ctx = r.ctx()
		src := fmt.Sprintf(getTmpl, r.id, r.id)
		out, err = run(t, ctx, src)
		if want := "*discordgo.Message " + msgLink(ctx.GuildID, ctx.ChannelID, r.id); err != nil || out != want {
			t.Errorf("%s, fetched: %q, %v; want %q", r.name, out, err, want)
		}
	}
}

// TestFetchedMessageHasNoMember pins that a message fetched with getMessage has no member, as
// a fetch from Discord doesn't, while the triggering message and a reaction run's execCC
// child keep their members.
func TestFetchedMessageHasNoMember(t *testing.T) {
	cases := []struct {
		name  string
		ctx   *ExecutionContext
		src   string
		child bool // an execCC child: its output is the child's response (runChild)
		want  string
	}{
		{"a fetch in a message run", messageCtx(t), `{{(getMessage nil .Message.ID).Member}}`, false, "<nil>"},
		{"a fetch in an execCC child", withChild(t, messageCtx(t), `{{(getMessage nil .Message.ID).Member}}`),
			execChildSrc, true, "<nil>"},
		{"a reaction run's .Message", reactionCtx(), `{{.Message.Member}}`, false, "<nil>"},
		{"a reaction run's execCC child", withChild(t, reactionCtx(), `{{.Message.Member.User.ID}}`),
			execChildSrc, true, "987654321"}, // the reactor, the run's user
	}
	for _, c := range cases {
		var out string
		var err error
		if c.child {
			out, err = runChild(t, c.ctx)
		} else {
			out, err = run(t, c.ctx, c.src)
		}
		if err != nil || out != c.want {
			t.Errorf("%s: %q, %v; want %q", c.name, out, err, c.want)
		}
	}
}

// TestReplyIsAReply pins that a message sent with "reply" is one: type 19 with a reference to
// the trigger, as Discord records it. A plain message has type 0 and no reference.
func TestReplyIsAReply(t *testing.T) {
	ctx := messageCtx(t)
	out, err := run(t, ctx, `{{$id := sendMessageRetID nil (complexMessage "content" "x" "reply" .Message.ID)}}`+
		`{{$m := getMessage nil $id}}{{$m.Type}}|{{$m.MessageReference.MessageID}}|{{$m.MessageReference.ChannelID}}`)
	if want := fmt.Sprintf("19|%d|%d", ctx.MessageID, ctx.ChannelID); err != nil || out != want {
		t.Errorf("reply: %q, %v; want %q", out, err, want)
	}
	out, err = run(t, messageCtx(t),
		`{{$id := sendMessageRetID nil "plain"}}{{$m := getMessage nil $id}}{{$m.Type}}|{{$m.MessageReference}}`)
	if err != nil || out != "0|<nil>" {
		t.Errorf("plain: %q, %v; want %q", out, err, "0|<nil>")
	}
}

// Each message the bot sends has its own copy of the bot user as Author, so changing one
// message's author can't change another's, nor the shared botUser the ID checks read.
func TestSentMessagesHaveTheirOwnBotAuthor(t *testing.T) {
	ctx := newCtx(false, true)
	if _, err := run(t, ctx, `{{sendMessageRetID nil "a"}}{{sendMessageRetID nil "b"}}`); err != nil {
		t.Fatal(err)
	}
	if len(ctx.Messages) < 2 {
		t.Fatalf("want two sent messages, got %d", len(ctx.Messages))
	}
	a := ctx.Messages[len(ctx.Messages)-2].Author
	b := ctx.Messages[len(ctx.Messages)-1].Author
	if a == nil || b == nil || a.ID != b.ID || a == b || a == botUser || b == botUser {
		t.Errorf("authors %p and %p: want equal IDs, distinct pointers, neither botUser", a, b)
	}
}
