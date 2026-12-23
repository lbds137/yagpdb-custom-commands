package runtime

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// Behaviors that come from running on YAGPDB's own template package and functions, or
// from modeling its database the way it serializes values.

func TestFidelityOutputs(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"dbGet returns sdicts as pointers, like msgpack decoding",
			`{{dbSet 0 "d" (sdict "a" 1)}}{{kindOf (dbGet 0 "d").Value}} {{kindOf (dbGet 0 "d").Value true}}`, "ptr map"},
		{"changing a value read with dbGet doesn't reach the database",
			`{{dbSet 0 "d" (sdict "a" 1)}}{{$v := (dbGet 0 "d").Value}}{{$v.Set "a" 2}}{{(dbGet 0 "d").Value.Get "a"}}`, "1"},
		{"changing a dict after dbSet doesn't reach the database",
			`{{$s := sdict "a" 1}}{{dbSet 0 "d" $s}}{{$s.Set "a" 2}}{{(dbGet 0 "d").Value.Get "a"}}`, "1"},
		{"a value read, changed and stored again is saved",
			`{{dbSet 0 "d" (sdict "a" 1)}}{{$v := (dbGet 0 "d").Value}}{{$v.Set "a" 3}}{{dbSet 0 "d" $v}}{{(dbGet 0 "d").Value.Get "a"}}`, "3"},
		{"nested dicts come back as pointers too",
			`{{dbSet 0 "d" (sdict "in" (sdict "x" 1))}}{{kindOf ((dbGet 0 "d").Value.Get "in")}}`, "ptr"},
		{"try catches an error returned by a function, with the error as dot",
			`{{try}}{{index (cslice) 5}}{{catch}}caught: {{.Error}}{{end}}`, "caught: index out of range: 5"}, // the function's own error, unprefixed
		{"while loops and break",
			`{{$i := 0}}{{while lt $i 10}}{{$i = add $i 1}}{{if eq $i 3}}{{break}}{{end}}{{end}}{{$i}}`, "3"},
		{"return from execTemplate",
			`{{define "sq"}}{{return (mult . .)}}{{end}}{{execTemplate "sq" 7}}`, "49"},
		{"in takes the list first",
			`{{in (cslice 1 2) 2}} {{in (cslice 1 2) 3}}`, "true false"},
		{"title lowercases the rest of each word (x/text cases)",
			`{{title "hELLO wORLD"}}`, "Hello World"},
		{"mod returns a float, as in YAGPDB",
			`{{kindOf (mod 7 2)}}`, "float64"},
		{"messages have discordgo's Link",
			`{{.Message.Link}}`, "https://discord.com/channels/1/123456789/234567890"},
		{"the guild has an owner who is a member (the triggering user by default)",
			`{{(userArg .Guild.OwnerID).Mention}}`, "<@987654321>"},
		{"%T gives YAGPDB's type names, which commands compare against",
			`{{dbSet 0 "d" (sdict "a" 1)}}{{printf "%T %T %T" (dbGet 0 "d").Value (dict 1 2) (cslice)}}`, "*templates.SDict templates.Dict templates.Slice"},
		{"a user prints as username#discriminator (discordgo's User.String)",
			`{{.User}} {{.User.String}}`, "TestUser#0001 TestUser#0001"},
		{"the default avatar is discriminator % 5, and a size is added only when given",
			`{{.User.AvatarURL "64"}} {{.User.AvatarURL ""}}`, "https://cdn.discordapp.com/embed/avatars/1.png?size=64 https://cdn.discordapp.com/embed/avatars/1.png"},
		{"and evaluates every argument",
			`{{$x := sdict}}{{if and false ($x.Set "k" 1)}}{{end}}{{$x.HasKey "k"}}`, "true"},
	}
	for _, c := range cases {
		out, err := run(t, newCtx(false, true), c.src)
		if err != nil || strings.TrimSpace(out) != c.want {
			t.Errorf("%s:\n  src:  %s\n  out:  %q\n  err:  %v\n  want: %q", c.name, c.src, out, err, c.want)
		}
	}
}

func TestFidelityErrors(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"eq across int and float is an error",
			`{{eq 1 1.0}}`, "incompatible types for comparison"},
		{"an 11th distinct regex is refused",
			`{{range seq 0 11}}{{reFind (print "a" .) "a1"}}{{end}}`, "too many unique regular expressions"},
		{"seq is capped at 10000",
			`{{seq 0 10001}}`, "sequence max length is 10000"},
		{"complexMessage rejects unknown keys",
			`{{complexMessage "contnet" "hi"}}`, `invalid key "contnet" passed to send message builder.`},
		{"sdict.HasKey takes a string",
			`{{(sdict "1" 1).HasKey 1}}`, "expected string; found 1"},
	}
	for _, c := range cases {
		_, err := run(t, newCtx(false, true), c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s:\n  src:  %s\n  err:  %v\n  want: %q", c.name, c.src, err, c.want)
		}
	}
}

func TestLimitErrorsAreCatchable(t *testing.T) {
	out, err := run(t, newCtx(true, false), `{{try}}{{range seq 0 11}}{{$e := dbGet 0 "k"}}{{end}}{{catch}}caught{{end}}`)
	if err != nil || strings.TrimSpace(out) != "caught" {
		t.Errorf("YAGPDB's limit errors can be caught: out=%q err=%v", out, err)
	}
}

func TestOperationLimit(t *testing.T) {
	src := `{{range seq 0 1100}}{{range seq 0 1000}}{{end}}{{end}}done`

	ctx := newCtx(true, false)
	if _, err := run(t, ctx, src); err == nil || !strings.Contains(err.Error(), "exceeded max operations") {
		t.Errorf("strict, free: want the operation limit error, got %v", err)
	}

	ctx = newCtx(false, false)
	out, err := run(t, ctx, src)
	if err != nil || !strings.HasSuffix(out, "done") {
		t.Fatalf("permissive: out=%q err=%v", out, err)
	}
	if w := kinds(ctx, KindLimit); len(w) != 1 || !strings.Contains(w[0], "1000000 operations") {
		t.Errorf("permissive: want one operation warning, got %q", w)
	}

	if _, err := run(t, newCtx(true, true), src); err != nil {
		t.Errorf("premium allows 2.5M operations: %v", err)
	}
}

func TestComplexMessageSplitsContentAndEmbed(t *testing.T) {
	ctx := newCtx(false, true)
	if _, err := run(t, ctx, `{{sendMessage nil (complexMessage "content" "hi" "embed" (cembed "title" "T") "file" "data" "filename" "log")}}`); err != nil {
		t.Fatal(err)
	}
	m := ctx.SentMessages[0]
	if m.Content != "hi" {
		t.Errorf("content = %q", m.Content)
	}
	if len(m.Embeds) != 1 {
		t.Fatalf("embeds = %#v", m.Embeds)
	}
	if m.Embeds[0].Title != "T" {
		t.Errorf("embed = %#v", m.Embeds[0])
	}
	if len(ctx.FileUploads) != 1 || ctx.FileUploads[0].Filename != "log.txt" || ctx.FileUploads[0].Content != "data" {
		t.Errorf("file = %+v", ctx.FileUploads)
	}
}

func TestSendingTwoEmbedsRecordsBoth(t *testing.T) {
	ctx := newCtx(false, true)
	src := `{{sendMessage nil (complexMessage "embed" (cslice (cembed "title" "T1") (cembed "title" "T2")))}}`
	if _, err := run(t, ctx, src); err != nil {
		t.Fatal(err)
	}
	embeds := ctx.SentMessages[0].Embeds
	if len(embeds) != 2 {
		t.Fatalf("embeds = %#v", embeds)
	}
	if embeds[0].Title != "T1" {
		t.Errorf("embeds[0] = %#v", embeds[0])
	}
	if embeds[1].Title != "T2" {
		t.Errorf("embeds[1] = %#v", embeds[1])
	}
}

func TestEditingToTwoEmbedsRecordsBoth(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.Messages = []types.CtxMessage{{ID: 7, ChannelID: ctx.ChannelID, Author: botUser}}
	src := `{{editMessage nil 7 (complexMessageEdit "embed" (cslice (cembed "title" "T1") (cembed "title" "T2")))}}`
	if _, err := run(t, ctx, src); err != nil {
		t.Fatal(err)
	}
	if len(ctx.EditedMessages) != 1 {
		t.Fatalf("edited messages = %#v", ctx.EditedMessages)
	}
	embeds := ctx.EditedMessages[0].Embeds
	if len(embeds) != 2 {
		t.Fatalf("embeds = %#v", embeds)
	}
	if embeds[0].Title != "T1" {
		t.Errorf("embeds[0] = %#v", embeds[0])
	}
	if embeds[1].Title != "T2" {
		t.Errorf("embeds[1] = %#v", embeds[1])
	}
}

func TestLoopCheckSeesWhile(t *testing.T) {
	ctx := newCtx(false, true)
	src := "{{$i := 0}}\n{{while lt $i (toInt (dbGet 0 \"max\"))}}{{$i = add $i 1}}{{end}}"
	if _, err := run(t, ctx, src); err != nil {
		t.Fatal(err)
	}
	if w := kinds(ctx, KindLoopDB); len(w) != 1 || !strings.Contains(w[0], "line 2: dbGet inside a loop") {
		t.Errorf("a db call in a while condition runs every iteration: %q", w)
	}
}

func TestRunawayLoopsStopOutsideStrictMode(t *testing.T) {
	for _, src := range []string{
		`{{$i := 0}}{{while lt $i 5}}{{end}}`, // no output: stopped by the operation cap
		`{{while true}}xxxxxxxxxx{{end}}`,     // output: stopped by the output cap
	} {
		done := make(chan error, 1)
		go func() { _, err := run(t, newCtx(false, true), src); done <- err }()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: a runaway loop should end with an error", src)
			}
		case <-time.After(20 * time.Second):
			t.Fatalf("%s: still running after 20s", src)
		}
	}
}

func TestStoredValuesComeBackAsMsgpackTypes(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"nested ints are int64",
			`{{dbSet 0 "s" (sdict "n" 5)}}{{kindOf ((dbGet 0 "s").Value.Get "n")}}`, "int64"},
		{"dict int keys become int64, so an int literal misses",
			`{{dbSet 0 "d" (dict 1 "one")}}{{index (dbGet 0 "d").Value 1}}`, "<no value>"},
		{"a map from jsonToSdict's contents stays a plain map",
			`{{dbSet 0 "j" (jsonToSdict "{\"a\":{\"b\":1}}")}}{{kindOf ((dbGet 0 "j").Value.Get "a")}}`, "map"},
		{"durations come back as int64",
			`{{dbSet 0 "t" (sdict "d" (toDuration "1h"))}}{{kindOf ((dbGet 0 "t").Value.Get "d")}}`, "int64"},
	}
	for _, c := range cases {
		out, err := run(t, newCtx(false, true), c.src)
		if err != nil || strings.TrimSpace(out) != c.want {
			t.Errorf("%s:\n  out: %q err: %v\n  want: %q", c.name, out, err, c.want)
		}
	}
}

func TestEmbedsAreValidatedLikeDiscord(t *testing.T) {
	for _, src := range []string{
		`{{cembed "description" 5}}`,
		`{{cembed "color" "red"}}`,
		`{{cembed "fields" (cslice (sdict "name" "n" "value" 3))}}`,
		`{{complexMessage "embed" (sdict "title" 1)}}`,
		`{{complexMessage "channel" 1}}`, // only valid inside "forward"
	} {
		if _, err := run(t, newCtx(false, true), src); err == nil {
			t.Errorf("%s: want an error, as in YAGPDB", src)
		}
	}
	if _, err := run(t, newCtx(false, true), `{{complexMessage (sdict "content" "hi" "is_components_v2" false)}}`); err != nil {
		t.Errorf("one sdict and is_components_v2 are accepted: %v", err)
	}
}

func TestEmbedIsACopyOfTheDict(t *testing.T) {
	ctx := newCtx(false, true)
	if _, err := run(t, ctx, `{{$e := sdict "title" "first"}}{{sendMessage nil (cembed $e)}}{{$e.Set "title" "second"}}{{sendMessage nil (cembed $e)}}`); err != nil {
		t.Fatal(err)
	}
	if got := ctx.SentMessages[0].Embeds[0].Title; got != "first" {
		t.Errorf("the first message changed with the dict: %v", got)
	}
}

func TestMessageContentUsesYAGPDBToString(t *testing.T) {
	ctx := newCtx(false, true)
	if _, err := run(t, ctx, `{{sendMessage nil 1.5}}{{sendMessage nil true}}{{sendMessage nil (sdict "a" 1)}}`); err != nil {
		t.Fatal(err)
	}
	got := []string{ctx.SentMessages[0].Content, ctx.SentMessages[1].Content, ctx.SentMessages[2].Content}
	if got[0] != "1.5E+00" || got[1] != "" || got[2] != "" || len(ctx.SentMessages[2].Embeds) != 0 {
		t.Errorf("contents = %q (a plain sdict is not an embed)", got)
	}
}

func TestSentMessagesCanBeFetched(t *testing.T) {
	ctx := newCtx(false, true)
	src := `{{$a := sendMessageRetID nil "first"}}{{$b := sendMessageRetID 42 (cembed "title" "T")}}` +
		`{{ne $a $b}} {{(getMessage nil $a).Content}} {{(getMessage 42 $b).Author.Bot}} ` +
		`{{len (getMessage 42 $b).Embeds}} {{(getMessage 42 $b).Link}}` +
		`{{if getMessage nil $b}} (nil is the current channel, not 42){{end}}`
	out, err := run(t, ctx, src)
	if err != nil {
		t.Fatal(err)
	}
	want := "true first true 1 https://discord.com/channels/1/42/1100000000000000002"
	if strings.TrimSpace(out) != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	if out, _ := run(t, newCtx(false, true), `{{sendDM "hi"}}{{if getMessage nil 1100000000000000001}}found{{end}}`); out != "" {
		t.Errorf("a DM isn't a server message: %q", out)
	}
}

func TestSentMessageIDsAreUniqueAcrossExecCC(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{sendMessage nil (print "from child, owner " .Guild.OwnerID)}}`)
	ctx := newCtx(false, true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	ctx.OwnerID = 55
	out, err := run(t, ctx, `{{$a := sendMessageRetID nil "a"}}{{execCC 7 nil 0 (sdict)}}`+
		`{{$b := sendMessageRetID nil "b"}}{{sub $b $a}} {{(getMessage nil $b).Content}}`)
	if err != nil {
		t.Fatal(err)
	}
	// the child's message took the ID between them
	if strings.TrimSpace(out) != "2 b" {
		t.Errorf("out = %q", out)
	}
	if got := ctx.SentMessages[1].Content; got != "from child, owner 55" {
		t.Errorf("the child sees the same guild owner: %q", got)
	}
}

func TestParseArgsOnlyParsesMessageTriggers(t *testing.T) {
	dir := t.TempDir()
	// Like gematria: parseArgs for the trigger, .ExecData when another command runs it
	writeFile(t, dir+"/child.gohtml", `{{$a := parseArgs 1 "Usage: [text]" (carg "string" "text")}}`+
		`{{sendMessage nil (or .ExecData.Text ($a.Get 0))}}`)
	ctx := newCtx(false, true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if err := ctx.SetTriggerMessage(Trigger{Type: "Command", Text: "t"}, `-t "two words" more`); err != nil {
		t.Fatal(err)
	}
	out, err := run(t, ctx, `{{(parseArgs 1 "" (carg "string" "s")).Get 0}}|{{.StrippedMsg}}{{execCC 7 nil 0 (sdict "Text" "from exec data")}}`)
	if err != nil {
		t.Fatal(err)
	}
	// the last argument takes the rest of the message, quotes and all, as in dcmd
	if out != `"two words" more|"two words" more` {
		t.Errorf("out = %q", out)
	}
	if len(kinds(ctx, KindExecCC)) != 0 || len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "from exec data" {
		t.Errorf("the execCC run parses nothing and fails nothing: %q %+v", ctx.Diagnostics, ctx.SentMessages)
	}
}

func TestMembersHaveNicksAndJoinTimes(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.Username = "Me"
	ctx.MemberNicks = map[int64]string{ctx.UserID: "My Nick", 5: "Five"}
	ctx.MemberJoinedAgo = map[int64]time.Duration{5: 12 * time.Hour}
	out, err := run(t, ctx, `{{.Member.Nick}}|{{(getMember .User.ID).User.Username}}|`+
		`{{(getMember 5).Nick}}|{{toInt (currentTime.Sub (getMember 5).JoinedAt.Parse).Hours}}|`+
		`{{toInt (currentTime.Sub .Member.JoinedAt.Parse).Hours}}|{{printf "%T" .Member.JoinedAt}}`)
	if err != nil {
		t.Fatal(err)
	}
	// Without a join time a member joined 30 days (720 hours) ago; JoinedAt is a string, as in discordgo
	if want := "My Nick|Me|Five|12|720|discordgo.Timestamp"; out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestJoinedAtLooksLikeDiscords(t *testing.T) {
	ts := types.NewTimestamp(time.Date(2021, 1, 2, 3, 4, 5, 120000000, time.FixedZone("x", 3600)))
	if ts != "2021-01-02T02:04:05.120000+00:00" {
		t.Errorf("got %s", ts)
	}
	if parsed, err := ts.Parse(); err != nil || parsed.Hour() != 2 {
		t.Errorf("Parse: %v, %v", parsed, err)
	}
}

func TestExecCCChildSeesMemberData(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{sendMessage nil (print (getMember 5).Nick "|" (toInt (currentTime.Sub (getMember 5).JoinedAt.Parse).Hours))}}`)
	ctx := newCtx(false, true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	ctx.MemberNicks = map[int64]string{5: "Five"}
	ctx.MemberJoinedAgo = map[int64]time.Duration{5: 3 * time.Hour}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "Five|3" {
		t.Errorf("sent %+v", ctx.SentMessages)
	}
}

// Avatars are the hashes a test gives: every mock user built from one carries it, an animated
// one ("a_") is a .gif, and a user without one has YAGPDB's default avatar
func TestUserAvatars(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.Username = "Me"
	ctx.Avatars = map[int64]string{ctx.UserID: "abc", 5: "a_def"}
	out, err := run(t, ctx, `{{.User.AvatarURL "64"}}|{{(getMember 5).User.AvatarURL ""}}|`+
		`{{(userArg 5).AvatarURL ""}}|{{.Message.Author.AvatarURL ""}}|{{(userArg 6).AvatarURL ""}}`)
	if err != nil {
		t.Fatal(err)
	}
	own := fmt.Sprintf("https://cdn.discordapp.com/avatars/%d/abc.png", ctx.UserID)
	animated := "https://cdn.discordapp.com/avatars/5/a_def.gif"
	defaultAvatar := "https://cdn.discordapp.com/embed/avatars/0.png"
	if want := strings.Join([]string{own + "?size=64", animated, animated, own, defaultAvatar}, "|"); out != want {
		t.Errorf("got %q, want %q", out, want)
	}
}

func TestDiscordFreeStandardFunctions(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.AvailableRoles = map[int64]types.CtxRole{
		1: {ID: 1, Position: 5}, 2: {ID: 2, Position: 3}, 3: {ID: 3, Position: 3},
	}
	cases := []struct{ src, want string }{
		// Discord's documented example snowflake, created 2016-04-30 11:18:25.796 UTC
		{`{{(snowflakeToTime 175928847299117063).Format "2006-01-02 15:04:05.000"}}`, "2016-04-30 11:18:25.000"},
		{`{{humanizeDurationHours (toDuration "25h30m")}}`, "1 day and 1 hour"},
		{`{{humanizeDurationSeconds (toDuration "1h2m3s")}}`, "1 hour 2 minutes and 3 seconds"},
		{`{{humanizeDurationMinutes 0}}`, "less than 1 minute"},
		{`{{humanizeTimeSinceDays (currentTime.AddDate 0 0 -2)}}`, "2 days"},
		{`{{sanitizeText "Ĥéĺĺó"}}`, "Hello"},
		// YAGPDB unescapes the path way: a + stays a plus, only %20 is a space
		{`{{sanitizeText "a+b%20c"}}`, "a+b c"},
		{`{{roleAbove (getRole 1) (getRole 2)}} {{roleAbove (getRole 2) (getRole 3)}} {{roleAbove (getRole 3) (getRole 2)}} {{roleAbove (getRole 2) (getRole 2)}}`, "true true false false"},
		{`{{gt (len adjective) 0}} {{gt (len noun) 0}} {{gt (len verb) 0}}`, "true true true"},
	}
	for _, c := range cases {
		out, err := run(t, ctx, c.src)
		if err != nil || out != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.src, out, err, c.want)
		}
	}
}

// TestStoredDiscordObjectsReadBackAsMaps pins that a stored Discord object or embed reads
// back through the msgpack round trip as a map of its fields, as YAGPDB's dbGet gives it.
func TestStoredDiscordObjectsReadBackAsMaps(t *testing.T) {
	cases := []struct {
		name, src, want string
		nick            string
	}{
		{name: "a stored member is a map", want: "map[string]interface {}",
			src: `{{dbSet 0 "m" .Member}}{{printf "%T" (dbGet 0 "m").Value}}`},
		{name: "a stored member's fields read by name", nick: "My Nick", want: "My Nick",
			src: `{{dbSet 0 "m" .Member}}{{(dbGet 0 "m").Value.Nick}}`},
		{name: "a stored member's user is nested", want: "TestUser",
			src: `{{dbSet 0 "m" .Member}}{{(dbGet 0 "m").Value.User.Username}}`},
		{name: "a stored embed reads its title", want: "T",
			src: `{{dbSet 0 "e" (cembed "title" "T")}}{{(dbGet 0 "e").Value.Title}}`},
		{name: "a stored entry keeps its key", want: "a",
			src: `{{dbSet 0 "a" 1}}{{dbSet 0 "b" (dbGet 0 "a")}}{{(dbGet 0 "b").Value.Key}}`},
		{name: "dbGet is a pointer to an entry", want: "*customcommands.LightDBEntry",
			src: `{{dbSet 0 "a" 1}}{{printf "%T" (dbGet 0 "a")}}`},
		{name: "dbGetPattern is a list of pointers to entries", want: "[]*customcommands.LightDBEntry",
			src: `{{dbSet 0 "a" 1}}{{printf "%T" (dbGetPattern 0 "%" 10 0)}}`},
	}
	for _, c := range cases {
		ctx := newCtx(false, true)
		ctx.MemberNicks = map[int64]string{ctx.UserID: c.nick}
		out, err := run(t, ctx, c.src)
		if err != nil || strings.TrimSpace(out) != c.want {
			t.Errorf("%s:\n  src:  %s\n  out:  %q\n  err:  %v\n  want: %q", c.name, c.src, out, err, c.want)
		}
	}
}

// TestValueThatCantBeReadBack pins a value over YAGPDB's 100000-byte limit: the first 100000
// bytes are stored, which cut the msgpack string short, so reading it fails as YAGPDB's
// dbGet does, and dbCount still counts the row.
func TestValueThatCantBeReadBack(t *testing.T) {
	// 99990 characters and 20 spaces: the 10 spaces past 100000 bytes are dropped
	const cut = `{{dbSet 0 "cut" (printf "%s%20s" (printf "%099990d" 1) "")}}`
	cases := []struct {
		name, src, want string
	}{
		{"dbGet fails with unexpected EOF", cut + `{{dbGet 0 "cut"}}`, "unexpected EOF"},
		{"try catches the failed read", cut + `{{try}}{{(dbGet 0 "cut").Value}}{{catch}}caught{{end}}`, "caught"},
		{"dbCount counts it", cut + `{{dbCount}}`, "1"},
		{"dbGetPattern skips it, keeping the good entry",
			cut + `{{dbSet 0 "good" "g"}}{{range dbGetPattern 0 "%" 10 0}}{{.Key}} {{end}}`, "good"},
		{"with amount 1 and the bad entry first, dbGetPattern returns none",
			cut + `{{dbSet 0 "good" "g"}}{{len (dbGetPattern 0 "%" 1 0)}}`, "0"},
	}
	for _, c := range cases {
		out, err := run(t, newCtx(false, true), c.src)
		if c.want == "unexpected EOF" {
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s: err %v, want %q; out %q", c.name, err, c.want, out)
			}
			continue
		}
		if err != nil || strings.TrimSpace(out) != c.want {
			t.Errorf("%s:\n  out:  %q\n  err:  %v\n  want: %q", c.name, out, err, c.want)
		}
	}
}

// TestPatternEntriesHaveTheirUsers pins how dbGetPattern, dbTopEntries and dbGet fill in an
// entry's User: a 16-digit ID that is a member gets the member's user, one that isn't gets
// its ID only, and with one ID to fetch every entry of the result gets that user (YAGPDB's
// fast path, which keeps the quirk).
func TestPatternEntriesHaveTheirUsers(t *testing.T) {
	const long1, long2 = "1234567890123456", "2345678901234567"
	cases := []struct {
		name    string
		members []int64
		src     string
		want    string
	}{
		{"a long member's user has its username", []int64{1234567890123456},
			`{{dbSet 1234567890123456 "k" 1}}{{(index (dbTopEntries "k" 10 0) 0).User.Username}}`,
			"MockUser"},
		{"a long ID that isn't a member has only its ID", []int64{},
			`{{dbSet ` + long2 + ` "k" 1}}{{(index (dbTopEntries "k" 10 0) 0).User.ID}}|` +
				`{{(index (dbTopEntries "k" 10 0) 0).User.Username}}`,
			long2 + "|"},
		{"two long IDs, one a member: one name and one bare ID", []int64{1234567890123456},
			`{{dbSet ` + long1 + ` "k" 1}}{{dbSet ` + long2 + ` "k" 2}}` +
				`{{range dbTopEntries "k" 10 0}}{{.User.ID}}={{.User.Username}};{{end}}`,
			long2 + "=;" + long1 + "=MockUser;"},
		{"one long member gives user 5's entry the member too (the fast path)",
			[]int64{1234567890123456},
			`{{dbSet ` + long1 + ` "k" 1}}{{dbSet 5 "k" 2}}` +
				`{{range dbTopEntries "k" 10 0}}{{.UserID}}:{{.User.ID}}:{{.User.Username}};{{end}}`,
			"5:" + long1 + ":MockUser;" + long1 + ":" + long1 + ":MockUser;"},
		{"dbGet's user has only the ID", []int64{1234567890123456},
			`{{dbSet ` + long1 + ` "k" 1}}{{(dbGet ` + long1 + ` "k").User.Username}}|` +
				`{{(dbGet ` + long1 + ` "k").User.ID}}`,
			"|" + long1},
	}
	for _, c := range cases {
		ctx := newCtx(false, true)
		ctx.Members = c.members
		out, err := run(t, ctx, c.src)
		if err != nil || strings.TrimSpace(out) != c.want {
			t.Errorf("%s:\n  out:  %q\n  err:  %v\n  want: %q", c.name, out, err, c.want)
		}
	}
}
