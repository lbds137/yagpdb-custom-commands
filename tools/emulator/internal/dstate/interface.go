// Copied from YAGPDB (github.com/botlabs-gg/yagpdb, commit c579722), lib/dstate/interface.go
// 305-403: MemberState, MemberFields, PresenceStatus with its constants, PresenceFields,
// LightGame and DgoMember. MIT license, see ../yagstd/LICENSE-YAGPDB. Left out:
// MemberStateFromMember and the rest of the file. The discordgo types come from this
// module's internal/discordgo, copied from the same YAGPDB commit.

package dstate

import (
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
)

// A fully cached member
type MemberState struct {
	// All the sparse fields are always available
	User    discordgo.User
	GuildID int64

	// These are not always available and all usages should be checked
	Member   *MemberFields
	Presence *PresenceFields
}

type MemberFields struct {
	JoinedAt                   discordgo.Timestamp
	Roles                      []int64
	Nick                       string
	Avatar                     string
	Banner                     string
	Pending                    bool
	PremiumSince               *time.Time
	Flags                      discordgo.MemberFlags
	CommunicationDisabledUntil *time.Time
}

type PresenceStatus int32

const (
	StatusNotSet       PresenceStatus = 0
	StatusOnline       PresenceStatus = 1
	StatusIdle         PresenceStatus = 2
	StatusDoNotDisturb PresenceStatus = 3
	StatusInvisible    PresenceStatus = 4
	StatusOffline      PresenceStatus = 5
)

type PresenceFields struct {
	// Acitvity here
	Game   *LightGame
	Status PresenceStatus
}

type LightGame struct {
	Name    string `json:"name"`
	URL     string `json:"url,omitempty"`
	Details string `json:"details,omitempty"`
	State   string `json:"state,omitempty"`

	Type discordgo.ActivityType `json:"type"`
}

// Converts a member state into a discordgo.Member
// this will return nil if member is not available
func (ms *MemberState) DgoMember() *discordgo.Member {
	if ms.Member == nil {
		return nil
	}

	m := &discordgo.Member{
		GuildID:                    ms.GuildID,
		JoinedAt:                   ms.Member.JoinedAt,
		Nick:                       ms.Member.Nick,
		Avatar:                     ms.Member.Avatar,
		Roles:                      ms.Member.Roles,
		User:                       &ms.User,
		Pending:                    ms.Member.Pending,
		PremiumSince:               ms.Member.PremiumSince,
		Flags:                      ms.Member.Flags,
		CommunicationDisabledUntil: ms.Member.CommunicationDisabledUntil,
	}

	if ms.Member != nil {
		m.JoinedAt = ms.Member.JoinedAt
	}

	return m
}
