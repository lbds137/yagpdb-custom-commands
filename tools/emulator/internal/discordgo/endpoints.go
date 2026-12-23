// Copied from YAGPDB (github.com/botlabs-gg/yagpdb, commit c579722), lib/discordgo/endpoints.go
// (the CDN endpoints the methods call, lines 259-268, 292-295, 309-314, 345, 380 and 394),
// with StrID from lib/discordgo/discord.go:154. discordgo's (github.com/bwmarrin/discordgo)
// code, BSD license, see LICENSE. The endpoints are constants and functions here, not the
// package variables discordgo keeps so a caller can replace them; the URLs are the same.
// Left out: every endpoint the emulator's methods don't reach, and the API endpoints.

package discordgo

import (
	"strconv"
)

// StrID is the snowflake ID as a string, as Discord's JSON has it.
func StrID(id int64) string {
	return strconv.FormatInt(id, 10)
}

const (
	EndpointCDN              = "https://cdn.discordapp.com/"
	EndpointCDNAvatars       = EndpointCDN + "avatars/"
	EndpointCDNGuilds        = EndpointCDN + "guilds/"
	EndpointCDNGuildTagBadge = EndpointCDN + "guild-tag-badges/"
	EndpointCDNBanners       = EndpointCDN + "banners/"
	EndpointCDNRoleIcons     = EndpointCDN + "role-icons/"
)

func EndpointUserAvatar(uID int64, aID string) string {
	return EndpointCDNAvatars + StrID(uID) + "/" + aID + ".png"
}

func EndpointUserAvatarAnimated(uID int64, aID string) string {
	return EndpointCDNAvatars + StrID(uID) + "/" + aID + ".gif"
}

func EndpointUserBanner(uID int64, aID string) string {
	return EndpointCDNBanners + StrID(uID) + "/" + aID + ".png"
}

func EndpointUserBannerAnimated(uID int64, aID string) string {
	return EndpointCDNBanners + StrID(uID) + "/" + aID + ".gif"
}

func EndpointGuildMemberAvatar(gID int64, uID int64, aID string) string {
	return EndpointCDNGuilds + StrID(gID) + "/users/" + StrID(uID) + "/avatars/" + aID + ".png"
}

func EndpointGuildMemberAvatarAnimated(gID int64, uID int64, aID string) string {
	return EndpointCDNGuilds + StrID(gID) + "/users/" + StrID(uID) + "/avatars/" + aID + ".gif"
}

func EndpointGuildTagBadge(gID int64, bID string) string {
	return EndpointCDNGuildTagBadge + StrID(gID) + "/" + bID + ".png"
}

func EndpointDefaultUserAvatar(index int) string {
	return EndpointCDN + "embed/avatars/" + strconv.Itoa(index) + ".png"
}

func EndpointRoleIcon(rID int64, iID string) string {
	return EndpointCDNRoleIcons + StrID(rID) + "/" + iID + ".png"
}
