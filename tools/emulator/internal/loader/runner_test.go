package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/runtime"
)

// msgChecks turns a possibly-nil slice into the pointer sent_messages/its callers now use:
// nil stays nil (no assertion), a non-nil slice (empty or not) becomes a checked pointer.
func msgChecks(cs []MessageCheck) *[]MessageCheck {
	if cs == nil {
		return nil
	}
	return &cs
}

func TestSetupTemplatesRunFirstOnTheSameDatabase(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("seed.gohtml", `{{dbSet 0 "seeded" "yes"}}{{sendMessage nil "from setup"}}`)
	write("broken.gohtml", `{{index (cslice) 3}}`)

	tc := &TestCase{
		Name:           "reads the seed",
		TemplateSource: `{{(dbGet 0 "seeded").Value}}`,
		SetupTemplates: []string{"seed.gohtml"},
		Expected:       ExpectedResult{OutputEquals: str("yes")},
		Assertions:     Assertions{SentMessages: &[]MessageCheck{{ContentEquals: str("from test")}}},
	}
	tc.applyDefaults()
	r := NewRunner(RunnerConfig{BaseDir: dir})
	res := r.RunTest(tc)
	// The setup's message isn't the test's: the only message check fails, nothing else
	if res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "no messages sent") {
		t.Errorf("want only the message check to fail: err=%v failures=%q", res.Error, res.Failures)
	}

	tc.SetupTemplates = []string{"broken.gohtml"}
	if res := r.RunTest(tc); res.Error == nil || !strings.Contains(res.Error.Error(), "setup template broken.gohtml") {
		t.Errorf("a failing setup template should fail the test and name itself: %v", res.Error)
	}
}

func TestArgsFollowTheHeaderTrigger(t *testing.T) {
	dir := t.TempDir()
	header := func(kind, trigger string) string {
		return "{{/*\n  Trigger type: `" + kind + "`\n  Trigger: `" + trigger + "`\n*/}}"
	}
	write := func(name, src string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("kb.gohtml", header("Command", "kb")+`{{json .Args}}|{{.Cmd}}|{{json .CmdArgs}}`)
	write("link.gohtml", header("Regex", `\d{3}`)+`{{.Cmd}}|{{json .CmdArgs}}`)
	write("interval.gohtml", "{{/*\n  Trigger type: `Minute interval`\n  Interval: `15`\n*/}}"+`ran {{.Message}} {{.User}}`)
	write("none.gohtml", header("None", "")+`{{.Message.Author.ID}}`)
	write("plain.gohtml", `{{.Cmd}}`)
	write("message.gohtml", header("Command", "m")+`{{.Message.Content}}`)

	r := NewRunner(RunnerConfig{BaseDir: dir})
	tests := []struct {
		name, template string
		ctx            ContextDef
		out, err       string
	}{
		{"command", "kb.gohtml", ContextDef{Args: []string{"a b", "c"}}, `["-kb","a b","c"]|-kb|["a b","c"]`, ""},
		{"server prefix", "kb.gohtml", ContextDef{Guild: GuildDef{Prefix: "!"}}, `["!kb"]|!kb|[]`, ""},
		{"regex", "link.gohtml", ContextDef{MessageContent: "see 123 x"}, `see 123|["x"]`, ""},
		{"no header", "plain.gohtml", ContextDef{}, "-plain", ""},
		{"interval", "interval.gohtml", ContextDef{}, "ran <no value> <no value>", ""}, // no message or member
		{"none", "none.gohtml", ContextDef{}, "987654321098765432", ""},                // run by execCC: a caller's message
		{"both", "kb.gohtml", ContextDef{Args: []string{"x"}, MessageContent: "-kb x"}, "", "not both"},
		{"regex with args", "link.gohtml", ContextDef{Args: []string{"x"}}, "", "needs message_content"},
		{"no match", "link.gohtml", ContextDef{MessageContent: "no digits"}, "", "doesn't match"},
		{"interval with args", "interval.gohtml", ContextDef{Args: []string{"x"}}, "", "need a message trigger"},
		{"exec_data with args", "kb.gohtml", ContextDef{Args: []string{"x"}, ExecData: map[string]interface{}{"a": 1}}, "", "not exec_data"},
		{"reaction with args", "kb.gohtml", ContextDef{Args: []string{"x"}, Reaction: &ReactionDef{Emoji: "👍"}}, "", "not exec_data or reaction"},
		{"regex without a message", "link.gohtml", ContextDef{}, "", "needs message_content"},
		{"exec_data sets .Message", "message.gohtml", ContextDef{MessageContent: "hi", ExecData: map[string]interface{}{"a": 1}}, "hi", ""},
	}
	for _, tt := range tests {
		tc := &TestCase{Name: tt.name, Template: tt.template, Context: tt.ctx}
		tc.applyDefaults()
		res := r.RunTest(tc)
		if tt.err != "" {
			if res.Error == nil || !strings.Contains(res.Error.Error(), tt.err) {
				t.Errorf("%s: want an error containing %q, got %v", tt.name, tt.err, res.Error)
			}
			continue
		}
		if res.Error != nil || res.Output != tt.out {
			t.Errorf("%s: got %q, %v; want %q", tt.name, res.Output, res.Error, tt.out)
		}
	}
}

func TestNoTrigger(t *testing.T) {
	header := func(kind, trigger string) string {
		return "{{/*\n  Trigger type: `" + kind + "`\n  Trigger: `" + trigger + "`\n*/}}"
	}
	r := NewRunner(RunnerConfig{})

	// A mismatch passes without running the template.
	tc := &TestCase{
		Name:           "no_trigger, mismatch",
		TemplateSource: header("Regex", `\A#(\d|[A-F]|[a-f]){6}\z`) + `{{this is not valid Go template syntax`,
		Context:        ContextDef{MessageContent: "ff0000"},
		Expected:       ExpectedResult{NoTrigger: true},
	}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed || res.Error != nil {
		t.Errorf("mismatch: want a pass, got %v %v", res.Passed, res.Error)
	}

	// A match fails the test, naming the trigger it matched.
	tc = &TestCase{
		Name:           "no_trigger, match",
		TemplateSource: header("Regex", `\A#(\d|[A-F]|[a-f]){6}\z`) + `{{"unused"}}`,
		Context:        ContextDef{MessageContent: "#ff0000"},
		Expected:       ExpectedResult{NoTrigger: true},
	}
	tc.applyDefaults()
	res := r.RunTest(tc)
	wantSubstr := "expected the message not to match the Regex trigger " +
		fmt.Sprintf("%q", `\A#(\d|[A-F]|[a-f]){6}\z`) + ", but it did"
	if res.Passed || res.Error == nil || !strings.Contains(res.Error.Error(), wantSubstr) {
		t.Errorf("match: want %q, got %v %v", wantSubstr, res.Passed, res.Error)
	}

	// A non-mismatch setup error (args and message_content together) still fails as today,
	// not converted into a no_trigger pass.
	tc = &TestCase{
		Name:           "no_trigger, unrelated setup error",
		TemplateSource: header("Command", "kb") + `{{"unused"}}`,
		Context:        ContextDef{Args: []string{"a"}, MessageContent: "-kb a"},
		Expected:       ExpectedResult{NoTrigger: true},
	}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Passed || res.Error == nil || !strings.Contains(res.Error.Error(), "not both") {
		t.Errorf("unrelated setup error: want it to still fail as a setup error, got %v %v", res.Passed, res.Error)
	}

	// A Command-type header goes through the same CheckMatch/SetTriggerMessage path as
	// Regex, so a non-matching message under a Command trigger passes the same way.
	tc = &TestCase{
		Name:           "no_trigger, Command header, non-matching message",
		TemplateSource: header("Command", "kb") + `{{"unused"}}`,
		Context:        ContextDef{MessageContent: "not the trigger at all"},
		Expected:       ExpectedResult{NoTrigger: true},
	}
	tc.applyDefaults()
	if res := r.RunTest(tc); !res.Passed || res.Error != nil {
		t.Errorf("Command header: want a pass, got %v %v", res.Passed, res.Error)
	}

	// no_trigger combined with another assertion is a load-time error, since nothing else
	// can be checked when the template never runs.
	dir := t.TempDir()
	path := filepath.Join(dir, "combo.yaml")
	src := "tests:\n  - name: x\n    template_source: \"hi\"\n    context:\n      message_content: \"nope\"\n" +
		"    expected:\n      no_trigger: true\n    assertions:\n      sent_messages: []\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), "no_trigger can't be combined") {
		t.Errorf("no_trigger + assertions: want a load-time error naming the conflict, got %v", err)
	}

	snapPath := filepath.Join(dir, "snap.yaml")
	snapSrc := "tests:\n  - name: x\n    snapshot: true\n    template_source: \"hi\"\n" +
		"    context:\n      message_content: \"nope\"\n    expected:\n      no_trigger: true\n"
	if err := os.WriteFile(snapPath, []byte(snapSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(snapPath); err == nil || !strings.Contains(err.Error(), "snapshot: true") {
		t.Errorf("no_trigger + snapshot: want a load-time error naming the conflict, got %v", err)
	}

	// no_trigger combined with an exec_data context is also a load-time error: exec_data
	// bypasses the header trigger check entirely, so no_trigger would never check anything.
	execDataPath := filepath.Join(dir, "exec_data.yaml")
	execDataSrc := "tests:\n  - name: x\n    template_source: \"hi\"\n    context:\n      exec_data: { Foo: 1 }\n" +
		"    expected:\n      no_trigger: true\n"
	if err := os.WriteFile(execDataPath, []byte(execDataSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(execDataPath); err == nil || !strings.Contains(err.Error(), "no_trigger can't be combined") {
		t.Errorf("no_trigger + exec_data: want a load-time error naming the conflict, got %v", err)
	}

	// Same for a reaction context.
	reactionPath := filepath.Join(dir, "reaction.yaml")
	reactionSrc := "tests:\n  - name: x\n    template_source: \"hi\"\n    context:\n      reaction: { emoji: \"👍\" }\n" +
		"    expected:\n      no_trigger: true\n"
	if err := os.WriteFile(reactionPath, []byte(reactionSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(reactionPath); err == nil || !strings.Contains(err.Error(), "no_trigger can't be combined") {
		t.Errorf("no_trigger + reaction: want a load-time error naming the conflict, got %v", err)
	}
}

func TestSuiteDefaultPrefix(t *testing.T) {
	tc := &TestCase{Name: "prefix", TemplateSource: `{{.Cmd}}|{{.ServerPrefix}}`}
	tc.mergeDefaults(ContextDef{Guild: GuildDef{Prefix: "!"}}, nil, nil)
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || res.Output != "!test|!" {
		t.Errorf("got %q, %v", res.Output, res.Error)
	}
}

func TestBadSuiteReportsItsOwnError(t *testing.T) {
	dir := t.TempDir()
	for name, want := range map[string]string{
		"days.yaml":     "72h, not 3d",
		"negative.yaml": "negative",
	} {
		value := map[string]string{"days.yaml": "3d", "negative.yaml": "-1h"}[name]
		src := "tests:\n  - name: x\n    template_source: \"hi\"\n    context:\n      member_joined_ago: { 5: " + value + " }\n"
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "line 5") {
			t.Errorf("%s: want an error naming line 5 and %q, got %v", name, want, err)
		}
	}
}

func TestUnknownKeysAreErrors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "typo.yaml")
	src := "tests:\n  - name: x\n    template_source: \"hi\"\n    assertions:\n      sent_mesages: []\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), "sent_mesages") {
		t.Errorf("a misspelled assertion should be an error naming it, got %v", err)
	}
}

func TestSuiteDefaultsCantTriggerACommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "defaults.yaml")
	src := "defaults:\n  args: [x]\ntests:\n  - name: x\n    template_source: \"hi\"\n"
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), "set them per test") {
		t.Errorf("args in defaults should be an error, got %v", err)
	}
}

// YAGPDB runs no custom command for a bot's message, so a test's user can't be the bot,
// set per test or by the suite's defaults
func TestTheUserCantBeTheBot(t *testing.T) {
	for _, src := range []string{
		"tests:\n  - name: x\n    context: { user: { id: 1234567890 } }\n    template_source: \"hi\"\n",
		"defaults: { user: { id: 1234567890 } }\ntests:\n  - name: x\n    template_source: \"hi\"\n",
	} {
		path := filepath.Join(t.TempDir(), "bot.yaml")
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), "is the bot's") {
			t.Errorf("%s: got %v", src, err)
		}
	}
}

func TestOversizedSetupValueIsAnError(t *testing.T) {
	tc := &TestCase{
		Name:           "big",
		TemplateSource: "hi",
		SetupDB:        []DBEntry{{Key: "big", Value: strings.Repeat("x", 100000)}},
	}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error == nil || !strings.Contains(res.Error.Error(), "short write") {
		t.Errorf("want a setup_db error naming the short write, got %v", res.Error)
	}
}

// A setup_db key over 256 bytes is stored cut, as dbSet stores it, so dbGet (which cuts
// the same way) finds it
func TestLongSetupKeyIsCut(t *testing.T) {
	tc := &TestCase{
		Name:           "long key",
		TemplateSource: `{{(dbGet 0 (printf "%0300d" 0)).Value}} {{dbCount}}`,
		SetupDB:        []DBEntry{{Key: strings.Repeat("0", 300), Value: "found"}},
	}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || res.Output != "found 1" {
		t.Errorf("got %q, %v", res.Output, res.Error)
	}
}

// A db_checks key over 256 bytes is looked up cut, as the command stored it
func TestLongDBCheckKeyIsCut(t *testing.T) {
	long := strings.Repeat("0", 300)
	tc := &TestCase{
		Name:           "long check key",
		TemplateSource: `{{dbSet 0 (printf "%0300d" 0) "v"}}`,
		Assertions:     Assertions{DBChecks: []DBCheck{{Key: long, ValueEquals: "v"}}},
	}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("got %v, %q", res.Error, res.Failures)
	}
}

// cutValueSrc stores a value over YAGPDB's 100000-byte limit, which can't be read back.
const cutValueSrc = `{{dbSet 0 "cut" (printf "%s%20s" (printf "%099990d" 1) "")}}`

// A db_checks entry on a value that can't be read back fails with the reason, for each check
// that reads the value; not_exists fails with the stored text.
func TestDBChecksOnAValueThatCantBeReadBack(t *testing.T) {
	cases := []struct {
		name  string
		check DBCheck
		want  string
	}{
		{"value_contains", DBCheck{Key: "cut", ValueContains: "1"},
			"db entry [user=0, key=cut] can't be read back: unexpected EOF"},
		{"value_equals", DBCheck{Key: "cut", ValueEquals: "x"},
			"db entry [user=0, key=cut] can't be read back: unexpected EOF"},
		{"not_exists", DBCheck{Key: "cut", NotExists: true},
			"should not exist but has value: <can't be read back: unexpected EOF>"},
	}
	for _, c := range cases {
		tc := &TestCase{
			Name:           c.name,
			TemplateSource: cutValueSrc,
			Assertions:     Assertions{DBChecks: []DBCheck{c.check}},
		}
		tc.applyDefaults()
		res := NewRunner(RunnerConfig{}).RunTest(tc)
		if res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], c.want) {
			t.Errorf("%s: got error %v, failures %q; want one containing %q",
				c.name, res.Error, res.Failures, c.want)
		}
	}
}

// value_contains looks at a plain string as it is, quote included, and at a nested dict in
// its JSON form, so both checks pass here.
func TestDBValueContainsReadsStringsAndNestedDicts(t *testing.T) {
	tc := &TestCase{
		Name: "contains",
		TemplateSource: `{{dbSet 0 "q" "say \"hi\""}}` +
			`{{dbSet 0 "d" (sdict "in" (sdict "x" "deep"))}}`,
		Assertions: Assertions{DBChecks: []DBCheck{
			{Key: "q", ValueContains: `"hi"`},
			{Key: "d", ValueContains: "deep"},
		}},
	}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("got %v, %q", res.Error, res.Failures)
	}
}

// embed_contains and embed_title match any of a message's embeds, not just the first
func TestEmbedChecksMatchAnyEmbed(t *testing.T) {
	src := `{{sendMessage 9 (complexMessage "embed" (cslice (cembed "title" "first") (cembed "title" "second")))}}`
	cases := []struct {
		name     string
		checks   []MessageCheck
		failures []string
	}{
		{"embed_contains matches the second embed", []MessageCheck{
			{ChannelID: 9, EmbedContains: `"second"`}}, nil},
		{"embed_title matches the second embed", []MessageCheck{
			{ChannelID: 9, EmbedTitle: "second"}}, nil},
		{"embed_contains matching neither fails naming both embeds", []MessageCheck{
			{ChannelID: 9, EmbedContains: "third"}},
			[]string{"embed should contain", "\"first\"", "\"second\""}},
		{"embed_title matching neither fails naming both titles", []MessageCheck{
			{ChannelID: 9, EmbedTitle: "third"}},
			[]string{`no embed titled "third"; titles found: ["first" "second"]`}},
	}
	for _, c := range cases {
		tc := &TestCase{Name: c.name, TemplateSource: src, Assertions: Assertions{SentMessages: &c.checks}}
		tc.applyDefaults()
		res := NewRunner(RunnerConfig{}).RunTest(tc)
		wantFailures := 0
		if len(c.failures) > 0 {
			wantFailures = 1
		}
		if res.Error != nil || len(res.Failures) != wantFailures {
			t.Errorf("%s: %v, %q", c.name, res.Error, res.Failures)
			continue
		}
		for _, want := range c.failures {
			if !strings.Contains(res.Failures[0], want) {
				t.Errorf("%s: failure %q, want it to contain %q", c.name, res.Failures, want)
			}
		}
	}
}

// A header setting the emulator can't read fails the test instead of defaulting
func TestBadHeaderSettingIsAnError(t *testing.T) {
	tc := &TestCase{Name: "bad header", TemplateSource: "{{/*\n  Show errors: `no`\n*/}}hi"}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error == nil || !strings.Contains(res.Error.Error(), "isn't true or false") {
		t.Errorf("got %v", res.Error)
	}
}

// nth picks a later message, and an explicit "" in content_equals or output_equals asserts
// emptiness instead of checking nothing
func TestMessageAndOutputEquals(t *testing.T) {
	src := `{{sendMessage 9 "a"}}{{sendMessage 9 "b"}}{{sendMessage 8 "c"}}{{$id := sendMessageRetID 7 (complexMessage "content" "d" "embed" (cembed "title" "t"))}}{{editMessage 7 $id (complexMessageEdit "content" "" "embed" (cembed "title" "t"))}}`
	cases := []struct {
		name     string
		output   *string
		checks   []MessageCheck
		edits    []MessageCheck
		failures []string
	}{
		{"nth in a channel and overall", nil, []MessageCheck{
			{ChannelID: 9, Nth: 2, ContentEquals: str("b")}, {Nth: 3, ContentEquals: str("c")}}, nil, nil},
		{"no such message", nil, []MessageCheck{{ChannelID: 9, Nth: 3}}, nil,
			[]string{"sent message check 0: no message #3 sent in channel 9"}},
		{"empty content is checked", nil, []MessageCheck{{ContentEquals: str("")}}, nil,
			[]string{"message check 0: content mismatch"}},
		{"an emptied edit", nil, nil, []MessageCheck{{ChannelID: 7, ContentEquals: str("")}}, nil},
		{"an embed title", nil, []MessageCheck{{ChannelID: 7, EmbedTitle: "t"}}, nil, nil},
		{"a wrong embed title", nil, []MessageCheck{{ChannelID: 7, EmbedTitle: "u"}}, nil,
			[]string{`message check 0: no embed titled "u"; titles found: ["t"]`}},
		{"an embed title on a message without one", nil, []MessageCheck{{EmbedTitle: "t"}}, nil,
			[]string{`message check 0: expected an embed titled "t" but the message has none`}},
		{"empty output passes", str(""), nil, nil, nil},
		{"output that isn't empty", str(""), nil, nil, nil},
	}
	for i, c := range cases {
		source := src
		if i == len(cases)-1 {
			source += "x"
		}
		tc := &TestCase{Name: c.name, TemplateSource: source,
			Expected:   ExpectedResult{OutputEquals: c.output},
			Assertions: Assertions{SentMessages: msgChecks(c.checks), EditedMessages: msgChecks(c.edits)}}
		tc.applyDefaults()
		res := NewRunner(RunnerConfig{}).RunTest(tc)
		want := c.failures
		if i == len(cases)-1 {
			want = []string{"output mismatch"}
		}
		if res.Error != nil || len(res.Failures) != len(want) {
			t.Errorf("%s: %v, %q", c.name, res.Error, res.Failures)
			continue
		}
		for j, f := range want {
			if !strings.Contains(res.Failures[j], f) {
				t.Errorf("%s: failure %q, want %q", c.name, res.Failures[j], f)
			}
		}
	}
}

func TestExpectedErrorStillChecksWhatTheRunDid(t *testing.T) {
	tc := &TestCase{
		Name:           "fails late",
		TemplateSource: `before{{dbSet 0 "k" "v"}}{{index (cslice) 5}}`,
		Expected:       ExpectedResult{ErrorContains: "index out of range", OutputEquals: str("before")},
		Assertions:     Assertions{DBChecks: []DBCheck{{Key: "k", ValueEquals: "v"}}},
	}
	tc.applyDefaults()
	r := NewRunner(RunnerConfig{})
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("want a pass, got %q %v", res.Failures, res.Error)
	}
	tc.Expected.OutputEquals = str("after")
	if res := r.RunTest(tc); res.Passed {
		t.Error("a wrong output assertion must fail even when the expected error matched")
	}
}

func TestRoleChangeAssertions(t *testing.T) {
	tc := &TestCase{
		Name:           "roles",
		TemplateSource: `{{giveRoleID 5 10 "90"}}`,
		Assertions:     Assertions{RoleChanges: []RoleCheck{{UserID: 5, RoleID: 10, Action: "add", Delay: Duration(90 * time.Second)}}},
	}
	tc.applyDefaults()
	r := NewRunner(RunnerConfig{})
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("a matching delay passes: %q %v", res.Failures, res.Error)
	}
	tc.Assertions.RoleChanges[0].Delay = Duration(time.Minute)
	if res := r.RunTest(tc); res.Passed {
		t.Error("a different delay fails")
	}
	tc.Assertions = Assertions{NoRoleChanges: true}
	if res := r.RunTest(tc); res.Passed {
		t.Error("no_role_changes fails when a role changed")
	}
	tc.TemplateSource = "nothing"
	if res := r.RunTest(tc); !res.Passed {
		t.Errorf("no_role_changes passes when nothing changed: %q", res.Failures)
	}
}

func str(s string) *string { return &s }

// A deletions check lists every deletion in order; unset fields match anything, and an
// explicit 0s delay means at once
func TestCheckDeletions(t *testing.T) {
	got := []runtime.Deletion{
		{Of: "trigger", ChannelID: 9, MessageID: 5, Delay: 0},
		{Of: "response", ChannelID: 9, Delay: 10 * time.Second},
	}
	zero, ten := Duration(0), Duration(10*time.Second)
	cases := []struct {
		checks []DeletionCheck
		fail   string
	}{
		{[]DeletionCheck{{Of: "trigger", Delay: &zero}, {Delay: &ten}}, ""},
		{[]DeletionCheck{{}, {Of: "response", ChannelID: 9}}, ""},
		{[]DeletionCheck{{Of: "trigger"}}, "expected 1 deletions, got 2"},
		{[]DeletionCheck{{Delay: &ten}, {}}, "deletion 0 doesn't match"},
		{[]DeletionCheck{{MessageID: 6}, {}}, "deletion 0 doesn't match"},
		{[]DeletionCheck{{}, {Of: "message"}}, "deletion 1 doesn't match"},
		{[]DeletionCheck{{}, {ChannelID: 8}}, "deletion 1 doesn't match"},
		{[]DeletionCheck{{Of: "reply"}, {}}, `of is "reply"`},
	}
	for i, c := range cases {
		failures := strings.Join(checkDeletions(got, &c.checks), "\n")
		if (c.fail == "") != (failures == "") || !strings.Contains(failures, c.fail) {
			t.Errorf("case %d: failures %q, want %q", i, failures, c.fail)
		}
	}
	if f := checkDeletions(nil, &[]DeletionCheck{}); f != nil {
		t.Errorf("[] with no deletions: %q", f)
	}
	if f := checkDeletions(got, nil); f != nil {
		t.Errorf("no check: %q", f)
	}
}

// A test whose deletions differ from its deletions check fails
func TestDeletionsCheckFailsTheTest(t *testing.T) {
	r := NewRunner(RunnerConfig{})
	tc := &TestCase{Name: "del", TemplateSource: `{{deleteTrigger 5}}`,
		Assertions: Assertions{Deletions: &[]DeletionCheck{}}}
	tc.applyDefaults()
	res := r.RunTest(tc)
	if res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "expected 0 deletions, got 1") {
		t.Errorf("got %v, %q", res.Error, res.Failures)
	}
}

// sent_messages: [] behaves like the other assertions' empty list: it asserts the run sent
// no messages at all, while an absent sent_messages leaves sent messages unchecked.
func TestSentMessagesEmptyListAssertsNone(t *testing.T) {
	r := NewRunner(RunnerConfig{})

	tc := &TestCase{Name: "none sent", TemplateSource: "nothing",
		Assertions: Assertions{SentMessages: &[]MessageCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("[] with nothing sent should pass: %v, %q", res.Error, res.Failures)
	}

	tc = &TestCase{Name: "one sent", TemplateSource: `{{sendMessage 9 "hi"}}`,
		Assertions: Assertions{SentMessages: &[]MessageCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 ||
		!strings.Contains(res.Failures[0], "expected 0 sent messages, got 1") {
		t.Errorf("[] with a message sent should fail: %v, %q", res.Error, res.Failures)
	}

	tc = &TestCase{Name: "absent", TemplateSource: `{{sendMessage 9 "hi"}}`}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("absent sent_messages should leave sent messages unchecked: %v, %q", res.Error, res.Failures)
	}
}

// edited_messages: [] has the same blind spot sent_messages had, and the same fix: absent
// leaves edits unchecked, [] asserts the run edited no messages at all.
func TestEditedMessagesEmptyListAssertsNone(t *testing.T) {
	r := NewRunner(RunnerConfig{})

	tc := &TestCase{Name: "none edited", TemplateSource: "nothing",
		Assertions: Assertions{EditedMessages: &[]MessageCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("[] with nothing edited should pass: %v, %q", res.Error, res.Failures)
	}

	tc = &TestCase{Name: "one edited",
		TemplateSource: `{{$id := sendMessageRetID 7 "d"}}{{editMessage 7 $id "e"}}`,
		Assertions:     Assertions{EditedMessages: &[]MessageCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 ||
		!strings.Contains(res.Failures[0], "expected 0 edited messages, got 1") {
		t.Errorf("[] with a message edited should fail: %v, %q", res.Error, res.Failures)
	}

	tc = &TestCase{Name: "absent",
		TemplateSource: `{{$id := sendMessageRetID 7 "d"}}{{editMessage 7 $id "e"}}`}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("absent edited_messages should leave edits unchecked: %v, %q", res.Error, res.Failures)
	}
}

// A reactions check lists every reaction change in order; unset fields match anything
func TestCheckReactions(t *testing.T) {
	got := []runtime.ReactionChange{
		{Action: "remove_all", ChannelID: 9, MessageID: 5},
		{Action: "add", ChannelID: 9, MessageID: 5, Emoji: "👋"},
		{Action: "remove", ChannelID: 9, MessageID: 5, UserID: 3, Emoji: "a"},
	}
	cases := []struct {
		checks []ReactionCheck
		fail   string
	}{
		{[]ReactionCheck{{Action: "remove_all"}, {Emoji: "👋", MessageID: 5}, {UserID: 3, ChannelID: 9}}, ""},
		{[]ReactionCheck{{}, {}}, "expected 2 reaction changes, got 3"},
		{[]ReactionCheck{{Action: "add"}, {}, {}}, "reaction change 0 doesn't match"},
		{[]ReactionCheck{{}, {Emoji: "👍"}, {}}, "reaction change 1 doesn't match"},
		{[]ReactionCheck{{}, {}, {UserID: 4}}, "reaction change 2 doesn't match"},
		{[]ReactionCheck{{ChannelID: 8}, {}, {}}, "reaction change 0 doesn't match"},
		{[]ReactionCheck{{MessageID: 6}, {}, {}}, "reaction change 0 doesn't match"},
		{[]ReactionCheck{{Action: "react"}, {}, {}}, `action is "react"`},
		{[]ReactionCheck{{}, {Response: true}, {}}, "reaction change 1 doesn't match"},
	}
	for i, c := range cases {
		failures := strings.Join(checkReactions(got, &c.checks), "\n")
		if (c.fail == "") != (failures == "") || !strings.Contains(failures, c.fail) {
			t.Errorf("case %d: failures %q, want %q", i, failures, c.fail)
		}
	}
	if f := checkReactions([]runtime.ReactionChange{{Action: "add", ChannelID: 9, Emoji: "a"}}, &[]ReactionCheck{{Response: true}}); f != nil {
		t.Errorf("a reaction on the response: %q", f)
	}
	if f := checkReactions(got, nil); f != nil {
		t.Errorf("no check: %q", f)
	}
	r := NewRunner(RunnerConfig{})
	tc := &TestCase{Name: "react", TemplateSource: `{{addReactions "a"}}`,
		Assertions: Assertions{Reactions: &[]ReactionCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "expected 0 reaction changes, got 1") {
		t.Errorf("a wrong reactions check fails the test: %v, %q", res.Error, res.Failures)
	}
}

// A pins check lists every pin change in order; unset fields match anything, and
// context pins_full makes a pin there fail as Discord's 30003
func TestCheckPins(t *testing.T) {
	got := []runtime.PinChange{
		{Action: "pin", ChannelID: 9, MessageID: 5},
		{Action: "unpin", ChannelID: 9, MessageID: 6},
	}
	cases := []struct {
		checks []PinCheck
		fail   string
	}{
		{[]PinCheck{{Action: "pin"}, {MessageID: 6, ChannelID: 9}}, ""},
		{[]PinCheck{{}}, "expected 1 pin changes, got 2"},
		{[]PinCheck{{Action: "unpin"}, {}}, "pin change 0 doesn't match"},
		{[]PinCheck{{}, {ChannelID: 8}}, "pin change 1 doesn't match"},
		{[]PinCheck{{}, {MessageID: 5}}, "pin change 1 doesn't match"},
		{[]PinCheck{{Action: "stick"}, {}}, `action is "stick"`},
	}
	for i, c := range cases {
		failures := strings.Join(checkPins(got, &c.checks), "\n")
		if (c.fail == "") != (failures == "") || !strings.Contains(failures, c.fail) {
			t.Errorf("case %d: failures %q, want %q", i, failures, c.fail)
		}
	}
	if f := checkPins(got, nil); f != nil {
		t.Errorf("no check: %q", f)
	}
	r := NewRunner(RunnerConfig{})
	tc := &TestCase{Name: "pin", TemplateSource: `{{pinMessage nil 1}}`,
		Context: ContextDef{PinsFull: []int64{123456789012345678},
			Messages: []MessageDef{{ID: 1, ChannelID: 123456789012345678}}},
		Assertions: Assertions{Pins: &[]PinCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("a pin in a pins_full channel is refused, so nothing is pinned: %v, %q", res.Error, res.Failures)
	}
	tc.Context.PinsFull = nil
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "expected 0 pin changes, got 1") {
		t.Errorf("a pin in any other channel lands: %v, %q", res.Error, res.Failures)
	}
}

// A channel_edits check lists every edit Discord accepted, in order; unset fields match
// anything, and a field other than name or topic fails
func TestCheckChannelEdits(t *testing.T) {
	got := []runtime.ChannelEdit{
		{ChannelID: 9, Field: "name", Value: "new-name"},
		{ChannelID: 8, Field: "topic", Value: "hello"},
	}
	str := func(s string) *string { return &s }
	cases := []struct {
		checks []ChannelEditCheck
		fail   string
	}{
		{[]ChannelEditCheck{{ChannelID: 9, Field: "name", Value: str("new-name")}, {Field: "topic"}}, ""},
		{[]ChannelEditCheck{{}}, "expected 1 channel edits, got 2"},
		{[]ChannelEditCheck{{Field: "name"}, {Value: str("hi")}}, "channel edit 1 doesn't match"},
		{[]ChannelEditCheck{{ChannelID: 9, Field: "name", Value: str("old")}, {}}, "channel edit 0 doesn't match"},
	}
	for i, c := range cases {
		failures := strings.Join(checkChannelEdits(got, &c.checks), "\n")
		if (c.fail == "") != (failures == "") || !strings.Contains(failures, c.fail) {
			t.Errorf("case %d: failures %q, want %q", i, failures, c.fail)
		}
	}
	if f := checkChannelEdits(got, nil); f != nil {
		t.Errorf("no check: %q", f)
	}
	r := NewRunner(RunnerConfig{})
	tc := &TestCase{Name: "edit", TemplateSource: `{{editChannelName nil "x"}}`,
		Assertions: Assertions{ChannelEdits: &[]ChannelEditCheck{{Field: "name", Value: str("x")}}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("the edit the run made is the one checked: %v, %q", res.Error, res.Failures)
	}
	tc.Assertions.ChannelEdits = &[]ChannelEditCheck{}
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "expected 0 channel edits, got 1") {
		t.Errorf("an edit the test didn't expect fails: %v, %q", res.Error, res.Failures)
	}
}

// A channel_edits check names a name or topic change, so any other field is refused at load
func TestChannelEditFieldIsValidatedAtLoad(t *testing.T) {
	dir := t.TempDir()
	suite := "name: \"edits\"\ntests:\n  - name: \"a bad field\"\n    template_source: \"x\"\n" +
		"    assertions:\n      channel_edits:\n        - field: nickname\n"
	path := filepath.Join(dir, "bad_edit_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	want := `channel_edits 0: field is "nickname"; it takes name or topic`
	if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("want %q refused at load, got %v", want, err)
	}
}

// A files check lists every uploaded file in order; unset fields match anything, and
// content_equals is exact
func TestCheckFiles(t *testing.T) {
	got := []runtime.FileUpload{
		{ChannelID: 9, Filename: "a.txt", Content: "alpha\n"},
		{ChannelID: 8, Filename: "b.txt", Content: "beta"},
	}
	str := func(s string) *string { return &s }
	cases := []struct {
		checks []FileCheck
		fail   string
	}{
		{[]FileCheck{{ChannelID: 9, Filename: "a.txt", ContentEquals: str("alpha\n")},
			{ChannelID: 8, Filename: "b.txt", ContentEquals: str("beta"), ContentContains: "et"}}, ""},
		{[]FileCheck{{}, {Filename: "b.txt"}}, ""},
		{[]FileCheck{{}}, "expected 1 files, got 2"},
		{[]FileCheck{{ChannelID: 9}, {ChannelID: 9}}, "file 1 doesn't match"},
		{[]FileCheck{{Filename: "a.txt"}, {Filename: "c.txt"}}, "file 1 doesn't match"},
		{[]FileCheck{{ContentEquals: str("alpha")}, {}}, "file 0 doesn't match"},
		{[]FileCheck{{}, {ContentEquals: str("")}}, "file 1 doesn't match"},
		{[]FileCheck{{}, {ContentContains: "zeta"}}, "file 1 doesn't match"},
		{[]FileCheck{{Filename: "b.txt"}, {Filename: "a.txt"}}, "file 0 doesn't match"},
	}
	for i, c := range cases {
		failures := strings.Join(checkFiles(got, &c.checks), "\n")
		if (c.fail == "") != (failures == "") || !strings.Contains(failures, c.fail) {
			t.Errorf("case %d: failures %q, want %q", i, failures, c.fail)
		}
	}
	if f := checkFiles(got, nil); f != nil {
		t.Errorf("no check: %q", f)
	}
	// A failure cuts the content to its first 200 characters, whole runes, then "..."
	hebrew := strings.Repeat("ש", 300)
	failures := strings.Join(checkFiles([]runtime.FileUpload{{Filename: "long.txt", Content: hebrew}},
		&[]FileCheck{{ContentEquals: str("b")}}), "\n")
	if !strings.Contains(failures, strings.Repeat("ש", 200)+"...") || strings.Contains(failures, strings.Repeat("ש", 201)) {
		t.Errorf("long content is cut to 200 characters: %q", failures)
	}

	r := NewRunner(RunnerConfig{})
	tc := &TestCase{Name: "file", TemplateSource: `{{sendMessage nil (complexMessage "file" "data" "filename" "log")}}`,
		Assertions: Assertions{Files: &[]FileCheck{}}}
	tc.applyDefaults()
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 1 || !strings.Contains(res.Failures[0], "expected 0 files, got 1") {
		t.Errorf("an upload that files: [] does not allow fails: %v, %q", res.Error, res.Failures)
	}
	tc.Assertions.Files = &[]FileCheck{{Filename: "log.txt", ContentEquals: str("data")}}
	if res := r.RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("the right file passes: %v, %q", res.Error, res.Failures)
	}
}

// Avatars come from the file's defaults, and a message's author shows its avatar; a message by
// the triggering user carries that user's name, as Discord's would
func TestAvatarsComeFromDefaultsAndMessageAuthors(t *testing.T) {
	path := filepath.Join(t.TempDir(), "avatars.yaml")
	src := `defaults:
  user: { id: 111111111111111111, username: "Me", discriminator: "0" }
  avatars: { 111111111111111111: "abc", 222222222222222222: "a_def" }
tests:
  - name: avatars
    template_source: '{{(getMessage 123456789012345678 5).Author.AvatarURL ""}}|{{(getMessage 123456789012345678 6).Author.Username}}'
    context:
      messages:
        - { id: 5, channel_id: 123456789012345678, author_id: 222222222222222222 }
        - { id: 6, channel_id: 123456789012345678, author_id: 111111111111111111 }
    expected: { output_equals: "https://cdn.discordapp.com/avatars/222222222222222222/a_def.gif|Me" }
`
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	tcs, err := LoadTestFile(path)
	if err != nil || len(tcs) != 1 {
		t.Fatalf("load: %v, %d tests", err, len(tcs))
	}
	if res := NewRunner(RunnerConfig{}).RunTest(tcs[0]); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("avatars from defaults and message authors: %v, %q", res.Error, res.Failures)
	}
}

// A failed execCC child fails its test, unless the test expects it with warning_contains
func TestFailedChildFailsTheTest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.gohtml"), []byte(`{{index (cslice) 5}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	r := NewRunner(RunnerConfig{})
	for _, want := range []string{"", "index out of range"} {
		tc := &TestCase{Name: "child", TemplateSource: `{{execCC 9 nil 0 nil}}ok`, CommandMap: map[int64]string{9: filepath.Join(dir, "broken.gohtml")}}
		tc.Expected.WarningContains = want
		tc.applyDefaults()
		res := r.RunTest(tc)
		failed := len(res.Failures) == 1 && strings.Contains(res.Failures[0], "an execCC child failed")
		if res.Error != nil || failed != (want == "") || (want != "" && len(res.Failures) != 0) {
			t.Errorf("warning_contains %q: %v, %q", want, res.Error, res.Failures)
		}
	}
}

// An execCC child keeps the test's guild owner (else the child's owner falls back to the
// triggering user, who then has every permission)
func TestExecCCChildKeepsGuildOwner(t *testing.T) {
	dir := t.TempDir()
	child := `{{if ne (toInt .Guild.OwnerID) 42}}{{index (cslice) 5}}{{end}}`
	if err := os.WriteFile(filepath.Join(dir, "child.gohtml"), []byte(child), 0o644); err != nil {
		t.Fatal(err)
	}
	tc := &TestCase{Name: "owner", TemplateSource: `{{execCC 9 nil 0 nil}}ok`, CommandMap: map[int64]string{9: filepath.Join(dir, "child.gohtml")}}
	tc.Context.Guild.OwnerID = 42
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || len(res.Failures) != 0 {
		t.Errorf("the child saw another owner: %v, %q", res.Error, res.Failures)
	}
}

func TestFixedClockAndSeed(t *testing.T) {
	src := `{{currentTime.Unix}} {{.Message.Timestamp.Parse.Unix}} ` +
		`{{humanizeTimeSinceDays (currentTime.Add -172800000000000)}} ` +
		`{{dbSet 0 "k" 1}}{{(dbGet 0 "k").CreatedAt.Unix}} ` +
		`{{randInt 1000000}} {{shuffle (seq 0 10)}} {{adjective}} {{noun}} {{verb}}`
	clock := TestClock(time.Date(2001, 2, 3, 4, 5, 6, 0, time.UTC))
	run := func(seed int64) string {
		tc := &TestCase{Name: "fixed", TemplateSource: src, Strict: true}
		tc.Context.Clock = &clock
		s := TestSeed(seed)
		tc.Context.Seed = &s
		tc.applyDefaults()
		res := NewRunner(RunnerConfig{}).RunTest(tc)
		if res.Error != nil || !res.Passed {
			t.Fatalf("run failed: %v %q", res.Error, res.Failures)
		}
		return res.Output
	}

	out := run(7)
	want := "981173106 981173106 2 days 981173106 "
	if !strings.HasPrefix(out, want) {
		t.Errorf("clock: got %q, want the prefix %q", out, want)
	}
	if again := run(7); again != out {
		t.Errorf("the same seed should repeat the run:\n%q\n%q", out, again)
	}
	if other := run(8); other == out {
		t.Errorf("another seed gave the same values: %q", other)
	}
}

func TestClockAndSeedFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.yaml")
	os.WriteFile(path, []byte("defaults:\n  clock: 2001-02-03T04:05:06Z\n  seed: 7\n"+
		"tests:\n  - name: one\n    template_source: '{{currentTime.Unix}}'\n"+
		"  - name: two\n    template_source: '{{currentTime.Unix}}'\n    context: { clock: 2002-02-03T04:05:06Z }\n"), 0o644)
	suite, err := LoadTestSuite(path)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(RunnerConfig{BaseDir: dir})
	for i, want := range []string{"981173106", "1012709106"} {
		tc := &suite.Tests[i]
		if res := r.RunTest(tc); res.Output != want || tc.Context.Seed == nil || *tc.Context.Seed != 7 {
			t.Errorf("%s: output %q (want %q), seed %v", tc.Name, res.Output, want, tc.Context.Seed)
		}
	}
}

// exec_responses in YAML reaches the run, and a suite's defaults apply when a test sets
// none.
func TestExecResponsesFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "t.yaml")
	os.WriteFile(path, []byte("defaults:\n  exec_responses: { 'ban 6': Banned }\n"+
		"tests:\n"+
		"  - name: per-test\n    template_source: '{{exec \"kick\" 5}}'\n"+
		"    context: { exec_responses: { 'kick 5': Kicked } }\n"+
		"  - name: from-defaults\n    template_source: '{{execAdmin \"ban\" 6}}'\n"), 0o644)
	suite, err := LoadTestSuite(path)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRunner(RunnerConfig{BaseDir: dir})
	for i, want := range []string{"Kicked", "Banned"} {
		tc := &suite.Tests[i]
		if res := r.RunTest(tc); res.Error != nil || res.Output != want {
			t.Errorf("%s: got %q, %v (want %q)", tc.Name, res.Output, res.Error, want)
		}
	}
}

// A declared channel that is the test's channel has its declared name everywhere
func TestTestChannelTakesItsDeclaredName(t *testing.T) {
	tc := &TestCase{Name: "n", TemplateSource: `{{.Channel.Name}} {{(getChannel nil).Name}}`}
	tc.Context.Channel = ChannelDef{ID: 99, Name: "here"}
	tc.Context.Guild.Channels = []ChannelDef{{ID: 99, Name: "other"}}
	tc.applyDefaults()
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || res.Output != "other other" {
		t.Errorf("got %q, %v", res.Output, res.Error)
	}
}

// A declared thread (type 10/11/12) never reaches .Guild.Channels, as
// dstate.GuildSet.Channels holds no thread state (vendor common/templates/context_funcs.go's
// baseChannelArg, GS.GetChannel); its own .Channel details still resolve, since a run's
// triggering channel is looked up directly (channelState), not through .Guild.Channels.
// getChannel specifically errors for it ("channel not in state", GS.GetChannel finding
// nothing), while getChannelOrThread (GS.GetChannelOrThread, checks Threads too) resolves
// it like any other channel. Exercises the loader's own channel-building loop (runner.go),
// not a hand-built ExecutionContext.
func TestDeclaredThreadStaysOutOfGuildState(t *testing.T) {
	tc := &TestCase{Name: "n", TemplateSource: `{{.Channel.IsThread}} {{.Channel.ParentID}} ` +
		`{{range .Guild.Channels}}{{.ID}},{{end}} ` +
		`{{try}}{{getChannel 30}}{{catch}}caught: {{.Error}}{{end}} ` +
		`{{(getChannelOrThread 30).ID}}`}
	tc.Context.Channel = ChannelDef{ID: 30, Name: "a-thread"}
	tc.Context.Guild.Channels = []ChannelDef{
		{ID: 11, Name: "general", Type: 0},
		{ID: 30, Name: "a-thread", Type: 11, ParentID: 11},
	}
	tc.applyDefaults()
	want := "true 11 11, caught: channel not in state 30"
	if res := NewRunner(RunnerConfig{}).RunTest(tc); res.Error != nil || res.Output != want {
		t.Errorf("got %q, %v; want %q", res.Output, res.Error, want)
	}
}

// human_spoke: false declares a thread the bot created earlier, where no human has spoken:
// a ping there notifies no one. Unset and true are a thread a human has spoken in.
func TestThreadHumanSpokeSilencesABotThread(t *testing.T) {
	no, yes := false, true
	cases := []struct {
		name  string
		spoke *bool
		want  PingsCheck
	}{
		{"false: silent", &no, PingsCheck{}},
		{"true: pings", &yes, PingsCheck{Users: []int64{5}}},
		{"unset: pings", nil, PingsCheck{Users: []int64{5}}},
	}
	for _, c := range cases {
		tc := &TestCase{Name: "n", TemplateSource: `{{sendMessage 30 "<@5>"}}`}
		tc.Context.Guild.Channels = []ChannelDef{
			{ID: 11, Name: "general", Type: 0},
			{ID: 30, Name: "a-thread", Type: 11, ParentID: 11, Thread: &ThreadDef{HumanSpoke: c.spoke}},
		}
		want := c.want
		tc.Assertions.SentMessages = &[]MessageCheck{{ChannelID: 30, Pings: &want}}
		tc.applyDefaults()
		if res := NewRunner(RunnerConfig{}).RunTest(tc); !res.Passed {
			t.Errorf("%s: error %v, failures %q", c.name, res.Error, res.Failures)
		}
	}
}

// components_contains matches any of a message's action rows as JSON (custom_id, label...)
func TestComponentsContains(t *testing.T) {
	src := `{{sendMessage 9 (complexMessage "buttons" (sdict "label" "Next" "custom_id" "pg:2") ` +
		`"menus" (sdict "type" "user" "custom_id" "pick"))}}{{sendMessage 9 "plain"}}`
	cases := []struct {
		name     string
		checks   []MessageCheck
		failures []string
	}{
		{"matches the button's prefixed custom id", []MessageCheck{
			{ChannelID: 9, ComponentsContains: `"custom_id": "templates-pg:2"`}}, nil},
		{"matches the menu in the second row", []MessageCheck{
			{ChannelID: 9, ComponentsContains: "templates-pick"}}, nil},
		{"matches a label", []MessageCheck{{ChannelID: 9, ComponentsContains: `"label": "Next"`}}, nil},
		{"matching neither fails naming both rows", []MessageCheck{
			{ChannelID: 9, ComponentsContains: "Prev"}},
			[]string{"components should contain", "templates-pg:2", "templates-pick"}},
		{"a message without components fails", []MessageCheck{
			{ChannelID: 9, Nth: 2, ComponentsContains: "Next"}},
			[]string{`expected components containing "Next" but none found`}},
	}
	for _, c := range cases {
		tc := &TestCase{Name: c.name, TemplateSource: src, Assertions: Assertions{SentMessages: &c.checks}}
		tc.applyDefaults()
		res := NewRunner(RunnerConfig{}).RunTest(tc)
		wantFailures := 0
		if len(c.failures) > 0 {
			wantFailures = 1
		}
		if res.Error != nil || len(res.Failures) != wantFailures {
			t.Errorf("%s: %v, %q", c.name, res.Error, res.Failures)
			continue
		}
		for _, want := range c.failures {
			if !strings.Contains(res.Failures[0], want) {
				t.Errorf("%s: failure %q, want it to contain %q", c.name, res.Failures, want)
			}
		}
	}
}

// dm: true matches only a DM (channel 0), and a failure says the DM.
func TestDMChecks(t *testing.T) {
	str := func(s string) *string { return &s }
	r := NewRunner(RunnerConfig{})
	messages := []runtime.SentMessage{
		{ChannelID: 9, Content: "a"},
		{ChannelID: 0, Content: "dm1"},
		{ChannelID: 0, Content: "dm2"},
	}
	cases := []struct {
		name  string
		check MessageCheck
		fail  string // a substring of the one failure; "" = passes
	}{
		{"the first DM", MessageCheck{DM: true, ContentEquals: str("dm1")}, ""},
		// nth counts only the DMs, so the channel message before them doesn't count
		{"nth skips channel messages", MessageCheck{DM: true, Nth: 2, ContentEquals: str("dm2")}, ""},
		// the first DM is dm1, so "a" (a channel's message) is not what the check finds
		{"a channel's message isn't a DM", MessageCheck{DM: true, ContentEquals: str("a")}, "content mismatch"},
		{"no DM at all", MessageCheck{DM: true, Nth: 3}, "sent message check 0: no message #3 sent in a DM"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			failures := r.checkMessages(messages, []MessageCheck{c.check}, "sent")
			if c.fail == "" {
				if len(failures) != 0 {
					t.Errorf("failures %q, want none", failures)
				}
				return
			}
			if len(failures) != 1 || !strings.Contains(failures[0], c.fail) {
				t.Errorf("failures %q, want one containing %q", failures, c.fail)
			}
		})
	}

	// with only a channel's message, a DM check says there is no message in a DM
	only := []runtime.SentMessage{{ChannelID: 9, Content: "a"}}
	if f := r.checkMessages(only, []MessageCheck{{DM: true}}, "sent"); len(f) != 1 ||
		f[0] != "sent message check 0: no message sent in a DM" {
		t.Errorf("a DM check on a channel's message: %q", f)
	}
	// an empty list names a DM as a DM
	if f := r.checkMessageAssertion([]runtime.SentMessage{{ChannelID: 0, Content: "dm"}},
		&[]MessageCheck{}, "sent"); len(f) != 1 || !strings.Contains(f[0], `first: a DM: "dm"`) {
		t.Errorf("an empty sent_messages list names a DM: %q", f)
	}
}

func TestDMFileChecks(t *testing.T) {
	str := func(s string) *string { return &s }
	files := []runtime.FileUpload{{ChannelID: 9, Filename: "a.txt", Content: "x"}}
	if f := checkFiles(files, &[]FileCheck{{DM: true}}); len(f) != 1 ||
		!strings.Contains(f[0], "a DM, the file is in channel 9") {
		t.Errorf("a DM check on a channel's file: %q", f)
	}
	dm := []runtime.FileUpload{{ChannelID: 0, Filename: "a.txt", Content: "x"}}
	if f := checkFiles(dm, &[]FileCheck{{DM: true, ContentEquals: str("x")}}); len(f) != 0 {
		t.Errorf("a DM check on a DM's file: %q", f)
	}
	if f := checkFiles(files, &[]FileCheck{}); len(f) != 1 || !strings.Contains(f[0], `"a.txt" in channel 9`) {
		t.Errorf("the files list names the channel: %q", f)
	}
	if f := checkFiles(dm, &[]FileCheck{}); len(f) != 1 || !strings.Contains(f[0], `"a.txt" in a DM`) {
		t.Errorf("the files list names a DM as a DM: %q", f)
	}
}
