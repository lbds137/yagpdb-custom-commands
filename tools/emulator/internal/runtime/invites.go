// Copied from YAGPDB (github.com/botlabs-gg/yagpdb, commit c579722), common/invites.go.
// MIT license, see ../yagstd/LICENSE-YAGPDB. Changes: no guild ID (the replacement is fixed,
// so the function takes only the text).

package runtime

import (
	"regexp"

	"github.com/lbds137/shamash/tools/emulator/internal/confusables"
)

// discordInviteRegex is YAGPDB's DiscordInviteSource: a discord.gg, discordapp.com/invite or
// discord.com/invite link.
var discordInviteRegex = regexp.MustCompile(`(?i)(discord\.gg|discordapp\.com[\/\\]+invite|discord\.com[\/\\]+invite)(?:\/+#)?[\/\\]+([a-zA-Z0-9-]+)`)

// thirdpartyInviteRegexes are YAGPDB's ThirdpartyDiscordSites, in its order.
var thirdpartyInviteRegexes = []*regexp.Regexp{
	regexp.MustCompile(`(?i)discord\.me\/+.+`),
	regexp.MustCompile(`(?i)invite\.gg\/+.+`),
	regexp.MustCompile(`(?i)discord\.io\/+.+`),
	regexp.MustCompile(`(?i)discord\.li\/+.+`),
	regexp.MustCompile(`(?i)disboard\.org\/+server\/+join\/+.+`),
	regexp.MustCompile(`(?i)discordy\.com\/+server\+.php`),
}

// replaceServerInvites is YAGPDB's ReplaceServerInvites with the replacement sendDM uses:
// the text is unescaped first, as YAGPDB does, then every invite is replaced, Discord's
// first and then the third-party sites'.
func replaceServerInvites(msg string) string {
	msg = confusables.NormalizeQueryEncodedText(msg)
	msg = discordInviteRegex.ReplaceAllString(msg, "[removed-server-invite]")
	for _, re := range thirdpartyInviteRegexes {
		msg = re.ReplaceAllString(msg, "[removed-server-invite]")
	}
	return msg
}
