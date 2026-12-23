package runtime

import (
	"fmt"
	"strings"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// checkServerInfoRow asserts the row YAGPDB puts first on every DM: one button, "Show
// Server Info", with the custom ID DM_<guild ID>.
func checkServerInfoRow(t *testing.T, row *types.ActionsRow) {
	t.Helper()
	if len(row.Components) != 1 {
		t.Fatalf("the server-info row has %d components, want 1", len(row.Components))
	}
	b, ok := row.Components[0].(*types.Button)
	if !ok || b.Label != "Show Server Info" || b.CustomID != "DM_1" {
		t.Fatalf("the server-info row is %#v, want the Show Server Info button DM_1", row.Components[0])
	}
}

// dmMessage is the one message a DM run sent, which must be a DM (channel 0).
func dmMessage(t *testing.T, ctx *ExecutionContext) SentMessage {
	t.Helper()
	if len(ctx.SentMessages) != 1 {
		t.Fatalf("sent %d messages, want 1", len(ctx.SentMessages))
	}
	m := ctx.SentMessages[0]
	if m.ChannelID != 0 {
		t.Fatalf("the DM is in channel %d, want 0 (a DM)", m.ChannelID)
	}
	return m
}

func TestSendDMTakesAnyMessage(t *testing.T) {
	cases := []struct {
		name, src   string
		content     string
		embeds      int
		rows        int
		checkFileTo bool // a file upload at channel 0 (a DM)
		check       func(t *testing.T, rows []*types.ActionsRow)
	}{
		{name: "text", src: `{{sendDM "hi"}}`, content: "hi", rows: 1},
		{name: "embed", src: `{{sendDM (cembed "title" "T")}}`, embeds: 1, rows: 1},
		{
			name: "complexMessage",
			src: `{{sendDM (complexMessage "content" "c" "embed" (cembed "title" "T")` +
				` "buttons" (cslice (sdict "label" "a" "custom_id" "b")))}}`,
			content: "c", embeds: 1, rows: 2,
		},
		{
			name: "file", src: `{{sendDM (complexMessage "file" "data" "filename" "n")}}`,
			rows: 1, checkFileTo: true,
		},
		{
			// the template passes ints, and fmt.Sprint joins them as Go does
			name: "several arguments", src: `{{sendDM "a" 1 2 "b"}}`,
			content: fmt.Sprint("a", 1, 2, "b"), rows: 1,
		},
		{
			// YAGPDB keeps four given rows, then the server-info row goes first: five in all
			name: "five rows",
			src: `{{sendDM (complexMessage "menus" (cslice` +
				` (sdict "type" "user" "custom_id" "m1") (sdict "type" "user" "custom_id" "m2")` +
				` (sdict "type" "user" "custom_id" "m3") (sdict "type" "user" "custom_id" "m4")` +
				` (sdict "type" "user" "custom_id" "m5")))}}`,
			rows: 5,
			check: func(t *testing.T, rows []*types.ActionsRow) {
				for _, row := range rows[1:] {
					if m, ok := row.Components[0].(*types.SelectMenu); ok && m.CustomID == "m5" {
						t.Errorf("the fifth given row is still there")
					}
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := newCtx(true, true)
			if _, err := run(t, ctx, tc.src); err != nil {
				t.Fatal(err)
			}
			m := dmMessage(t, ctx)
			if m.Content != tc.content {
				t.Errorf("content %q, want %q", m.Content, tc.content)
			}
			if len(m.Embeds) != tc.embeds {
				t.Errorf("%d embeds, want %d", len(m.Embeds), tc.embeds)
			}
			if len(m.Components) != tc.rows {
				t.Fatalf("%d rows, want %d", len(m.Components), tc.rows)
			}
			rows := sentRows(t, ctx)
			checkServerInfoRow(t, rows[0])
			if tc.check != nil {
				tc.check(t, rows)
			}
			if tc.checkFileTo && len(ctx.FileUploads) != 1 {
				t.Errorf("%d file uploads, want 1", len(ctx.FileUploads))
			} else if tc.checkFileTo && ctx.FileUploads[0].ChannelID != 0 {
				t.Errorf("the file is in channel %d, want 0 (a DM)", ctx.FileUploads[0].ChannelID)
			}
		})
	}
}

func TestSendDMSendsNothingWhenEmpty(t *testing.T) {
	for name, src := range map[string]string{
		"empty string":   `{{sendDM ""}}`,
		"blank string":   `{{sendDM "  "}}`,
		"nil":            `{{sendDM nil}}`,
		"only a sticker": `{{sendDM (complexMessage "sticker" 123)}}`,
	} {
		t.Run(name, func(t *testing.T) {
			ctx := newCtx(true, true)
			if _, err := run(t, ctx, src); err != nil {
				t.Fatalf("err=%v", err)
			}
			if len(ctx.SentMessages) != 0 {
				t.Errorf("sent %d messages, want none", len(ctx.SentMessages))
			}
			if w := kinds(ctx, KindResponse); len(w) != 1 || !strings.Contains(w[0], "empty") {
				t.Errorf("want one warning that YAGPDB sends no DM for an empty message, got %q", w)
			}
		})
	}
}

func TestSendDMWithNoArgumentsDoesNothing(t *testing.T) {
	ctx := newCtx(true, true)
	out, err := run(t, ctx, `{{sendDM}}ok`)
	if err != nil || out != "ok" {
		t.Fatalf("out=%q err=%v", out, err)
	}
	if len(ctx.SentMessages) != 0 {
		t.Errorf("sent %d messages, want none", len(ctx.SentMessages))
	}
	if w := kinds(ctx, KindResponse); len(w) != 0 {
		t.Errorf("no warning expected, got %q", w)
	}
}

func TestSendDMReplacesInvites(t *testing.T) {
	cases := map[string]string{
		`{{sendDM "join discord.gg/abc now"}}`:                   "join [removed-server-invite] now",
		`{{sendDM "discord%2Egg/abc"}}`:                          "[removed-server-invite]",
		`{{sendDM "a+b"}}`:                                       "a+b",
		`{{sendDM "https://discord.me/x y"}}`:                    "https://[removed-server-invite]",
		`{{sendDM (complexMessage "content" "discord.gg/abc")}}`: "discord.gg/abc",
	}
	for src, want := range cases {
		t.Run(src, func(t *testing.T) {
			ctx := newCtx(true, true)
			if _, err := run(t, ctx, src); err != nil {
				t.Fatal(err)
			}
			if got := dmMessage(t, ctx).Content; got != want {
				t.Errorf("content %q, want %q", got, want)
			}
		})
	}
}

func TestSendDMChangesTheMessageItWasGiven(t *testing.T) {
	// YAGPDB changes the caller's MessageSend, so a later send of the same value has the row too
	ctx := newCtx(true, true)
	src := `{{$m := complexMessage "content" "x"}}{{sendDM $m}}{{sendMessage nil $m}}`
	if _, err := run(t, ctx, src); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 2 {
		t.Fatalf("sent %d messages, want 2", len(ctx.SentMessages))
	}
	rows := sentRows(t, ctx)
	if len(rows) != 1 {
		t.Fatalf("the second message has %d rows, want the server-info row", len(rows))
	}
	checkServerInfoRow(t, rows[0])
}

func TestSendDMWithoutArgumentsIsntCounted(t *testing.T) {
	ctx := newCtx(true, false)
	if _, err := run(t, ctx, `{{sendDM}}{{sendDM "one"}}`); err != nil {
		t.Fatal(err)
	}
	if len(ctx.SentMessages) != 1 {
		t.Errorf("sent %d messages, want 1", len(ctx.SentMessages))
	}
	if w := kinds(ctx, KindLimit); len(w) != 0 {
		t.Errorf("no limit warning expected, got %q", w)
	}
}

func TestSendDMComponentRefusalIsSilent(t *testing.T) {
	// two buttons on one custom ID: Discord refuses the message, and YAGPDB never says so
	const dupButtons = `(complexMessage "buttons" (cslice (sdict "label" "a" "custom_id" "b")` +
		` (sdict "label" "c" "custom_id" "b")))`
	cases := map[string]struct {
		src    string
		strict bool
	}{
		"strict":          {`{{sendDM ` + dupButtons + `}}after`, true},
		"non-strict, try": {`{{try}}{{sendDM ` + dupButtons + `}}after{{catch}}caught{{end}}`, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := newCtx(tc.strict, true)
			out, err := run(t, ctx, tc.src)
			if err != nil || out != "after" {
				t.Fatalf("out=%q err=%v", out, err)
			}
			if len(ctx.SentMessages) != 0 {
				t.Errorf("sent %d messages, want none", len(ctx.SentMessages))
			}
			if w := kinds(ctx, KindLimit); len(w) != 1 || !strings.Contains(w[0], "silently") {
				t.Errorf("want one warning saying YAGPDB skips it silently, got %q", w)
			}
		})
	}
}
