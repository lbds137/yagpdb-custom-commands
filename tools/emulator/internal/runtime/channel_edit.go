package runtime

import (
	"errors"
	"fmt"
	"strconv"
	"unicode/utf8"
)

// editChannelName and editChannelTopic are YAGPDB's tmplEditChannelName and
// tmplEditChannelTopic (vendor common/templates/context_funcs.go). withLimits counts them
// on the edit_channel counter first (10 per run, shared by both, as limitedFuncs lists it),
// then the channel is looked up ("unknown channel" when it resolves to nothing; a topic
// takes no thread), then the 10-minute cooldown per channel and function. Discord's side is
// the emulator's record (ctx.ChannelEdits) plus its refusals: a name over 100 runes, and a
// topic over 1024 (4096 in a forum or media channel).

// ErrFuncOnCooldown is YAGPDB's error for a function still on its cooldown.
var ErrFuncOnCooldown = errors.New("function is on cooldown")

// Discord's limits on a channel's name and topic, counted in runes
// (discord.com/developers/docs/resources/channel#modify-channel).
const (
	maxChannelNameRunes   = 100
	maxChannelTopicRunes  = 1024
	maxForumTopicRunes    = 4096
	channelTypeGuildMedia = 16
)

// ChannelEdit is a name or topic change the run asked Discord for and Discord accepted.
type ChannelEdit struct {
	ChannelID int64
	Field     string // "name" or "topic"
	Value     string
}

func (c ChannelEdit) String() string {
	return fmt.Sprintf("channel %d: %s %q", c.ChannelID, c.Field, c.Value)
}

func (e *Engine) editChannelName(channel interface{}, newName string) (string, error) {
	return e.editChannel(false, channel, newName)
}

func (e *Engine) editChannelTopic(channel interface{}, newTopic string) (string, error) {
	return e.editChannel(true, channel, newTopic)
}

func (e *Engine) editChannel(topic bool, channel interface{}, value string) (string, error) {
	fn, field := "editChannelName", "name"
	if topic {
		fn, field = "editChannelTopic", "topic"
	}
	cID := e.channelArg(channel)
	if cID == 0 || (topic && e.ctx.channelState(cID).IsThread) {
		return "", errors.New("unknown channel")
	}

	// The cooldown is a set of keys. A run sleeps 60 seconds at most, so ten minutes never
	// pass inside one. The key is marked before Discord is asked, so a refused edit holds
	// the cooldown too. Vendor's per-key counter of 1 after the cooldown check is never
	// reached, since the cooldown already refused a second call, so it isn't modelled.
	key := "edit_channel_" + field + strconv.FormatInt(cID, 10)
	if e.ctx.channelEditCooldowns[key] {
		return "", ErrFuncOnCooldown
	}
	if e.ctx.channelEditCooldowns == nil {
		e.ctx.channelEditCooldowns = map[string]bool{}
	}
	e.ctx.channelEditCooldowns[key] = true

	// An empty value is left out of YAGPDB's request (omitempty), so Discord changes nothing
	if value == "" {
		e.ctx.Warn(KindResponse, "%s: an empty %s is left out of Discord's request, so the %s doesn't change",
			fn, field, field)
		return "", nil
	}
	limit := maxChannelNameRunes
	if topic {
		limit = maxChannelTopicRunes
		if t := e.ctx.channelState(cID).Type; t == channelTypeForum || t == channelTypeGuildMedia {
			limit = maxForumTopicRunes
		}
	}
	if n := utf8.RuneCountInString(value); n > limit {
		return "", e.ctx.discordRefuses(fn, errInvalidFormBody,
			fmt.Sprintf("the %s is %d characters, over the limit of %d", field, n, limit))
	}
	e.ctx.ChannelEdits = append(e.ctx.ChannelEdits, ChannelEdit{ChannelID: cID, Field: field, Value: value})
	return "", nil
}
