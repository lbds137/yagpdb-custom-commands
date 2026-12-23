package runtime

import (
	"strings"
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// A server for the permission math: guild 1 (@everyone is role 1), owner 900, channels 10
// (text) and 11 (a thread of 10), role 20 "Mod", role 21 "Admin", members 100 (Mod),
// 101 (Admin), 102 (no roles).
func permCtx() *ExecutionContext {
	ctx := newCtx(false, true)
	ctx.OwnerID = 900
	ctx.UserID = 100
	ctx.UserRoles = []int64{20}
	ctx.AvailableRoles = map[int64]types.CtxRole{
		1:  {ID: 1, Name: "@everyone", Permissions: permViewChannel},
		20: {ID: 20, Name: "Mod"},
		21: {ID: 21, Name: "Admin", Permissions: permAdministrator},
	}
	ctx.Channels = map[int64]string{ctx.ChannelID: "here", 10: "text"}
	ctx.ChannelOrder = []int64{ctx.ChannelID, 10}
	ctx.Threads = map[int64]string{11: "thread"}
	ctx.ThreadOrder = []int64{11}
	ctx.ChannelDetails = map[int64]types.CtxChannel{
		10: {ID: 10, Name: "text"},
		11: {ID: 11, Name: "thread", Type: channelTypeGuildPublicThread, ParentID: 10},
	}
	ctx.Members = []int64{100, 101, 102, 900}
	ctx.MemberRoles = map[int64][]int64{101: {21}}
	return ctx
}

// Each case is taken from vendor lib/dstate/permissions.go (CalculateBasePermissions and
// ApplyChannelPermissions) and interface.go (GetMemberPermissions)
func TestGetTargetPermissionsIn(t *testing.T) {
	deny := func(id, bits int64, typ int) types.PermissionOverwrite {
		return types.PermissionOverwrite{ID: id, Type: typ, Deny: bits}
	}
	allow := func(id, bits int64, typ int) types.PermissionOverwrite {
		return types.PermissionOverwrite{ID: id, Type: typ, Allow: bits}
	}
	const role, member = types.PermissionOverwriteTypeRole, types.PermissionOverwriteTypeMember
	cases := []struct {
		name       string
		src        string
		overwrites []types.PermissionOverwrite // on channel 10
		want       string
	}{
		{"the owner has every permission", `{{getTargetPermissionsIn 900 10}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role)}, "9223372036854775807"},
		{"an Administrator role has every permission, overwrites included", `{{getTargetPermissionsIn 101 10}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role)}, "9223372036854775807"},
		{"@everyone's bits apply to a member with no roles", `{{getTargetPermissionsIn 102 10}}`,
			nil, "1024"},
		{"an @everyone deny removes the bit", `{{getTargetPermissionsIn 102 10}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role)}, "0"},
		{"a role allow beats an @everyone deny", `{{getTargetPermissionsIn 100 10}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role), allow(20, permViewChannel, role)}, "1024"},
		{"a role allow doesn't reach a member without the role", `{{getTargetPermissionsIn 102 10}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role), allow(20, permViewChannel, role)}, "0"},
		{"a member overwrite beats a role's", `{{getTargetPermissionsIn 100 10}}`,
			[]types.PermissionOverwrite{allow(20, permViewChannel, role), deny(100, permViewChannel, member)}, "0"},
		{"a member's id matches only a member overwrite", `{{getTargetPermissionsIn 100 10}}`,
			[]types.PermissionOverwrite{deny(100, permViewChannel, role)}, "1024"},
		{"a thread uses its parent's overwrites", `{{getTargetPermissionsIn 102 11}}`,
			[]types.PermissionOverwrite{deny(1, permViewChannel, role)}, "0"},
		{"a user not in the server is the Unknown Member error", `{{getTargetPermissionsIn 555 10}}`,
			nil, "Unknown Member"},
		{"an unknown user is 0", `{{getTargetPermissionsIn 0 10}}`, nil, "0"},
		{"a channel the server lacks is 0", `{{getTargetPermissionsIn 100 77}}`, nil, "0"},
	}
	for _, c := range cases {
		ctx := permCtx()
		ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{10: c.overwrites}
		out, err := run(t, ctx, c.src)
		if c.want == "Unknown Member" {
			if err == nil || !strings.Contains(err.Error(), "Unknown Member") {
				t.Errorf("%s: got %q, %v; want the Unknown Member error", c.name, out, err)
			}
			continue
		}
		if err != nil || out != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, out, err, c.want)
		}
	}
}

// GetMemberPermissions errors for a thread whose parent the server lacks (the permissions
// are still computed), and the owner default is the triggering user
func TestGetTargetPermissionsInEdges(t *testing.T) {
	ctx := permCtx()
	ctx.ChannelDetails[11] = types.CtxChannel{ID: 11, Name: "thread", Type: channelTypeGuildPublicThread, ParentID: 99}
	if out, err := run(t, ctx, `{{getTargetPermissionsIn 102 11}}`); err == nil || out != "" ||
		!strings.Contains(err.Error(), "Channel not found: 11") {
		t.Errorf("orphaned thread: got %q, %v", out, err)
	}

	ctx = permCtx()
	ctx.OwnerID = 0 // the triggering user (100) owns the server
	ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{
		10: {{ID: 1, Type: types.PermissionOverwriteTypeRole, Deny: permViewChannel}},
	}
	if out, err := run(t, ctx, `{{getTargetPermissionsIn 100 10}} {{getTargetPermissionsIn 102 10}}`); err != nil ||
		out != "9223372036854775807 0" {
		t.Errorf("default owner: got %q, %v", out, err)
	}
}

// An overwrite can't grant or deny the bits dstate.ChannelPermsMask filters out
func TestChannelPermsMask(t *testing.T) {
	ctx := permCtx()
	ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{
		10: {{ID: 1, Type: types.PermissionOverwriteTypeRole, Allow: permManageRoles | permViewChannel}},
	}
	out, err := run(t, ctx, `{{getTargetPermissionsIn 102 10}}`)
	if err != nil || out != "1024" {
		t.Errorf("got %q, %v; want 1024", out, err)
	}
}

// hasPermissions and hasAnyPermissions check the triggering member in the run's channel,
// and the target forms check the target there (vendor context_funcs.go tmplHasPermissions
// and tmplTargetHasPermissions)
func TestHasPermissions(t *testing.T) {
	deny := func(ctx *ExecutionContext) {
		ctx.ChannelOverwrites = map[int64][]types.PermissionOverwrite{
			ctx.ChannelID: {{ID: 1, Type: types.PermissionOverwriteTypeRole, Deny: permViewChannel}},
		}
	}
	admin := func(ctx *ExecutionContext) { ctx.UserRoles = []int64{21} }
	orphanThread := func(ctx *ExecutionContext) {
		ctx.ChannelID = 11
		ctx.ChannelDetails[11] = types.CtxChannel{ID: 11, Name: "thread", Type: channelTypeGuildPublicThread, ParentID: 99}
	}
	noMember := func(ctx *ExecutionContext) { ctx.NoMember = true }
	none := func(*ExecutionContext) {}
	cases := []struct {
		name   string
		setup  func(ctx *ExecutionContext)
		src    string
		want   string // the printed output
		errSub string // the error text, when the run errors
		anyErr bool   // any error will do
	}{
		{"hasPermissions needs the bit", none, `{{hasPermissions 1024}}`, "true", "", false},
		{"hasPermissions needs every bit", none, `{{hasPermissions 1026}}`, "false", "", false},
		{"hasAnyPermissions needs one bit", none, `{{hasAnyPermissions 1026}}`, "true", "", false},
		{"hasAnyPermissions needs a held bit", none, `{{hasAnyPermissions 2}}`, "false", "", false},
		{"hasPermissions 0 is true", none, `{{hasPermissions 0}}`, "true", "", false},
		{"hasAnyPermissions 0 is true", none, `{{hasAnyPermissions 0}}`, "true", "", false},
		{"hasPermissions below 0 is false", none, `{{hasPermissions -1}}`, "false", "", false},
		{"hasAnyPermissions below 0 is false", none, `{{hasAnyPermissions -1}}`, "false", "", false},
		{"an Administrator role has every permission", admin, `{{hasPermissions 2}}`, "true", "", false},
		{"an Administrator role has any permission", admin, `{{hasAnyPermissions 2}}`, "true", "", false},
		{"an @everyone deny on the channel removes the bit", deny, `{{hasPermissions 1024}}`, "false", "", false},
		{"target 102 has the bit", none, `{{targetHasPermissions 102 1024}}`, "true", "", false},
		{"target 102 lacks a bit", none, `{{targetHasPermissions 102 1026}}`, "false", "", false},
		{"target 102 has one of the bits", none, `{{targetHasAnyPermissions 102 1026}}`, "true", "", false},
		{"the owner has every permission", none, `{{targetHasPermissions 900 2}}`, "true", "", false},
		{"an Administrator target has every permission", none, `{{targetHasPermissions 101 2}}`, "true", "", false},
		{"target 0 is false with no error", none, `{{targetHasPermissions 0 1024}}`, "false", "", false},
		{"a target not in the server is the Unknown Member error", none,
			`{{targetHasPermissions 555 0}}`, "", "Unknown Member", false},
		{"a target not in the server errors with any needed", none,
			`{{targetHasAnyPermissions 555 0}}`, "", "Unknown Member", false},
		{"a member value is accepted as a target", none,
			`{{targetHasPermissions (getMember 102).User 1024}}`, "true", "", false},
		{"no member in the run is false", noMember, `{{hasPermissions 0}}`, "false", "", false},
		{"a thread whose parent is missing errors", orphanThread, `{{hasPermissions 1024}}`,
			"", "Channel not found: 11", false},
		{"a thread whose parent is missing errors for an Administrator too", func(ctx *ExecutionContext) {
			admin(ctx)
			orphanThread(ctx)
		}, `{{hasPermissions 1024}}`, "", "Channel not found: 11", false},
		{"needed 0 doesn't look up the channel", orphanThread, `{{hasPermissions 0}}`, "true", "", false},
		{"a string isn't an int64", none, `{{hasPermissions "8"}}`, "", "", true},
	}
	for _, c := range cases {
		ctx := permCtx()
		c.setup(ctx)
		out, err := run(t, ctx, c.src)
		switch {
		case c.anyErr:
			if err == nil {
				t.Errorf("%s: got %q, no error; want an error", c.name, out)
			}
		case c.errSub != "":
			if err == nil || !strings.Contains(err.Error(), c.errSub) {
				t.Errorf("%s: got %q, %v; want the error %q", c.name, out, err, c.errSub)
			}
		default:
			if err != nil || out != c.want {
				t.Errorf("%s: got %q, %v; want %q", c.name, out, err, c.want)
			}
		}
	}
}

// aboveCtx is permCtx with positions: role 20 (Mod) at 5, role 21 (Admin) at 10, and role 22
// at 5 too, so the lower ID is above. Members 103 (role 22) and 104 (role 77, which the server
// doesn't have) join the server.
func aboveCtx() *ExecutionContext {
	ctx := permCtx()
	ctx.AvailableRoles[20] = types.CtxRole{ID: 20, Name: "Mod", Position: 5}
	ctx.AvailableRoles[21] = types.CtxRole{ID: 21, Name: "Admin", Position: 10, Permissions: permAdministrator}
	ctx.AvailableRoles[22] = types.CtxRole{ID: 22, Name: "Helper", Position: 5}
	ctx.Members = append(ctx.Members, 103, 104)
	ctx.MemberRoles[103] = []int64{22}
	ctx.MemberRoles[104] = []int64{77}
	return ctx
}

// memberAbove and memberAboveRole are YAGPDB's tmplMemberAbove and tmplMemberAboveRole, with
// bot.IsMemberAbove and IsMemberAboveRole: the owner is above everyone, then the highest role
// decides, and a member with no role of the server is below one that has one
func TestMemberAbove(t *testing.T) {
	cases := []struct{ name, src, want string }{
		{"the member is not above 101", `{{memberAbove .Member (getMember 101)}}`, "false"},
		{"101 is above the member", `{{memberAbove (getMember 101) .Member}}`, "true"},
		{"the owner is above 101", `{{memberAbove (getMember 900) (getMember 101)}}`, "true"},
		{"101 is not above the owner", `{{memberAbove (getMember 101) (getMember 900)}}`, "false"},
		{"the owner is above the owner", `{{memberAbove (getMember 900) (getMember 900)}}`, "true"},
		{"no role is not above no role", `{{memberAbove (getMember 102) (getMember 102)}}`, "false"},
		{"no role is not above a role", `{{memberAbove (getMember 102) (getMember 100)}}`, "false"},
		{"a role is above no role", `{{memberAbove (getMember 100) (getMember 102)}}`, "true"},
		{"a member is not above itself", `{{memberAbove (getMember 100) (getMember 100)}}`, "false"},
		{"same position: the lower role ID is above", `{{memberAbove (getMember 100) (getMember 103)}}`, "true"},
		{"same position: the higher role ID is not", `{{memberAbove (getMember 103) (getMember 100)}}`, "false"},
		{"an unknown role is no role", `{{memberAbove (getMember 104) (getMember 102)}}`, "false"},
		{"a role is above an unknown role", `{{memberAbove (getMember 100) (getMember 104)}}`, "true"},
		{"a nil member is not above", `{{memberAbove (getMember 555) (getMember 100)}}`, "false"},
		{"anyone is above a nil member", `{{memberAbove (getMember 100) (getMember 555)}}`, "true"},
		{"a nil member is not above a nil member", `{{memberAbove (getMember 555) (getMember 555)}}`, "false"},
		{"the member is not above role 21", `{{memberAboveRole .Member (getRole 21)}}`, "false"},
		{"101 is above role 20", `{{memberAboveRole (getMember 101) (getRole 20)}}`, "true"},
		{"the member is not above role 20 (same position, same role)", `{{memberAboveRole .Member (getRole 20)}}`, "false"},
		{"no role is not above role 1", `{{memberAboveRole (getMember 102) (getRole 1)}}`, "false"},
		{"the owner is above role 21", `{{memberAboveRole (getMember 900) (getRole 21)}}`, "true"},
		{"the owner is not above a nil role", `{{memberAboveRole (getMember 900) (getRole 99)}}`, "false"},
		{"a nil member is not above a role", `{{memberAboveRole (getMember 555) (getRole 20)}}`, "false"},
	}
	for _, c := range cases {
		out, err := run(t, aboveCtx(), c.src)
		if err != nil || out != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, out, err, c.want)
		}
	}
}

// With no roles declared nobody has a highest role, so only the owner is above anyone; the
// comparison that decides it warns once, and the roles a member has are not guessed
func TestMemberAboveWithoutRoles(t *testing.T) {
	ctx := newCtx(false, true)
	ctx.OwnerID = 900
	ctx.UserID = 100
	ctx.MemberRoles = map[int64][]int64{5: {20}, 6: {21}}
	out, err := run(t, ctx, `{{memberAbove (getMember 5) (getMember 6)}}{{memberAbove (getMember 6) (getMember 5)}}`)
	if err != nil || out != "falsefalse" {
		t.Errorf("got %q, %v; want falsefalse", out, err)
	}
	if w := kinds(ctx, KindRole); len(w) != 1 || !strings.Contains(w[0], "no guild roles are declared") {
		t.Errorf("want one warning that no guild roles are declared, got %q", w)
	}

	ctx = newCtx(false, true)
	ctx.OwnerID = 900
	out, err = run(t, ctx, `{{memberAbove (getMember 900) (getMember 5)}}`)
	if err != nil || out != "true" || len(kinds(ctx, KindRole)) != 0 {
		t.Errorf("the owner is above without a warning: got %q, %v, %q", out, err, kinds(ctx, KindRole))
	}
}

// Each of the six functions is an API call, counted as the YAGPDB functions are: 100 calls
// pass and the 101st is ErrTooManyAPICalls
func TestPermissionFunctionsCountAPICalls(t *testing.T) {
	calls := map[string]string{
		"hasPermissions":          "hasPermissions 0",
		"hasAnyPermissions":       "hasAnyPermissions 0",
		"targetHasPermissions":    "targetHasPermissions 100 0",
		"targetHasAnyPermissions": "targetHasAnyPermissions 100 0",
		"memberAbove":             "memberAbove $.Member $.Member",
		"memberAboveRole":         "memberAboveRole $.Member nil",
	}
	for name, call := range calls {
		ctx := permCtx()
		ctx.Strict = true
		if _, err := run(t, ctx, `{{range seq 0 101}}{{`+call+`}}{{end}}`); err == nil ||
			!strings.Contains(err.Error(), ErrTooManyAPICalls.Error()) {
			t.Errorf("%s: the 101st call is over the API call limit, got %v", name, err)
		}
		ctx = permCtx()
		ctx.Strict = true
		if _, err := run(t, ctx, `{{range seq 0 100}}{{`+call+`}}{{end}}`); err != nil {
			t.Errorf("%s: 100 calls are within the limit: %v", name, err)
		}
	}
}
