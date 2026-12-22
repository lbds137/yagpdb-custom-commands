package loader

import (
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/runtime"
	"github.com/lbds137/shamash/tools/emulator/internal/state"
	"gopkg.in/yaml.v3"
)

func durPtr(d time.Duration) *Duration {
	x := Duration(d)
	return &x
}

// TestDeleteResponseIsAssertableAsKindDelete: the /staff shape (an ephemeral ack, a followup,
// then the delete of the ack in the same run) passes its delete check, and the delay is
// checked when the check sets one, on the delete kinds only.
func TestDeleteResponseIsAssertableAsKindDelete(t *testing.T) {
	r := NewRunner(RunnerConfig{BaseDir: t.TempDir()})
	const header = "{{/* Trigger type: `Slash Command`\nTrigger: `probe` */}}"
	const ackFollowupDelete = `{{ sendResponse nil (complexMessage "content" "⏳ On it." "ephemeral" true) }}
{{ sendResponse nil "Posted." }}
{{ deleteInteractionResponse nil 0 0 }}`

	tc := &TestCase{Name: "ack, followup, then the ack's delete", TemplateSource: header + ackFollowupDelete,
		Context:  ContextDef{Interaction: &InteractionDef{Type: "slash"}},
		Expected: ExpectedResult{OutputEquals: str("")}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil {
		t.Fatalf("err=%v", res.Error)
	}
	good := []InteractionResponseCheck{
		{Kind: "message", Ephemeral: boolPtr(true), ContentContains: "On it."},
		{Kind: "followup", ContentContains: "Posted."},
		{Kind: "delete", Ephemeral: boolPtr(true), ContentContains: "On it.", Delay: durPtr(0)},
	}
	tc.Assertions.InteractionResponses = &good
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("err=%v failures=%q warnings=%q", res.Error, res.Failures, res.Warnings)
	}

	// the delay is checked when set: the default (10 s) isn't 0
	wrong := []InteractionResponseCheck{
		{Kind: "message"}, {Kind: "followup"},
		{Kind: "delete", Delay: durPtr(10 * time.Second)},
	}
	tc.Assertions.InteractionResponses = &wrong
	if res := r.RunTest(tc); len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "the delay is 0s, want 10s") {
		t.Errorf("a wrong delay: failures=%q", res.Failures)
	}

	// the delay isn't a property of a message: a set one on the ack fails, with the reason
	onMessage := []InteractionResponseCheck{
		{Kind: "message", Delay: durPtr(0)}, {Kind: "followup"}, {Kind: "delete"},
	}
	tc.Assertions.InteractionResponses = &onMessage
	if res := r.RunTest(tc); len(res.Failures) != 1 ||
		!strings.Contains(res.Failures[0], "delay applies only to a delete") {
		t.Errorf("a delay on a message: failures=%q", res.Failures)
	}

	// a delete check with no kind still matches the delete, and followup_delete is a kind
	anyKind := []InteractionResponseCheck{
		{Kind: "message"}, {Kind: "followup"}, {Kind: "followup_delete"},
	}
	tc.Assertions.InteractionResponses = &anyKind
	if res := r.RunTest(tc); len(res.Failures) != 1 || !strings.Contains(res.Failures[0], `doesn't match (kind "followup_delete"`) {
		t.Errorf("a followup_delete where the delete is: failures=%q", res.Failures)
	}
}

// TestDeleteResponseSnapshotRecordsTheDelay: the delay is in the snapshot for the delete
// kinds only, so the snapshots of every other response stay as they were.
func TestDeleteResponseSnapshotRecordsTheDelay(t *testing.T) {
	ctx := runtime.NewExecutionContext(1, state.NewMockDB(1))
	ctx.InteractionResponses = []runtime.InteractionResponse{
		{Kind: runtime.ResponseMessage, MessageID: 5, Content: "x"},
		{Kind: runtime.ResponseDelete, MessageID: 5, Content: "x", Delay: 0},
		{Kind: runtime.ResponseFollowupDelete, MessageID: 6, Content: "y", Delay: 10 * time.Second},
	}
	data, err := yaml.Marshal(takeSnapshot("", ctx, ctx.DB))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(data), "delay:"); n != 2 ||
		!strings.Contains(string(data), "delay: 0s") || !strings.Contains(string(data), "delay: 10s") {
		t.Errorf("the delay of the two delete kinds only:\n%s", data)
	}
}

// TestModalTextsOnlyOnAModal: field_values and placeholders apply to a modal alone. On any
// other response, a listed text fails once, naming the check and the response, and not as
// "isn't a field of the modal".
func TestModalTextsOnlyOnAModal(t *testing.T) {
	r := NewRunner(RunnerConfig{BaseDir: t.TempDir()})
	const header = "{{/* Trigger type: `Slash Command`\nTrigger: `probe` */}}"
	tc := &TestCase{Name: "a message with a modal's field values", TemplateSource: header +
		`{{ sendResponse nil "Posted." }}`,
		Context:  ContextDef{Interaction: &InteractionDef{Type: "slash"}},
		Expected: ExpectedResult{OutputEquals: str("")}}
	tc.applyDefaults()
	tc.Assertions.InteractionResponses = &[]InteractionResponseCheck{{Kind: "message",
		FieldValues: map[string]string{"a": "x", "b": "y"}}}
	res := r.RunTest(tc)
	if len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "field_values applies only to a modal") ||
		!strings.Contains(res.Failures[0], "interaction response 0") ||
		strings.Contains(res.Failures[0], "isn't a field") {
		t.Errorf("field_values on a message: failures=%q", res.Failures)
	}
	tc.Assertions.InteractionResponses = &[]InteractionResponseCheck{{Kind: "message",
		Placeholders: map[string]string{"a": "x"}}}
	res = r.RunTest(tc)
	if len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "placeholders applies only to a modal") {
		t.Errorf("placeholders on a message: failures=%q", res.Failures)
	}
}
