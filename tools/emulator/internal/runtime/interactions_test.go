package runtime

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

func TestCheckMatchComponent(t *testing.T) {
	pager := Trigger{Type: "Message Component", Text: `^pg:(\w+):(\d+)$`}
	tests := []struct {
		name     string
		t        Trigger
		cID      string
		match    bool
		stripped string
		args     []string
	}{
		{"anchored regex", pager, "pg:stale:2", true, "", []string{"pg:stale:2"}},
		{"case-insensitive by default", pager, "PG:stale:2", true, "", []string{"PG:stale:2"}},
		{"case-sensitive", Trigger{Type: "Component", Text: "^pg:", CaseSensitive: true}, "PG:x", false, "", nil},
		{"no match", pager, "confirm:delete:7", false, "", nil},
		{"the rest is split into arguments", Trigger{Type: "Component", Text: "^bucket"}, "bucket a b",
			true, " a b", []string{"bucket", "a", "b"}},
		{"a message trigger never matches a click", Trigger{Type: "Command", Text: "pg"}, "pg", false, "", nil},
	}
	for _, tt := range tests {
		match, stripped, args := CheckMatchComponent(tt.t, tt.cID)
		if match != tt.match || stripped != tt.stripped || !reflect.DeepEqual(args, tt.args) {
			t.Errorf("%s: got %v %q %q", tt.name, match, stripped, args)
		}
	}
}

func TestReadDeferMode(t *testing.T) {
	for src, want := range map[string]DeferMode{
		"{{/* Trigger type: `Message Component` */}}":                    DeferModeNone,
		"{{/* Defer mode: `None` */}}":                                   DeferModeNone,
		"{{/* Defer mode: `Message Response` */}}":                       DeferModeMessage,
		"{{/* Defer mode: `ephemeral message response` */}}":             DeferModeEphemeral,
		"{{- /*\n  Defer mode: `Update Message Response`\n*/ -}}\nhello": DeferModeUpdate,
	} {
		if got := ReadDeferMode(src); got != want {
			t.Errorf("%q: got %v, want %v", src, got, want)
		}
	}
	err := ValidateHeader("{{/* Defer mode: `Later` */}}")
	if err == nil || !strings.Contains(err.Error(), "isn't one of the panel's") {
		t.Errorf("a bad defer mode should fail the header: %v", err)
	}
	if err := ValidateHeader("{{/* Defer mode: `Update Message Response` */}}"); err != nil {
		t.Errorf("a panel label is valid: %v", err)
	}
}

// componentCtx is a run answering a click on message 7 in the run's channel.
func componentCtx(t *testing.T, trigger Trigger, customID string, mode DeferMode) *ExecutionContext {
	t.Helper()
	ctx := newCtx(false, true)
	ctx.Messages = append(ctx.Messages, types.CtxMessage{ID: 7, ChannelID: ctx.ChannelID, GuildID: ctx.GuildID,
		Author: botUser, Content: "page 1"})
	click := ComponentClick{CustomID: customID, MessageID: 7, ComponentType: types.ButtonComponent}
	if err := ctx.SetInteractionComponent(trigger, click, mode); err != nil {
		t.Fatalf("SetInteractionComponent: %v", err)
	}
	return ctx
}

func TestSetInteractionComponent(t *testing.T) {
	pager := Trigger{Type: "Message Component", Text: `^pg:(\w+):(\d+)$`}
	ctx := componentCtx(t, pager, "pg:stale:2", DeferModeNone)
	if ctx.Interaction.RespondedTo || ctx.Interaction.Deferred {
		t.Error("nothing responded yet")
	}
	if ctx.Interaction.Type != types.InteractionMessageComponent || ctx.Interaction.Message.ID != 7 {
		t.Errorf("interaction: %+v", ctx.Interaction.Interaction)
	}
	if got := ctx.Interaction.Data.(types.MessageComponentInteractionData).CustomID; got != "templates-pg:stale:2" {
		t.Errorf("the raw custom ID keeps the prefix: %q", got)
	}
	if ctx.Component.CustomID != "pg:stale:2" || ctx.Component.Cmd != "pg:stale:2" || len(ctx.Component.CmdArgs) != 0 {
		t.Errorf("component data: %+v", ctx.Component)
	}
	if sendType, token := ctx.tokenArg(nil); token != ctx.Interaction.Token || sendType != sendMessageInteractionResponse {
		t.Errorf("nil token is the current interaction's response: %v %q", sendType, token)
	}
	if sendType, _ := ctx.tokenArg(ctx.Interaction.Token); sendType != sendMessageInteractionResponse {
		t.Error("the interaction's own token is accepted")
	}
	if _, token := ctx.tokenArg("not a token"); token != "" {
		t.Errorf("a token that doesn't decode is invalid: %q", token)
	}
	data := ctx.BuildTemplateData()
	if data["IsButton"] != true || data["CustomID"] != "pg:stale:2" || data["StrippedID"] != "" {
		t.Errorf("data keys: %v %v %v", data["IsButton"], data["CustomID"], data["StrippedID"])
	}
	if msg := data["Message"].(*types.CtxMessage); msg.Author.ID != ctx.UserID || msg.Member == nil || msg.ID != 7 {
		t.Errorf(".Message is the clicked message by the clicker: %+v", msg)
	}
	if ctx.Messages[0].Author.ID != botUser.ID {
		t.Error("the stored message keeps its real author")
	}

	// A mismatch is a trigger mismatch a no_trigger test can detect
	other := newCtx(false, true)
	other.Messages = ctx.Messages
	err := other.SetInteractionComponent(pager, ComponentClick{CustomID: "confirm:1", MessageID: 7}, DeferModeNone)
	if err == nil || !strings.Contains(err.Error(), "doesn't match") {
		t.Errorf("want a mismatch, got %v", err)
	}
	if _, ok := err.(*triggerMismatchError); !ok {
		t.Errorf("a mismatch unwraps to ErrTriggerMismatch: %T", err)
	}
	err = other.SetInteractionComponent(pager, ComponentClick{CustomID: "pg:a:1", MessageID: 8}, DeferModeNone)
	if err == nil || !strings.Contains(err.Error(), "isn't a message in channel") {
		t.Errorf("an undeclared message is refused: %v", err)
	}

	// A deferral counts as the response
	deferred := componentCtx(t, pager, "pg:stale:2", DeferModeEphemeral)
	if !deferred.Interaction.RespondedTo || !deferred.Interaction.Deferred {
		t.Error("a defer mode responds before the run")
	}
}

func TestInteractionResponseErrors(t *testing.T) {
	ctx := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeNone)
	e := NewEngine(ctx)
	if _, err := e.updateMessage("updateMessage", true, "one"); err != nil {
		t.Fatalf("first update: %v", err)
	}
	_, err := e.updateMessage("updateMessage", true, "two")
	if err == nil || err.Error() != "cannot respond to an interaction > 1 time; consider using a followup" {
		t.Errorf("second update: %v", err)
	}
	if len(ctx.InteractionResponses) != 1 || ctx.InteractionResponses[0].Kind != ResponseUpdate {
		t.Errorf("one update recorded: %+v", ctx.InteractionResponses)
	}
	if ctx.Messages[0].Content != "one" || ctx.Interaction.Message.Content != "one" {
		t.Error("the update edits the channel's message and the interaction's copy")
	}
	// After the update, sendResponse is a followup, with the message's ID for RetID
	id, err := e.sendResponse("sendResponseRetID", true, true, nil, "more")
	if err != nil || id == "" || ctx.InteractionResponses[1].Kind != ResponseFollowup {
		t.Errorf("followup: %v %v %+v", id, err, ctx.InteractionResponses)
	}

	plain := newCtx(false, true)
	pe := NewEngine(plain)
	if _, err := pe.updateMessage("updateMessage", true, "x"); err == nil ||
		err.Error() != "no interaction data in context; consider editMessage or editResponse" {
		t.Errorf("updateMessage without an interaction: %v", err)
	}
	if _, err := pe.sendResponse("sendResponse", true, false, nil, "x"); err == nil || err.Error() != "invalid interaction token" {
		t.Errorf("sendResponse without an interaction: %v", err)
	}
	if pe.ephemeralResponse(); plain.ephemeralResponse {
		t.Error("ephemeralResponse is a no-op without an interaction")
	}
}

// TestUpdateMessageChecksTheInteractionBeforeCounting pins the vendor order
// (context_interactions.go:376-380): at the api_call cap with no interaction the error is
// the no-interaction one; with one, the cap's error (strict), and lenient mode goes on.
func TestUpdateMessageChecksTheInteractionBeforeCounting(t *testing.T) {
	// Through the function map, as a template calls it (the withLimits wrapper included)
	plain := newCtx(true, true)
	plain.Counters["api_call"] = limitAPI.premium
	update := NewEngine(plain).BuildFuncMap()["updateMessage"].(func(interface{}) (interface{}, error))
	_, err := update("x")
	if err == nil || err.Error() != errNoInteractionUpdate.Error() {
		t.Errorf("no interaction at the cap: %v", err)
	}
	if plain.Counters["api_call"] != limitAPI.premium {
		t.Error("nothing counted without an interaction")
	}

	strict := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeNone)
	strict.Strict = true
	strict.Counters["api_call"] = limitAPI.premium
	if _, err := NewEngine(strict).updateMessage("updateMessage", true, "x"); err == nil ||
		err.Error() != ErrTooManyAPICalls.Error() {
		t.Errorf("at the cap with -strict: %v", err)
	}

	lenient := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeNone)
	lenient.Counters["api_call"] = limitAPI.premium
	if _, err := NewEngine(lenient).updateMessage("updateMessage", true, "x"); err != nil ||
		len(lenient.InteractionResponses) != 1 || len(kinds(lenient, KindLimit)) != 1 {
		t.Errorf("at the cap, lenient: err %v, %d responses, warnings %q", err,
			len(lenient.InteractionResponses), kinds(lenient, KindLimit))
	}
}

// TestDeferredMessageResponseStaysVisible pins that ephemeralResponse can't make a
// Message Response deferral ephemeral (only the Ephemeral defer mode is), while the
// response reactions are still skipped.
func TestDeferredMessageResponseStaysVisible(t *testing.T) {
	ctx := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeMessage)
	ctx.ephemeralResponse = true
	ctx.responseReactions = []string{"👋"}
	ctx.respondWithOutput("done")
	r := ctx.InteractionResponses[0]
	if r.Kind != ResponseDeferredEdit || r.Ephemeral || ctx.SentMessages[0].Ephemeral {
		t.Errorf("a deferred Message Response stays visible: %+v", r)
	}
	if len(ctx.Reactions) != 0 {
		t.Error("ephemeralResponse still skips the response reactions")
	}
	if len(ctx.Messages) != 2 {
		t.Errorf("a visible message is in the channel: %d messages", len(ctx.Messages))
	}
}

// TestClickNeedsADeclaredMessage pins that the clicked message must be in messages: (or
// sent), never the trigger message knownMessage falls back to.
func TestClickNeedsADeclaredMessage(t *testing.T) {
	ctx := newCtx(false, true) // no messages: the default trigger message has ID 234567890
	if ctx.knownMessage(ctx.ChannelID, ctx.MessageID) == nil {
		t.Fatal("positive control: knownMessage finds the trigger message")
	}
	click := ComponentClick{CustomID: "pg:1", MessageID: ctx.MessageID, ComponentType: types.ButtonComponent}
	err := ctx.SetInteractionComponent(Trigger{Type: "Component", Text: "^pg:"}, click, DeferModeNone)
	if err == nil || !strings.Contains(err.Error(), "isn't a message in channel") {
		t.Errorf("the trigger message isn't a clicked message: %v", err)
	}
}

func TestRespondWithOutput(t *testing.T) {
	// The output is the response, then a followup
	ctx := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeNone)
	ctx.ephemeralResponse = true
	ctx.responseReactions = []string{"👋"}
	ctx.respondWithOutput("hello")
	ctx.respondWithOutput("again")
	if len(ctx.InteractionResponses) != 2 || ctx.InteractionResponses[0].Kind != ResponseMessage ||
		!ctx.InteractionResponses[0].Ephemeral || ctx.InteractionResponses[1].Kind != ResponseFollowup {
		t.Errorf("responses: %+v", ctx.InteractionResponses)
	}
	if len(ctx.Reactions) != 0 {
		t.Error("an ephemeral response gets no response reactions")
	}
	if len(ctx.SentMessages) != 2 || !ctx.SentMessages[0].Ephemeral || len(ctx.Messages) != 1 {
		t.Errorf("ephemeral messages are sent but not in the channel's messages: %d sent, %d in channel",
			len(ctx.SentMessages), len(ctx.Messages))
	}

	// Under Update Message Response the deferred edit is of the clicked message
	upd := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeUpdate)
	upd.respondWithOutput("edited")
	if len(upd.EditedMessages) != 1 || upd.Messages[0].Content != "edited" || upd.Interaction.Deferred ||
		upd.InteractionResponses[0].Kind != ResponseDeferredEdit || len(upd.SentMessages) != 0 {
		t.Errorf("deferred update: edits %+v, responses %+v", upd.EditedMessages, upd.InteractionResponses)
	}

	// Under Ephemeral Message Response the deferred edit is a new ephemeral message
	eph := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeEphemeral)
	eph.respondWithOutput("done")
	if len(eph.SentMessages) != 1 || !eph.SentMessages[0].Ephemeral || eph.InteractionResponses[0].Kind != ResponseDeferredEdit {
		t.Errorf("deferred ephemeral: %+v", eph.InteractionResponses)
	}
}

// slashCtxNoOptions is a slash run of a command without options or subcommands: an
// interaction nobody has responded to.
func slashCtxNoOptions(t *testing.T, mode DeferMode) *ExecutionContext {
	t.Helper()
	ctx, err := slashCtx(t, "{{/* Trigger type: `Slash Command`\nTrigger: `probe` */}}", SlashInvocation{}, mode)
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}

// TestRefusedEditResponseChangesNothing: an edit of a deferred original that Discord
// refuses leaves the clicked message and the deferral as they were
// (context_interactions.go:210-213 clears Deferred on success only). Over-long content is
// refused under strict (lenient warns and records it, see checkSend); a repeated custom_id
// is refused in either mode.
func TestRefusedEditResponseChangesNothing(t *testing.T) {
	overLong := func(ctx *ExecutionContext) error {
		_, err := NewEngine(ctx).editResponse("editResponse", true, nil, 0, strings.Repeat("x", 2001))
		return err
	}
	twins := func(ctx *ExecutionContext) error {
		_, err := run(t, ctx, `{{editResponse nil 0 (complexMessage "content" "x" "buttons" (cslice `+
			`(sdict "label" "a" "custom_id" "same") (sdict "label" "b" "custom_id" "same")))}}`)
		return err
	}
	for name, tc := range map[string]struct {
		strict bool
		edit   func(*ExecutionContext) error
	}{"strict, over-long": {true, overLong}, "lenient, twin button": {false, twins}} {
		for mode, ctx := range map[string]*ExecutionContext{
			"update":    componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeUpdate),
			"ephemeral": slashCtxNoOptions(t, DeferModeEphemeral),
		} {
			ctx.Strict = tc.strict
			before := ""
			if ctx.Interaction.Message != nil {
				before = ctx.Interaction.Message.Content
			}
			err := tc.edit(ctx)
			if (err != nil) != tc.strict || (!tc.strict && len(kinds(ctx, KindLimit)) != 1) {
				t.Errorf("%s/%s: not refused: err %v, warnings %q", name, mode, err, kinds(ctx, KindLimit))
			}
			if !ctx.Interaction.Deferred || len(ctx.EditedMessages) != 0 {
				t.Errorf("%s/%s: the refused edit left a trace: deferred %v, %d edits", name, mode,
					ctx.Interaction.Deferred, len(ctx.EditedMessages))
			}
			if m := ctx.Interaction.Message; m != nil && m.Content != before {
				t.Errorf("%s/%s: the clicked message changed (%d characters)", name, mode, len(m.Content))
			}
			if _, err := NewEngine(ctx).editResponse("editResponse", true, nil, 0, "ok"); err != nil ||
				ctx.Interaction.Deferred || !ctx.Interaction.RespondedTo {
				t.Errorf("%s/%s: a good edit after it: err %v, deferred %v", name, mode, err, ctx.Interaction.Deferred)
			}
		}
	}

	// a modal no message opened: its Update deferral failed, so there is no original
	failed := modalCtx(t, false, DeferModeUpdate)
	failed.Strict = true
	if _, err := NewEngine(failed).editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		!strings.Contains(explain(err), "the interaction has no response to edit") ||
		len(failed.EditedMessages) != 0 {
		t.Errorf("a failed deferral: err %v, %d edits", err, len(failed.EditedMessages))
	}
}

// TestExpiredInteractionRefusesTheFirstResponse pins the closed 3-second window: each way
// to answer first is Discord's 10062, records nothing and leaves RespondedTo false
// (context_interactions.go:336-344), so a later editResponse has no original to edit.
func TestExpiredInteractionRefusesTheFirstResponse(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.Strict, ctx.Interaction.Expired = true, true
	e := NewEngine(ctx)
	if _, err := e.sendResponse("sendResponse", true, false, nil, "ack"); err == nil ||
		err.Error() != errUnknownInteraction.Error() {
		t.Errorf("sendResponse: %v", err)
	}
	if _, err := e.editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		err.Error() != errUnknownMessage.Error() {
		t.Errorf("editResponse after the failed ack: %v", err)
	}
	if ctx.Interaction.RespondedTo || len(ctx.InteractionResponses) != 0 || len(ctx.SentMessages) != 0 {
		t.Errorf("a refused response left a trace: %+v / %+v", ctx.InteractionResponses, ctx.SentMessages)
	}

	lenient := slashCtxNoOptions(t, DeferModeNone)
	lenient.Interaction.Expired = true
	if _, err := NewEngine(lenient).sendResponse("sendResponse", true, false, nil, "ack"); err != nil ||
		len(kinds(lenient, KindLimit)) != 1 {
		t.Errorf("lenient: err %v, warnings %q", err, kinds(lenient, KindLimit))
	}
	lenient.respondWithOutput("printed")
	if w := kinds(lenient, KindResponse); len(w) != 1 || !strings.Contains(w[0], "10062") ||
		len(lenient.InteractionResponses) != 0 {
		t.Errorf("printed output: warnings %q, responses %+v", w, lenient.InteractionResponses)
	}
}

// ackWithEmbed is a first response carrying an embed, as a slash command's ack might.
const ackWithEmbed = `{{ sendResponse nil (complexMessage "content" "Working…" "ephemeral" true
	"embed" (cembed "title" "Hold on")) }}`

// TestEditResponseEditsTheOriginalInPlace pins the original path
// (context_interactions.go:207-213): msgID 0 edits the response the run sent, keeping
// what the payload leaves out (a content-only edit keeps the embed), with the original's
// visibility; the message sent stays on record as sent, and the edit is its own record.
func TestEditResponseEditsTheOriginalInPlace(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	if out, err := run(t, ctx, ackWithEmbed); err != nil || out != "" {
		t.Fatalf("ack: out %q err %v", out, err)
	}
	e := NewEngine(ctx)
	ackID := ctx.InteractionResponses[0].MessageID
	if _, err := e.editResponse("editResponse", true, nil, 0, "Posted the Opening Announcement."); err != nil {
		t.Fatalf("edit: %v", err)
	}
	if len(ctx.InteractionResponses) != 2 {
		t.Fatalf("responses: %+v", ctx.InteractionResponses)
	}
	ack, edit := ctx.InteractionResponses[0], ctx.InteractionResponses[1]
	if ack.Kind != ResponseMessage || ack.Content != "Working…" {
		t.Errorf("the record of what was sent stays as sent: %+v", ack)
	}
	if edit.Kind != ResponseEdit || edit.MessageID != ackID || !edit.Ephemeral ||
		edit.Content != "Posted the Opening Announcement." || len(edit.Embeds) != 1 {
		t.Errorf("the edit: %+v", edit)
	}
	if len(ctx.EditedMessages) != 1 || ctx.EditedMessages[0].Content != "Posted the Opening Announcement." ||
		!ctx.EditedMessages[0].Ephemeral {
		t.Errorf("edited_messages: %+v", ctx.EditedMessages)
	}
	if !ctx.Interaction.RespondedTo || ctx.Interaction.Deferred {
		t.Error("the interaction counts as responded to")
	}
	// A later response is a followup, not a second edit of the original
	if _, err := e.sendResponse("sendResponse", true, false, nil, "more"); err != nil ||
		ctx.InteractionResponses[2].Kind != ResponseFollowup {
		t.Errorf("after the edit: %v %+v", err, ctx.InteractionResponses[2])
	}

	// An empty content keeps the message's text (WebhookParams leaves it out)
	if _, err := e.editResponse("editResponse", true, nil, 0, ""); err != nil {
		t.Fatal(err)
	} else if last := ctx.InteractionResponses[len(ctx.InteractionResponses)-1]; last.Content != "Posted the Opening Announcement." {
		t.Errorf("an empty content keeps the text: %+v", last)
	}
}

// TestEditResponseEditsAFollowupById pins the followup path (context_interactions.go:
// 214-215): a nonzero msgID edits that followup, with its visibility.
func TestEditResponseEditsAFollowupById(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	e := NewEngine(ctx)
	if _, err := e.sendResponse("sendResponse", true, false, nil, "ack"); err != nil {
		t.Fatal(err)
	}
	job := &types.MessageSend{Content: "Queued", Ephemeral: true,
		Embeds: []*types.MessageEmbed{{Title: "Job"}}}
	followupID, err := e.sendResponse("sendResponseRetID", true, true, nil, job)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.editResponse("editResponse", true, nil, followupID, "Done."); err != nil {
		t.Fatalf("edit: %v", err)
	}
	last := ctx.InteractionResponses[len(ctx.InteractionResponses)-1]
	if last.Kind != ResponseFollowupEdit || last.MessageID != ctx.InteractionResponses[1].MessageID ||
		!last.Ephemeral || last.Content != "Done." || len(last.Embeds) != 1 {
		t.Errorf("the followup edit: %+v (id %v)", last, followupID)
	}
	if ctx.InteractionResponses[1].Content != "Queued" {
		t.Error("the followup's own record stays as sent")
	}
}

// TestEditedPublicFollowupKeepsItsAuthor: a public followup is in the channel, and an edit of it
// by ID leaves the bot as its author, which getMessage reads back from the stored message.
func TestEditedPublicFollowupKeepsItsAuthor(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	e := NewEngine(ctx)
	if _, err := e.sendResponse("sendResponse", true, false, nil, "ack"); err != nil {
		t.Fatal(err)
	}
	followupID, err := e.sendResponse("sendResponseRetID", true, true, nil,
		&types.MessageSend{Content: "Queued"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.editResponse("editResponse", true, nil, followupID, "Done."); err != nil {
		t.Fatalf("edit: %v", err)
	}
	m := e.getMessage(nil, followupID)
	if m == nil || m.Author == nil || m.Author.ID != BotUserID || m.Content != "Done." {
		t.Errorf("the edited followup: %+v", m)
	}
}

// TestEditResponseRefusals pins the errors (context_interactions.go:174-185 for the two
// vendor ones; 10008 is the emulator's stand-in for an original nobody responded with or
// a followup the run didn't send): an error with -strict or inside {{try}}, else a warning
// and nothing edited.
func TestEditResponseRefusals(t *testing.T) {
	plain := newCtx(false, true)
	if _, err := NewEngine(plain).editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		err.Error() != "no interaction data in context" {
		t.Errorf("without an interaction: %v", err)
	}

	strict := slashCtxNoOptions(t, DeferModeNone)
	strict.Strict = true
	if _, err := NewEngine(strict).editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		err.Error() != errUnknownMessage.Error() ||
		explain(err) != "editResponse: Discord refuses this ("+errUnknownMessage.Error()+"): the interaction has no response to edit" {
		t.Errorf("before any response: %v / %s", err, explain(err))
	}
	if _, err := NewEngine(strict).sendResponse("sendResponse", true, false, nil, "ack"); err != nil {
		t.Fatal(err)
	}
	if _, err := NewEngine(strict).editResponse("editResponse", true, nil, 987, "x"); err == nil ||
		!strings.Contains(explain(err), "the interaction has no followup 987 to edit") {
		t.Errorf("an unknown followup: %v / %s", err, explain(err))
	}
	if _, err := NewEngine(strict).editResponse("editResponse", true, "not base64", 0, "x"); err == nil ||
		err.Error() != "invalid interaction token" {
		t.Errorf("a bad token: %v", err)
	}
	if len(strict.InteractionResponses) != 1 || len(strict.EditedMessages) != 0 {
		t.Errorf("nothing recorded for a refused edit: %+v", strict.InteractionResponses)
	}

	// lenient: a warning, and the call succeeds
	lenient := slashCtxNoOptions(t, DeferModeNone)
	if _, err := NewEngine(lenient).editResponse("editResponse", true, nil, 0, "x"); err != nil ||
		len(lenient.InteractionResponses) != 0 || len(kinds(lenient, KindLimit)) != 1 {
		t.Errorf("lenient: err %v, %d responses, warnings %q", err,
			len(lenient.InteractionResponses), kinds(lenient, KindLimit))
	}

	// At the api_call cap, with -strict, the cap's error (the check after the interaction)
	capped := slashCtxNoOptions(t, DeferModeNone)
	capped.Strict = true
	capped.Counters["api_call"] = limitAPI.premium
	if _, err := NewEngine(capped).editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		err.Error() != ErrTooManyAPICalls.Error() {
		t.Errorf("at the cap: %v", err)
	}
}

// TestEditResponseAfterADeferral pins the deferral cases: the edit is the original (the
// "thinking..." message), ephemeral only under the Ephemeral deferral, and leaves the
// interaction no longer deferred; under Update Message Response it is the clicked message.
func TestEditResponseAfterADeferral(t *testing.T) {
	ephemeral := slashCtxNoOptions(t, DeferModeEphemeral)
	if _, err := NewEngine(ephemeral).editResponse("editResponse", true, nil, 0, "Done."); err != nil {
		t.Fatal(err)
	}
	if r := ephemeral.InteractionResponses[0]; r.Kind != ResponseEdit || !r.Ephemeral || r.Content != "Done." {
		t.Errorf("deferred ephemeral: %+v", r)
	}
	if ephemeral.Interaction.Deferred || !ephemeral.Interaction.RespondedTo {
		t.Error("no longer deferred")
	}
	// The printed output after it is a followup
	ephemeral.respondWithOutput("later")
	if last := ephemeral.InteractionResponses[len(ephemeral.InteractionResponses)-1]; last.Kind != ResponseFollowup {
		t.Errorf("after the edit of a deferral: %+v", last)
	}

	visible := slashCtxNoOptions(t, DeferModeMessage)
	if _, err := NewEngine(visible).editResponse("editResponse", true, nil, 0, "Done."); err != nil {
		t.Fatal(err)
	}
	if r := visible.InteractionResponses[0]; r.Ephemeral {
		t.Errorf("a Message Response deferral stays visible: %+v", r)
	}

	update := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeUpdate)
	if _, err := NewEngine(update).editResponse("editResponse", true, nil, 0, "page 2"); err != nil {
		t.Fatal(err)
	}
	if r := update.InteractionResponses[0]; r.Kind != ResponseEdit || r.MessageID != 7 || r.Content != "page 2" ||
		update.Interaction.Message.Content != "page 2" || update.Messages[0].Content != "page 2" {
		t.Errorf("under Update: %+v msg %q %q", r, update.Interaction.Message.Content, update.Messages[0].Content)
	}
}

// TestEditResponseAcrossAnExecCC pins the /staff shape: the root acks ephemerally, then an
// execCC child (tmplextensions.go:240-243 hands it the caller's Interaction pointer) edits
// that original with editResponse nil 0. The edit is kind edit, on the ack's message, as
// ephemeral as the ack, even though the child's own context holds no response record.
func TestEditResponseAcrossAnExecCC(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/handler.gohtml", `{{ editResponse nil 0 (complexMessage "content" "Posted the Opening Announcement.") }}`)
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "handler.gohtml"}
	out, err := run(t, ctx, ackWithEmbed+`
{{ try }}{{ execCC 7 nil 0 nil }}{{ catch }}{{ editResponse nil 0 (complexMessage "content" "Not installed") }}{{ end }}`)
	if err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(ctx.InteractionResponses) != 2 || len(ctx.EditedMessages) != 1 {
		t.Fatalf("responses %+v, edited %+v", ctx.InteractionResponses, ctx.EditedMessages)
	}
	ack, edit := ctx.InteractionResponses[0], ctx.InteractionResponses[1]
	if ack.Kind != ResponseMessage || !ack.Ephemeral || ack.Content != "Working…" {
		t.Errorf("the ack: %+v", ack)
	}
	if edit.Kind != ResponseEdit || edit.MessageID != ack.MessageID || !edit.Ephemeral ||
		edit.Content != "Posted the Opening Announcement." || edit.Embeds == nil {
		t.Errorf("the child's edit: %+v", edit)
	}
	if edited := ctx.EditedMessages[0]; !edited.Ephemeral || edited.ID != ack.MessageID {
		t.Errorf("edited_messages: %+v (ack %d)", edited, ack.MessageID)
	}
	if warnings := kinds(ctx, KindLimit); len(warnings) != 0 {
		t.Errorf("no warning: %v", warnings)
	}
}

// TestEditResponseIsInFunctionMap goes through the function map, as a template calls it.
func TestEditResponseIsInFunctionMap(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	if out, err := run(t, ctx, ackWithEmbed+"\n{{ try }}{{ editResponse nil 0 (complexMessage \"content\" \"Posted\") }}{{ catch }}{{ end }}"); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(ctx.InteractionResponses) != 2 || ctx.InteractionResponses[1].Kind != ResponseEdit ||
		ctx.InteractionResponses[1].Content != "Posted" {
		t.Errorf("responses: %+v", ctx.InteractionResponses)
	}
	for _, name := range []string{"editResponse", "editResponseNoEscape"} {
		if _, ok := NewEngine(newCtx(false, true)).BuildFuncMap()[name].(func(interface{}, interface{}, interface{}) (interface{}, error)); !ok {
			t.Errorf("%s isn't in the function map with (token, msgID, msg)", name)
		}
	}
}

// TestDeleteInteractionResponseIsInFunctionMap goes through the function map, as a template
// calls it: the delay is variadic.
func TestDeleteInteractionResponseIsInFunctionMap(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	if out, err := run(t, ctx, ackWithEmbed+"\n{{ deleteInteractionResponse nil 0 0 }}"); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(ctx.InteractionResponses) != 2 || ctx.InteractionResponses[1].Kind != ResponseDelete {
		t.Errorf("responses: %+v", ctx.InteractionResponses)
	}
	if _, ok := NewEngine(newCtx(false, true)).BuildFuncMap()["deleteInteractionResponse"].(func(interface{}, interface{}, ...interface{}) (interface{}, error)); !ok {
		t.Error("deleteInteractionResponse isn't in the function map with (token, msgID, delay...)")
	}
}

// TestDeleteInteractionResponseRemovesTheAck is the /staff shape in one run: the ack is the
// original response, the followup an answer, and the delete (msgID 0, delay 0) removes the
// ack beside it. The delete is a record of its own: no sent message, edit or deletion.
func TestDeleteInteractionResponseRemovesTheAck(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	src := `{{ sendResponse nil (complexMessage "content" "⏳ On it." "ephemeral" true) }}
{{ sendResponse nil "Posted." }}
{{ deleteInteractionResponse nil 0 0 }}`
	if out, err := run(t, ctx, src); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(ctx.InteractionResponses) != 3 || len(ctx.SentMessages) != 2 {
		t.Fatalf("responses %+v, sent %+v", ctx.InteractionResponses, ctx.SentMessages)
	}
	ack, followup, del := ctx.InteractionResponses[0], ctx.InteractionResponses[1], ctx.InteractionResponses[2]
	if ack.Kind != ResponseMessage || !ack.Ephemeral || followup.Kind != ResponseFollowup {
		t.Errorf("the ack and its followup: %+v / %+v", ack, followup)
	}
	if del.Kind != ResponseDelete || del.MessageID != ack.MessageID || !del.Ephemeral ||
		del.Content != "⏳ On it." || del.Delay != 0 || del.ChannelID != ctx.ChannelID {
		t.Errorf("the delete: %+v", del)
	}
	if len(ctx.EditedMessages) != 0 || len(ctx.Deletions) != 0 {
		t.Errorf("a delete is neither an edit nor a deletion: edited %+v, deletions %+v",
			ctx.EditedMessages, ctx.Deletions)
	}
	if s := interactionState(ctx.Interaction, 0); s == nil || !s.Deleted {
		t.Error("the ack is marked deleted")
	}
	if !ctx.Interaction.RespondedTo || ctx.Interaction.Deferred {
		t.Error("the delete leaves RespondedTo and Deferred as they were")
	}
	if warnings := kinds(ctx, KindResponse); len(warnings) != 0 {
		t.Errorf("no warning for a delete of a real message: %v", warnings)
	}
}

// TestDeleteInteractionResponseInAnExecCC is the same delete run by an execCC child, which
// holds the caller's interaction: the ack the root sent is the child's target.
func TestDeleteInteractionResponseInAnExecCC(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/handler.gohtml", `{{ deleteInteractionResponse nil 0 0 }}`)
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "handler.gohtml"}
	if out, err := run(t, ctx, ackWithEmbed+"\n{{ execCC 7 nil 0 nil }}"); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(ctx.InteractionResponses) != 2 {
		t.Fatalf("responses: %+v", ctx.InteractionResponses)
	}
	ack, del := ctx.InteractionResponses[0], ctx.InteractionResponses[1]
	if del.Kind != ResponseDelete || del.MessageID != ack.MessageID || del.Delay != 0 {
		t.Errorf("the child's delete: %+v (ack %+v)", del, ack)
	}
}

// TestDeleteInteractionResponseDelay pins the vendor's delay rules: the default is 10
// seconds, above 10 is capped at 10, and 0 is a delete at once (the message is then gone).
func TestDeleteInteractionResponseDelay(t *testing.T) {
	for _, tc := range []struct {
		call    string
		want    time.Duration
		deleted bool
	}{
		{"deleteInteractionResponse nil 0", 10 * time.Second, false},
		{"deleteInteractionResponse nil 0 99", 10 * time.Second, false},
		{"deleteInteractionResponse nil 0 0", 0, true},
	} {
		ctx := slashCtxNoOptions(t, DeferModeNone)
		if _, err := run(t, ctx, ackWithEmbed+"\n{{ "+tc.call+" }}"); err != nil {
			t.Fatalf("%s: %v", tc.call, err)
		}
		del := ctx.InteractionResponses[len(ctx.InteractionResponses)-1]
		if !del.IsDelete() || del.Delay != tc.want {
			t.Errorf("%s: delay %v, want %v: %+v", tc.call, del.Delay, tc.want, del)
		}
		if s := interactionState(ctx.Interaction, 0); s == nil || s.Deleted != tc.deleted {
			t.Errorf("%s: deleted %v, want %v", tc.call, s != nil && s.Deleted, tc.deleted)
		}
	}
}

// TestDeleteInteractionResponseThenEdit pins what a removed message refuses: after a delay
// of 0 an edit of the original, or of a followup by ID, is the refusal of a missing message
// (strict: an error); after a delay the message is still there and the edit works.
func TestDeleteInteractionResponseThenEdit(t *testing.T) {
	gone := slashCtxNoOptions(t, DeferModeNone)
	gone.Strict = true
	if out, err := run(t, gone, ackWithEmbed); err != nil || out != "" {
		t.Fatalf("ack: out %q err %v", out, err)
	}
	e := NewEngine(gone)
	if _, err := e.sendResponse("sendResponse", true, false, nil, "more"); err != nil {
		t.Fatalf("followup: %v", err)
	}
	followupID := gone.InteractionResponses[1].MessageID
	if _, err := e.deleteInteractionResponse(nil, 0, 0); err != nil {
		t.Fatalf("delete of the original: %v", err)
	}
	if _, err := e.editResponse("editResponse", true, nil, 0, "x"); err == nil ||
		!strings.Contains(explain(err), errUnknownMessage.Error()) ||
		!strings.Contains(explain(err), "the interaction's response was deleted, so there is nothing to edit") {
		t.Errorf("an edit of the deleted original: %v", err)
	}
	if _, err := e.deleteInteractionResponse(nil, followupID, 0); err != nil {
		t.Fatalf("delete of the followup: %v", err)
	}
	if _, err := e.editResponse("editResponse", true, nil, followupID, "x"); err == nil ||
		!strings.Contains(explain(err), fmt.Sprintf("the interaction's followup %v was deleted, so there is nothing to edit", followupID)) {
		t.Errorf("an edit of the deleted followup: %v", err)
	}
	if n := len(gone.EditedMessages); n != 0 {
		t.Errorf("a refused edit changed nothing: %d edits", n)
	}

	later := slashCtxNoOptions(t, DeferModeNone)
	if out, err := run(t, later, ackWithEmbed); err != nil || out != "" {
		t.Fatalf("ack: out %q err %v", out, err)
	}
	le := NewEngine(later)
	if _, err := le.deleteInteractionResponse(nil, 0, 5); err != nil {
		t.Fatalf("delayed delete: %v", err)
	}
	if del := later.InteractionResponses[1]; del.Delay != 5*time.Second {
		t.Errorf("the delayed delete: %+v", del)
	}
	if _, err := le.editResponse("editResponse", true, nil, 0, "Posted."); err != nil ||
		len(later.EditedMessages) != 1 {
		t.Errorf("an edit after a delayed delete: err %v, %d edits", err, len(later.EditedMessages))
	}
}

// TestDeleteInteractionResponseNothingToDelete: a target that doesn't exist is a warning,
// with nothing recorded and no error, under strict too (YAGPDB drops Discord's error).
func TestDeleteInteractionResponseNothingToDelete(t *testing.T) {
	for _, strict := range []bool{false, true} {
		for name, setup := range map[string]func(*testing.T) (*ExecutionContext, interface{}, int64){
			"never responded": func(t *testing.T) (*ExecutionContext, interface{}, int64) {
				return slashCtxNoOptions(t, DeferModeNone), nil, 0
			},
			"an unknown followup": func(t *testing.T) (*ExecutionContext, interface{}, int64) {
				ctx := slashCtxNoOptions(t, DeferModeNone)
				run(t, ctx, ackWithEmbed)
				return ctx, nil, 987
			},
			"already deleted": func(t *testing.T) (*ExecutionContext, interface{}, int64) {
				ctx := slashCtxNoOptions(t, DeferModeNone)
				run(t, ctx, ackWithEmbed)
				NewEngine(ctx).deleteInteractionResponse(nil, 0, 0)
				return ctx, nil, 0
			},
			"a failed deferral": func(t *testing.T) (*ExecutionContext, interface{}, int64) {
				return modalCtx(t, false, DeferModeUpdate), nil, 0
			},
			"another interaction's token": func(t *testing.T) (*ExecutionContext, interface{}, int64) {
				ctx := slashCtxNoOptions(t, DeferModeNone)
				run(t, ctx, ackWithEmbed)
				return ctx, interactionToken(999), 0
			},
		} {
			ctx, token, msgID := setup(t)
			ctx.Strict = strict
			before, warned := len(ctx.InteractionResponses), len(kinds(ctx, KindResponse))
			if _, err := NewEngine(ctx).deleteInteractionResponse(token, msgID, 0); err != nil {
				t.Errorf("%s (strict %v): an error, want a warning: %v", name, strict, err)
			}
			if len(ctx.InteractionResponses) != before || len(kinds(ctx, KindResponse)) != warned+1 {
				t.Errorf("%s (strict %v): responses %d (was %d), warnings %q", name, strict,
					len(ctx.InteractionResponses), before, kinds(ctx, KindResponse))
			}
		}
	}
}

// TestDeleteInteractionResponseNoInteraction: with no interaction, or an empty token, the
// call is the invalid-token error (there is no separate no-interaction error).
func TestDeleteInteractionResponseNoInteraction(t *testing.T) {
	plain := newCtx(false, true)
	e := NewEngine(plain)
	for _, token := range []interface{}{nil, ""} {
		if _, err := e.deleteInteractionResponse(token, 0); err == nil || err.Error() != "invalid interaction token" {
			t.Errorf("token %v with no interaction: %v", token, err)
		}
	}
	if len(kinds(plain, KindResponse)) != 0 {
		t.Error("no warning for an invalid token")
	}
}

// TestDeleteInteractionResponseAPICap: the api_call cap is checked first. Strict returns its
// error and records nothing; lenient warns and goes on, as the other API calls do.
func TestDeleteInteractionResponseAPICap(t *testing.T) {
	for _, strict := range []bool{true, false} {
		ctx := slashCtxNoOptions(t, DeferModeNone)
		ctx.Strict = strict
		if out, err := run(t, ctx, ackWithEmbed); err != nil || out != "" {
			t.Fatalf("ack: out %q err %v", out, err)
		}
		ctx.Counters["api_call"] = limitAPI.premium
		_, err := NewEngine(ctx).deleteInteractionResponse(nil, 0, 0)
		if strict {
			if err == nil || err.Error() != ErrTooManyAPICalls.Error() || len(ctx.InteractionResponses) != 1 {
				t.Errorf("strict at the cap: err %v, %d responses", err, len(ctx.InteractionResponses))
			}
			continue
		}
		if err != nil || len(kinds(ctx, KindLimit)) != 1 || len(ctx.InteractionResponses) != 2 {
			t.Errorf("lenient at the cap: err %v, %d responses, warnings %q", err,
				len(ctx.InteractionResponses), kinds(ctx, KindLimit))
		}
	}
}

// TestDeleteInteractionResponseUnderADeferral: a deferred original can be deleted too. Under
// Update Message Response the original is the clicked message, so the delete records it; a
// refused edit follows, and the output of the run is lost (it has no message to change).
func TestDeleteInteractionResponseUnderADeferral(t *testing.T) {
	upd := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeUpdate)
	upd.Strict = true
	e := NewEngine(upd)
	if _, err := e.deleteInteractionResponse(nil, 0, 0); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if del := upd.InteractionResponses[0]; del.Kind != ResponseDelete || del.MessageID != 7 ||
		del.Content != "page 1" || del.Ephemeral {
		t.Errorf("the clicked message's delete: %+v", del)
	}
	if _, err := e.editResponse("editResponse", true, nil, 0, "x"); err == nil {
		t.Error("an edit of the deleted clicked message is refused")
	}
	e.ctx.respondWithOutput("printed")
	if len(upd.InteractionResponses) != 1 || len(kinds(upd, KindResponse)) != 1 ||
		!strings.Contains(kinds(upd, KindResponse)[0], "the output is lost") {
		t.Errorf("the output after the delete: responses %+v, warnings %q", upd.InteractionResponses,
			kinds(upd, KindResponse))
	}

	// Message Response: an original no run recorded has ID 0 and visibility false
	msg := slashCtxNoOptions(t, DeferModeMessage)
	if _, err := NewEngine(msg).deleteInteractionResponse(nil, 0, 0); err != nil {
		t.Fatalf("delete of a deferral: %v", err)
	}
	if del := msg.InteractionResponses[0]; del.Kind != ResponseDelete || del.MessageID != 0 || del.Ephemeral {
		t.Errorf("the deferral's delete: %+v", del)
	}
	msg.respondWithOutput("printed")
	if w := kinds(msg, KindResponse); len(msg.InteractionResponses) != 1 || len(w) != 1 ||
		!strings.Contains(w[0], "the output is lost") {
		t.Errorf("the output after a deferral's delete: %+v", msg.InteractionResponses)
	}
}

// TestEditAndDeleteByTheOriginalsID pins the original's own ID (sendResponseRetID returns it,
// context_interactions.go:348): an edit by it is an edit of the original and leaves
// RespondedTo and Deferred alone (only msgID 0 clears Deferred); a delete by it is the
// original's delete, after which msgID 0 finds the original deleted.
func TestEditAndDeleteByTheOriginalsID(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	e := NewEngine(ctx)
	ackID, err := e.sendResponse("sendResponseRetID", true, true, nil, "Working…")
	if err != nil {
		t.Fatal(err)
	}
	ctx.Interaction.Deferred = true // as a deferral leaves it: msgID 0 clears it, the ID doesn't
	if _, err := e.editResponse("editResponse", true, nil, ackID, "By ID."); err != nil {
		t.Fatalf("edit by the original's ID: %v", err)
	}
	last := ctx.InteractionResponses[len(ctx.InteractionResponses)-1]
	if last.Kind != ResponseEdit || last.MessageID != ackID || last.Content != "By ID." {
		t.Errorf("an edit by the original's ID is an edit of the original: %+v", last)
	}
	if !ctx.Interaction.Deferred {
		t.Error("an edit by the original's ID leaves Deferred alone")
	}

	// msgID 0 finds the original the ID edit changed, and clears Deferred as its edit does
	if _, err := e.editResponse("editResponse", true, nil, 0, "By 0."); err != nil {
		t.Fatalf("edit by 0 after the ID edit: %v", err)
	}
	last = ctx.InteractionResponses[len(ctx.InteractionResponses)-1]
	if last.Kind != ResponseEdit || last.MessageID != ackID || last.Content != "By 0." {
		t.Errorf("msgID 0 finds the original the ID edit changed: %+v", last)
	}
	if ctx.Interaction.Deferred {
		t.Error("an edit by 0 clears Deferred")
	}

	// a delete by the original's ID is the original's delete (kind delete), and with delay 0
	// msgID 0 finds it deleted: the edit is refused
	if _, err := e.deleteInteractionResponse(nil, ackID, 0); err != nil {
		t.Fatalf("delete by the original's ID: %v", err)
	}
	last = ctx.InteractionResponses[len(ctx.InteractionResponses)-1]
	if last.Kind != ResponseDelete || last.MessageID != ackID || last.Delay != 0 {
		t.Errorf("a delete by the original's ID is the original's delete: %+v", last)
	}
	if !ctx.originalDeleted() {
		t.Error("a delay-0 delete by the original's ID removes the original for msgID 0")
	}
	responses := len(ctx.InteractionResponses)
	if _, err := e.editResponse("editResponse", true, nil, 0, "gone"); err != nil {
		t.Fatalf("lenient edit of the deleted original: %v", err)
	}
	if w := kinds(ctx, KindLimit); len(w) != 1 || !strings.Contains(w[0], "the interaction's response was deleted, so there is nothing to edit") ||
		len(ctx.InteractionResponses) != responses {
		t.Errorf("an edit of the deleted original is refused with a warning: %q", w)
	}
}

// TestGetResponseReadsTheOriginal: a visible and an ephemeral original, read by 0 and by its
// ID, are the same message. A visible one is the channel's copy (getMessage's timestamp);
// an ephemeral one is in no channel, so it's built from the state. After an edit, the read
// is the edited message.
func TestGetResponseReadsTheOriginal(t *testing.T) {
	for _, ephemeral := range []bool{false, true} {
		src := `{{ sendResponse nil "Visible." }}`
		if ephemeral {
			src = `{{ sendResponse nil (complexMessage "content" "Visible." "ephemeral" true) }}`
		}
		ctx := slashCtxNoOptions(t, DeferModeNone)
		if out, err := run(t, ctx, src); err != nil || out != "" {
			t.Fatalf("ephemeral %v: out %q err %v", ephemeral, out, err)
		}
		e := NewEngine(ctx)
		id := ctx.InteractionResponses[0].MessageID
		byZero, err := e.getResponse(nil, 0)
		if err != nil || byZero == nil {
			t.Fatalf("ephemeral %v: read by 0: %v / %v", ephemeral, byZero, err)
		}
		byID, err := e.getResponse(nil, id)
		if err != nil || byID == nil || byID.ID != id || byID.Content != "Visible." ||
			byZero.ID != id || byZero.Content != "Visible." || byZero.ChannelID != ctx.ChannelID ||
			byZero.Author.ID != botUser.ID {
			t.Errorf("ephemeral %v: the original by 0 %+v, by its ID %+v (%v)", ephemeral, byZero, byID, err)
		}
		if ephemeral {
			if byZero.Timestamp == "" || e.getMessage(ctx.ChannelID, id) != nil {
				t.Errorf("an ephemeral original isn't in the channel, and is built from the state: %+v", byZero)
			}
		} else if stored := e.getMessage(ctx.ChannelID, id); stored == nil || stored.Timestamp != byZero.Timestamp {
			t.Errorf("a visible original keeps getMessage's timestamp: %+v vs %+v", byZero, stored)
		}

		if _, err := e.editResponse("editResponse", true, nil, 0, "Edited."); err != nil {
			t.Fatalf("ephemeral %v: edit: %v", ephemeral, err)
		}
		if after, err := e.getResponse(nil, 0); err != nil || after == nil || after.Content != "Edited." {
			t.Errorf("ephemeral %v: the read after an edit: %+v / %v", ephemeral, after, err)
		}
	}
}

// TestGetResponseReadsAFollowup: a followup is read by its ID, and the original by 0 is the
// original still.
func TestGetResponseReadsAFollowup(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	e := NewEngine(ctx)
	if _, err := e.sendResponse("sendResponse", true, false, nil, "ack"); err != nil {
		t.Fatal(err)
	}
	followupID, err := e.sendResponse("sendResponseRetID", true, true, nil, "follow")
	if err != nil {
		t.Fatal(err)
	}
	if m, err := e.getResponse(nil, followupID); err != nil || m == nil || m.ID != followupID || m.Content != "follow" {
		t.Errorf("the followup by its ID: %+v / %v", m, err)
	}
	if m, err := e.getResponse(nil, 0); err != nil || m == nil || m.Content != "ack" {
		t.Errorf("the original by 0 is still the original: %+v / %v", m, err)
	}
}

// TestGetResponseInAnExecCCChild: an execCC child holds the caller's interaction, so it reads
// the parent's ack by 0.
func TestGetResponseInAnExecCCChild(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/reader.gohtml", `{{ editResponse nil 0 (print "read: " (getResponse nil 0).Content) }}`)
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "reader.gohtml"}
	if out, err := run(t, ctx, ackWithEmbed+"\n{{ execCC 7 nil 0 nil }}"); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	if last := ctx.InteractionResponses[len(ctx.InteractionResponses)-1]; last.Kind != ResponseEdit ||
		last.Content != "read: Working…" {
		t.Errorf("the child's read of the parent's ack: %+v", last)
	}
}

// TestGetResponseCopyChangesNothing: the result is a fresh copy, so changing it leaves the
// interaction's state and the channel's copy as they were.
func TestGetResponseCopyChangesNothing(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	// visible, so the channel holds a copy too (ackWithEmbed is ephemeral, which is in no channel)
	visible := `{{ sendResponse nil (complexMessage "content" "Working…" "embed" (cembed "title" "Hold on")
		"buttons" (cbutton "label" "Go" "custom_id" "go")) }}`
	if out, err := run(t, ctx, visible); err != nil || out != "" {
		t.Fatalf("out %q err %v", out, err)
	}
	e := NewEngine(ctx)
	m, err := e.getResponse(nil, 0)
	if err != nil || m == nil || len(m.Embeds) != 1 {
		t.Fatalf("the read: %+v / %v", m, err)
	}
	m.Content = "changed"
	m.Embeds[0].Title = "changed"
	button := func(m *types.CtxMessage) *types.Button {
		return m.Components[0].(*types.ActionsRow).Components[0].(*types.Button)
	}
	button(m).Label = "changed"
	again, err := e.getResponse(nil, 0)
	if err != nil || again.Content != "Working…" || again.Embeds[0].Title != "Hold on" || button(again).Label != "Go" {
		t.Errorf("a changed read leaves the state alone: %+v / %v", again, err)
	}
	if known := ctx.knownMessage(ctx.ChannelID, m.ID); known == nil || known.Content != "Working…" ||
		known.Embeds[0].Title != "Hold on" || button(known).Label != "Go" {
		t.Errorf("a changed read leaves the channel's copy alone: %+v", known)
	}
}

// TestGetResponseRecordsNothing: a read is no response, no edit and no deletion, and it leaves
// RespondedTo and Deferred as they were.
func TestGetResponseRecordsNothing(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	e := NewEngine(ctx)
	ackID, err := e.sendResponse("sendResponseRetID", true, true, nil, "Working…")
	if err != nil {
		t.Fatal(err)
	}
	responses, edits := len(ctx.InteractionResponses), len(ctx.EditedMessages)
	for _, id := range []interface{}{0, ackID} {
		if _, err := e.getResponse(nil, id); err != nil {
			t.Fatalf("read %v: %v", id, err)
		}
	}
	if len(ctx.InteractionResponses) != responses || len(ctx.EditedMessages) != edits ||
		len(ctx.Deletions) != 0 || !ctx.Interaction.RespondedTo || ctx.Interaction.Deferred {
		t.Errorf("a read records nothing: responses %+v, edited %+v", ctx.InteractionResponses, ctx.EditedMessages)
	}
}

// TestDeletedTargetRefusalsSayDeleted: a read or an edit of a message a delay-0 delete removed
// says it was deleted, for a followup by its ID and for the original read by its own ID.
func TestDeletedTargetRefusalsSayDeleted(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.Strict = true
	e := NewEngine(ctx)
	ackID, err := e.sendResponse("sendResponseRetID", true, true, nil, "Working…")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.sendResponse("sendResponse", true, false, nil, "more"); err != nil {
		t.Fatalf("followup: %v", err)
	}
	followupID := ctx.InteractionResponses[1].MessageID
	if _, err := e.deleteInteractionResponse(nil, followupID, 0); err != nil {
		t.Fatalf("delete of the followup: %v", err)
	}
	if _, err := e.getResponse(nil, followupID); err == nil ||
		!strings.Contains(explain(err), fmt.Sprintf("the interaction's followup %v was deleted, so there is nothing to read", followupID)) {
		t.Errorf("a read of the deleted followup: %v / %s", err, explain(err))
	}
	if _, err := e.editResponse("editResponse", true, nil, followupID, "x"); err == nil ||
		!strings.Contains(explain(err), fmt.Sprintf("the interaction's followup %v was deleted, so there is nothing to edit", followupID)) {
		t.Errorf("an edit of the deleted followup: %v / %s", err, explain(err))
	}
	if _, err := e.deleteInteractionResponse(nil, 0, 0); err != nil {
		t.Fatalf("delete of the original: %v", err)
	}
	if _, err := e.getResponse(nil, ackID); err == nil ||
		!strings.Contains(explain(err), "the interaction's response was deleted, so there is nothing to read") {
		t.Errorf("a read of the original by its own ID after the delete by 0: %v / %s", err, explain(err))
	}
}

// TestGetResponseRefusals pins what Discord refuses: a deleted original, an original never
// responded to, and an ID the interaction never had. Strict is an error; lenient is a warning
// and a nil message.
func TestGetResponseRefusals(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(*testing.T, *ExecutionContext)
		id     interface{}
		detail string
	}{
		{"deleted original", func(t *testing.T, ctx *ExecutionContext) {
			if out, err := run(t, ctx, ackWithEmbed+"\n{{ deleteInteractionResponse nil 0 0 }}"); err != nil || out != "" {
				t.Fatalf("setup: out %q err %v", out, err)
			}
		}, 0, "the interaction's response was deleted, so there is nothing to read"},
		{"never responded", func(*testing.T, *ExecutionContext) {}, 0,
			"the interaction has no response to read"},
		{"unknown ID", func(t *testing.T, ctx *ExecutionContext) {
			if out, err := run(t, ctx, ackWithEmbed); err != nil || out != "" {
				t.Fatalf("setup: out %q err %v", out, err)
			}
		}, int64(987), "the interaction has no followup 987 to read"},
	}
	for _, c := range cases {
		strict := slashCtxNoOptions(t, DeferModeNone)
		strict.Strict = true
		c.setup(t, strict)
		if _, err := NewEngine(strict).getResponse(nil, c.id); err == nil ||
			!strings.Contains(explain(err), c.detail) {
			t.Errorf("%s, strict: %v / %s", c.name, err, explain(err))
		}

		lenient := slashCtxNoOptions(t, DeferModeNone)
		c.setup(t, lenient)
		if m, err := NewEngine(lenient).getResponse(nil, c.id); err != nil || m != nil {
			t.Errorf("%s, lenient: want nil and no error, got %+v / %v", c.name, m, err)
		} else if w := kinds(lenient, KindLimit); len(w) != 1 || !strings.Contains(w[0], c.detail) {
			t.Errorf("%s, lenient: the warning %q", c.name, w)
		}
	}
}

// TestGetResponseUnderADeferralAndUnseen: under Update Message Response the original is the
// clicked message; a responded-to original the run never saw has ID 0, empty content and a
// warning that says so.
func TestGetResponseUnderADeferralAndUnseen(t *testing.T) {
	clicked := componentCtx(t, Trigger{Type: "Component", Text: "^pg:"}, "pg:1", DeferModeUpdate)
	if m, err := NewEngine(clicked).getResponse(nil, 0); err != nil || m == nil || m.ID != 7 ||
		m.Content != "page 1" || len(kinds(clicked, KindResponse)) != 0 {
		t.Errorf("the clicked message under Update Message Response: %+v / %v", m, err)
	}
	// A run's data makes the clicker the interaction message's author and member; the read is
	// the message as the channel has it, so its author is the stored message's.
	clicked.BuildTemplateData()
	if m, err := NewEngine(clicked).getResponse(nil, 0); err != nil || m == nil || m.Author == nil ||
		m.Author.ID != botUser.ID || m.Member != nil {
		t.Errorf("the stored message after a run's data: %+v / %v", m, err)
	}

	unseen := slashCtxNoOptions(t, DeferModeNone)
	unseen.Interaction.RespondedTo = true // the delayed shape: responded to, nothing recorded
	m, err := NewEngine(unseen).getResponse(nil, 0)
	if err != nil || m == nil || m.ID != 0 || m.Content != "" {
		t.Errorf("an unseen original: %+v / %v", m, err)
	}
	if w := kinds(unseen, KindResponse); len(w) != 1 || !strings.Contains(w[0], "never saw") {
		t.Errorf("an unseen original warns that it never saw the message: %q", w)
	}
}

// TestGetResponseForeignTokenAndNoInteraction: another interaction's token warns and returns nil
// (strict too); without an interaction, a nil or bad token is "invalid interaction token".
func TestGetResponseForeignTokenAndNoInteraction(t *testing.T) {
	ctx := slashCtxNoOptions(t, DeferModeNone)
	ctx.Strict = true
	if m, err := NewEngine(ctx).getResponse(interactionToken(12345), 0); err != nil || m != nil {
		t.Errorf("a foreign token: %+v / %v", m, err)
	} else if w := kinds(ctx, KindResponse); len(w) != 1 || !strings.Contains(w[0], "a read of another interaction's message isn't modelled") {
		t.Errorf("a foreign token warns: %q", w)
	}

	plain := newCtx(false, true)
	for _, token := range []interface{}{nil, "not base64!"} {
		if _, err := NewEngine(plain).getResponse(token, 0); err == nil || err.Error() != "invalid interaction token" {
			t.Errorf("no interaction, token %v: %v", token, err)
		}
	}
}

// TestGetResponseAPICap: at the api_call cap, strict is the cap's error; lenient warns, and the
// read goes on as the other api_call-counted functions do (countAPICall).
func TestGetResponseAPICap(t *testing.T) {
	for _, strict := range []bool{true, false} {
		ctx := slashCtxNoOptions(t, DeferModeNone)
		ctx.Strict = strict
		if out, err := run(t, ctx, ackWithEmbed); err != nil || out != "" {
			t.Fatalf("ack: out %q err %v", out, err)
		}
		ctx.Counters["api_call"] = limitAPI.premium
		m, err := NewEngine(ctx).getResponse(nil, 0)
		if strict {
			if err == nil || err.Error() != ErrTooManyAPICalls.Error() || m != nil {
				t.Errorf("strict at the cap: %+v / %v", m, err)
			}
			continue
		}
		if err != nil || m == nil || len(kinds(ctx, KindLimit)) != 1 {
			t.Errorf("lenient at the cap: %+v / %v, warnings %q", m, err, kinds(ctx, KindLimit))
		}
	}
}

// TestGetResponseIsInFunctionMap goes through the function map, as a template calls it.
func TestGetResponseIsInFunctionMap(t *testing.T) {
	if _, ok := NewEngine(newCtx(false, true)).BuildFuncMap()["getResponse"].(func(interface{}, interface{}) (*types.CtxMessage, error)); !ok {
		t.Error("getResponse isn't in the function map with (token, msgID)")
	}
}
