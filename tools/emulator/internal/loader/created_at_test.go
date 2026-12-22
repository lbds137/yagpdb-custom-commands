package loader

import (
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// A setup_db entry's created_at is optional and read like clock:; absent, it stays nil
func TestDBEntryCreatedAtDecodes(t *testing.T) {
	src := "setup_db:\n" +
		"  - { user_id: 1, key: \"Last Active\", value: 5, created_at: 2025-12-01T00:00:00Z }\n" +
		"  - { user_id: 2, key: \"Last Active\", value: 6 }\n"
	var got struct {
		SetupDB []DBEntry `yaml:"setup_db"`
	}
	if err := types.StrictYAML([]byte(src), &got); err != nil {
		t.Fatal(err)
	}
	want := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	if c := got.SetupDB[0].CreatedAt; c == nil || !time.Time(*c).Equal(want) {
		t.Errorf("created_at: got %v, want %v", c, want)
	}
	if got.SetupDB[1].CreatedAt != nil {
		t.Errorf("absent created_at: got %v, want nil", *got.SetupDB[1].CreatedAt)
	}
}
