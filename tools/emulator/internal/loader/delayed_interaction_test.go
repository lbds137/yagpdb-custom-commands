package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestDelayedInteractionIsValidatedAtLoad checks that exec_data comes with an interaction
// only in the explicit delayed shape, and that the shape's own fields are checked.
func TestDelayedInteractionIsValidatedAtLoad(t *testing.T) {
	dir := t.TempDir()
	load := func(name, src string) error {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := LoadTestFile(path)
		return err
	}
	cases := []struct{ name, src, want string }{
		{"exec_data without delayed", `
tests:
  - name: x
    template_source: "{{ .ExecData }}"
    context:
      exec_data: { a: 1 }
      interaction: { type: slash }
`, "can't be combined with args, message_content, reaction or exec_data"},
		{"delayed without exec_data", `
tests:
  - name: x
    template_source: "x"
    context:
      interaction: { type: slash, delayed: true }
`, "needs exec_data"},
		{"delayed with a component", `
tests:
  - name: x
    template_source: "x"
    context:
      exec_data: { a: 1 }
      interaction: { type: component, delayed: true, custom_id: "a", message_id: 7 }
`, "write type: slash"},
		{"delayed with options", `
tests:
  - name: x
    template_source: "x"
    context:
      exec_data: { a: 1 }
      interaction: { type: slash, delayed: true, options: { a: "b" } }
`, "takes no subcommand or options"},
		{"responded_to alone", `
tests:
  - name: x
    template_source: "x"
    context:
      interaction: { type: slash, responded_to: true }
`, "only for a delayed run"},
		{"delayed with args", `
tests:
  - name: x
    template_source: "x"
    context:
      args: ["a"]
      exec_data: { a: 1 }
      interaction: { type: slash, delayed: true }
`, "can't be combined with args"},
		{"expired on a delayed run", `
tests:
  - name: x
    template_source: "x"
    context:
      exec_data: { a: 1 }
      interaction: { type: slash, delayed: true, expired: true }
`, "expired is only for a slash command's own run"},
		{"expired on a component", `
tests:
  - name: x
    template_source: "x"
    context:
      interaction: { type: component, custom_id: a, message_id: 1, expired: true }
`, "expired is only for a slash command's own run"},
		{"deferred without delayed", `
tests:
  - name: x
    template_source: "x"
    context:
      interaction: { type: slash, deferred: message }
`, "interaction deferred is only for a delayed run (delayed: true)"},
		{"deferred update on a delayed run", `
tests:
  - name: x
    template_source: "x"
    context:
      exec_data: { a: 1 }
      interaction: { type: slash, delayed: true, deferred: update }
`, `interaction deferred is "update"; it takes message or ephemeral`},
	}
	for i, c := range cases {
		err := load("d"+string(rune('a'+i))+".yaml", c.src)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error containing %q, got %v", c.name, c.want, err)
		}
	}
	if err := load("ok.yaml", `
tests:
  - name: x
    template_source: "x"
    context:
      exec_data: { a: 1 }
      interaction: { type: slash, delayed: true, responded_to: true }
`); err != nil {
		t.Errorf("the delayed shape should load: %v", err)
	}
}

// TestDelayedInteractionRuns runs the delayed shape end to end: the response is a
// followup when responded_to, the first response when not, and the scheduled_runs
// interaction field matches the state recorded at schedule time.
func TestDelayedInteractionRuns(t *testing.T) {
	r := NewRunner(RunnerConfig{BaseDir: t.TempDir()})
	src := "{{/* Trigger type: `Slash Command`\nTrigger: `probe` */}}{{ sendResponse nil .ExecData.Msg }}"
	tc := &TestCase{Name: "delayed", TemplateSource: src,
		Context: ContextDef{ExecData: map[string]interface{}{"Msg": "later"},
			Interaction: &InteractionDef{Type: "slash", Delayed: true, RespondedTo: true}},
		Assertions: Assertions{InteractionResponses: &[]InteractionResponseCheck{
			{Kind: "followup", ContentContains: "later"}}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("responded: err=%v failures=%q", res.Error, res.Failures)
	}
	tc.Context.Interaction.RespondedTo = false
	if res := r.RunTest(tc); len(res.Failures) != 1 || !strings.Contains(res.Failures[0], `doesn't match (kind "followup"`) {
		t.Errorf("pending should be a first response: err=%v failures=%q", res.Error, res.Failures)
	}

	// scheduled_runs: interaction
	sched := "{{/* Trigger type: `Slash Command`\nTrigger: `probe` */}}{{ sendResponse nil \"a\" }}{{ execCC 5 nil 1 nil }}"
	tc = &TestCase{Name: "schedules", TemplateSource: sched,
		Context:    ContextDef{Interaction: &InteractionDef{Type: "slash"}},
		Assertions: Assertions{ScheduledRuns: &[]ScheduledRunCheck{{CCID: 5, Interaction: "responded"}}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("schedules: err=%v failures=%q", res.Error, res.Failures)
	}
	tc.Assertions.ScheduledRuns = &[]ScheduledRunCheck{{CCID: 5, Interaction: "pending"}}
	if res := r.RunTest(tc); len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "interaction pending") {
		t.Errorf("wrong state should fail: failures=%q", res.Failures)
	}
	tc.Assertions.ScheduledRuns = &[]ScheduledRunCheck{{Interaction: "sometimes"}}
	if res := r.RunTest(tc); len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "takes none, pending, responded or deferred") {
		t.Errorf("bad value should fail: failures=%q", res.Failures)
	}
}

// TestDelayedDeferredRuns runs a deferred delayed run end to end: its printed output edits the
// deferred response, ephemeral for an Ephemeral defer, whatever the template's header says (the
// delayed run takes no defer mode of its own). A scheduler whose header defers it schedules a
// run checked as deferred.
func TestDelayedDeferredRuns(t *testing.T) {
	r := NewRunner(RunnerConfig{BaseDir: t.TempDir()})
	yes := true
	src := "{{/* Trigger type: `Slash Command`\nTrigger: `probe`\nDefer mode: `None` */}}{{ .ExecData.Msg }}"
	tc := &TestCase{Name: "deferred", TemplateSource: src,
		Context: ContextDef{ExecData: map[string]interface{}{"Msg": "later"},
			Interaction: &InteractionDef{Type: "slash", Delayed: true, Deferred: "ephemeral"}},
		Assertions: Assertions{InteractionResponses: &[]InteractionResponseCheck{
			{Kind: "deferred_edit", Ephemeral: &yes, ContentContains: "later"}}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("ephemeral deferred: err=%v failures=%q", res.Error, res.Failures)
	}

	sched := "{{/* Trigger type: `Slash Command`\nTrigger: `probe`\nDefer mode: `Ephemeral Message Response` */}}{{ execCC 5 nil 1 nil }}"
	tc = &TestCase{Name: "deferred scheduler", TemplateSource: sched,
		Context:    ContextDef{Interaction: &InteractionDef{Type: "slash"}},
		Assertions: Assertions{ScheduledRuns: &[]ScheduledRunCheck{{CCID: 5, Interaction: "deferred"}}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("deferred scheduler: err=%v failures=%q", res.Error, res.Failures)
	}
}
