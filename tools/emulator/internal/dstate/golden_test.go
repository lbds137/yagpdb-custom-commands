package dstate

import (
	"testing"

	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
	"github.com/lbds137/shamash/tools/emulator/internal/goldentest"
)

// The memberstate entry is recorded from the real dstate package, so it lives here, in
// testdata/golden.json, rather than with the discordgo values.
func TestGoldenMemberState(t *testing.T) {
	golden := goldentest.Load(t, "testdata/golden.json")

	u := &discordgo.User{ID: 5, Username: "Mock", Globalname: "G", Avatar: "a", Discriminator: "0",
		Bot: true, PublicFlags: 64,
		PrimaryGuild: &discordgo.UserPrimaryGuild{IdentityGuildID: 1, Tag: "T"}}
	v := &MemberState{User: *u, GuildID: 1,
		Member: &MemberFields{JoinedAt: "j", Roles: []int64{7}, Nick: "N"}}

	goldentest.Check(t, golden, "memberstate", v)
}
