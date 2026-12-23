package runtime

import (
	"fmt"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// Discord permission bits the calculation names (vendor lib/discordgo/permission.go).
const (
	permKickMembers    int64 = 1 << 1
	permBanMembers     int64 = 1 << 2
	permAdministrator  int64 = 1 << 3
	permManageGuild    int64 = 1 << 5
	permViewChannel    int64 = 1 << 10
	permChangeNickname int64 = 1 << 26
	permManageRoles    int64 = 1 << 28
	// discordgo.PermissionAll, dstate.AllPermissions
	permAllPermissions int64 = int64(^uint64(0) >> 1)
	// dstate.ChannelPermsMask (vendor lib/dstate/permissions.go): the bits an overwrite
	// can't change
	permChannelPermMask = ^(permAdministrator | permManageGuild | permChangeNickname |
		permManageRoles | permKickMembers | permBanMembers)
)

// errUnknownMember is the REST error bot.GetMember returns for a user who isn't in the
// server (vendor bot/memberfetcher.go: the state misses, so the Discord call answers).
var errUnknownMember = discordError{"404 Not Found", 10007, "Unknown Member"}

// calculateBasePermissions is dstate.CalculateBasePermissions (vendor
// lib/dstate/permissions.go): the owner has everything; else @everyone's (the role whose
// ID is the guild's) and the member's roles' bits, Administrator being everything.
func (ctx *ExecutionContext) calculateBasePermissions(memberID int64, roles []int64) int64 {
	if ctx.guildOwnerID() == memberID {
		return permAllPermissions
	}
	var perms int64
	if everyone, ok := ctx.AvailableRoles[ctx.GuildID]; ok {
		perms |= everyone.Permissions
	}
	for _, roleID := range roles {
		if role, ok := ctx.AvailableRoles[roleID]; ok {
			perms |= role.Permissions
		}
	}
	if perms&permAdministrator == permAdministrator {
		return permAllPermissions
	}
	return perms
}

// guildOwnerID is .Guild.OwnerID: the test's owner, or the triggering user.
func (ctx *ExecutionContext) guildOwnerID() int64 {
	if ctx.OwnerID == 0 {
		return ctx.UserID
	}
	return ctx.OwnerID
}

// applyChannelPermissions is dstate.ApplyChannelPermissions (vendor
// lib/dstate/permissions.go): the @everyone overwrite, then the member's roles' overwrites
// (denies and allows gathered, applied together), then the member's own.
func applyChannelPermissions(perms, guildID int64, overwrites []types.PermissionOverwrite, memberID int64, roles []int64) int64 {
	if len(overwrites) == 0 {
		return perms
	}
	// an admin or owner is not subject to overwrites
	if perms == permAllPermissions {
		return perms
	}
	for _, ow := range overwrites {
		if guildID == ow.ID {
			perms &= ^(ow.Deny & permChannelPermMask)
			perms |= ow.Allow & permChannelPermMask
			break
		}
	}
	var denies, allows int64
	for _, ow := range overwrites {
		for _, roleID := range roles {
			if ow.Type == types.PermissionOverwriteTypeRole && roleID == ow.ID {
				denies |= ow.Deny & permChannelPermMask
				allows |= ow.Allow & permChannelPermMask
				break
			}
		}
	}
	perms &= ^denies
	perms |= allows
	for _, ow := range overwrites {
		if ow.Type == types.PermissionOverwriteTypeMember && ow.ID == memberID {
			perms &= ^(ow.Deny & permChannelPermMask)
			perms |= ow.Allow & permChannelPermMask
			break
		}
	}
	return perms
}

// memberPermissions is dstate.GuildSet.GetMemberPermissions (vendor
// lib/dstate/interface.go): a thread uses its parent's overwrites; a channel (or a
// thread's parent) the server doesn't have is an error, with the permissions still
// computed from the roles alone. Without declared channels every channel is assumed to
// exist (see channelArg) and has no overwrites.
func (ctx *ExecutionContext) memberPermissions(channelID, memberID int64, roles []int64) (int64, error) {
	var overwrites []types.PermissionOverwrite
	var err error
	if len(ctx.Channels) > 0 || len(ctx.Threads) > 0 {
		lookup := channelID
		if d, ok := ctx.ChannelDetails[channelID]; ok && IsThreadChannelType(d.Type) {
			lookup = d.ParentID
		}
		if _, ok := ctx.Channels[lookup]; ok {
			overwrites = ctx.ChannelOverwrites[lookup]
		} else if channelID != 0 {
			err = fmt.Errorf("Channel not found: %d", channelID)
		}
	}
	perms := ctx.calculateBasePermissions(memberID, roles)
	perms = applyChannelPermissions(perms, ctx.GuildID, overwrites, memberID, roles)
	return perms, err
}

// hasPermissions is YAGPDB's tmplHasPermissions: the triggering member has every bit of
// needed in the run's channel.
func (e *Engine) hasPermissions(needed int64) (bool, error) {
	return e.hasPerms(!e.ctx.NoMember, e.ctx.UserID, needed, false)
}

// hasAnyPermissions is YAGPDB's tmplHasAnyPermissions: the triggering member has one of the
// bits of needed in the run's channel.
func (e *Engine) hasAnyPermissions(needed int64) (bool, error) {
	return e.hasPerms(!e.ctx.NoMember, e.ctx.UserID, needed, true)
}

// targetHasPermissions is YAGPDB's tmplTargetHasPermissions: the target has every bit of
// needed in the run's channel. 0 is no user; a user not in the server is the Unknown Member
// error, as bot.GetMember gives it.
func (e *Engine) targetHasPermissions(target interface{}, needed int64) (bool, error) {
	id := targetUserID(target)
	if id == 0 {
		return false, nil
	}
	if !e.ctx.isMember(id) {
		return false, errUnknownMember
	}
	return e.hasPerms(true, id, needed, false)
}

// targetHasAnyPermissions is YAGPDB's tmplTargetHasAnyPermissions: as targetHasPermissions,
// with one of the bits of needed.
func (e *Engine) targetHasAnyPermissions(target interface{}, needed int64) (bool, error) {
	id := targetUserID(target)
	if id == 0 {
		return false, nil
	}
	if !e.ctx.isMember(id) {
		return false, errUnknownMember
	}
	return e.hasPerms(true, id, needed, true)
}

// hasPerms is YAGPDB's hasPerms: no member, or a needed below 0, is false; a needed of 0 is
// true; the permissions error (a channel the server lacks) comes before the Administrator
// check; then every bit of needed, or any of them when requireAny.
func (e *Engine) hasPerms(isMember bool, memberID, needed int64, requireAny bool) (bool, error) {
	if !isMember || needed < 0 {
		return false, nil
	}
	if needed == 0 {
		return true, nil
	}
	perms, err := e.ctx.memberPermissions(e.ctx.ChannelID, memberID, e.ctx.rolesOf(memberID))
	if err != nil {
		return false, err
	}
	if perms&permAdministrator != 0 {
		return true, nil
	}
	if requireAny {
		return perms&needed != 0, nil
	}
	return perms&needed == needed, nil
}

// memberAbove is YAGPDB's tmplMemberAbove (bot.IsMemberAbove): a nil a is never above, and
// anything is above a nil b; the owner is above everyone else; else the highest role decides.
// It reads the argument's roles, not the run's, since any member can be passed.
func (e *Engine) memberAbove(a, b *types.CtxMember) (bool, error) {
	if a == nil {
		return false, nil
	}
	if b == nil {
		return true, nil
	}
	owner := e.ctx.guildOwnerID()
	if a.User.ID == owner {
		return true, nil
	}
	if b.User.ID == owner {
		return false, nil
	}
	highA, highB := e.highestRole(a.Roles), e.highestRole(b.Roles)
	if highA == nil && highB == nil {
		e.warnNoRolesDeclared()
	}
	return e.roleAbove(highA, highB), nil
}

// memberAboveRole is YAGPDB's tmplMemberAboveRole (bot.IsMemberAboveRole): a nil member or
// role is never above; the owner is above any role; a member with no role of the server is
// not above one.
func (e *Engine) memberAboveRole(a *types.CtxMember, role *types.CtxRole) (bool, error) {
	if a == nil || role == nil {
		return false, nil
	}
	if a.User.ID == e.ctx.guildOwnerID() {
		return true, nil
	}
	high := e.highestRole(a.Roles)
	if high == nil {
		e.warnNoRolesDeclared()
		return false, nil
	}
	return e.roleAbove(high, role), nil
}

// highestRole is bot.MemberHighestRole over the server's roles: the highest by roleAbove of
// the IDs it has. An ID it lacks is skipped; guildRole would invent a rank for it. With no
// roles declared, nobody has a highest role.
func (e *Engine) highestRole(roles []int64) *types.CtxRole {
	var highest *types.CtxRole
	for _, roleID := range roles {
		role, ok := e.ctx.AvailableRoles[roleID]
		if !ok {
			continue
		}
		if highest == nil || e.roleAbove(&role, highest) {
			highest = &role
		}
	}
	return highest
}

// warnNoRolesDeclared records, once per run, that a comparison was decided with no roles
// declared: then no member is above another, so a test should declare guild.roles.
func (e *Engine) warnNoRolesDeclared() {
	if len(e.ctx.AvailableRoles) > 0 || e.noRolesWarned {
		return
	}
	e.noRolesWarned = true
	e.ctx.Warn(KindRole, "no guild roles are declared (a test's guild.roles), so no member is above another")
}
