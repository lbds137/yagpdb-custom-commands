// Package runtime provides the template execution runtime for the YAGPDB emulator.
package runtime

import (
	"cmp"
	"fmt"
	"math/rand"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/schema"
	"github.com/lbds137/shamash/tools/emulator/internal/state"
	"github.com/lbds137/shamash/tools/emulator/internal/types"
	yagstd "github.com/lbds137/shamash/tools/emulator/internal/yagstd"
)

// SentMessage represents a message that was "sent" during template execution.
type SentMessage struct {
	ID        int64
	ChannelID int64
	Content   string
	Embeds    []*types.MessageEmbed
	// Components are the message's action rows of buttons and menus, as complexMessage
	// built them (custom IDs prefixed and numbered)
	Components []types.TopLevelComponent
	Pings      Pings // who the message notifies
	// SentAfterSeconds is how far the run's clock had moved on from sleep when this
	// message was recorded (whole seconds); 0 for a message an edit produced.
	SentAfterSeconds int
	// Ephemeral is set on an interaction response only the clicker sees
	Ephemeral bool
}

// RoleChange represents a role change that occurred during template execution.
type RoleChange struct {
	UserID int64
	RoleID int64
	Action string        // "add" or "remove"
	Delay  time.Duration // scheduled this far ahead (0 = now)
}

// Deletion is a message deletion a run asked for: deleteTrigger ("trigger"), deleteMessage
// ("message") or deleteResponse ("response"; a top-level response has no MessageID).
type Deletion struct {
	Of        string
	ChannelID int64
	MessageID int64
	Delay     time.Duration // how long after the run asked (0 = at once)
}

func (d Deletion) String() string {
	s := d.Of
	if d.MessageID != 0 {
		s += fmt.Sprintf(" %d", d.MessageID)
	}
	return s + fmt.Sprintf(" in channel %d after %s", d.ChannelID, d.Delay)
}

// FileUpload represents a file that was "uploaded" during template execution.
type FileUpload struct {
	ChannelID int64
	Filename  string
	Content   string
}

// ExecutionContext holds all state for a single template execution.
type ExecutionContext struct {
	// Guild/Server context
	GuildID   int64
	GuildName string
	GuildIcon string // the guild icon hash, as Discord's guild "icon"; "" for none
	OwnerID   int64  // The guild owner; 0 means the triggering user
	// BotCannotMentionEveryone: the bot lacks "Mention @everyone, @here, and All Roles", so
	// only mentionable roles ping and @everyone/@here don't
	BotCannotMentionEveryone bool
	Prefix                   string

	// Channel context
	ChannelID   int64
	ChannelName string

	// User context
	UserID        int64
	Username      string
	Discriminator string
	UserRoles     []int64

	// Message context
	MessageID      int64
	MessageContent string

	// Command arguments, set by SetTriggerMessage; triggered is whether a message ran the command
	Args        []interface{}
	CmdArgs     []interface{}
	StrippedMsg string
	Cmd         string
	triggered   bool

	// SourceName names the template in warnings (usually its file path)
	SourceName string

	// ExecData for execCC calls
	ExecData interface{}
	// NoMessage and NoMember are set for a scheduled (interval or cron) run, which YAGPDB
	// starts with neither: no .Message, and no .User or .Member (.BotUser is always set,
	// member or not). An execCC child of such a run keeps NoMember and gets a blank
	// .Message (see triggerMsg). A None command only runs by execCC, so it always has its
	// caller's message.
	NoMessage bool
	NoMember  bool
	// InheritedMessage is an execCC child's .Message: its caller's triggering message as
	// YAGPDB keeps it (see triggerMsg)
	InheritedMessage *types.CtxMessage
	// inheritedFromReaction: InheritedMessage is a reaction run's, whose author is the
	// reactor, not the message's real author
	inheritedFromReaction bool

	// Messages that exist, for getMessage; Members, if set, are the only users in the server
	Messages []types.CtxMessage
	sentIDs  *int64 // see sentMessageIDs
	// createdThreads counts the threads the run created, createForumPost's and createThread's
	// (nextThreadID); shared with execCC children, as sentIDs is, so no two get one ID
	createdThreads *int64 // see createdThreadCount
	Members        []int64
	// MemberRoles are other members' roles; the triggering user's are UserRoles
	MemberRoles map[int64][]int64
	// MemberNicks and MemberJoinedAgo give members' nicknames and how long before the run
	// they joined, the triggering user's included (default DefaultJoinedAgo)
	MemberNicks     map[int64]string
	MemberJoinedAgo map[int64]time.Duration
	// Avatars are users' avatar hashes, as Discord's user "avatar" ("a_" for an animated one);
	// a user not listed has none, so the default avatar
	Avatars map[int64]string

	// Reaction trigger: set for commands triggered by a reaction
	Reaction      *types.CtxReaction
	ReactionAdded bool

	// Interaction is the interaction the run answers (YAGPDB's CurrentFrame.Interaction):
	// a button or menu click, a slash command, a context menu use or a modal submission;
	// nil for every other run. One pointer is shared with execCC
	// children, as YAGPDB shares it (tmplextensions.go:240-243), so a child's response
	// counts as the interaction's
	Interaction *types.CustomCommandInteraction
	// InteractionDelayed marks the delayed half of a slash command (SetInteractionDelayed):
	// the run's .Message and trigger message are the scheduler's blank slash message
	// (handle_timed.go:102-107) and .Interaction is the inner *Interaction (:114-116)
	InteractionDelayed bool
	// Component is the click's data as the Component handler exposes it (.CustomID, .Cmd,
	// .CmdArgs...); nil for an execCC child, which only inherits .Interaction
	Component *ComponentTrigger
	// Slash is a slash command invocation's data as its handler exposes it (.Options,
	// .SubCommand, .CmdArgs...); nil for an execCC child, as Component
	Slash *SlashTrigger
	// ContextMenu is a context menu use's data as its handler exposes it (.TargetUser,
	// .TargetMember, .Author...); nil for an execCC child, as Component. Such a run has
	// NoMember (the handler passes a nil member)
	ContextMenu *ContextMenuTrigger
	// Modal is a modal submission's data as the Modal handler exposes it (.CustomID,
	// .Values, .ModalValues...); nil for an execCC child, as Component
	Modal *ModalTrigger
	// deferMode is the command's header Defer mode, applied before the run
	deferMode DeferMode
	// ephemeralResponse is ephemeralResponse's flag (CurrentFrame.EphemeralResponse): the
	// output's response is visible to the clicker only
	ephemeralResponse bool

	// Premium mode
	IsPremium bool

	// Strict makes YAGPDB's execution limits fail the run, as they would in production;
	// the error has YAGPDB's text and the emulator's explanation is a warning. Without
	// it, a breached limit is recorded as a warning and execution continues, except
	// inside {{try}} (see returnsError).
	Strict bool
	// inTry is whether the template function being called is inside {{try}}; the
	// template engine sets it before each call (OnCall), and it is false after the run.
	// Read it only during a function call.
	inTry bool

	// Mocked services
	DB *state.MockDB

	// Schema, when set, holds the expected types of database values (warnings on mismatch).
	Schema *schema.Schema

	// Side effects captured during execution
	SentMessages []SentMessage
	// EditedMessages are messages as editMessage left them, in the order they were edited
	EditedMessages []SentMessage
	RoleChanges    []RoleChange
	// Deletions are the message deletions the run asked for, in order (none happen within
	// the run: YAGPDB deletes later, from a goroutine or a scheduled event)
	Deletions []Deletion
	// Reactions are the reactions the run added and removed, in order
	Reactions []ReactionChange
	// Pins are the pins and unpins the run made, in order (see pins.go)
	Pins []PinChange
	// PinsFull are the channels (by ID, created threads included) whose pin list is full
	// (a test's pins_full): a pin there fails as Discord's 30003
	PinsFull map[int64]bool
	// ChannelEdits are the name and topic changes Discord accepted, in order (see channel_edit.go)
	ChannelEdits []ChannelEdit
	// channelEditCooldowns are the edit_channel_name and edit_channel_topic keys of the
	// channels on their cooldown (see channel_edit.go). It is shared with an execCC child, as
	// YAGPDB's cooldown tracker is for the whole process.
	channelEditCooldowns map[string]bool
	// forumPosts are the threads createForumPost created, whose first message has the
	// thread's own ID
	forumPosts map[int64]bool
	// InteractionResponses are the run's answers to its interaction, in order: the
	// response, followups, an edit of a deferred response, an update of the component's
	// message, a modal opened (see InteractionResponse)
	InteractionResponses []InteractionResponse
	// Execs are the bot commands the run executed with exec and execAdmin, in order
	Execs []Exec
	// ExecResponses declares what exec/execAdmin return for a given command line (the
	// same line an Exec records); a call whose line isn't a key returns "" and warns,
	// since the emulator can't run the bot command YAGPDB would.
	ExecResponses map[string]string
	// ExecErrors declares command lines whose exec/execAdmin fails with the given message
	// (returned as "exec/execadmin, run: <message>")
	ExecErrors  map[string]string
	FileUploads []FileUpload
	// ResponsePings are who the response (the template's output) notifies
	ResponsePings Pings

	scheduled *[]ScheduledRun // see ScheduledRuns

	// Set by mentionEveryone/mentionHere and mentionRole, so the response pings them
	mentionEveryone bool
	mentionRoles    []int64
	// deleteResponse's setting: YAGPDB sends no response it would delete at once (delay < 1)
	delResponse      bool
	delResponseDelay int
	// addResponseReactions' emoji, added once the response is sent
	responseReactions []string

	// Warnings found during execution (limits, db calls in loops, schema mismatches)
	Diagnostics []Diagnostic

	// Per-run call counters, keyed like YAGPDB's Context.Counters
	Counters map[string]int
	warned   map[string]bool // limit warnings already recorded

	// CCID is the custom command's number (set for execCC children): it names the template,
	// as in YAGPDB's errors, and the over-2k notice
	CCID int64

	// StartTime is when the run started, by Clock: the trigger's timestamp and members'
	// join times count from it
	StartTime time.Time
	// Clock is the run's clock (currentTime, timestamps, database entry times); nil is the
	// system clock. A test's clock: sets a fixed one
	Clock func() time.Time
	// Random is where randInt, shuffle, adjective, noun and verb draw from; nil is
	// math/rand's global source. A test's seed: sets a seeded one
	Random yagstd.Random
	// secondsSlept counts sleep's seconds against YAGPDB's 60 per run (an execCC child
	// starts at 0); timeSlept is how far the clock has moved on for the sleeps, this run's
	// and, for a child, its callers' before the call
	secondsSlept int
	timeSlept    time.Duration

	// Available roles (for hasRole checks)
	AvailableRoles map[int64]types.CtxRole
	// Channels are the server's channels by ID (name as value), when the test declares them;
	// empty, any channel ID is taken to exist (see channelArg)
	Channels map[int64]string
	// Threads are the server's declared threads by ID (name as value), YAGPDB's
	// dstate.GuildSet.Threads: resolvable by ChannelArg/getChannelOrThread but absent from
	// .Guild.Channels, ChannelOrder and getChannel (baseChannelArg,
	// vendor common/templates/context_funcs.go)
	Threads map[int64]string
	// ThreadOrder is Threads' keys in declaration order, for a deterministic name lookup
	// (baseChannelArg's second, thread-only loop tries text-like channels first)
	ThreadOrder []int64
	// ChannelDetails are the declared channels' (and threads') type, parent, position,
	// topic and NSFW
	ChannelDetails map[int64]types.CtxChannel
	// ChannelOverwrites are the declared channels' permission overwrites (a test's
	// guild.channels permission_overwrites), which getTargetPermissionsIn applies
	ChannelOverwrites map[int64][]types.PermissionOverwrite
	// ChannelOrder is the channels in YAGPDB's order (.Guild.Channels, name lookups):
	// sorted by position as its state tracker sorts them (SortChannels)
	ChannelOrder []int64
	// ChannelsCannotSend are declared channels the bot lacks Send Messages permission in
	// (a test's guild.channels bot_cannot_send): a send there fails as Discord's REST call
	// would (403 Missing Permissions), nothing recorded
	ChannelsCannotSend map[int64]bool
	// ThreadsHumanSilent are declared threads the bot created where no human has spoken, so
	// a ping in them notifies no one (ThreadDef.HumanSpoke false). Threads the run created
	// are silent the same way (threadMadeByRun), without being declared.
	ThreadsHumanSilent map[int64]bool

	// Command ID mapping (for execCC)
	CommandIDMap map[int64]string
	// CommandStatus makes execCC/scheduleUniqueCC of an id fail as YAGPDB's do for a
	// command that doesn't exist, is disabled, or whose group is disabled (see
	// ValidCommandStatus); checked before CommandIDMap
	CommandStatus map[int64]string

	// execCC tracking
	ExecCCDepth     int    // Current nesting depth
	MaxExecCCDepth  int    // Maximum allowed depth (default 2)
	TemplateBaseDir string // Base directory for resolving template paths
	// TemplateRoot, when set, re-reads every path under commands/ (a test's template:,
	// setup_templates and command_map entries) from this root instead. yagmin's
	// equivalence proof runs the suite against minified copies this way
	TemplateRoot string
}

// NewExecutionContext creates a new execution context with default values.
func NewExecutionContext(guildID int64, db *state.MockDB) *ExecutionContext {
	ctx := &ExecutionContext{
		GuildID:        guildID,
		GuildName:      "Test Server",
		Prefix:         DefaultPrefix,
		ChannelID:      123456789,
		ChannelName:    "test-channel",
		UserID:         987654321,
		MessageID:      234567890, // every Discord message has an ID
		Username:       "TestUser",
		Discriminator:  "0001",
		UserRoles:      []int64{},
		Args:           []interface{}{},
		CmdArgs:        []interface{}{},
		DB:             db,
		IsPremium:      true,
		Counters:       make(map[string]int),
		StartTime:      time.Now(),
		AvailableRoles: make(map[int64]types.CtxRole),
		Channels:       make(map[int64]string),
		Threads:        make(map[int64]string),
		CommandIDMap:   make(map[int64]string),
		MaxExecCCDepth: 2, // YAGPDB default
	}
	// The database reads the run's clock, so entry times and expiry move on with its sleeps
	if db != nil {
		db.SetClock(ctx.Now)
	}
	return ctx
}

// SetNonPremium configures the context for non-premium limits.
func (ctx *ExecutionContext) SetNonPremium() {
	ctx.IsPremium = false
}

// Now is the time by the run's clock, moved on by the run's sleeps.
func (ctx *ExecutionContext) Now() time.Time {
	now := time.Now()
	if ctx.Clock != nil {
		now = ctx.Clock()
	}
	return now.Add(ctx.timeSlept)
}

// random is the run's random source.
func (ctx *ExecutionContext) random() yagstd.Random {
	if ctx.Random != nil {
		return ctx.Random
	}
	return yagstd.GlobalRandom{}
}

// FixClock stops the run's clock at t (the database reads it through Now).
func (ctx *ExecutionContext) FixClock(t time.Time) {
	ctx.Clock = func() time.Time { return t }
	ctx.StartTime = t
}

// Seed makes the random functions draw from a source seeded with seed.
func (ctx *ExecutionContext) Seed(seed int64) {
	ctx.Random = rand.New(rand.NewSource(seed))
}

// BuildTemplateData creates the data map passed to template execution (the "dot").
func (ctx *ExecutionContext) BuildTemplateData() map[string]interface{} {
	// .User and .Member.User are one pointer, as in YAGPDB (its context.go:367-369)
	ms := ctx.memberState(ctx.UserID)
	user := &ms.User
	member := ms.DgoMember()

	// Build channel object
	channel := ctx.channelState(ctx.ChannelID)
	if channel.Name == "" {
		channel.Name = ctx.ChannelName
	}
	// ChannelOrThreadParent: the channel itself, or a thread's parent (ChannelOrThreadParentID,
	// vendor common/dutil.go)
	channelOrThreadParent := channel
	if channel.IsThread {
		channelOrThreadParent = ctx.channelState(channel.ParentID)
	}
	guildChannels := make([]types.ChannelState, 0, len(ctx.ChannelOrder))
	for _, id := range ctx.ChannelOrder {
		guildChannels = append(guildChannels, ctx.channelState(id).State())
	}
	// .Guild.Threads: the declared threads, in declaration order (vendor's GuildSet.Threads)
	guildThreads := make([]types.ChannelState, 0, len(ctx.ThreadOrder))
	for _, id := range ctx.ThreadOrder {
		guildThreads = append(guildThreads, ctx.channelState(id).State())
	}

	// With no roles declared, @everyone, as getRole has it
	guildRoles := ctx.sortedRoles()
	if len(guildRoles) == 0 && ctx.GuildID != 0 {
		guildRoles = append(guildRoles, types.CtxRole{ID: ctx.GuildID, Name: "@everyone"})
	}
	ownerID := ctx.OwnerID
	if ownerID == 0 {
		ownerID = ctx.UserID
	}
	guild := types.CtxGuild{
		ID:       ctx.GuildID,
		Name:     ctx.GuildName,
		Icon:     ctx.GuildIcon,
		OwnerID:  ownerID,
		Roles:    guildRoles,
		Channels: guildChannels,
		Threads:  guildThreads,
	}

	message := ctx.message()
	gateway := ctx.gatewayMessage()

	// Build permissions map
	permissions := map[string]int64{
		"Administrator":         0x8,
		"ManageServer":          0x20,
		"ManageRoles":           0x10000000,
		"ManageChannels":        0x10,
		"KickMembers":           0x2,
		"BanMembers":            0x4,
		"ManageMessages":        0x2000,
		"MentionEveryone":       0x20000,
		"ManageNicknames":       0x8000000,
		"ManageWebhooks":        0x20000000,
		"ManageEmojis":          0x40000000,
		"ViewAuditLog":          0x80,
		"SendMessages":          0x800,
		"EmbedLinks":            0x4000,
		"AttachFiles":           0x8000,
		"ReadMessageHistory":    0x10000,
		"UseExternalEmojis":     0x40000,
		"Connect":               0x100000,
		"Speak":                 0x200000,
		"MuteMembers":           0x400000,
		"DeafenMembers":         0x800000,
		"MoveMembers":           0x1000000,
		"UseVAD":                0x2000000,
		"CreateInstantInvite":   0x1,
		"ChangeNickname":        0x4000000,
		"AddReactions":          0x40,
		"ViewChannel":           0x400,
		"SendTTSMessages":       0x1000,
		"PrioritySpeaker":       0x100,
		"Stream":                0x200,
		"UseSlashCommands":      0x80000000,
		"RequestToSpeak":        0x100000000,
		"ManageThreads":         0x400000000,
		"CreatePublicThreads":   0x800000000,
		"CreatePrivateThreads":  0x1000000000,
		"UseExternalStickers":   0x2000000000,
		"SendMessagesInThreads": 0x4000000000,
		"UseEmbeddedActivities": 0x8000000000,
		"ModerateMembers":       0x10000000000,
	}

	data := map[string]interface{}{
		// User/Member
		"User":   user,
		"user":   user,   // YAGPDB supports both cases
		"Member": member, // a pointer, as YAGPDB's is: memberAbove takes *CtxMember

		// Guild/Server
		"Guild":        &guild, // pointers, as YAGPDB's are (*dstate.GuildSet, *CtxChannel)
		"Server":       &guild,
		"server":       &guild,
		"ServerPrefix": ctx.Prefix,

		// Channel; ChannelOrThreadParent is the channel itself, or a thread's parent
		"Channel":               &channel,
		"channel":               &channel,
		"ChannelOrThreadParent": &channelOrThreadParent,

		// Message: a pointer to this run's copy, so an edit later in the run doesn't show
		"Message": &gateway,

		// Bot user (simplified)
		"BotUser": botUser,

		// Permissions
		"Permissions": permissions,

		// Premium status
		"IsPremium": ctx.IsPremium,

		// Time constants
		"DiscordEpoch": time.Date(2015, 1, 1, 0, 0, 0, 0, time.UTC),
		"UnixEpoch":    time.Unix(0, 0),
		"TimeHour":     time.Hour,
		"TimeMinute":   time.Minute,
		"TimeSecond":   time.Second,

		// Nil constant
		"nil": nil,
	}

	// An immediate execCC sets ExecData even when it is nil, so .ExecData.Key errors there;
	// other runs only have it when there is data (delayed runs: DelayedRunCCData.UserData)
	if ctx.ExecCCDepth > 0 || ctx.ExecData != nil {
		data["ExecData"] = ctx.ExecData
	}
	if ctx.ExecCCDepth > 0 {
		data["StackDepth"] = ctx.ExecCCDepth
	}

	switch {
	case ctx.InheritedMessage != nil:
		inherited := *ctx.InheritedMessage
		data["Message"] = &inherited
	case ctx.NoMessage:
		delete(data, "Message")
	}
	if ctx.NoMember { // setupBaseData sets User/user/Member only when there is a member;
		// BotUser is set unconditionally (vendor context.go), so it stays
		for _, k := range []string{"User", "user", "Member"} {
			delete(data, k)
		}
	}
	if ctx.Reaction != nil {
		data["Reaction"] = ctx.Reaction
		data["ReactionAdded"] = ctx.ReactionAdded
		// YAGPDB sets both to the message that was reacted to: one pointer for both keys
		reacted := ctx.reactedMessage(message)
		data["ReactionMessage"] = &reacted
		data["Message"] = data["ReactionMessage"]
	}
	if ctx.Interaction != nil {
		// tmplRunCC passes the pointer to a child (tmplextensions.go:242); the handler's
		// other keys are the handler's alone
		data["Interaction"] = ctx.Interaction
		if ctx.InteractionDelayed {
			// handle_timed.go:114-116 sets the frame's inner *discordgo.Interaction
			data["Interaction"] = ctx.Interaction.Interaction
		}
	}
	if ctx.InteractionDelayed {
		// the scheduler's message is restored (handle_timed.go:102-107): the blank
		// message the slash handler built when it scheduled the run
		delayed := ctx.slashMessage()
		data["Message"] = &delayed
	}
	if ctx.Component != nil {
		ctx.Component.setData(data)
		component := ctx.componentMessage()
		data["Message"] = &component
	}
	if ctx.Slash != nil || ctx.ContextMenu != nil {
		// the handlers' .InteractionData is the interaction's DataCommand pointer
		// (handle_slashcommand.go:121, handle_contextmenu.go:132)
		data["InteractionData"] = ctx.Interaction.DataCommand
	}
	if ctx.Slash != nil {
		ctx.Slash.setData(data)
		slash := ctx.slashMessage()
		data["Message"] = &slash
	}
	if ctx.ContextMenu != nil {
		ctx.ContextMenu.setData(data)
	}
	if ctx.Modal != nil {
		ctx.Modal.setData(data)
		modal := ctx.modalMessage()
		data["Message"] = &modal
	}
	// Only a message trigger sets the arguments; YAGPDB leaves them unset otherwise
	if ctx.triggered {
		data["Args"] = ctx.Args
		data["CmdArgs"] = ctx.CmdArgs
		data["StrippedMsg"] = ctx.StrippedMsg
		data["Cmd"] = ctx.Cmd
	}

	return data
}

// HasRole checks if the current user has a specific role.
func (ctx *ExecutionContext) HasRole(roleID int64) bool {
	for _, r := range ctx.UserRoles {
		if r == roleID {
			return true
		}
	}
	return false
}

// RecordSentMessage records a message sent during execution. Messages the bot sends to a
// channel can be fetched with getMessage, as on Discord, with all their embeds and
// components; it returns their ID.
func (ctx *ExecutionContext) RecordSentMessage(channelID int64, content string, embeds []*types.MessageEmbed,
	components []types.TopLevelComponent, pings Pings) int64 {
	embeds = sentEmbeds(embeds)
	*ctx.sentMessageIDs()++
	id := firstSentMessageID + *ctx.sentIDs
	ctx.SentMessages = append(ctx.SentMessages, SentMessage{
		ID:               id,
		ChannelID:        channelID,
		Content:          content,
		Embeds:           embeds,
		Components:       components,
		Pings:            pings,
		SentAfterSeconds: int(ctx.timeSlept.Seconds()),
	})
	msg := types.CtxMessage{
		ID:         id,
		ChannelID:  channelID,
		GuildID:    ctx.GuildID,
		Author:     botAuthor(),
		Content:    content,
		Components: components,
		Timestamp:  types.NewTimestamp(ctx.Now()),
	}
	msg.Embeds = embeds
	if channelID != 0 { // a DM isn't in the server's channels
		ctx.Messages = append(ctx.Messages, msg)
	}
	return id
}

// Sent messages get IDs from here up, clear of the IDs tests declare.
const firstSentMessageID = 1_100_000_000_000_000_000

// Threads createForumPost creates get IDs from here up, clear of the IDs tests declare,
// the messages the run sends and the interactions (firstSentMessageID's space is below).
const firstThreadID = 1_200_000_000_000_000_000

// nextThreadID is the deterministic ID of the next thread createForumPost or
// createThread creates, so a test can name the channel a post's first message landed in.
func (ctx *ExecutionContext) nextThreadID() int64 {
	n := ctx.createdThreadCount()
	*n++
	return firstThreadID + *n - 1
}

// declaresChannels says whether the test declares any channel or thread: a thread the run
// created itself doesn't count.
func (ctx *ExecutionContext) declaresChannels() bool {
	if len(ctx.Channels) > 0 {
		return true
	}
	for id := range ctx.Threads {
		if !ctx.threadMadeByRun(id) {
			return true
		}
	}
	for id := range ctx.ChannelDetails {
		if !ctx.threadMadeByRun(id) {
			return true
		}
	}
	return false
}

// threadMadeByRun is whether id is a thread this run (or an execCC child of it) created: its
// IDs are the ones createForumPost and createThread gave out.
func (ctx *ExecutionContext) threadMadeByRun(id int64) bool {
	created := *ctx.createdThreadCount()
	return id >= firstThreadID && id < firstThreadID+created
}

// createdThreadCount is the count of threads created so far, shared with execCC children so
// a thread the child creates takes the next ID rather than one its caller already gave out.
func (ctx *ExecutionContext) createdThreadCount() *int64 {
	if ctx.createdThreads == nil {
		ctx.createdThreads = new(int64)
	}
	return ctx.createdThreads
}

// sentMessageIDs is the count of messages sent so far, shared with execCC children so every
// message in a run gets its own ID.
func (ctx *ExecutionContext) sentMessageIDs() *int64 {
	if ctx.sentIDs == nil {
		ctx.sentIDs = new(int64)
	}
	return ctx.sentIDs
}

// recordDeletion records a deletion after delay seconds (YAGPDB's MaybeScheduledDeleteMessage
// deletes at once for a delay under 1).
func (ctx *ExecutionContext) recordDeletion(of string, channelID, messageID int64, delay int) {
	ctx.Deletions = append(ctx.Deletions, Deletion{Of: of, ChannelID: channelID, MessageID: messageID,
		Delay: time.Duration(max(delay, 0)) * time.Second})
}

// recordResponseSent records what SendResponse does after sending the response: its
// deletion (deleteResponse) and its reactions (addResponseReactions).
func (ctx *ExecutionContext) recordResponseSent(channelID, messageID int64) {
	if ctx.delResponse {
		ctx.recordDeletion("response", channelID, messageID, ctx.delResponseDelay)
	}
	ctx.recordResponseReactions(channelID, messageID)
}

// BotUserID is the emulated bot's user ID.
const BotUserID = 1234567890

// botUser is the emulated bot. Its discriminator "0" (printed as the bare name) is a stand-in:
// the real bot's isn't recorded in YAGPDB's source.
// A pointer, as YAGPDB's common.BotUser is. Nothing writes through it.
var botUser = &types.DiscordUser{ID: BotUserID, Username: "YAGPDB.xyz", Discriminator: "0", Bot: true}

// botAuthor is a fresh copy of botUser for one message's Author, so Go code that writes
// through a message's Author can't change every other message's. `.BotUser` stays botUser
// itself: YAGPDB's common.BotUser is one shared value too.
func botAuthor() *types.DiscordUser {
	author := *botUser
	return &author
}

// RecordRoleChange records a role change during execution.
func (ctx *ExecutionContext) RecordRoleChange(userID, roleID int64, action string, delay time.Duration) {
	ctx.RoleChanges = append(ctx.RoleChanges, RoleChange{
		UserID: userID,
		RoleID: roleID,
		Action: action,
		Delay:  delay,
	})
}

// RecordFileUpload records a file that was "uploaded" during execution.
func (ctx *ExecutionContext) RecordFileUpload(channelID int64, filename, content string) {
	ctx.FileUploads = append(ctx.FileUploads, FileUpload{
		ChannelID: channelID,
		Filename:  filename,
		Content:   content,
	})
}

// isMember reports whether a user is in the server: anyone, unless the test lists members.
func (ctx *ExecutionContext) isMember(userID int64) bool {
	if userID == ctx.UserID || ctx.Members == nil {
		return true
	}
	for _, m := range ctx.Members {
		if m == userID {
			return true
		}
	}
	return false
}

// DefaultJoinedAgo is how long before now a member joined, unless a test says otherwise.
const DefaultJoinedAgo = 30 * 24 * time.Hour

// User is the mock user a test gives an ID: the triggering user has the test's name, any other
// user is MockUser, and every user has the avatar the test gives (none, so the default). Every
// mock user is built here, so a user reads the same wherever the test reaches them.
// A new user each call, so a pointer to it shares nothing with another run's.
func (ctx *ExecutionContext) User(id int64) *types.DiscordUser {
	user := types.DiscordUser{ID: id, Username: "MockUser", Discriminator: "0", Avatar: ctx.Avatars[id]}
	if id == ctx.UserID {
		user.Username, user.Discriminator = ctx.Username, ctx.Discriminator
	}
	return &user
}

// memberState is the mock member as the bot's member state holds it (dstate.MemberState):
// its JoinedAt, Roles and Nick are the member's, and DgoMember makes what getMember gives.
func (ctx *ExecutionContext) memberState(userID int64) *types.CtxTargetMember {
	ago, ok := ctx.MemberJoinedAgo[userID]
	if !ok {
		ago = DefaultJoinedAgo
	}
	return &types.CtxTargetMember{
		User:    *ctx.User(userID),
		GuildID: ctx.GuildID,
		Member: &types.CtxMemberFields{
			JoinedAt: types.NewTimestamp(ctx.StartTime.Add(-ago)),
			Roles:    ctx.rolesOf(userID),
			Nick:     ctx.MemberNicks[userID],
		},
	}
}

// member is what YAGPDB's getMember gives for a server member.
func (ctx *ExecutionContext) member(userID int64) *types.CtxMember {
	return ctx.memberState(userID).DgoMember()
}

// rolesOf returns a member's role IDs.
func (ctx *ExecutionContext) rolesOf(userID int64) []int64 {
	if userID == ctx.UserID {
		return ctx.UserRoles
	}
	return ctx.MemberRoles[userID]
}

// sortedRoles is the guild's roles in YAGPDB's order: its state tracker sorts them as
// dstate.Roles (IsRoleAbove), highest position first and the lower ID on a tie.
func (ctx *ExecutionContext) sortedRoles() []types.CtxRole {
	roles := make([]types.CtxRole, 0, len(ctx.AvailableRoles))
	for _, role := range ctx.AvailableRoles {
		roles = append(roles, role)
	}
	slices.SortFunc(roles, func(a, b types.CtxRole) int {
		return cmp.Or(cmp.Compare(b.Position, a.Position), cmp.Compare(a.ID, b.ID))
	})
	return roles
}

// message is the triggering message as the test gives it: the user's, with the test's
// content. It has no Member: a message fetched from Discord has none, and gatewayMessage adds
// the author's member for the message the run gets in the event.
func (ctx *ExecutionContext) message() types.CtxMessage {
	return types.CtxMessage{
		ID:        ctx.MessageID,
		ChannelID: ctx.ChannelID,
		GuildID:   ctx.GuildID,
		Author:    ctx.User(ctx.UserID),
		Content:   ctx.MessageContent,
		Timestamp: types.NewTimestamp(ctx.StartTime),
	}
}

// gatewayMessage is the triggering message as YAGPDB gets it in the event: with the author's
// member, whose User is the author (bot/discordevents.go:459-462). A run without a member never
// uses it: that run has no message, inherits its caller's, or is a context menu, which has its own.
func (ctx *ExecutionContext) gatewayMessage() types.CtxMessage {
	msg := ctx.message()
	ctx.byUser(&msg)
	return msg
}

// knownMessage is the message with that ID in the channel, as the emulator knows it: a
// test's or a sent message (a pointer into Messages, so an edit sticks), the message an
// execCC caller passed on (not a reaction run's, whose author there is the reactor), or
// the triggering message. Nil when it's none of those; no message has ID 0.
func (ctx *ExecutionContext) knownMessage(channelID, id int64) *types.CtxMessage {
	if id == 0 {
		return nil
	}
	for i := range ctx.Messages {
		if m := &ctx.Messages[i]; m.ID == id && m.ChannelID == channelID {
			return m
		}
	}
	var trigger types.CtxMessage
	switch {
	case ctx.InheritedMessage != nil && !ctx.inheritedFromReaction:
		trigger = *ctx.InheritedMessage
		// a fetched message has no member, though the event's copy has one
		trigger.Member = nil
	case ctx.Reaction == nil && !ctx.NoMessage:
		trigger = ctx.message()
	}
	if trigger.ID == id && trigger.ChannelID == channelID {
		return &trigger
	}
	return nil
}

// reactedMessage is the message a reaction run reacted to: the test's message with that ID
// in this channel, else the triggering message's defaults with the ID.
func (ctx *ExecutionContext) reactedMessage(defaults types.CtxMessage) types.CtxMessage {
	for _, m := range ctx.Messages {
		if m.ID == ctx.Reaction.MessageID && m.ChannelID == ctx.ChannelID {
			return m
		}
	}
	defaults.ID = ctx.Reaction.MessageID
	return defaults
}

// triggerMsg is YAGPDB's ctx.Msg for this run, which an execCC child gets as .Message: a
// reaction run's is the reacted-to message with the reactor as author (bot.go
// ExecuteCustomCommandFromReaction), and a run with no message gets a blank one from the
// bot, which Context.Execute makes before the template runs.
func (ctx *ExecutionContext) triggerMsg() types.CtxMessage {
	message := ctx.message()
	switch {
	case ctx.InheritedMessage != nil:
		return *ctx.InheritedMessage
	case ctx.Reaction != nil:
		reacted := ctx.reactedMessage(message)
		ctx.byUser(&reacted) // the reactor is the author and the member (handle_reaction.go:173-174)
		return reacted
	case ctx.Component != nil:
		// the component's message with the clicker as author (handle_component.go:311-316)
		return ctx.componentMessage()
	case ctx.Slash != nil || ctx.InteractionDelayed:
		// the blank message the slash handler builds (handle_slashcommand.go:166-173)
		return ctx.slashMessage()
	case ctx.Modal != nil:
		// the modal's source message or a blank one, the submitter as author
		// (handle_component.go:426-434)
		return ctx.modalMessage()
	case ctx.ContextMenu != nil && ctx.ContextMenu.Message != nil:
		// the clicked message (handle_contextmenu.go:145-148)
		return *ctx.ContextMenu.Message
	case ctx.NoMessage:
		// the fake message Context.Execute builds (context.go:427-445): the bot as author
		// and as member
		return types.CtxMessage{ChannelID: ctx.ChannelID, GuildID: ctx.GuildID, Author: botAuthor(),
			Member: ctx.botMember()}
	}
	return ctx.gatewayMessage()
}

// botMember is the bot as a member of the server (bot.GetMember(gs.ID, BotUser.ID)).
func (ctx *ExecutionContext) botMember() *types.CtxMember {
	ms := ctx.memberState(BotUserID)
	ms.User = *botUser
	return ms.DgoMember()
}

// channelNamed is the ID of the first channel, in position order, with that name (any
// case), or 0; no channel has an empty name. Without declared channels only the current
// one has a name. As in YAGPDB's baseChannelArg, only text, voice, announcement and forum
// channels are found by name (not categories) — tried first — then threads (declaration
// order), so a thread never shadows a same-named text-like channel.
func (ctx *ExecutionContext) channelNamed(name string) int64 {
	if name == "" {
		return 0
	}
	if len(ctx.Channels) == 0 && len(ctx.Threads) == 0 {
		if strings.EqualFold(name, ctx.ChannelName) {
			return ctx.ChannelID
		}
		return 0
	}
	for _, id := range ctx.ChannelOrder {
		switch ctx.channelState(id).Type {
		case channelTypeText, channelTypeVoice, channelTypeNews, channelTypeForum:
			if strings.EqualFold(name, ctx.Channels[id]) {
				return id
			}
		}
	}
	for _, id := range ctx.ThreadOrder {
		if strings.EqualFold(name, ctx.Threads[id]) {
			return id
		}
	}
	return 0
}

// Discord's channel types (discordgo.ChannelType) the emulator tells apart
const (
	channelTypeText               = 0
	channelTypeVoice              = 2
	channelTypeNews               = 5
	channelTypeGuildNewsThread    = 10
	channelTypeGuildPublicThread  = 11
	channelTypeGuildPrivateThread = 12
	channelTypeForum              = 15
)

// IsThreadChannelType reports whether a Discord channel type (10/11/12) is a thread, as
// discordgo's ChannelType.IsThread does (vendor lib/discordgo/structs.go). Exported so the
// loader can keep a declared thread out of .Guild.Channels/ChannelOrder, the way YAGPDB's
// dstate.GuildSet.Channels holds no threads.
func IsThreadChannelType(t int) bool {
	return t == channelTypeGuildNewsThread || t == channelTypeGuildPublicThread || t == channelTypeGuildPrivateThread
}

// channelState is the channel as YAGPDB's state tracker has it: a declared channel's
// details, or just its ID and name.
func (ctx *ExecutionContext) channelState(id int64) types.CtxChannel {
	c, ok := ctx.ChannelDetails[id]
	if !ok {
		c = types.CtxChannel{ID: id, Name: ctx.channelName(id)}
	}
	// vendor's CtxChannelFromCS makes the overwrites a non-nil slice, empty when there are none
	overwrites := ctx.ChannelOverwrites[id]
	c.PermissionOverwrites = make([]*types.PermissionOverwrite, 0, len(overwrites))
	for i := range overwrites {
		ow := overwrites[i]
		c.PermissionOverwrites = append(c.PermissionOverwrites, &ow)
	}
	c.GuildID = ctx.GuildID
	c.IsForum = c.Type == channelTypeForum // as CtxChannelFromCS sets it
	// as CtxChannelFromCS sets it (cs.Type.IsThread(), vendor lib/discordgo/structs.go)
	c.IsThread = IsThreadChannelType(c.Type)
	return c
}

// SortChannels puts ChannelOrder in YAGPDB's order: its state tracker sorts a server's
// channels by position with sort.Sort (dstate.Channels), which isn't stable, so channels
// with the same position keep the order that sort leaves them in, from the declared one.
func (ctx *ExecutionContext) SortChannels() {
	states := make(channelsByPosition, len(ctx.ChannelOrder))
	for i, id := range ctx.ChannelOrder {
		states[i] = ctx.channelState(id)
	}
	sort.Sort(states)
	for i, c := range states {
		ctx.ChannelOrder[i] = c.ID
	}
}

// channelsByPosition is dstate.Channels (lib/dstate/helpers.go).
type channelsByPosition []types.CtxChannel

func (r channelsByPosition) Len() int           { return len(r) }
func (r channelsByPosition) Less(i, j int) bool { return r[i].Position < r[j].Position }
func (r channelsByPosition) Swap(i, j int)      { r[i], r[j] = r[j], r[i] }

// channelName is the name of the channel with that ID: the current one's, or a declared one's.
func (ctx *ExecutionContext) channelName(id int64) string {
	if id == ctx.ChannelID {
		return ctx.ChannelName
	}
	return ctx.Channels[id]
}
