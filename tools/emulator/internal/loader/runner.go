// Package loader provides test running capabilities for the YAGPDB emulator.
package loader

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	goruntime "runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/customcommands"
	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
	"github.com/lbds137/shamash/tools/emulator/internal/funcs"
	"github.com/lbds137/shamash/tools/emulator/internal/runtime"
	"github.com/lbds137/shamash/tools/emulator/internal/schema"
	"github.com/lbds137/shamash/tools/emulator/internal/state"
	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// TestResult represents the result of running a single test.
type TestResult struct {
	Name     string
	Passed   bool
	Error    error
	Failures []string
	Warnings []string
	Output   string
	Duration string

	SnapshotWritten bool // A new or updated snapshot was saved
}

// RunnerConfig configures the test runner.
type RunnerConfig struct {
	BaseDir         string         // Base directory for resolving template paths
	Verbose         bool           // Show detailed output
	StopOnFail      bool           // Stop on first failure
	Strict          bool           // Fail on YAGPDB execution limits in every test
	Schema          *schema.Schema // Expected database value types
	UpdateSnapshots bool           // Rewrite snapshots instead of comparing
	CI              bool           // A missing snapshot fails instead of being written
	// TemplateRoot, when set, reads every template under commands/ from this root
	// instead of the repository's tree (yagmin's equivalence proof). Paths that aren't
	// under commands/ still resolve against BaseDir
	TemplateRoot string
}

// Runner executes test cases.
type Runner struct {
	config         RunnerConfig
	duplicateNames map[string]bool // snapshot keys used by more than one test
	parallelTaken  bool            // RunTests ran the worker pool (tests pin the gate)

	// snapshotCache holds parsed snapshot files for this run, so a suite that reads one
	// file for every snapshot test parses it once. Entries are stamped with the file's
	// size and mtime and dropped when either changes, so a rewritten file (a Runner's own
	// write, another Runner's, or an external one) re-parses on the next read (stamp
	// caveat on snapCacheEntry). Reads may run concurrently, so access is guarded by
	// snapshotMu.
	snapshotMu    sync.Mutex
	snapshotCache map[string]*snapCacheEntry
	// parseSnapshots parses one snapshot file; nil means readSnapshots. Tests swap in a
	// counting parser to pin the parse-once behavior.
	parseSnapshots func(path string) (map[string]Snapshot, error)
}

// NewRunner creates a new test runner.
func NewRunner(config RunnerConfig) *Runner {
	return &Runner{config: config}
}

// getTemplateSource reads the test's template, honoring TemplateRoot: a path under
// commands/ is read from the root instead, so the minified copy runs in its place.
// Source names and the paths error messages quote stay the test's own.
func (r *Runner) getTemplateSource(tc *TestCase) (string, error) {
	if remapped, ok := runtime.RemapTemplateRoot(r.config.TemplateRoot, tc.Template); ok {
		data, err := os.ReadFile(remapped)
		if err != nil {
			return "", fmt.Errorf("reading template %s: %w", tc.Template, err)
		}
		return string(data), nil
	}
	return tc.GetTemplateSource(r.config.BaseDir)
}

// RunTest executes a single test case.
func (r *Runner) RunTest(tc *TestCase) *TestResult {
	result := &TestResult{
		Name: tc.Name,
	}

	// Get template source
	source, err := r.getTemplateSource(tc)
	if err != nil {
		result.Error = err
		return result
	}

	// Set up database
	db := state.NewMockDB(tc.Context.Guild.ID)
	if c := tc.Context.Clock; c != nil {
		db.SetClock(func() time.Time { return time.Time(*c) })
	}
	for _, entry := range tc.SetupDB {
		// Fixture maps stand in for sdicts a command stored, and keys are cut as dbSet cuts them
		key := funcs.LimitString(entry.Key, 256)
		if _, err := db.Set(entry.UserID, key, types.FixtureForStorage(entry.Value)); err != nil {
			result.Error = fmt.Errorf("setup_db %q: %w", entry.Key, err)
			return result
		}
		if entry.CreatedAt != nil {
			db.SetCreatedAt(entry.UserID, key, time.Time(*entry.CreatedAt))
		}
	}

	for _, path := range tc.SetupTemplates {
		if err := r.runSetupTemplate(tc, db, path); err != nil {
			result.Error = err
			return result
		}
	}

	ctx := r.newContext(tc, db)
	ctx.SourceName = runtime.DisplayPath(r.config.BaseDir, tc.Template)
	if ctx.SourceName == "" {
		ctx.SourceName = fmt.Sprintf("inline template of %q", tc.Name)
	}
	if err := runtime.ValidateHeader(source); err != nil {
		result.Error = err
		return result
	}
	t, err := setTriggerMessage(tc, source, ctx)
	if err != nil {
		if tc.Expected.NoTrigger && errors.Is(err, runtime.ErrTriggerMismatch) {
			result.Passed = true
			return result
		}
		result.Error = err
		return result
	}
	if tc.Expected.NoTrigger {
		result.Error = fmt.Errorf("expected the message not to match the %s trigger %q, but it did", t.Type, t.Text)
		return result
	}

	// Execute template
	engine := runtime.NewEngine(ctx)
	output, execErr := engine.Execute(source)
	result.Output = output
	for _, d := range ctx.Diagnostics {
		result.Warnings = append(result.Warnings, d.String())
	}

	// Check for expected errors
	if tc.Expected.ErrorContains != "" {
		if execErr == nil {
			result.Failures = append(result.Failures,
				fmt.Sprintf("expected error containing %q but got no error", tc.Expected.ErrorContains))
		} else if !strings.Contains(execErr.Error(), tc.Expected.ErrorContains) {
			result.Failures = append(result.Failures,
				fmt.Sprintf("expected error containing %q but got: %v", tc.Expected.ErrorContains, execErr))
		}
		// An expected error goes on to the other assertions: YAGPDB keeps what the run did
		// and sends what it printed before the error
	} else if execErr != nil {
		result.Error = execErr
		return result
	}

	// Check output assertions
	failures := r.checkOutput(output, tc.Expected)
	result.Failures = append(result.Failures, failures...)

	// Check database assertions
	failures = r.checkDatabase(db, tc.Assertions.DBChecks)
	result.Failures = append(result.Failures, failures...)

	// Check sent messages
	failures = r.checkMessageAssertion(ctx.SentMessages, tc.Assertions.SentMessages, "sent")
	if f := checkPings(ctx.ResponsePings, tc.Assertions.ResponsePings); f != "" {
		failures = append(failures, "response "+f)
	}
	failures = append(failures, r.checkMessageAssertion(ctx.EditedMessages, tc.Assertions.EditedMessages, "edited")...)
	result.Failures = append(result.Failures, failures...)

	result.Failures = append(result.Failures, checkScheduledRuns(ctx.ScheduledRuns(), tc.Assertions.ScheduledRuns)...)
	result.Failures = append(result.Failures, checkDeletions(ctx.Deletions, tc.Assertions.Deletions)...)
	result.Failures = append(result.Failures, checkExecs(ctx.Execs, tc.Assertions.Execs)...)
	result.Failures = append(result.Failures, checkReactions(ctx.Reactions, tc.Assertions.Reactions)...)
	result.Failures = append(result.Failures, checkPins(ctx.Pins, tc.Assertions.Pins)...)
	result.Failures = append(result.Failures, checkChannelEdits(ctx.ChannelEdits, tc.Assertions.ChannelEdits)...)
	result.Failures = append(result.Failures, checkFiles(ctx.FileUploads, tc.Assertions.Files)...)
	result.Failures = append(result.Failures, checkInteractionResponses(ctx.InteractionResponses, tc.Assertions.InteractionResponses)...)

	// Check role changes
	failures = r.checkRoleChanges(ctx.RoleChanges, tc.Assertions.RoleChanges)
	if tc.Assertions.NoRoleChanges && len(ctx.RoleChanges) > 0 {
		failures = append(failures, fmt.Sprintf("expected no role changes, got %+v", ctx.RoleChanges))
	}
	result.Failures = append(result.Failures, failures...)

	if want := tc.Expected.WarningContains; want != "" && !containsAny(result.Warnings, want) {
		result.Failures = append(result.Failures,
			fmt.Sprintf("expected a warning containing %q but got: %q", want, result.Warnings))
	}
	// A failed execCC child is only a warning to its caller, as in YAGPDB, but a test fails
	// on it unless it expects it (warning_contains)
	for _, d := range ctx.Diagnostics {
		if d.Kind == runtime.KindExecCC && strings.Contains(d.Message, ") failed: ") &&
			(tc.Expected.WarningContains == "" || !strings.Contains(d.Message, tc.Expected.WarningContains)) {
			result.Failures = append(result.Failures, "an execCC child failed (expect it with warning_contains): "+d.Message)
		}
	}

	if tc.Snapshot {
		failures, written := r.checkSnapshot(tc, output, ctx, db)
		result.Failures = append(result.Failures, failures...)
		result.SnapshotWritten = written
	}

	result.Passed = len(result.Failures) == 0 && result.Error == nil
	return result
}

// newContext builds the execution context a test describes, on the given database.
func (r *Runner) newContext(tc *TestCase, db *state.MockDB) *runtime.ExecutionContext {
	ctx := runtime.NewExecutionContext(tc.Context.Guild.ID, db)
	ctx.Strict = r.config.Strict || tc.Strict
	ctx.Schema = r.config.Schema
	if tc.Context.Premium != nil && !*tc.Context.Premium {
		ctx.SetNonPremium()
	}
	if tc.Context.Clock != nil {
		ctx.FixClock(time.Time(*tc.Context.Clock))
	}
	if tc.Context.Seed != nil {
		ctx.Seed(int64(*tc.Context.Seed))
	}
	ctx.GuildName = tc.Context.Guild.Name
	ctx.GuildIcon = tc.Context.Guild.Icon
	ctx.OwnerID = tc.Context.Guild.OwnerID
	if tc.Context.Guild.Prefix != "" {
		ctx.Prefix = tc.Context.Guild.Prefix
	}
	ctx.ChannelID = tc.Context.Channel.ID
	ctx.ChannelName = tc.Context.Channel.Name
	ctx.UserID = tc.Context.User.ID
	ctx.Username = tc.Context.User.Username
	ctx.Discriminator = tc.Context.User.Discriminator
	ctx.UserRoles = tc.Context.User.Roles
	// before the messages below, whose authors' avatars come from it
	ctx.Avatars = tc.Context.Avatars

	if b := tc.Context.Guild.BotMentionEveryone; b != nil {
		ctx.BotCannotMentionEveryone = !*b
	}
	for _, m := range tc.Context.Messages {
		var embeds []*types.MessageEmbed
		for _, e := range m.Embeds {
			embeds = append(embeds, e.MessageEmbed)
		}
		embeds = discordgo.ValidateComplexMessageEmbeds(embeds) // drops the empty ones
		ctx.Messages = append(ctx.Messages, types.CtxMessage{
			Embeds:    embeds,
			ID:        m.ID,
			ChannelID: m.ChannelID,
			GuildID:   ctx.GuildID,
			Author:    ctx.User(m.AuthorID),
			Content:   m.Content,
			// as Discord's: the time its snowflake ID holds, to the millisecond (Discord's
			// epoch is 1420070400000 ms)
			Timestamp: types.NewTimestamp(time.UnixMilli(m.ID>>22 + 1420070400000)),
		})
	}
	ctx.Members = tc.Context.Members
	ctx.MemberRoles = tc.Context.MemberRoles
	ctx.MemberNicks = tc.Context.MemberNicks
	ctx.ExecResponses = tc.Context.ExecResponses
	ctx.ExecErrors = tc.Context.ExecErrors
	if len(tc.Context.PinsFull) > 0 {
		ctx.PinsFull = map[int64]bool{}
		for _, id := range tc.Context.PinsFull {
			ctx.PinsFull[id] = true
		}
	}
	if len(tc.Context.MemberJoinedAgo) > 0 {
		ctx.MemberJoinedAgo = make(map[int64]time.Duration, len(tc.Context.MemberJoinedAgo))
		for id, ago := range tc.Context.MemberJoinedAgo {
			ctx.MemberJoinedAgo[id] = time.Duration(ago)
		}
	}
	ctx.ChannelDetails = map[int64]types.CtxChannel{}
	for _, ch := range tc.Context.Guild.Channels {
		details := types.CtxChannel{ID: ch.ID, Name: ch.Name, Type: ch.Type,
			ParentID: ch.ParentID, Position: ch.Position, Topic: ch.Topic, NSFW: ch.NSFW,
			AvailableTags: forumTags(ch.AvailableTags), OwnerID: ch.OwnerID, Bitrate: ch.Bitrate,
			AppliedTags: ch.AppliedTags}
		if runtime.IsThreadChannelType(ch.Type) {
			details.ThreadMetadata = threadMetadata(ch.Thread)
		}
		ctx.ChannelDetails[ch.ID] = details
		if len(ch.PermissionOverwrites) > 0 {
			if ctx.ChannelOverwrites == nil {
				ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{}
			}
			for _, ow := range ch.PermissionOverwrites {
				ctx.ChannelOverwrites[ch.ID] = append(ctx.ChannelOverwrites[ch.ID],
					types.PermissionOverwrite{ID: ow.ID, Type: int(ow.Type), Allow: ow.Allow, Deny: ow.Deny})
			}
		}
		if ch.BotCannotSend {
			if ctx.ChannelsCannotSend == nil {
				ctx.ChannelsCannotSend = map[int64]bool{}
			}
			ctx.ChannelsCannotSend[ch.ID] = true
		}
		// a thread the bot created where no human has spoken: unset means one has
		if ch.Thread != nil && ch.Thread.HumanSpoke != nil && !*ch.Thread.HumanSpoke {
			if ctx.ThreadsHumanSilent == nil {
				ctx.ThreadsHumanSilent = map[int64]bool{}
			}
			ctx.ThreadsHumanSilent[ch.ID] = true
		}
		// Threads aren't in dstate.GuildSet.Channels (YAGPDB's state tracker keeps them in
		// GS.Threads instead), so they never appear in .Guild.Channels or ChannelOrder, and
		// getChannel can't find them; but ChannelArg/getChannelOrThread and a name lookup
		// still resolve them (baseChannelArg, vendor common/templates/context_funcs.go), so
		// they're declared into Threads/ThreadOrder instead of Channels/ChannelOrder.
		if runtime.IsThreadChannelType(ch.Type) {
			// an archived thread is in ChannelDetails only: YAGPDB's state drops it, so
			// only getThread, which fetches it from Discord, finds it
			if ch.Thread == nil || !ch.Thread.Archived {
				ctx.Threads[ch.ID] = ch.Name
				ctx.ThreadOrder = append(ctx.ThreadOrder, ch.ID)
			}
			continue
		}
		ctx.Channels[ch.ID] = ch.Name
		ctx.ChannelOrder = append(ctx.ChannelOrder, ch.ID)
	}
	if name, ok := ctx.Channels[ctx.ChannelID]; ok {
		ctx.ChannelName = name // declared, the test's channel has its declared name
	} else if _, declared := ctx.ChannelDetails[ctx.ChannelID]; !declared && len(tc.Context.Guild.Channels) > 0 {
		// the test's channel, undeclared, on a server that declares channels: a text channel
		// at position 0. A declared thread is in ChannelDetails, so it isn't undeclared. A
		// server of only threads still has its own channel: the permission functions look
		// it up.
		ctx.Channels[ctx.ChannelID] = ctx.ChannelName
		ctx.ChannelOrder = append(ctx.ChannelOrder, ctx.ChannelID)
	}
	ctx.SortChannels()
	for _, role := range tc.Context.Guild.Roles {
		ctx.AvailableRoles[role.ID] = types.CtxRole{ID: role.ID, Name: role.Name, Color: role.Color, Position: role.Position, Mentionable: role.Mentionable, Managed: role.Managed, Permissions: role.Permissions}
	}
	if len(ctx.AvailableRoles) > 0 {
		// Every guild has @everyone, whose ID is the guild's
		if _, ok := ctx.AvailableRoles[ctx.GuildID]; !ok {
			ctx.AvailableRoles[ctx.GuildID] = types.CtxRole{ID: ctx.GuildID, Name: "@everyone"}
		}
	}
	if rd := tc.Context.Reaction; rd != nil {
		ctx.Reaction = &types.CtxReaction{
			UserID:    ctx.UserID,
			MessageID: rd.MessageID,
			ChannelID: ctx.ChannelID,
			GuildID:   ctx.GuildID,
			Emoji:     types.CtxEmoji{ID: rd.EmojiID, Name: rd.Emoji},
		}
		ctx.ReactionAdded = rd.Added == nil || *rd.Added
	}

	// Set ExecData if provided
	if tc.Context.ExecData != nil {
		ctx.ExecData = types.SDict(tc.Context.ExecData)
	}

	// Set command map for execCC
	if tc.CommandMap != nil {
		ctx.CommandIDMap = tc.CommandMap
	}
	ctx.CommandStatus = tc.CommandStatus
	ctx.TemplateBaseDir = r.config.BaseDir
	ctx.TemplateRoot = r.config.TemplateRoot
	return ctx
}

// threadMetadata is a declared thread's metadata: Discord's 7-day archive duration unless
// the test gives another, and not archived, locked or invitable unless it says so.
func threadMetadata(d *ThreadDef) *types.ThreadMetadata {
	m := &types.ThreadMetadata{AutoArchiveDuration: 10080}
	if d == nil {
		return m
	}
	if d.AutoArchiveMinutes != nil {
		m.AutoArchiveDuration = *d.AutoArchiveMinutes
	}
	m.Archived, m.ArchiveTimestamp, m.Locked, m.Invitable = d.Archived, d.ArchiveTimestamp, d.Locked, d.Invitable
	return m
}

// forumTags converts a channel's declared tags; nil when none are, so a forum channel
// without them applies no "tags" argument silently (vendor's nil AvailableTags).
func forumTags(defs []TagDef) []types.ForumTag {
	if len(defs) == 0 {
		return nil
	}
	tags := make([]types.ForumTag, len(defs))
	for i, d := range defs {
		tags[i] = types.ForumTag{ID: d.ID, Name: d.Name, EmojiID: d.EmojiID, EmojiName: d.EmojiName}
	}
	return tags
}

// setTriggerMessage gives the command the message that triggered it: the test's
// message_content, or its args after the trigger the template's header names. Commands
// run by execCC or a reaction have no trigger, but message_content can set their .Message;
// commands without a message trigger have neither. A component interaction gives a
// Message Component command the click instead, which must match its trigger regex (an
// ErrTriggerMismatch otherwise, like a message). It also returns the trigger it resolved
// (the zero Trigger for exec_data/reaction contexts, which have none), for callers that
// want to describe it, such as a no_trigger assertion's failure message.
func setTriggerMessage(tc *TestCase, source string, ctx *runtime.ExecutionContext) (runtime.Trigger, error) {
	c := tc.Context
	if c.ExecData != nil || c.Reaction != nil {
		if len(c.Args) > 0 {
			return runtime.Trigger{}, fmt.Errorf("args need a message trigger, not exec_data or reaction")
		}
		ctx.MessageContent = c.MessageContent
		if c.Interaction != nil && c.Interaction.Delayed {
			// the delayed half of a slash command (validateContext allows no other
			// interaction with exec_data): the stored interaction, no handler keys
			name := strings.TrimSuffix(filepath.Base(tc.Template), filepath.Ext(tc.Template))
			if t, ok := runtime.ReadTrigger(source); ok {
				name = t.Text
			}
			ctx.SetInteractionDelayed(name, c.Interaction.RespondedTo)
			if c.Interaction.Deferred != "" {
				// validate allows only message or ephemeral here
				mode := runtime.DeferModeMessage
				if c.Interaction.Deferred == "ephemeral" {
					mode = runtime.DeferModeEphemeral
				}
				ctx.SetDelayedDeferred(mode)
			}
		}
		return runtime.Trigger{}, nil
	}
	t, ok := runtime.ReadTrigger(source)
	if !ok {
		// Inline templates and ones without a header are commands named after their file
		name := strings.TrimSuffix(filepath.Base(tc.Template), filepath.Ext(tc.Template))
		if tc.Template == "" {
			name = "test"
		}
		t = runtime.Trigger{Type: "Command", Text: name}
	}
	if c.Interaction != nil {
		mode := runtime.ReadDeferMode(source)
		switch c.Interaction.Type {
		case "component":
			if !t.ComponentTriggered() {
				return t, fmt.Errorf("a component interaction needs a Message Component trigger; the template's is %q", t.Type)
			}
			return t, ctx.SetInteractionComponent(t, c.Interaction.click(), mode)
		case "slash":
			if !t.SlashTriggered() {
				return t, fmt.Errorf("a slash interaction needs a Slash Command trigger; the template's is %q", t.Type)
			}
			def, err := runtime.ReadSlashCommand(source)
			if err != nil {
				return t, err
			}
			if err := ctx.SetInteractionSlash(t, def, c.Interaction.slash(), mode); err != nil {
				return t, err
			}
			ctx.Interaction.Expired = c.Interaction.Expired
			return t, nil
		case "user_menu", "message_menu":
			want := "User Context Menu"
			if c.Interaction.Type == "message_menu" {
				want = "Message Context Menu"
			}
			if !strings.EqualFold(t.Type, want) {
				return t, fmt.Errorf("a %s interaction needs a %s trigger; the template's is %q",
					c.Interaction.Type, want, t.Type)
			}
			return t, ctx.SetInteractionContextMenu(t, c.Interaction.contextMenuTarget(), mode)
		case "modal":
			if !t.ModalTriggered() {
				return t, fmt.Errorf("a modal interaction needs a Modal Submission trigger; the template's is %q", t.Type)
			}
			return t, ctx.SetInteractionModal(t, c.Interaction.modal(), mode)
		}
	}
	switch {
	case t.ComponentTriggered():
		return t, fmt.Errorf("a Message Component trigger runs on a click: give context.interaction " +
			"{ type: component, custom_id, message_id }")
	case t.ModalTriggered():
		return t, fmt.Errorf("a Modal Submission trigger runs on a modal submission: give " +
			"context.interaction { type: modal, custom_id, fields, message_id (optional) }")
	case t.SlashTriggered():
		return t, fmt.Errorf("a Slash Command trigger runs on a slash invocation: give context.interaction " +
			"{ type: slash, subcommand, options }")
	case t.IsContextMenu():
		return t, fmt.Errorf("a %s trigger runs from the context menu: give context.interaction "+
			"{ type: user_menu, target } or { type: message_menu, message_id }", t.Type)
	}
	if !t.MessageTriggered() {
		if len(c.Args) > 0 || c.MessageContent != "" {
			return t, fmt.Errorf("args and message_content need a message trigger; the template's is %q", t.Type)
		}
		ctx.NoMessage, ctx.NoMember = t.Scheduled(), t.Scheduled()
		return t, nil
	}

	msg := c.MessageContent
	switch {
	case msg != "" && len(c.Args) > 0:
		return t, fmt.Errorf("give args or message_content, not both")
	case msg == "" && t.Type == "Regex":
		return t, fmt.Errorf("a Regex trigger needs message_content (the whole message)")
	case msg == "":
		msg = runtime.TriggerMessage(ctx.Prefix, t, c.Args)
	}
	return t, ctx.SetTriggerMessage(t, msg)
}

// runSetupTemplate runs a template the test lists under setup_templates, in the test's
// context and on its database, and discards what it sends.
func (r *Runner) runSetupTemplate(tc *TestCase, db *state.MockDB, path string) error {
	full := path
	if remapped, ok := runtime.RemapTemplateRoot(r.config.TemplateRoot, path); ok {
		full = remapped
	} else if !filepath.IsAbs(full) {
		full = filepath.Join(r.config.BaseDir, path)
	}
	source, err := os.ReadFile(full)
	if err != nil {
		return fmt.Errorf("setup template: %w", err)
	}
	ctx := r.newContext(tc, db)
	ctx.SourceName = runtime.DisplayPath(r.config.BaseDir, path)
	ctx.ExecData = nil
	if _, err := runtime.NewEngine(ctx).Execute(string(source)); err != nil {
		return fmt.Errorf("setup template %s: %w", path, err)
	}
	return nil
}

// checkOutput verifies output assertions.
func (r *Runner) checkOutput(output string, expected ExpectedResult) []string {
	var failures []string

	// Normalize output (trim whitespace)
	output = strings.TrimSpace(output)

	if expected.OutputEquals != nil {
		expectedNorm := strings.TrimSpace(*expected.OutputEquals)
		if output != expectedNorm {
			failures = append(failures,
				fmt.Sprintf("output mismatch:\n  expected: %q\n  got:      %q", expectedNorm, output))
		}
	}

	if expected.OutputContains != "" {
		if !strings.Contains(output, expected.OutputContains) {
			failures = append(failures,
				fmt.Sprintf("output should contain %q but got: %q", expected.OutputContains, output))
		}
	}

	if expected.OutputMatches != "" {
		re, err := regexp.Compile(expected.OutputMatches)
		if err != nil {
			failures = append(failures,
				fmt.Sprintf("invalid output regex %q: %v", expected.OutputMatches, err))
		} else if !re.MatchString(output) {
			failures = append(failures,
				fmt.Sprintf("output should match %q but got: %q", expected.OutputMatches, output))
		}
	}

	return failures
}

// checkDatabase verifies database assertions.
func (r *Runner) checkDatabase(db *state.MockDB, checks []DBCheck) []string {
	var failures []string

	for _, check := range checks {
		row := db.Get(check.UserID, funcs.LimitString(check.Key, 256)) // as dbGet looks it up

		if check.NotExists {
			if row != nil {
				failures = append(failures,
					fmt.Sprintf("db entry [user=%d, key=%s] should not exist but has value: %s",
						check.UserID, check.Key, storedText(row)))
			}
			continue
		}

		if row == nil {
			failures = append(failures,
				fmt.Sprintf("db entry [user=%d, key=%s] not found", check.UserID, check.Key))
			continue
		}

		// the entry is only read when err is nil
		entry, err := customcommands.ToLightDBEntry(row)
		if err != nil {
			failures = append(failures,
				fmt.Sprintf("db entry [user=%d, key=%s] can't be read back: %v", check.UserID, check.Key, err))
			continue
		}

		if check.ValueEquals != nil {
			// Compare as JSON for complex values
			expectedJSON, _ := json.Marshal(check.ValueEquals)
			actualJSON, _ := json.Marshal(entry.Value)
			if string(expectedJSON) != string(actualJSON) {
				failures = append(failures,
					fmt.Sprintf("db entry [user=%d, key=%s] value mismatch:\n  expected: %s\n  got:      %s",
						check.UserID, check.Key, expectedJSON, actualJSON))
			}
		}

		if check.ValueContains != "" && !valueContains(entry.Value, check.ValueContains) {
			failures = append(failures,
				fmt.Sprintf("db entry [user=%d, key=%s] should contain %q but has: %s",
					check.UserID, check.Key, check.ValueContains, storedText(row)))
		}
	}

	return failures
}

// valueContains is value_contains: the text is in a string value itself, or in the value's
// JSON, compact or readable. A nested value is matched in its JSON; formatting it with %v
// would show pointers.
func valueContains(value interface{}, text string) bool {
	if s, ok := value.(string); ok && strings.Contains(s, text) {
		return true
	}
	compact, _ := json.Marshal(value)
	return strings.Contains(string(compact), text) || strings.Contains(readableJSON(value), text)
}

// checkMessageAssertion checks a sent_messages or edited_messages assertion (how says
// which): absent (nil) skips the check entirely, a non-nil empty list asserts the run
// sent/edited no matching messages at all, and a non-empty list is checked message by
// message exactly as before.
func (r *Runner) checkMessageAssertion(messages []runtime.SentMessage, checks *[]MessageCheck, how string) []string {
	if checks == nil {
		return nil
	}
	if len(*checks) == 0 {
		if len(messages) == 0 {
			return nil
		}
		return []string{fmt.Sprintf("expected 0 %s messages, got %d; first: %s",
			how, len(messages), describeSentMessage(messages[0]))}
	}
	return r.checkMessages(messages, *checks, how)
}

// channelText names where a message or file went: channel 0 is a DM.
func channelText(channelID int64) string {
	if channelID == 0 {
		return "a DM"
	}
	return fmt.Sprintf("channel %d", channelID)
}

func describeSentMessage(m runtime.SentMessage) string {
	return fmt.Sprintf("%s: %q", channelText(m.ChannelID), m.Content)
}

// inChannel reports whether a message in channelID is one the check looks at: with dm, only a
// DM; otherwise the check's channel, or any channel when channel_id is 0.
func (c MessageCheck) inChannel(channelID int64) bool {
	if c.DM {
		return channelID == 0
	}
	return c.ChannelID == 0 || channelID == c.ChannelID
}

// checkMessages checks sent or edited messages (how says which); each check matches the
// first message in its channel.
func (r *Runner) checkMessages(messages []runtime.SentMessage, checks []MessageCheck, how string) []string {
	var failures []string

	for i, check := range checks {
		// The nth message (the first by default) in the check's channel, or of any channel
		var found *runtime.SentMessage
		n := max(check.Nth, 1)
		for j := range messages {
			if check.inChannel(messages[j].ChannelID) {
				if n--; n == 0 {
					found = &messages[j]
					break
				}
			}
		}

		if found == nil {
			which := "no message"
			if check.Nth > 1 {
				which = fmt.Sprintf("no message #%d", check.Nth)
			} else if check.ChannelID == 0 && !check.DM {
				which = "no messages"
			}
			where := ""
			if check.DM {
				where = " in a DM"
			} else if check.ChannelID != 0 {
				where = fmt.Sprintf(" in channel %d", check.ChannelID)
			}
			failures = append(failures, fmt.Sprintf("%s message check %d: %s %s%s", how, i, which, how, where))
			continue
		}

		if check.ContentEquals != nil && found.Content != *check.ContentEquals {
			failures = append(failures,
				fmt.Sprintf("message check %d: content mismatch:\n  expected: %q\n  got:      %q",
					i, *check.ContentEquals, found.Content))
		}

		if check.ContentContains != "" && !strings.Contains(found.Content, check.ContentContains) {
			failures = append(failures,
				fmt.Sprintf("message check %d: content should contain %q but got: %q",
					i, check.ContentContains, found.Content))
		}

		if check.HasEmbed && len(found.Embeds) == 0 {
			failures = append(failures,
				fmt.Sprintf("message check %d: expected embed but none found", i))
		}

		if check.EmbedContains != "" {
			if len(found.Embeds) == 0 {
				failures = append(failures,
					fmt.Sprintf("message check %d: expected an embed containing %q but none found", i, check.EmbedContains))
			} else {
				var matched bool
				var embeds []string
				for _, e := range found.Embeds {
					embed := embedJSON(e)
					embeds = append(embeds, embed)
					if strings.Contains(embed, check.EmbedContains) {
						matched = true
						break
					}
				}
				if !matched {
					failures = append(failures,
						fmt.Sprintf("message check %d: embed should contain %q but the embeds are:\n%s",
							i, check.EmbedContains, strings.Join(embeds, "\n---\n")))
				}
			}
		}

		if check.ComponentsContains != "" {
			if len(found.Components) == 0 {
				failures = append(failures,
					fmt.Sprintf("message check %d: expected components containing %q but none found",
						i, check.ComponentsContains))
			} else {
				var matched bool
				var rows []string
				for _, c := range found.Components {
					row := readableJSON(c)
					rows = append(rows, row)
					if strings.Contains(row, check.ComponentsContains) {
						matched = true
						break
					}
				}
				if !matched {
					failures = append(failures,
						fmt.Sprintf("message check %d: components should contain %q but the rows are:\n%s",
							i, check.ComponentsContains, strings.Join(rows, "\n---\n")))
				}
			}
		}

		if check.EmbedTitle != "" {
			var titles []string
			var matched bool
			for _, e := range found.Embeds {
				if e == nil {
					continue
				}
				title := e.Title
				titles = append(titles, title)
				if title == check.EmbedTitle {
					matched = true
					break
				}
			}
			switch {
			case matched:
				// found
			case len(found.Embeds) == 0:
				failures = append(failures,
					fmt.Sprintf("message check %d: expected an embed titled %q but the message has none", i, check.EmbedTitle))
			default:
				failures = append(failures,
					fmt.Sprintf("message check %d: no embed titled %q; titles found: %q",
						i, check.EmbedTitle, titles))
			}
		}

		if check.SentAfterSeconds != nil && found.SentAfterSeconds != *check.SentAfterSeconds {
			failures = append(failures,
				fmt.Sprintf("message check %d: sent_after_seconds mismatch:\n  expected: %d\n  got:      %d",
					i, *check.SentAfterSeconds, found.SentAfterSeconds))
		}

		if check.Ephemeral != nil && found.Ephemeral != *check.Ephemeral {
			failures = append(failures,
				fmt.Sprintf("message check %d: ephemeral mismatch:\n  expected: %v\n  got:      %v",
					i, *check.Ephemeral, found.Ephemeral))
		}

		if f := checkPings(found.Pings, check.Pings); f != "" {
			failures = append(failures, fmt.Sprintf("message check %d: %s", i, f))
		}
	}

	return failures
}

// checkPings compares who a message notifies with the expected pings, if any.
func checkPings(got runtime.Pings, check *PingsCheck) string {
	if check == nil {
		return ""
	}
	users := slices.Compact(slices.Sorted(slices.Values(check.Users)))
	roles := slices.Compact(slices.Sorted(slices.Values(check.Roles)))
	if got.Everyone == check.Everyone && slices.Equal(got.Users, users) && slices.Equal(got.Roles, roles) {
		return ""
	}
	want := runtime.Pings{Everyone: check.Everyone, Users: users, Roles: roles}
	return fmt.Sprintf("pings mismatch:\n  expected: %s\n  got:      %s", want, got)
}

// checkRoleChanges verifies role change assertions.
func (r *Runner) checkRoleChanges(changes []runtime.RoleChange, checks []RoleCheck) []string {
	var failures []string

	for i, check := range checks {
		found := false
		for _, change := range changes {
			if change.UserID == check.UserID && change.RoleID == check.RoleID && change.Action == check.Action &&
				(check.Delay == 0 || change.Delay == time.Duration(check.Delay)) {
				found = true
				break
			}
		}

		if !found {
			failures = append(failures,
				fmt.Sprintf("role check %d: expected %s role %d for user %d but not found",
					i, check.Action, check.RoleID, check.UserID))
		}
	}

	return failures
}

// checkScheduledRuns compares the scheduled runs with the expected list, one by one.
func checkScheduledRuns(runs []runtime.ScheduledRun, checks *[]ScheduledRunCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	for i, check := range *checks {
		switch check.Interaction {
		case "", string(runtime.ScheduledNoInteraction), string(runtime.ScheduledInteractionPending),
			string(runtime.ScheduledInteractionResponded), string(runtime.ScheduledInteractionDeferred):
		default:
			failures = append(failures, fmt.Sprintf("scheduled run check %d: interaction is %q; it takes none, pending, responded or deferred", i, check.Interaction))
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if len(runs) != len(*checks) {
		return []string{fmt.Sprintf("expected %d scheduled runs, got %d: %s", len(*checks), len(runs), describeRuns(runs))}
	}
	for i, check := range *checks {
		run := runs[i]
		data := compactJSON(run.ExecData)
		if (check.Interaction != "" && string(run.Interaction) != check.Interaction) ||
			(check.CCID != 0 && run.CCID != check.CCID) ||
			(check.ChannelID != 0 && run.ChannelID != check.ChannelID) ||
			(check.Delay != 0 && run.Delay != time.Duration(check.Delay)) ||
			(check.Key != nil && (run.Key == nil || *run.Key != *check.Key)) ||
			!strings.Contains(data, check.ExecDataContains) {
			want := fmt.Sprintf("cc %d, channel %d, delay %s", check.CCID, check.ChannelID, time.Duration(check.Delay))
			if check.Key != nil {
				want += fmt.Sprintf(", key %q", *check.Key)
			}
			if check.ExecDataContains != "" {
				want += fmt.Sprintf(", data containing %s", check.ExecDataContains)
			}
			if check.Interaction != "" {
				want += ", interaction " + check.Interaction
			}
			failures = append(failures, fmt.Sprintf("scheduled run %d doesn't match (%s; 0 = any): %s", i, want, describeRuns(runs[i:i+1])))
		}
	}
	return failures
}

// checkDeletions compares the deletions with the expected list, one by one.
func checkDeletions(deletions []runtime.Deletion, checks *[]DeletionCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	for i, c := range *checks {
		switch c.Of {
		case "", "trigger", "message", "response":
		default:
			failures = append(failures, fmt.Sprintf("deletion check %d: of is %q; it takes trigger, message or response", i, c.Of))
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if len(deletions) != len(*checks) {
		return []string{fmt.Sprintf("expected %d deletions, got %d: %s", len(*checks), len(deletions), describeDeletions(deletions))}
	}
	for i, c := range *checks {
		d := deletions[i]
		if (c.Of != "" && d.Of != c.Of) || (c.ChannelID != 0 && d.ChannelID != c.ChannelID) ||
			(c.MessageID != 0 && d.MessageID != c.MessageID) || (c.Delay != nil && d.Delay != time.Duration(*c.Delay)) {
			want := fmt.Sprintf("of %q, channel %d, message %d", c.Of, c.ChannelID, c.MessageID)
			if c.Delay != nil {
				want += fmt.Sprintf(", after %s", time.Duration(*c.Delay))
			}
			failures = append(failures, fmt.Sprintf("deletion %d doesn't match (%s; unset = any): %s", i, want, d))
		}
	}
	return failures
}

// checkExecs compares the exec and execAdmin calls with the expected list, one by one.
func checkExecs(execs []runtime.Exec, checks *[]ExecCheck) []string {
	if checks == nil {
		return nil
	}
	if len(execs) != len(*checks) {
		var got []string
		for _, x := range execs {
			got = append(got, x.String())
		}
		return []string{fmt.Sprintf("expected %d execs, got %d: [%s]", len(*checks), len(execs), strings.Join(got, "; "))}
	}
	var failures []string
	for i, c := range *checks {
		x := execs[i]
		if (c.Line != "" && x.Line != c.Line) || (c.Admin != nil && x.Admin != *c.Admin) ||
			(c.ChannelID != 0 && x.ChannelID != c.ChannelID) {
			failures = append(failures, fmt.Sprintf("exec %d doesn't match (line %q, admin %v, channel %d; unset = any): %s",
				i, c.Line, fmtBoolPtr(c.Admin), c.ChannelID, x))
		}
	}
	return failures
}

func fmtBoolPtr(b *bool) string {
	if b == nil {
		return "any"
	}
	return strconv.FormatBool(*b)
}

// checkReactions compares the reaction changes with the expected list, one by one.
func checkReactions(changes []runtime.ReactionChange, checks *[]ReactionCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	for i, c := range *checks {
		switch c.Action {
		case "", "add", "remove", "remove_emoji", "remove_all":
		default:
			failures = append(failures, fmt.Sprintf("reaction check %d: action is %q; it takes add, remove, remove_emoji or remove_all", i, c.Action))
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if len(changes) != len(*checks) {
		parts := make([]string, len(changes))
		for i, r := range changes {
			parts[i] = r.String()
		}
		return []string{fmt.Sprintf("expected %d reaction changes, got %d: [%s]", len(*checks), len(changes), strings.Join(parts, "; "))}
	}
	for i, c := range *checks {
		r := changes[i]
		if (c.Action != "" && r.Action != c.Action) || (c.Emoji != "" && r.Emoji != c.Emoji) ||
			(c.ChannelID != 0 && r.ChannelID != c.ChannelID) || (c.MessageID != 0 && r.MessageID != c.MessageID) ||
			(c.UserID != 0 && r.UserID != c.UserID) || (c.Response && r.MessageID != 0) {
			want := fmt.Sprintf("action %q, emoji %q, channel %d, message %d, user %d", c.Action, c.Emoji, c.ChannelID, c.MessageID, c.UserID)
			if c.Response {
				want += ", on the response"
			}
			failures = append(failures, fmt.Sprintf("reaction change %d doesn't match (%s; unset = any): %s", i, want, r))
		}
	}
	return failures
}

// checkPins compares the pins and unpins with the expected list, one by one.
func checkPins(pins []runtime.PinChange, checks *[]PinCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	for i, c := range *checks {
		switch c.Action {
		case "", "pin", "unpin":
		default:
			failures = append(failures, fmt.Sprintf("pin check %d: action is %q; it takes pin or unpin", i, c.Action))
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if len(pins) != len(*checks) {
		parts := make([]string, len(pins))
		for i, p := range pins {
			parts[i] = p.String()
		}
		return []string{fmt.Sprintf("expected %d pin changes, got %d: [%s]", len(*checks), len(pins), strings.Join(parts, "; "))}
	}
	for i, c := range *checks {
		p := pins[i]
		if (c.Action != "" && p.Action != c.Action) || (c.ChannelID != 0 && p.ChannelID != c.ChannelID) ||
			(c.MessageID != 0 && p.MessageID != c.MessageID) {
			want := fmt.Sprintf("action %q, channel %d, message %d", c.Action, c.ChannelID, c.MessageID)
			failures = append(failures, fmt.Sprintf("pin change %d doesn't match (%s; unset = any): %s", i, want, p))
		}
	}
	return failures
}

// checkChannelEdits compares the name and topic changes with the expected list, one by one.
func checkChannelEdits(edits []runtime.ChannelEdit, checks *[]ChannelEditCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	if len(edits) != len(*checks) {
		parts := make([]string, len(edits))
		for i, e := range edits {
			parts[i] = e.String()
		}
		return []string{fmt.Sprintf("expected %d channel edits, got %d: [%s]", len(*checks), len(edits), strings.Join(parts, "; "))}
	}
	for i, c := range *checks {
		e := edits[i]
		if (c.Field != "" && e.Field != c.Field) || (c.ChannelID != 0 && e.ChannelID != c.ChannelID) ||
			(c.Value != nil && e.Value != *c.Value) {
			want := fmt.Sprintf("field %q, channel %d", c.Field, c.ChannelID)
			if c.Value != nil {
				want += fmt.Sprintf(", value %q", *c.Value)
			}
			failures = append(failures, fmt.Sprintf("channel edit %d doesn't match (%s; unset = any): %s", i, want, e))
		}
	}
	return failures
}

// checkFiles compares the uploaded files with the expected list, one by one.
func checkFiles(files []runtime.FileUpload, checks *[]FileCheck) []string {
	if checks == nil {
		return nil
	}
	if len(files) != len(*checks) {
		parts := make([]string, len(files))
		for i, f := range files {
			parts[i] = fmt.Sprintf("%q in %s (%d bytes)", f.Filename, channelText(f.ChannelID), len(f.Content))
		}
		return []string{fmt.Sprintf("expected %d files, got %d: [%s]", len(*checks), len(files), strings.Join(parts, "; "))}
	}
	var failures []string
	for i, c := range *checks {
		f := files[i]
		var diffs []string
		if c.DM && f.ChannelID != 0 {
			diffs = append(diffs, fmt.Sprintf("a DM, the file is in channel %d", f.ChannelID))
		} else if !c.DM && c.ChannelID != 0 && f.ChannelID != c.ChannelID {
			diffs = append(diffs, fmt.Sprintf("channel %d, the file is in %d", c.ChannelID, f.ChannelID))
		}
		if c.Filename != "" && f.Filename != c.Filename {
			diffs = append(diffs, fmt.Sprintf("filename %q, the file is %q", c.Filename, f.Filename))
		}
		if c.ContentEquals != nil && f.Content != *c.ContentEquals {
			diffs = append(diffs, fmt.Sprintf("content %s, the file has %s", cutContent(*c.ContentEquals), cutContent(f.Content)))
		}
		if c.ContentContains != "" && !strings.Contains(f.Content, c.ContentContains) {
			diffs = append(diffs, fmt.Sprintf("content containing %s, the file has %s", cutContent(c.ContentContains), cutContent(f.Content)))
		}
		if len(diffs) > 0 {
			failures = append(failures, fmt.Sprintf("file %d doesn't match (%s; unset = any)", i, strings.Join(diffs, "; ")))
		}
	}
	return failures
}

// cutContent quotes file content for a failure message, cut to its first 200 characters
// (whole runes) with "..." when longer, so a big upload doesn't flood the report.
func cutContent(s string) string {
	runes := []rune(s)
	if len(runes) > 200 {
		return strconv.Quote(string(runes[:200]) + "...")
	}
	return strconv.Quote(s)
}

// checkInteractionResponses compares the interaction responses with the expected list,
// one by one. The message checks are sent_messages' (any embed, any action row).
func checkInteractionResponses(responses []runtime.InteractionResponse, checks *[]InteractionResponseCheck) []string {
	if checks == nil {
		return nil
	}
	var failures []string
	for i, c := range *checks {
		switch c.Kind {
		case "", runtime.ResponseMessage, runtime.ResponseFollowup, runtime.ResponseDeferredEdit, runtime.ResponseUpdate,
			runtime.ResponseEdit, runtime.ResponseFollowupEdit, runtime.ResponseModal,
			runtime.ResponseDelete, runtime.ResponseFollowupDelete:
		default:
			failures = append(failures, fmt.Sprintf("interaction response check %d: kind is %q; it takes message, followup, deferred_edit, edit, followup_edit or update (a message), modal, delete or followup_delete", i, c.Kind))
		}
	}
	if len(failures) > 0 {
		return failures
	}
	if len(responses) != len(*checks) {
		parts := make([]string, len(responses))
		for i, r := range responses {
			parts[i] = r.String()
		}
		return []string{fmt.Sprintf("expected %d interaction responses, got %d: [%s]", len(*checks), len(responses), strings.Join(parts, "; "))}
	}
	for i, c := range *checks {
		r := responses[i]
		if (c.Kind != "" && r.Kind != c.Kind) || (c.Ephemeral != nil && r.Ephemeral != *c.Ephemeral) {
			failures = append(failures, fmt.Sprintf("interaction response %d doesn't match (kind %q, ephemeral %s; unset = any): %s",
				i, c.Kind, fmtBoolPtr(c.Ephemeral), r))
		}
		if c.Delay != nil {
			switch {
			case !r.IsDelete():
				failures = append(failures, fmt.Sprintf("interaction response %d: delay applies only to a delete (kind delete or followup_delete), and this response is not one: %s", i, r))
			case r.Delay != time.Duration(*c.Delay):
				failures = append(failures, fmt.Sprintf("interaction response %d: the delay is %s, want %s: %s", i, r.Delay, time.Duration(*c.Delay), r))
			}
		}
		if (c.Title != nil && r.Title != *c.Title) || (c.CustomID != nil && r.CustomID != *c.CustomID) ||
			(c.Fields != nil && !slices.Equal(r.Fields, *c.Fields)) {
			failures = append(failures, fmt.Sprintf("interaction response %d: the modal doesn't match "+
				"(title, custom_id and fields exactly; unset = any): %s", i, r))
		}
		failures = append(failures, checkModalTexts(i, r, "field_values", "value", c.FieldValues, r.FieldValues)...)
		failures = append(failures, checkModalTexts(i, r, "placeholders", "placeholder", c.Placeholders, r.Placeholders)...)
		if c.ContentEquals != nil && r.Kind == runtime.ResponseModal {
			failures = append(failures, fmt.Sprintf("interaction response %d: content_equals applies only to "+
				"a message, and this response is a modal, which has no content: %s", i, r))
		}
		msg := runtime.SentMessage{ID: r.MessageID, ChannelID: r.ChannelID, Content: r.Content, Embeds: r.Embeds, Components: r.Components}
		check := MessageCheck{ContentEquals: c.ContentEquals, ContentContains: c.ContentContains, EmbedTitle: c.EmbedTitle,
			EmbedContains: c.EmbedContains, ComponentsContains: c.ComponentsContains}
		for _, f := range (&Runner{}).checkMessages([]runtime.SentMessage{msg}, []MessageCheck{check}, "interaction response") {
			failures = append(failures, fmt.Sprintf("interaction response %d: %s", i, f))
		}
	}
	return failures
}

// checkModalTexts checks a modal's prefilled values or placeholders (what is "value" or
// "placeholder", key the check's YAML name) against the listed field IDs, in sorted order.
// A listed ID that isn't a field of the modal fails on its own, so a typo can't pass as "".
// Only a modal has fields, so a listed text on any other response fails once, naming it.
func checkModalTexts(i int, r runtime.InteractionResponse, key, what string, want, got map[string]string) []string {
	if len(want) > 0 && r.Kind != runtime.ResponseModal {
		return []string{fmt.Sprintf("interaction response %d: %s applies only to a modal, and this "+
			"response is not one: %s", i, key, r)}
	}
	var failures []string
	for _, id := range slices.Sorted(maps.Keys(want)) {
		if !slices.Contains(r.Fields, id) {
			failures = append(failures, fmt.Sprintf(
				"interaction response %d: %s lists field %q, which isn't a field of the modal (fields %q)",
				i, what, id, r.Fields))
			continue
		}
		if actual := got[id]; actual != want[id] {
			failures = append(failures, fmt.Sprintf("interaction response %d: field %q %s is %q, want %q",
				i, id, what, actual, want[id]))
		}
	}
	return failures
}

func describeDeletions(deletions []runtime.Deletion) string {
	parts := make([]string, len(deletions))
	for i, d := range deletions {
		parts[i] = d.String()
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

func describeRuns(runs []runtime.ScheduledRun) string {
	var parts []string
	for _, r := range runs {
		s := fmt.Sprintf("cc %d in channel %d after %s", r.CCID, r.ChannelID, r.Delay)
		if r.Key != nil {
			s += fmt.Sprintf(" (key %q)", *r.Key)
		}
		s += ", interaction " + string(r.Interaction)
		parts = append(parts, s+" with "+compactJSON(r.ExecData))
	}
	return "[" + strings.Join(parts, "; ") + "]"
}

func containsAny(items []string, substr string) bool {
	for _, item := range items {
		if strings.Contains(item, substr) {
			return true
		}
	}
	return false
}

// RunTests executes multiple test cases and returns results.
func (r *Runner) RunTests(tests []*TestCase) []*TestResult {
	r.duplicateNames = findDuplicateNames(tests)

	// The pool runs only when CI && !UpdateSnapshots && !StopOnFail. The first two
	// keep every snapshot path a compare (a missing snapshot fails in CI instead of
	// being written, snapshot.go's checkSnapshot), so writeSnapshot's
	// read-modify-write of its file never runs concurrently; StopOnFail needs the
	// sequential loop's early exit, which a pool can't give.
	if r.config.CI && !r.config.UpdateSnapshots && !r.config.StopOnFail {
		return r.runTestsParallel(tests)
	}

	var results []*TestResult
	for _, tc := range tests {
		result := r.RunTest(tc)
		results = append(results, result)

		if r.config.StopOnFail && !result.Passed {
			break
		}
	}

	return results
}

// runTestsParallel runs tests on a worker pool, results in input order: each
// worker writes only results[i] for the indices it takes, distinct indices so no
// lock is needed. r.duplicateNames is written once in RunTests before the pool
// starts and only read here.
func (r *Runner) runTestsParallel(tests []*TestCase) []*TestResult {
	r.parallelTaken = true // written once, before the workers start
	results := make([]*TestResult, len(tests))
	indices := make(chan int)

	workers := goruntime.GOMAXPROCS(0)
	if workers > len(tests) {
		workers = len(tests)
	}
	var wg sync.WaitGroup
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range indices {
				results[i] = r.RunTest(tests[i])
			}
		}()
	}
	for i := range tests {
		indices <- i
	}
	close(indices)
	wg.Wait()
	return results
}
