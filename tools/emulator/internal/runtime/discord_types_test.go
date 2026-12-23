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
		{`{{printf "%T" .Message}}`, "*types.CtxMessage"}, // a pointer, as discordgo.Message is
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
