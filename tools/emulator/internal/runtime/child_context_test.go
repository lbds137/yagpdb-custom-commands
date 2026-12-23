package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/schema"
	"github.com/lbds137/shamash/tools/emulator/internal/state"
	"github.com/lbds137/shamash/tools/emulator/internal/types"
	yagstd "github.com/lbds137/shamash/tools/emulator/internal/yagstd"
)

// An execCC child runs in its caller's server: a channel the bot can't send to refuses the
// child's send too, as YAGPDB's child (the caller's guild set) would be refused
func TestExecCCChildCannotSend(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{sendMessage 42 "x"}}`)
	ctx := channelCtx()
	ctx.ChannelsCannotSend = map[int64]bool{42: true}
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	if n := sentOutside(ctx, ctx.ChannelID); n != 0 {
		t.Errorf("the child sent to the channel the bot can't send in: %+v", ctx.SentMessages)
	}
	warns := kinds(ctx, KindExecCC)
	if len(warns) != 1 || !strings.Contains(warns[0], "Missing Permissions") {
		t.Errorf("execCC warnings %q; want one naming Missing Permissions", warns)
	}
}

// A child's permission overwrites are the caller's channel's, as YAGPDB's are
func TestExecCCChildPermissionOverwrites(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{sendMessage nil (str (getTargetPermissionsIn 102 10))}}`)
	ctx := permCtx()
	ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{10: {{ID: 1,
		Type: types.PermissionOverwriteTypeRole, Deny: permViewChannel}}}
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "0" {
		t.Errorf("child's permissions: sent %+v; want one message %q", ctx.SentMessages, "0")
	}
}

// A child's thread takes the next ID after its caller's, so the two never share one
func TestExecCCChildThreadIDs(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{$b := createThread 78 0 "childs"}}`+
		`{{sendMessage nil (print $b.ID " " (getChannelOrThread "callers").ID)}}`)
	ctx := forumCtx(true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	out, err := run(t, ctx, `{{$a := createThread 78 0 "callers"}}`+
		`{{execCC 7 nil 0 nil}}{{(getChannelOrThread $a.ID).Name}}`)
	if err != nil || out != "callers" {
		t.Errorf("caller's thread: got %q, %v; want %q", out, err, "callers")
	}
	want := fmt.Sprintf("%d %d", firstThreadID+1, firstThreadID)
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != want {
		t.Errorf("child's message: sent %+v; want %q", ctx.SentMessages, want)
	}
}

// A thread the child creates is the child's: the caller can't resolve it, and it isn't added
// to the caller's threads
func TestExecCCChildThreadStaysTheChilds(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{$b := createThread 78 0 "childs"}}`)
	ctx := forumCtx(true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	src := fmt.Sprintf(`{{execCC 7 nil 0 nil}}{{getChannelOrThread %d}}`, firstThreadID)
	out, err := run(t, ctx, src)
	if err != nil || out != "<nil>" {
		t.Errorf("caller resolved the child's thread: got %q, %v; want <nil>", out, err)
	}
	if _, ok := ctx.Threads[firstThreadID]; ok {
		t.Errorf("the child's thread is in the caller's Threads: %v", ctx.Threads)
	}
	if slices.Contains(ctx.ThreadOrder, firstThreadID) {
		t.Errorf("the child's thread is in the caller's ThreadOrder: %v", ctx.ThreadOrder)
	}
	if _, ok := ctx.ChannelDetails[firstThreadID]; ok {
		t.Errorf("the child's thread is in the caller's ChannelDetails")
	}
}

// A post a child makes is in the forum posts the caller sees, as the run's own posts are
func TestExecCCChildForumPost(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{$p := createForumPost 77 "t" "hello"}}`)
	ctx := forumCtx(true)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	if !ctx.forumPosts[firstThreadID] {
		t.Errorf("the child's forum post isn't in the caller's forumPosts: %v", ctx.forumPosts)
	}
}

// A grandchild reads its template from the TemplateRoot the caller's run was given
func TestExecCCGrandchildReadsTemplateRoot(t *testing.T) {
	base, root := t.TempDir(), t.TempDir()
	for name, dir := range map[string]string{"base": base, "root": root} {
		if err := os.MkdirAll(filepath.Join(dir, "commands", "x"), 0o755); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(dir, "commands", "x", "child.gohtml"), `{{execCC 8 nil 0 nil}}`)
		writeFile(t, filepath.Join(dir, "commands", "x", "grandchild.gohtml"),
			`{{sendMessage nil "`+name+`"}}`)
	}
	ctx := newCtx(false, true)
	ctx.TemplateBaseDir = base
	ctx.TemplateRoot = root
	ctx.CommandIDMap = map[int64]string{7: "commands/x/child.gohtml", 8: "commands/x/grandchild.gohtml"}
	if _, err := run(t, ctx, `{{execCC 7 nil 0 nil}}`); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 1 || ctx.SentMessages[0].Content != "root" {
		t.Errorf("grandchild sent %+v; want one message %q", ctx.SentMessages, "root")
	}
}

// editMessageNoEscape's refusals name it, as editMessage's name editMessage
func TestEditMessageNoEscapeNamesItself(t *testing.T) {
	warnings := func(src string) string {
		ctx := newCtx(false, true)
		if _, err := run(t, ctx, src); err != nil {
			t.Fatal(err)
		}
		var msgs []string
		for _, d := range ctx.Diagnostics {
			msgs = append(msgs, d.Message)
		}
		return strings.Join(msgs, "\n")
	}
	if w := warnings(`{{editMessageNoEscape nil 5 "x"}}`); !strings.Contains(w, "editMessageNoEscape: Discord refuses") {
		t.Errorf("editMessageNoEscape's warning doesn't name it: %q", w)
	}
	w := warnings(`{{editMessage nil 5 "x"}}`)
	if !strings.Contains(w, "editMessage: Discord refuses") || strings.Contains(w, "NoEscape") {
		t.Errorf("editMessage's warning: %q", w)
	}
}

// Every ExecutionContext field is decided: a child takes it (childContext copies it, listed in
// inherited) or it is the child's own, with the reason in own. A field in neither list fails,
// and so does one in both or a name that is no field. The test can't tell a shared map from
// a copied one: TestExecCCChildThreadStaysTheChilds covers that.
func TestChildContextCoversEveryField(t *testing.T) {
	inherited := []string{
		"GuildID", "GuildName", "GuildIcon", "OwnerID", "BotCannotMentionEveryone", "Prefix",
		"UserID", "Username", "Discriminator", "UserRoles", "MessageContent",
		"IsPremium", "Strict", "DB", "Schema", "StartTime", "Clock", "Random", "timeSlept",
		"Messages", "sentIDs", "createdThreads", "Members", "MemberRoles", "MemberNicks",
		"Avatars", "MemberJoinedAgo", "NoMember", "Interaction", "deferMode", "forumPosts", "PinsFull",
		"AvailableRoles", "Channels", "ChannelOrder", "ChannelDetails", "ChannelOverwrites",
		"ChannelsCannotSend", "Threads", "ThreadOrder", "CommandIDMap", "CommandStatus",
		"ExecResponses", "ExecErrors", "MaxExecCCDepth", "TemplateBaseDir", "TemplateRoot",
		"scheduled", "channelEditCooldowns", "ThreadsHumanSilent",
	}
	const trigger = "the trigger's data: a child only inherits .Message and .Interaction"
	const response = "the run's own response: a child's output is its own"
	const merged = "side effect: merged back by execCC"
	own := map[string]string{
		"ChannelID":             "the channel execCC runs the child in",
		"ChannelName":           "the child's channel's name, read for that channel",
		"CCID":                  "the command execCC runs, which names the child's template",
		"ExecCCDepth":           "derived from the call: one level below the caller",
		"SourceName":            "derived from the call: the command_map name of the child",
		"ExecData":              "the data the caller passed to execCC",
		"InheritedMessage":      "derived from the call: the caller's trigger message (triggerMsg)",
		"inheritedFromReaction": "derived from the call: whether the caller's message was a reaction's",
		"Counters":              "a new run's own limits: execCC starts with its own counters",
		"warned":                "a new run's own limit warnings",
		"secondsSlept":          "a new run's own limits: a child starts its sleep count at 0",
		"NoMessage":             "a scheduled run's flag; a child's blank .Message comes from InheritedMessage",
		"MessageID":             trigger,
		"Args":                  trigger,
		"CmdArgs":               trigger,
		"StrippedMsg":           trigger,
		"Cmd":                   trigger,
		"triggered":             trigger,
		"Reaction":              trigger,
		"ReactionAdded":         trigger,
		"InteractionDelayed":    trigger,
		"Component":             trigger,
		"Slash":                 trigger,
		"ContextMenu":           trigger,
		"Modal":                 trigger,
		"ephemeralResponse":     response,
		"ResponsePings":         response,
		"mentionEveryone":       response,
		"mentionRoles":          response,
		"delResponse":           response,
		"delResponseDelay":      response,
		"responseReactions":     response,
		"inTry":                 "set by the engine before each function call",
		"SentMessages":          merged,
		"EditedMessages":        merged,
		"RoleChanges":           merged,
		"Deletions":             merged,
		"Reactions":             merged,
		"Pins":                  merged,
		"FileUploads":           merged,
		"Execs":                 merged,
		"InteractionResponses":  merged,
		"ChannelEdits":          merged,
		"Diagnostics":           merged + ", with the child's name on each warning",
	}

	inheritedSet := map[string]bool{}
	for _, name := range inherited {
		inheritedSet[name] = true
	}
	typ := reflect.TypeOf(ExecutionContext{})
	fields := map[string]bool{}
	for i := 0; i < typ.NumField(); i++ {
		name := typ.Field(i).Name
		fields[name] = true
		_, isOwn := own[name]
		switch {
		case inheritedSet[name] && isOwn:
			t.Errorf("ExecutionContext.%s is in both inherited and own: keep it in one", name)
		case !inheritedSet[name] && !isOwn:
			t.Errorf("ExecutionContext.%s is in neither list: add it to childContext and inherited, "+
				"or to own with a reason", name)
		}
	}
	for _, name := range inherited {
		if !fields[name] {
			t.Errorf("inherited names %s, which ExecutionContext has no field of", name)
		}
	}
	for name := range own {
		if !fields[name] {
			t.Errorf("own names %s, which ExecutionContext has no field of", name)
		}
	}

	// Every inherited field is non-zero on a parent that sets it, so a listed field can't pass
	// by being zero on both sides; and the child has it non-zero
	parent := &ExecutionContext{
		GuildID: 1, GuildName: "g", GuildIcon: "i", OwnerID: 2, BotCannotMentionEveryone: true,
		Prefix: "!", UserID: 3, Username: "u", Discriminator: "d", UserRoles: []int64{4},
		MessageContent: "m", IsPremium: true, Strict: true, DB: state.NewMockDB(1),
		Schema: &schema.Schema{}, StartTime: time.Unix(5, 0),
		Clock:  func() time.Time { return time.Unix(6, 0) },
		Random: yagstd.GlobalRandom{}, timeSlept: time.Second,
		Messages: []types.CtxMessage{{ID: 7}}, sentIDs: new(int64), createdThreads: new(int64),
		Members: []int64{8}, MemberRoles: map[int64][]int64{8: {9}},
		MemberNicks: map[int64]string{8: "n"}, Avatars: map[int64]string{8: "a"},
		MemberJoinedAgo: map[int64]time.Duration{8: time.Second},
		NoMember:        true, Interaction: &types.CustomCommandInteraction{}, deferMode: DeferModeUpdate,
		forumPosts: map[int64]bool{10: true}, PinsFull: map[int64]bool{10: true},
		AvailableRoles: map[int64]types.CtxRole{12: {ID: 12}}, Channels: map[int64]string{13: "c"},
		ChannelOrder:       []int64{13},
		ChannelDetails:     map[int64]types.CtxChannel{14: {ID: 14}},
		ChannelOverwrites:  map[int64][]types.PermissionOverwrite{13: {{ID: 1}}},
		ChannelsCannotSend: map[int64]bool{13: true},
		ThreadsHumanSilent: map[int64]bool{15: true},
		Threads:            map[int64]string{15: "t"}, ThreadOrder: []int64{15},
		CommandIDMap: map[int64]string{16: "x"}, CommandStatus: map[int64]string{17: "disabled"},
		ExecResponses: map[string]string{"a": "b"}, ExecErrors: map[string]string{"a": "b"},
		MaxExecCCDepth: 2, TemplateBaseDir: "dir", TemplateRoot: "root",
		scheduled: new([]ScheduledRun),
	}
	child := parent.childContext(7, 42, nil)
	pv, cv := reflect.ValueOf(parent).Elem(), reflect.ValueOf(child).Elem()
	for _, name := range inherited {
		if pv.FieldByName(name).IsZero() {
			t.Errorf("the parent's %s is zero, so this check can't show the child takes it", name)
		}
		if cv.FieldByName(name).IsZero() {
			t.Errorf("childContext leaves %s zero: add it to childContext, or take it out of inherited", name)
		}
	}
}
