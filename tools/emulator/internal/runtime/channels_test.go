package runtime

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

func channelCtx() *ExecutionContext {
	ctx := newCtx(true, true)
	ctx.ChannelName = "general"
	ctx.Channels = map[int64]string{ctx.ChannelID: "general", 42: "Staff-Log"}
	ctx.ChannelOrder = []int64{ctx.ChannelID, 42}
	return ctx
}

// Channel arguments follow YAGPDB's baseChannelArg: nil is this channel, an int an ID, a
// string an ID or a name (any case), anything else no channel; the channel must exist
func TestChannelArguments(t *testing.T) {
	cases := []struct{ src, out, err string }{
		{`{{(getChannel nil).Name}} {{(getChannel 42).Name}} {{(getChannel "42").ID}} {{(getChannel "staff-log").ID}}`, "general Staff-Log 42 42", ""},
		{`{{getChannel 43}} {{getChannel 42.0}} {{getChannel "nope"}}`, "<nil> <nil> <nil>", ""},
		{`{{sendMessage "staff-log" "a"}}{{sendMessage 43 "b"}}{{sendMessage 42.0 "c"}}`, "", ""},
		{`{{$id := sendMessageRetID 42 "a"}}{{$none := sendMessageRetID 43 "b"}}[{{$none}}]`, "[]", ""},
		{`{{getMessage 43 1}}`, "<nil>", ""},
		{`{{editMessage 43 1 "x"}}`, "", "unknown channel"},
		{`{{execCC 7 43 0 nil}}`, "", "Unknown channel"},
		{`{{execCC 7 43 10 nil}}`, "", "Unknown channel"},
		{`{{scheduleUniqueCC 7 43 0 "k" nil}}`, "", "Unknown channel"},
	}
	for _, c := range cases {
		ctx := channelCtx()
		out, err := run(t, ctx, c.src)
		if out != c.out || (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s: got %q, %v; want %q, %q", c.src, out, err, c.out, c.err)
		}
	}
	// Only the message to a real channel was sent
	ctx := channelCtx()
	if _, err := run(t, ctx, `{{sendMessage "staff-log" "a"}}{{sendMessage 43 "b"}}{{sendMessage 42.0 "c"}}`); err != nil ||
		len(ctx.SentMessages) != 1 || ctx.SentMessages[0].ChannelID != 42 {
		t.Errorf("sent %+v, %v", ctx.SentMessages, err)
	}
}

// With no channels declared any channel ID is taken to exist, with one warning per ID;
// names match only the current channel
func TestUndeclaredChannelsWarn(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.ChannelName = "general"
	out, err := run(t, ctx, `{{(getChannel 42).ID}} {{(getChannel 42).Name}}|{{(getChannel "general").ID}} {{getChannel "other"}}{{sendMessage 42 "a"}}`)
	want := fmt.Sprintf("42 |%d <nil>", ctx.ChannelID)
	if err != nil || out != want || len(ctx.Diagnostics) != 1 || ctx.Diagnostics[0].Kind != KindChannel {
		t.Errorf("got %q, %v, %q; want %q", out, err, ctx.Diagnostics, want)
	}
}

// parseArgs' channel argument is dcmd's: a mention or an ID of a channel the server has
func TestParseArgsChannel(t *testing.T) {
	ctx := channelCtx()
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "c"}, "-c <#42>"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, ctx, `{{$a := parseArgs 1 "" (carg "channel" "c")}}{{($a.Get 0).Name}}`)
	if err != nil || out != "Staff-Log" {
		t.Errorf("got %q, %v", out, err)
	}
	ctx = channelCtx()
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "c"}, "-c 43"); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, ctx, `{{parseArgs 1 "" (carg "channel" "c")}}`); err == nil || !strings.Contains(err.Error(), `Improper mention "43"`) {
		t.Errorf("unknown channel: %v", err)
	}
}

// An execCC child knows the server's channels and is in its target channel
func TestExecCCChildChannels(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{sendMessage nil (print .Channel.Name " " (getChannel "general").ID)}}`)
	ctx := channelCtx()
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 "staff-log" 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("Staff-Log %d", ctx.ChannelID)
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != want || ctx.SentMessages[0].ChannelID != 42 {
		t.Errorf("sent %+v, want %q in 42", ctx.SentMessages, want)
	}
}

// An execCC child copies the caller's declared threads (YAGPDB's child shares the caller's
// GS, tmplextensions.go:235): a thread is a send target by ID, and resolves by name
func TestExecCCChildThreads(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/send.gohtml", `{{sendMessage 77 "hi from the child"}}`)
	writeFile(t, dir+"/named.gohtml", `{{sendMessage nil (print (getChannelOrThread "a-thread").ID)}}`)
	threadID := int64(77)
	declare := func() *ExecutionContext {
		ctx := channelCtx()
		ctx.ChannelDetails = map[int64]types.CtxChannel{threadID: {ID: threadID, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: ctx.ChannelID}}
		ctx.Threads = map[int64]string{threadID: "a-thread"}
		ctx.ThreadOrder = []int64{threadID}
		ctx.TemplateBaseDir = dir
		ctx.CommandIDMap = map[int64]string{7: "send.gohtml", 8: "named.gohtml"}
		return ctx
	}

	ctx := declare()
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil || len(ctx.SentMessages) != 1 ||
		ctx.SentMessages[0].ChannelID != threadID || ctx.SentMessages[0].Content != "hi from the child" {
		t.Errorf("send by ID: sent %+v, %v; want one message in %d", ctx.SentMessages, err, threadID)
	}

	ctx = declare()
	if _, err := run(t, ctx, `{{execCC 8 nil 0 nil}}`); err != nil || len(ctx.SentMessages) != 1 ||
		ctx.SentMessages[0].Content != fmt.Sprint(threadID) {
		t.Errorf("resolve by name: sent %+v, %v; want %d", ctx.SentMessages, err, threadID)
	}
}

// dcmd cuts a mention's "<#" and its last character, whatever that is
func TestParseArgsChannelMentionCut(t *testing.T) {
	ctx := channelCtx()
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "c"}, "-c <#42x"); err != nil {
		t.Fatal(err)
	}
	if out, err := run(t, ctx, `{{((parseArgs 1 "" (carg "channel" "c")).Get 0).ID}}`); err != nil || out != "42" {
		t.Errorf("got %q, %v", out, err)
	}
}

// An edit sets the message's EditedTimestamp, as Discord does; like discordgo's, the
// timestamps are strings ("" until edited) with a Parse method
func TestEditSetsEditedTimestamp(t *testing.T) {
	ctx := channelCtx()
	ctx.FixClock(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC))
	out, err := run(t, ctx, `{{$id := sendMessageRetID nil "a"}}{{$m := getMessage nil $id}}{{$m.Timestamp}} [{{$m.EditedTimestamp}}] {{editMessage nil $id "b"}}{{((getMessage nil $id).EditedTimestamp.Parse).Unix}}`)
	if err != nil || out != "2001-02-03T04:05:06.000000+00:00 [] 981173106" {
		t.Errorf("got %q, %v", out, err)
	}
}

// A fixed clock is the database's clock too
func TestFixClockReachesTheDatabase(t *testing.T) {
	ctx := channelCtx()
	ctx.FixClock(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC))
	out, err := run(t, ctx, `{{dbSet 0 "k" 1}}{{(dbGet 0 "k").CreatedAt.Unix}}`)
	if err != nil || out != "981173106" {
		t.Errorf("got %q, %v", out, err)
	}
}

// Over the API-call limit sendMessageRetID returns "" like YAGPDB, not nil; getMessage
// finds a message by its channel's name
func TestRetIDOverTheLimitAndGetMessageByName(t *testing.T) {
	out, err := run(t, channelCtx(), `{{range seq 0 100}}{{sendMessage nil "x"}}{{end}}{{printf "%T" (sendMessageRetID nil "y")}}`)
	if err != nil || out != "string" {
		t.Errorf("got %q, %v", out, err)
	}
	out, err = run(t, channelCtx(), `{{$id := sendMessageRetID 42 "a"}}{{(getMessage "staff-log" $id).Content}} {{getMessage 42.0 $id}} {{getChannel ""}}`)
	if err != nil || out != "a <nil> <nil>" {
		t.Errorf("got %q, %v", out, err)
	}
}

// getMessage fetches a copy, as YAGPDB's asks Discord each time: an edit after the fetch
// doesn't show through it, and a fetch after the edit sees it
func TestGetMessageIsAFetch(t *testing.T) {
	out, err := run(t, channelCtx(), `{{$id := sendMessageRetID nil (cembed "title" "a")}}`+
		`{{$m := getMessage nil $id}}{{editMessage nil $id (complexMessageEdit "content" "b" "embed" (cembed "title" "c"))}}`+
		`{{$m.Content}}|{{(index $m.Embeds 0).Title}}|{{(getMessage nil $id).Content}}|{{(index (getMessage nil $id).Embeds 0).Title}}`)
	if err != nil || out != "|a|b|c" {
		t.Errorf("got %q, %v", out, err)
	}
}

// No channel has an empty name, even an unnamed test channel; of two channels with the
// same name the first in declared (position) order wins
func TestChannelNameEdgeCases(t *testing.T) {
	ctx := channelCtx()
	ctx.ChannelName, ctx.Channels[ctx.ChannelID] = "", ""
	ctx.Channels[7], ctx.Channels[42] = "dup", "dup"
	ctx.ChannelOrder = []int64{42, 7, ctx.ChannelID}
	out, err := run(t, ctx, `{{getChannel ""}} {{(getChannel "DUP").ID}}`)
	if err != nil || out != "<nil> 42" {
		t.Errorf("got %q, %v", out, err)
	}
}

// getMessage finds the triggering message, as YAGPDB (which asks Discord) does, and an
// execCC child finds its caller's; editMessage refuses it, as someone else's
func TestGetMessageFindsTheTrigger(t *testing.T) {
	ctx := channelCtx()
	ctx.MessageID = 55
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "c"}, "-c hi"); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, ctx, `{{$m := getMessage nil .Message.ID}}{{$m.Content}}|{{eq $m.Author.ID .User.ID}}|{{getMessage 42 .Message.ID}}|{{getMessage nil 0}}`)
	if err != nil || out != "-c hi|true|<nil>|<nil>" {
		t.Errorf("got %q, %v", out, err)
	}

	ctx = channelCtx() // strict
	if _, err := run(t, ctx, `{{editMessage nil .Message.ID "x"}}`); err == nil || !strings.Contains(err.Error(), `"code": 50005`) {
		t.Errorf("editing the trigger: %v", err)
	}

	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{(getMessage nil 55).Content}}`)
	ctx = channelCtx()
	ctx.MessageID = 55
	ctx.MessageContent = "caller"
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil || len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "caller" {
		t.Errorf("execCC child: %v, %+v", err, ctx.SentMessages)
	}
}

// Without a triggering message (an interval run) or with one only reacted to, getMessage
// finds only what the test declares
func TestGetMessageWithoutATrigger(t *testing.T) {
	ctx := channelCtx()
	ctx.MessageID = 55
	ctx.NoMessage = true
	if out, err := run(t, ctx, `{{getMessage nil 55}}|{{getMessage nil 0}}`); err != nil || out != "<nil>|<nil>" {
		t.Errorf("interval: %q, %v", out, err)
	}
	// an interval run's execCC child has a blank .Message, with no ID
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{getMessage nil 0}}`)
	ctx = channelCtx()
	ctx.NoMessage = true
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil || len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "<nil>" {
		t.Errorf("interval execCC child: %v, %+v", err, ctx.SentMessages)
	}
	ctx = channelCtx()
	ctx.MessageID = 55
	ctx.Reaction = &types.CtxReaction{MessageID: 56}
	if out, err := run(t, ctx, `{{getMessage nil 55}}|{{getMessage nil 56}}`); err != nil || out != "<nil>|<nil>" {
		t.Errorf("reaction: %q, %v", out, err)
	}
	// nor does a reaction run's execCC child, whose .Message has the reactor as author
	writeFile(t, dir+"/child.gohtml", `{{getMessage nil .Message.ID}}`)
	ctx = channelCtx()
	ctx.Reaction = &types.CtxReaction{MessageID: 56}
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil || len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "<nil>" {
		t.Errorf("reaction execCC child: %v, %+v", err, ctx.SentMessages)
	}
}

// Declared details reach .Channel, getChannel and .Guild.Channels, which is in position
// order; a name finds text, voice, announcement and forum channels, not a category
func TestChannelDetails(t *testing.T) {
	ctx := channelCtx()
	ctx.Channels[50] = "Info"
	ctx.Channels[51] = "info"
	ctx.ChannelOrder = append(ctx.ChannelOrder, 50, 51)
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		ctx.ChannelID: {ID: ctx.ChannelID, Name: "general", Topic: "t", NSFW: true, Position: 3, ParentID: 50},
		42:            {ID: 42, Name: "Staff-Log", Type: channelTypeVoice, Position: 1},
		50:            {ID: 50, Name: "Info", Type: 4, Position: 0},
		51:            {ID: 51, Name: "info", Type: channelTypeForum, Position: 2},
	}
	ctx.SortChannels()
	out, err := run(t, ctx, `{{.Channel.Topic}} {{.Channel.NSFW}} {{.Channel.ParentID}} {{(getChannel 42).Type}} `+
		`{{range .Guild.Channels}}{{.ID}},{{end}} {{(getChannel "info").ID}} {{(getChannel "staff-log").ID}}`)
	want := fmt.Sprintf("t true 50 2 50,42,51,%d, 51 42", ctx.ChannelID)
	if err != nil || out != want {
		t.Errorf("got %q, %v; want %q", out, err, want)
	}
}

// .Guild.Channels holds dstate.ChannelState: a declared channel's details and the
// server's ID, zero for what isn't modelled (Bitrate), its IsPrivate and Mention methods,
// and no IsThread or IsForum, which fail as in production
func TestGuildChannelsAreChannelStates(t *testing.T) {
	ctx := channelCtx()
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		ctx.ChannelID: {ID: ctx.ChannelID, Name: "general", Type: channelTypeForum, Topic: "t", NSFW: true, Position: 3, ParentID: 50},
	}
	out, err := run(t, ctx, `{{range .Guild.Channels}}{{if eq .ID $.Channel.ID}}`+
		`{{.Name}} {{.Type}} {{.Topic}} {{.NSFW}} {{.Position}} {{.ParentID}} {{eq .GuildID $.Guild.ID}} {{.Bitrate}} `+
		`{{.IsPrivate}} {{eq .Mention $.Channel.Mention}} {{(index $.Guild.Channels 0).IsPrivate}}{{end}}{{end}}`)
	if err != nil || out != "general 15 t true 3 50 true 0 false true false" {
		t.Errorf("got %q, %v", out, err)
	}
	// .Channel and .Guild are pointers, as YAGPDB's are; .server and .ChannelOrThreadParent
	// are there too
	out, err = run(t, channelCtx(), `{{printf "%T %T" .Channel .Guild}} {{eq .server.ID .Guild.ID}} {{.ChannelOrThreadParent.Mention}}`)
	if want := fmt.Sprintf("*types.CtxChannel *types.CtxGuild true <#%d>", channelCtx().ChannelID); err != nil || out != want {
		t.Errorf("got %q, %v; want %q", out, err, want)
	}
	for _, field := range []string{"IsThread", "IsForum"} {
		if _, err := run(t, channelCtx(), `{{(index .Guild.Channels 0).`+field+`}}`); err == nil || !strings.Contains(err.Error(), "can't evaluate field "+field) {
			t.Errorf("%s: want a field error, got %v", field, err)
		}
	}
}

// IsForum follows the type, as YAGPDB's CtxChannelFromCS sets it
func TestChannelIsForum(t *testing.T) {
	ctx := channelCtx()
	ctx.ChannelDetails = map[int64]types.CtxChannel{ctx.ChannelID: {ID: ctx.ChannelID, Name: "general", Type: channelTypeForum}}
	if out, err := run(t, ctx, `{{.Channel.IsForum}} {{(getChannel 42).IsForum}}`); err != nil || out != "true false" {
		t.Errorf("got %q, %v", out, err)
	}
}

// IsThread follows the type (10/11/12), as YAGPDB's CtxChannelFromCS sets it
// (cs.Type.IsThread(), vendor lib/discordgo/structs.go)
func TestChannelIsThread(t *testing.T) {
	ctx := channelCtx()
	ctx.ChannelDetails = map[int64]types.CtxChannel{ctx.ChannelID: {ID: ctx.ChannelID, Name: "a-thread", Type: channelTypeGuildPublicThread}}
	if out, err := run(t, ctx, `{{.Channel.IsThread}} {{(getChannel 42).IsThread}}`); err != nil || out != "true false" {
		t.Errorf("got %q, %v", out, err)
	}
}

// ChannelOrThreadParent is the channel itself, or (for a thread) its parent
// (ChannelOrThreadParentID, vendor common/dutil.go)
func TestChannelOrThreadParent(t *testing.T) {
	ctx := channelCtx() // ctx.ChannelID (42's sibling) is a normal, non-thread channel
	if out, err := run(t, ctx, `{{eq .ChannelOrThreadParent.ID .Channel.ID}}`); err != nil || out != "true" {
		t.Errorf("non-thread: got %q, %v", out, err)
	}

	ctx = channelCtx()
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		ctx.ChannelID: {ID: ctx.ChannelID, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: 42},
	}
	if out, err := run(t, ctx, `{{.ChannelOrThreadParent.ID}} {{.ChannelOrThreadParent.Name}}`); err != nil || out != "42 Staff-Log" {
		t.Errorf("thread: got %q, %v", out, err)
	}
}

// A declared thread (type 10/11/12) is kept out of .Guild.Channels, ChannelOrder and
// getChannel/name lookups, as dstate.GuildSet.Channels holds no thread state (vendor
// common/templates/context_funcs.go's tmplGetChannel errors "channel not in state" for a
// channel GetChannel can't find); only its own declared details still resolve via .Channel,
// since a run's triggering channel is looked up directly, not through that state.
func TestThreadNotInGuildState(t *testing.T) {
	ctx := channelCtx() // ctx.ChannelID is the thread; 42 "Staff-Log" is its declared parent
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		ctx.ChannelID: {ID: ctx.ChannelID, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: 42},
	}
	// mirrors what the loader does for a declared thread (runner.go): out of
	// Channels/ChannelOrder (absent from .Guild.Channels) but into Threads/ThreadOrder
	// (still resolvable by ChannelArg/getChannelOrThread, just not by getChannel)
	delete(ctx.Channels, ctx.ChannelID)
	ctx.ChannelOrder = []int64{42}
	ctx.Threads = map[int64]string{ctx.ChannelID: "a-thread"}
	ctx.ThreadOrder = []int64{ctx.ChannelID}

	out, err := run(t, ctx, `{{.Channel.IsThread}} {{.Channel.ParentID}} `+
		`{{range .Guild.Channels}}{{.ID}},{{end}} `+
		`{{try}}{{getChannel `+fmt.Sprint(ctx.ChannelID)+`}}{{catch}}caught: {{.Error}}{{end}}`)
	if want := "true 42 42, caught: channel not in state"; err != nil || out != want {
		t.Errorf("got %q, %v; want %q", out, err, want)
	}
}

// getChannelOrThread resolves a declared thread (GS.GetChannelOrThread checks Threads
// too), unlike getChannel; vendor tmplGetChannelOrThread, context_funcs.go
func TestGetChannelOrThreadResolvesAThread(t *testing.T) {
	ctx := channelCtx()
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		ctx.ChannelID: {ID: ctx.ChannelID, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: 42},
	}
	delete(ctx.Channels, ctx.ChannelID)
	ctx.ChannelOrder = []int64{42}
	ctx.Threads = map[int64]string{ctx.ChannelID: "a-thread"}
	ctx.ThreadOrder = []int64{ctx.ChannelID}

	out, err := run(t, ctx, `{{(getChannelOrThread `+fmt.Sprint(ctx.ChannelID)+`).Name}} `+
		`{{(getChannelOrThread `+fmt.Sprint(ctx.ChannelID)+`).IsThread}}`)
	if want := "a-thread true"; err != nil || out != want {
		t.Errorf("got %q, %v; want %q", out, err, want)
	}
}

// A thread is a real send target by ID, as production's ChannelArg resolves it
// (baseChannelArg -> GS.GetChannelOrThread); sendMessage records into it like any channel.
func TestSendMessageToThreadByID(t *testing.T) {
	ctx := channelCtx()
	threadID := int64(77)
	ctx.ChannelDetails = map[int64]types.CtxChannel{threadID: {ID: threadID, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: ctx.ChannelID}}
	ctx.Threads = map[int64]string{threadID: "a-thread"}
	ctx.ThreadOrder = []int64{threadID}

	if _, err := run(t, ctx, `{{sendMessage 77 "hi from the thread"}}`); err != nil {
		t.Fatalf("send: %v", err)
	}
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].ChannelID != threadID || ctx.SentMessages[0].Content != "hi from the thread" {
		t.Errorf("got %+v", ctx.SentMessages)
	}
}

// A name is matched against text-like channels first (types 0/2/5/15), then threads, so a
// thread never shadows a same-named text-like channel; it's still found when no channel
// has that name. baseChannelArg's two loops, vendor context_funcs.go:100-107.
func TestThreadNameLookupOrder(t *testing.T) {
	ctx := channelCtx()
	textID, threadID := int64(50), int64(51)
	ctx.Channels[textID] = "dup-name"
	ctx.ChannelOrder = append(ctx.ChannelOrder, textID)
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		textID:   {ID: textID, Name: "dup-name", Type: channelTypeText},
		threadID: {ID: threadID, Name: "dup-name", Type: channelTypeGuildPublicThread},
	}
	ctx.Threads = map[int64]string{threadID: "dup-name"}
	ctx.ThreadOrder = []int64{threadID}

	// a same-named text channel wins
	if out, err := run(t, ctx, `{{(getChannel "dup-name").ID}}`); err != nil || out != fmt.Sprint(textID) {
		t.Errorf("text wins: got %q, %v; want %d", out, err, textID)
	}

	// with no text-like channel of that name, the thread is found (via getChannelOrThread,
	// since getChannel itself would error for a resolved thread)
	delete(ctx.Channels, textID)
	ctx.ChannelOrder = nil
	if out, err := run(t, ctx, `{{(getChannelOrThread "dup-name").ID}}`); err != nil || out != fmt.Sprint(threadID) {
		t.Errorf("falls back to thread: got %q, %v; want %d", out, err, threadID)
	}
}

// A channel a test marks ChannelsCannotSend (guild.channels bot_cannot_send) fails a send
// as Discord's REST call would (403 Missing Permissions), with nothing recorded; YAGPDB's
// tmplSendMessage has no permission pre-check, so this is the send's own error
func TestSendToChannelWithoutPermission(t *testing.T) {
	// -strict returns the error even outside {{try}} (a failed run still posts its own
	// error message, as YAGPDB's show_errors does; that isn't the refused send itself)
	ctx := channelCtx()
	ctx.ChannelsCannotSend = map[int64]bool{42: true}
	out, err := run(t, ctx, `{{sendMessage 42 "a"}}`)
	if err == nil || !strings.Contains(err.Error(), `"code": 50013`) {
		t.Errorf("got %q, %v; want the 50013 Missing Permissions error", out, err)
	}

	// Outside strict mode, {{try}} gets the error and {{catch}} runs; sendMessageNoEscape
	// and sendMessageRetID share the send path, and a permitted channel still sends
	ctx = channelCtx()
	ctx.ChannelsCannotSend = map[int64]bool{42: true}
	ctx.Strict = false
	out, err = run(t, ctx, `{{try}}{{sendMessageRetID 42 "a"}}after{{catch}}caught: {{.Error}}{{end}}{{sendMessageNoEscape nil "b"}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "caught: "+errMissingPerms.Error()) || strings.Contains(out, "after") {
		t.Errorf("want the catch to get Discord's refusal: %q", out)
	}
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].ChannelID != ctx.ChannelID {
		t.Errorf("only the permitted channel's message is recorded: %+v", ctx.SentMessages)
	}

	// Outside {{try}} and -strict, YAGPDB's own errors are warnings and the run goes on;
	// checkSend and discordRefuses share that convention (limits.go), so this does too
	ctx = channelCtx()
	ctx.ChannelsCannotSend = map[int64]bool{42: true}
	ctx.Strict = false
	out, err = run(t, ctx, `before{{sendMessage 42 "a"}}after`)
	if err != nil || out != "beforeafter" || len(ctx.SentMessages) != 0 {
		t.Errorf("got %q, %v, %+v; want the run to continue with nothing sent", out, err, ctx.SentMessages)
	}
}

// threadServer declares a server the way the loader does for the thread tests: text channel
// 42 "Staff-Log" with an overwrite, thread 77 "a-thread" in it (locked, owned by 5), and
// archived thread 78 "old-thread", which is in ChannelDetails only (YAGPDB's state drops an
// archived thread). current is the run's channel: 42, or the thread 77.
func threadServer(current int64) *ExecutionContext {
	ctx := newCtx(true, true)
	ctx.ChannelID = current
	ctx.ChannelName = "current"
	ctx.Channels = map[int64]string{42: "Staff-Log"}
	ctx.ChannelOrder = []int64{42}
	ctx.Threads = map[int64]string{77: "a-thread"}
	ctx.ThreadOrder = []int64{77}
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		42: {ID: 42, Name: "Staff-Log", Type: channelTypeText},
		77: {ID: 77, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: 42, OwnerID: 5,
			ThreadMetadata: &types.ThreadMetadata{AutoArchiveDuration: 10080, Locked: true}},
		78: {ID: 78, Name: "old-thread", Type: channelTypeGuildPublicThread, ParentID: 42,
			ThreadMetadata: &types.ThreadMetadata{Archived: true, AutoArchiveDuration: 60}},
	}
	ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{42: {{ID: 1, Deny: 1024}}}
	return ctx
}

// getThread is YAGPDB's tmplGetThread (vendor common/templates/context_funcs.go:1125-1163):
// an int is the ID itself, anything else goes through ChannelArg; a thread in state is
// returned, an archived one is fetched from Discord, and a channel is "invalid thread id".
func TestGetThread(t *testing.T) {
	cases := []struct {
		current  int64
		src, out string
		err      string
	}{
		{42, `{{(getThread 77).Name}}`, "a-thread", ""},
		{42, `{{(getThread "77").Name}}`, "a-thread", ""},
		{42, `{{(getThread "a-thread").Name}}`, "a-thread", ""},
		{77, `{{(getThread nil).Name}}`, "a-thread", ""},
		{42, `{{getThread nil}}`, "", "invalid thread id 42"},
		{42, `{{getThread 42}}`, "", "invalid thread id 42"},
		{42, `{{getThread 999}}`, "", "failed to get thread 999"},
		{42, `{{getThread "999"}}`, "", "unknown or invalid thread"},
		{42, `{{getThread 0}}`, "", "unknown or invalid thread"},
		{42, `{{getThread "nope"}}`, "", "unknown or invalid thread"},
		{42, `{{(getThread 78).ThreadMetadata.Archived}}`, "true", ""},
		{42, `{{getThread "78"}}`, "", "unknown or invalid thread"},
	}
	for _, c := range cases {
		ctx := threadServer(c.current)
		out, err := run(t, ctx, c.src)
		if out != c.out || (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%s (current %d): got %q, %v; want %q, %q", c.src, c.current, out, err, c.out, c.err)
		}
	}
}

// With no channels declared, any thread ID is taken to exist as a public thread, with one
// KindChannel warning per ID (channelArg's convention, sharing its mockChannels).
func TestGetThreadNothingDeclared(t *testing.T) {
	ctx := newCtx(true, true)
	out, err := run(t, ctx, `{{(getThread 555).IsThread}} {{(getThread 555).ID}}`)
	if err != nil || out != "true 555" {
		t.Errorf("got %q, %v; want %q", out, err, "true 555")
	}
	if got := kinds(ctx, KindChannel); len(got) != 1 {
		t.Errorf("want one KindChannel warning, got %q", got)
	}
}

// A thread the run created itself isn't a declared channel, so an undeclared thread ID is
// still assumed to exist, with the warning
func TestGetThreadAfterCreateThreadNothingDeclared(t *testing.T) {
	ctx := newCtx(true, true)
	out, err := run(t, ctx, `{{$x := createThread nil 0 "t"}}{{(getThread 999).ID}}`)
	if err != nil || out != "999" {
		t.Errorf("got %q, %v; want %q", out, err, "999")
	}
	warned := false
	for _, d := range ctx.Diagnostics {
		if strings.Contains(d.Message, "thread 999 is assumed to exist") {
			warned = true
		}
	}
	if !warned {
		t.Errorf("want the assumed-to-exist warning, got %+v", ctx.Diagnostics)
	}
}

// getThread counts against the API-call limit as getChannelOrThread does (limitAPI, 100)
func TestGetThreadCountsAsAnAPICall(t *testing.T) {
	ctx := threadServer(42)
	if _, err := run(t, ctx, `{{range seq 0 101}}{{getThread 77}}{{end}}`); err == nil || !strings.Contains(err.Error(), ErrTooManyAPICalls.Error()) {
		t.Errorf("want the 101st call refused with %v, got %v", ErrTooManyAPICalls, err)
	}
}

// A thread's fields reach a template: .Channel.ThreadMetadata (nil for a text channel), the
// metadata and owner getThread returns, .Guild.Threads (declared threads only, with their
// metadata, never .Guild.Channels) and the channel's permission overwrites.
func TestThreadFields(t *testing.T) {
	ctx := threadServer(42)
	out, err := run(t, ctx, `{{if .Channel.ThreadMetadata}}set{{else}}nil{{end}} `+
		`{{(getThread 77).ThreadMetadata.Locked}} {{(getThread 77).OwnerID}} `+
		`{{len .Guild.Threads}} {{range .Guild.Threads}}{{.ID}}={{.ThreadMetadata.AutoArchiveDuration}}{{end}} `+
		`{{range .Guild.Channels}}[{{.ID}}]{{end}} `+
		`{{len .Channel.PermissionOverwrites}} {{(index .Channel.PermissionOverwrites 0).Deny}}`)
	if want := "nil true 5 1 77=10080 [42] 1 1024"; err != nil || out != want {
		t.Errorf("got %q, %v; want %q", out, err, want)
	}
}

// createThread and createForumPost give the new thread the metadata Discord would: 7 days
// and not invitable by default; invitable counts only for a private thread, the only kind
// Discord has the field for; the archive timestamp is the run's clock, 32 characters as
// Discord writes it. A thread made in a run isn't in .Guild.Threads of that run, since
// .Guild was built before it (vendor replaces c.GS, but the template keeps the old pointer).
func TestCreateThreadMetadata(t *testing.T) {
	// one creation per run: create_thread allows one (limitCreateThread), so each case
	// gets its own server
	cases := []struct{ src, out string }{
		{`{{$a := createThread 42 0 "defaults"}}{{$a.ThreadMetadata.AutoArchiveDuration}} {{$a.ThreadMetadata.Invitable}} {{$a.OwnerID}} {{len $a.ThreadMetadata.ArchiveTimestamp}}`,
			"10080 false 1234567890 32"},
		{`{{$b := createThread 42 0 "private" true 60 true}}{{$b.Type}} {{$b.ThreadMetadata.AutoArchiveDuration}} {{$b.ThreadMetadata.Invitable}}`,
			"12 60 true"},
		{`{{$c := createThread 42 0 "public" false 1440 true}}{{$c.ThreadMetadata.AutoArchiveDuration}} {{$c.ThreadMetadata.Invitable}}`,
			"1440 false"},
		{`{{$p := createForumPost 43 "post" "first"}}{{if $p.ThreadMetadata}}{{$p.ThreadMetadata.Archived}} {{$p.ThreadMetadata.AutoArchiveDuration}} {{len $p.ThreadMetadata.ArchiveTimestamp}}{{else}}nil{{end}}`,
			"false 0 32"},
		{`{{$x := createThread 42 0 "later"}}{{len .Guild.Threads}}`, "1"},
	}
	for _, c := range cases {
		ctx := threadServer(42)
		ctx.Channels[43] = "Forum"
		ctx.ChannelOrder = append(ctx.ChannelOrder, 43)
		ctx.ChannelDetails[43] = types.CtxChannel{ID: 43, Name: "Forum", Type: channelTypeForum}
		out, err := run(t, ctx, c.src)
		if err != nil || out != c.out {
			t.Errorf("%s: got %q, %v; want %q", c.src, out, err, c.out)
		}
	}
}
