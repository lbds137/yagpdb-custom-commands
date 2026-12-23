package loader

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// guild.roles' permissions and guild.channels' permission_overwrites reach
// getTargetPermissionsIn (yaml → AvailableRoles/ChannelOverwrites → the permission math)
func TestPermissionFixturesPlumbThrough(t *testing.T) {
	dir := t.TempDir()
	suite := `
name: "permissions"
tests:
  - name: "an overwrite by type"
    template_source: |
      {{ getTargetPermissionsIn 2 10 }} {{ getTargetPermissionsIn 3 10 }}
    context:
      user: { id: 2 }
      guild:
        id: 1
        owner_id: 9
        roles: [{ id: 1, name: "@everyone", permissions: 1024 }]
        channels:
          - id: 10
            name: "text"
            permission_overwrites:
              - { id: 1, deny: 1024 }
              - { id: 3, type: member, allow: 1024 }
    expected:
      output_equals: "0 1024"
`
	path := filepath.Join(dir, "permissions_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	tests, err := LoadTestFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res := NewRunner(RunnerConfig{BaseDir: dir}).RunTest(tests[0])
	if res.Error != nil || !res.Passed {
		t.Errorf("got error=%v failures=%q output=%q", res.Error, res.Failures, res.Output)
	}
}

// A server whose only declared channel is a thread still knows the test's own channel: the
// permission functions look it up, and it's undeclared, so the run declares it
func TestThreadOnlyServerKeepsItsChannel(t *testing.T) {
	dir := t.TempDir()
	suite := `
name: "thread only"
tests:
  - name: "the test's channel is known beside a thread"
    template_source: "{{ hasPermissions 1024 }} {{ (getChannel nil).ID }}"
    context:
      user: { id: 2 }
      channel: { id: 10 }
      guild:
        id: 1
        owner_id: 9
        roles: [{ id: 1, name: "@everyone", permissions: 1024 }]
        channels:
          - { id: 30, name: "a-thread", type: 11, parent_id: 31 }
    expected:
      output_equals: "true 10"
`
	path := filepath.Join(dir, "thread_only_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	tests, err := LoadTestFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res := NewRunner(RunnerConfig{BaseDir: dir}).RunTest(tests[0])
	if res.Error != nil || !res.Passed {
		t.Errorf("got error=%v failures=%q output=%q", res.Error, res.Failures, res.Output)
	}
}

// guild.icon reaches .Guild.Icon (default: none)
func TestGuildIconPlumbsThrough(t *testing.T) {
	dir := t.TempDir()
	suite := `
name: "icon"
tests:
  - name: "an icon"
    template_source: "[{{ .Guild.Icon }}]"
    context:
      guild: { id: 1, icon: "abc123" }
    expected:
      output_equals: "[abc123]"
  - name: "no icon"
    template_source: "[{{ .Guild.Icon }}]"
    context:
      guild: { id: 1 }
    expected:
      output_equals: "[]"
`
	path := filepath.Join(dir, "icon_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	tests, err := LoadTestFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range tests {
		res := NewRunner(RunnerConfig{BaseDir: dir}).RunTest(tc)
		if res.Error != nil || !res.Passed {
			t.Errorf("%s: error=%v failures=%q output=%q", tc.Name, res.Error, res.Failures, res.Output)
		}
	}
}

// An overwrite's type is "role" or "member"; anything else is refused at load
func TestOverwriteTypeIsValidatedAtLoad(t *testing.T) {
	dir := t.TempDir()
	suite := `
name: "permissions"
tests:
  - name: "a bad type"
    template_source: "x"
    context:
      guild:
        channels:
          - { id: 10, name: "text", permission_overwrites: [{ id: 1, type: user }] }
`
	path := filepath.Join(dir, "bad_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), `write "role" or "member"`) {
		t.Errorf("want the type refused at load, got %v", err)
	}
}

// owner_id, bitrate and applied_tags reach a channel, a forum tag's emoji reaches its
// AvailableTags, and a thread's thread: block reaches its ThreadMetadata (a thread without
// one gets Discord's 7 days). An archived thread is found by getThread only: YAGPDB's state
// drops it, so getChannelOrThread doesn't know it.
func TestChannelAndThreadFieldsPlumbThrough(t *testing.T) {
	dir := t.TempDir()
	suite := `
name: "thread fields"
tests:
  - name: "the fields reach the templates"
    template_source: |
      {{ (getChannel 10).OwnerID }} {{ (getChannel 10).Bitrate }} {{ index (getChannel 10).AppliedTags 0 }} {{ (index (getChannel 15).AvailableTags 0).EmojiID }} {{ (index (getChannel 15).AvailableTags 0).EmojiName }} {{ (getThread 30).ThreadMetadata.Locked }} {{ (getThread 30).ThreadMetadata.AutoArchiveDuration }} {{ (getThread 31).ThreadMetadata.AutoArchiveDuration }} {{ if getChannelOrThread 32 }}found{{else}}unknown{{end}} {{ (getThread 32).ThreadMetadata.Archived }}
    context:
      user: { id: 2 }
      guild:
        id: 1
        owner_id: 9
        channels:
          - { id: 10, name: "text", owner_id: 5, bitrate: 64, applied_tags: [7] }
          - { id: 15, name: "forum", type: 15, available_tags: [{ id: 99, name: "star", emoji_id: 555, emoji_name: "star" }] }
          - { id: 30, name: "a-thread", type: 11, parent_id: 10, thread: { locked: true, auto_archive_minutes: 1440, archive_timestamp: "2026-01-01T00:00:00.000000+00:00", invitable: true } }
          - { id: 31, name: "plain-thread", type: 11, parent_id: 10 }
          - { id: 32, name: "old-thread", type: 11, parent_id: 10, thread: { archived: true } }
    expected:
      output_equals: "5 64 7 555 star true 1440 10080 unknown true"
`
	path := filepath.Join(dir, "thread_fields_tests.yaml")
	if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
		t.Fatal(err)
	}
	tests, err := LoadTestFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res := NewRunner(RunnerConfig{BaseDir: dir}).RunTest(tests[0])
	if res.Error != nil || !res.Passed {
		t.Errorf("got error=%v failures=%q output=%q", res.Error, res.Failures, res.Output)
	}
}

// thread: belongs on a thread (type 10, 11 or 12), and auto_archive_minutes is one of the
// four durations Discord allows; both are refused at load
func TestThreadDefsAreValidatedAtLoad(t *testing.T) {
	cases := []struct{ name, channel, want string }{
		{"a thread block on a text channel", `{ id: 10, name: "text", thread: { archived: true } }`, "thread:"},
		{"a bad archive duration", `{ id: 10, name: "thr", type: 11, thread: { auto_archive_minutes: 30 } }`, "60, 1440, 4320 or 10080"},
	}
	for _, c := range cases {
		dir := t.TempDir()
		suite := "name: \"threads\"\ntests:\n  - name: \"a bad thread\"\n    template_source: \"x\"\n" +
			"    context:\n      guild:\n        channels:\n          - " + c.channel + "\n"
		path := filepath.Join(dir, "bad_thread_tests.yaml")
		if err := os.WriteFile(path, []byte(suite), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadTestFile(path); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want %q refused at load, got %v", c.name, c.want, err)
		}
	}
}
