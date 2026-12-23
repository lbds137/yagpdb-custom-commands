package types

import (
	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
)

// The message component types a template can build with cbutton, cmenu, ctextInput and
// clabel are discordgo's own (internal/discordgo/components.go), under the names the emulator
// uses, so a template sees the same values as in YAGPDB. The emulator doesn't build
// Components V2 (sections, containers, ...).

// ComponentType is discordgo's component type.
type ComponentType = discordgo.ComponentType

// MessageComponent types.
const (
	ActionsRowComponent            = discordgo.ActionsRowComponent
	ButtonComponent                = discordgo.ButtonComponent
	SelectMenuComponent            = discordgo.SelectMenuComponent
	TextInputComponent             = discordgo.TextInputComponent
	UserSelectMenuComponent        = discordgo.UserSelectMenuComponent
	RoleSelectMenuComponent        = discordgo.RoleSelectMenuComponent
	MentionableSelectMenuComponent = discordgo.MentionableSelectMenuComponent
	ChannelSelectMenuComponent     = discordgo.ChannelSelectMenuComponent
	LabelComponent                 = discordgo.LabelComponent
)

type MessageComponent = discordgo.MessageComponent

type TopLevelComponent = discordgo.TopLevelComponent

type InteractiveComponent = discordgo.InteractiveComponent

type ActionsRow = discordgo.ActionsRow

type ButtonStyle = discordgo.ButtonStyle

// Button styles.
const (
	PrimaryButton   = discordgo.PrimaryButton
	SecondaryButton = discordgo.SecondaryButton
	SuccessButton   = discordgo.SuccessButton
	DangerButton    = discordgo.DangerButton
	LinkButton      = discordgo.LinkButton
)

type ComponentEmoji = discordgo.ComponentEmoji

type Button = discordgo.Button

type SelectMenuOption = discordgo.SelectMenuOption

type SelectMenuDefaultValueType = discordgo.SelectMenuDefaultValueType

// SelectMenuDefaultValue types.
const (
	SelectMenuDefaultValueUser    = discordgo.SelectMenuDefaultValueUser
	SelectMenuDefaultValueRole    = discordgo.SelectMenuDefaultValueRole
	SelectMenuDefaultValueChannel = discordgo.SelectMenuDefaultValueChannel
)

type SelectMenuDefaultValue = discordgo.SelectMenuDefaultValue

type SelectMenuType = discordgo.SelectMenuType

// SelectMenu types.
const (
	StringSelectMenu      = discordgo.StringSelectMenu
	UserSelectMenu        = discordgo.UserSelectMenu
	RoleSelectMenu        = discordgo.RoleSelectMenu
	MentionableSelectMenu = discordgo.MentionableSelectMenu
	ChannelSelectMenu     = discordgo.ChannelSelectMenu
)

type SelectMenu = discordgo.SelectMenu

type TextInput = discordgo.TextInput

type TextInputStyle = discordgo.TextInputStyle

// Text styles.
const (
	TextInputShort     = discordgo.TextInputShort
	TextInputParagraph = discordgo.TextInputParagraph
)

type Label = discordgo.Label

// NewShortTextInput is a text input of the short style.
func NewShortTextInput() TextInput {
	return discordgo.NewShortTextInput()
}

// CloneComponents copies a message's action rows and their buttons and menus, so a
// message fetched with getMessage (a fresh fetch from Discord in YAGPDB) doesn't share
// them with the stored message. Rows and components of other types are kept as they are.
func CloneComponents(rows []TopLevelComponent) []TopLevelComponent {
	if rows == nil {
		return nil
	}
	out := make([]TopLevelComponent, 0, len(rows))
	for _, row := range rows {
		r, ok := row.(*ActionsRow)
		if !ok {
			out = append(out, row)
			continue
		}
		clone := &ActionsRow{Components: make([]InteractiveComponent, 0, len(r.Components))}
		for _, c := range r.Components {
			switch t := c.(type) {
			case *Button:
				b := *t
				if t.Emoji != nil {
					emoji := *t.Emoji
					b.Emoji = &emoji
				}
				clone.Components = append(clone.Components, &b)
			case *SelectMenu:
				m := *t
				if t.MinValues != nil {
					min := *t.MinValues
					m.MinValues = &min
				}
				m.Options = append([]SelectMenuOption(nil), t.Options...)
				for i := range m.Options {
					if e := m.Options[i].Emoji; e != nil {
						emoji := *e
						m.Options[i].Emoji = &emoji
					}
				}
				m.DefaultValues = append([]SelectMenuDefaultValue(nil), t.DefaultValues...)
				m.Values = append([]string(nil), t.Values...)
				m.ChannelTypes = append([]discordgo.ChannelType(nil), t.ChannelTypes...)
				clone.Components = append(clone.Components, &m)
			default:
				clone.Components = append(clone.Components, c)
			}
		}
		out = append(out, clone)
	}
	return out
}
