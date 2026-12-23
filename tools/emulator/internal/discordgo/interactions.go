// Copied from YAGPDB (github.com/botlabs-gg/yagpdb, commit c579722), lib/discordgo/interactions.go,
// which is discordgo's (github.com/bwmarrin/discordgo) interactions.go. BSD license, see LICENSE.
// Only InteractionType, its constants and its String method are copied (lines 159-182). Left
// out: the rest of the file, among it the interaction, its data and its responses.

package discordgo

import "fmt"

// InteractionType indicates the type of an interaction event.
type InteractionType uint8

// Interaction types
const (
	InteractionPing                           InteractionType = 1
	InteractionApplicationCommand             InteractionType = 2
	InteractionMessageComponent               InteractionType = 3
	InteractionApplicationCommandAutocomplete InteractionType = 4
	InteractionModalSubmit                    InteractionType = 5
)

func (t InteractionType) String() string {
	switch t {
	case InteractionPing:
		return "Ping"
	case InteractionApplicationCommand:
		return "ApplicationCommand"
	case InteractionMessageComponent:
		return "MessageComponent"
	case InteractionModalSubmit:
		return "ModalSubmit"
	}
	return fmt.Sprintf("InteractionType(%d)", t)
}
