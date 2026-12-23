package runtime

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// editCtx is a strict premium context (channelCtx) with a forum (50) and a media channel
// (51) among its channels, and a public thread (60) of the general channel
func editCtx() *ExecutionContext {
	ctx := channelCtx()
	ctx.Channels[50] = "forum"
	ctx.Channels[51] = "media"
	ctx.ChannelOrder = append(ctx.ChannelOrder, 50, 51)
	ctx.Threads = map[int64]string{60: "a-thread"}
	ctx.ThreadOrder = []int64{60}
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		50: {ID: 50, Name: "forum", Type: channelTypeForum},
		51: {ID: 51, Name: "media", Type: 16},
		60: {ID: 60, Name: "a-thread", Type: channelTypeGuildPublicThread, ParentID: ctx.ChannelID},
	}
	return ctx
}

// editChanges is the channel edits the run recorded, as they are shown in a snapshot
func editChanges(ctx *ExecutionContext) []string {
	var out []string
	for _, e := range ctx.ChannelEdits {
		out = append(out, e.String())
	}
	return out
}

// runes is n copies of a two-byte letter: n runes, 2n bytes
func runes(n int) string { return strings.Repeat("é", n) }

func TestEditChannel(t *testing.T) {
	cases := []struct {
		src   string
		edits []string
		err   string // a substring of the error
		warn  string // a substring of the run's one KindResponse warning
	}{
		{`{{editChannelName nil "new-name"}}`, []string{`channel 123456789: name "new-name"`}, "", ""},
		{`{{editChannelName 42 "x"}}`, []string{`channel 42: name "x"`}, "", ""},
		{`{{editChannelName "staff-log" "x"}}`, []string{`channel 42: name "x"`}, "", ""},
		{`{{editChannelTopic nil "t"}}`, []string{`channel 123456789: topic "t"`}, "", ""},
		{`{{editChannelTopic "STAFF-LOG" "t"}}`, []string{`channel 42: topic "t"`}, "", ""},
		// a thread takes a name, and a topic is "unknown channel" for one
		{`{{editChannelName 60 "x"}}`, []string{`channel 60: name "x"`}, "", ""},
		{`{{editChannelTopic 60 "t"}}`, nil, "unknown channel", ""},
		{`{{editChannelName 43 "x"}}`, nil, "unknown channel", ""},
		{`{{editChannelTopic 43 "t"}}`, nil, "unknown channel", ""},
		// an empty name or topic is left out of YAGPDB's request, so nothing changes
		{`{{editChannelName nil ""}}`, nil, "", "left out"},
		{`{{editChannelTopic nil ""}}`, nil, "", "left out"},
		// Discord counts runes, so 100 and 1024 two-byte letters are fine
		{`{{editChannelName nil "` + runes(100) + `"}}`,
			[]string{fmt.Sprintf("channel 123456789: name %q", runes(100))}, "", ""},
		{`{{editChannelName nil "` + runes(101) + `"}}`, nil, `"code": 50035`, ""},
		{`{{editChannelTopic nil "` + runes(1024) + `"}}`,
			[]string{fmt.Sprintf("channel 123456789: topic %q", runes(1024))}, "", ""},
		{`{{editChannelTopic nil "` + runes(1025) + `"}}`, nil, `"code": 50035`, ""},
		// the limit of 4096 in a forum or media channel
		{`{{editChannelTopic 50 "` + runes(1025) + `"}}`,
			[]string{fmt.Sprintf("channel 50: topic %q", runes(1025))}, "", ""},
		{`{{editChannelTopic 51 "` + runes(1025) + `"}}`,
			[]string{fmt.Sprintf("channel 51: topic %q", runes(1025))}, "", ""},
	}
	for _, c := range cases {
		ctx := editCtx()
		out, err := run(t, ctx, c.src)
		if c.err != "" {
			if err == nil || !strings.Contains(explained(ctx, err), c.err) {
				t.Errorf("%.60s: want error %q, got %q, %v", c.src, c.err, out, err)
			}
		} else if err != nil || out != "" {
			t.Errorf("%.60s: got %q, %v", c.src, out, err)
		}
		if got := editChanges(ctx); !slices.Equal(got, c.edits) {
			t.Errorf("%.60s: edits %q, want %q", c.src, got, c.edits)
		}
		warns := strings.Join(kinds(ctx, KindResponse), "\n")
		if (c.warn != "") != (warns != "") || !strings.Contains(warns, c.warn) {
			t.Errorf("%.60s: response warnings %q, want one containing %q", c.src, warns, c.warn)
		}
	}
}

func TestEditChannelCooldown(t *testing.T) {
	cases := []struct {
		src   string
		err   string // a substring of the error; "" for none
		edits int    // the edits recorded
	}{
		{`{{editChannelName nil "a"}}{{editChannelName nil "b"}}`, "function is on cooldown", 1},
		// the cooldown is per function and per channel
		{`{{editChannelName nil "a"}}{{editChannelTopic nil "t"}}`, "", 2},
		{`{{editChannelName nil "a"}}{{editChannelName 42 "b"}}`, "", 2},
		// a refused edit holds the cooldown too, so its retry is on cooldown
		{`{{try}}{{editChannelName nil "` + runes(101) + `"}}{{catch}}refused{{end}}` +
			`{{editChannelName nil "ok"}}`, "function is on cooldown", 0},
		// ten minutes never pass in one run: a sleep of the 60 seconds allowed doesn't help
		{`{{editChannelName nil "a"}}{{sleep 60}}{{editChannelName nil "b"}}`, "function is on cooldown", 1},
	}
	for _, c := range cases {
		ctx := editCtx()
		out, err := run(t, ctx, c.src)
		if c.err != "" {
			if err == nil || !strings.Contains(explained(ctx, err), c.err) {
				t.Errorf("%.60s: want error %q, got %q, %v", c.src, c.err, out, err)
			}
		} else if err != nil {
			t.Errorf("%.60s: got %q, %v", c.src, out, err)
		}
		if len(ctx.ChannelEdits) != c.edits {
			t.Errorf("%.60s: %d edits recorded, want %d: %q", c.src, len(ctx.ChannelEdits), c.edits, editChanges(ctx))
		}
	}
}

func TestEditChannelCounter(t *testing.T) {
	// Seven calls edit, and three more fail inside {{try}} (a thread's topic, and an
	// unknown channel's name and topic). The eleventh call is over the limit. It is channel
	// 42's topic again, which is also on cooldown, and the counter is checked first (vendor's
	// order), so the error is ErrTooManyCalls
	mixed := `{{editChannelName nil "a"}}{{editChannelTopic nil "a"}}{{editChannelName 42 "a"}}` +
		`{{editChannelTopic 42 "a"}}{{editChannelName 50 "a"}}{{editChannelTopic 50 "a"}}` +
		`{{editChannelName 60 "a"}}{{try}}{{editChannelTopic 60 "a"}}{{catch}}{{end}}` +
		`{{try}}{{editChannelName 43 "a"}}{{catch}}{{end}}` +
		`{{try}}{{editChannelTopic 43 "a"}}{{catch}}{{end}}` +
		`{{editChannelTopic 42 "b"}}`
	ctx := editCtx()
	_, err := run(t, ctx, mixed)
	if err == nil || !strings.Contains(err.Error(), ErrTooManyCalls.Error()) {
		t.Errorf("the eleventh call: want ErrTooManyCalls, got %v", err)
	}
	if len(ctx.ChannelEdits) != 7 {
		t.Errorf("%d edits recorded before the limit, want 7: %q", len(ctx.ChannelEdits), editChanges(ctx))
	}

	// ten calls for an unknown channel use up the counter, though none edits anything
	ctx = editCtx()
	src := strings.Repeat(`{{try}}{{editChannelName 43 "a"}}{{catch}}{{end}}`, 10) +
		`{{editChannelName nil "a"}}`
	if _, err := run(t, ctx, src); err == nil || !strings.Contains(err.Error(), ErrTooManyCalls.Error()) {
		t.Errorf("after ten failed calls: want ErrTooManyCalls, got %v", err)
	}
}

func TestEditChannelInAChild(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir+"/child.gohtml", `{{editChannelName 42 "from child"}}`)
	ctx := editCtx()
	ctx.TemplateBaseDir = dir
	ctx.CommandIDMap = map[int64]string{7: "child.gohtml"}
	_, err := run(t, ctx, `{{execCC 7 nil 0 nil}}{{editChannelName 42 "from caller"}}`)
	if err == nil || !strings.Contains(err.Error(), "function is on cooldown") {
		t.Errorf("the caller's edit of the child's channel: want the cooldown, got %v", err)
	}
	if got := editChanges(ctx); !slices.Equal(got, []string{`channel 42: name "from child"`}) {
		t.Errorf("the child's edit is the caller's: got %q", got)
	}
}

func TestEditChannelKeepsTheOldValueInTheRun(t *testing.T) {
	ctx := editCtx()
	ctx.ChannelDetails[42] = types.CtxChannel{ID: 42, Name: "Staff-Log", Topic: "old topic"}
	out, err := run(t, ctx,
		`{{editChannelName 42 "new-name"}}{{editChannelTopic 42 "new topic"}}`+
			`{{(getChannel 42).Name}} {{(getChannel 42).Topic}}`)
	if err != nil || out != "Staff-Log old topic" {
		t.Errorf("reads in the run keep the old name and topic: got %q, %v", out, err)
	}
	if len(ctx.ChannelEdits) != 2 {
		t.Errorf("both edits are recorded: %q", editChanges(ctx))
	}
}
