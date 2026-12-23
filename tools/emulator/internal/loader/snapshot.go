package loader

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/lbds137/shamash/tools/emulator/internal/customcommands"
	"github.com/lbds137/shamash/tools/emulator/internal/runtime"
	"github.com/lbds137/shamash/tools/emulator/internal/state"
	"github.com/lbds137/shamash/tools/emulator/internal/types"
)

// Snapshot records what a test run produced: its output and side effects.
type Snapshot struct {
	Output      snapText          `yaml:"output"`
	Messages    []SnapshotMessage `yaml:"messages,omitempty"`
	Edits       []SnapshotMessage `yaml:"edits,omitempty"`
	Files       []SnapshotFile    `yaml:"files,omitempty"`
	RoleChanges []string          `yaml:"role_changes,omitempty"`
	Deletions   []string          `yaml:"deletions,omitempty"`
	Reactions   []string          `yaml:"reactions,omitempty"`
	Pins        []string          `yaml:"pins,omitempty"`
	// ChannelEdits are the name and topic changes Discord accepted, in order
	ChannelEdits []string `yaml:"channel_edits,omitempty"`
	Execs        []string `yaml:"execs,omitempty"`
	// InteractionResponses are the run's answers to its interaction, in order
	InteractionResponses []SnapshotResponse `yaml:"interaction_responses,omitempty"`
	DB                   []SnapshotEntry    `yaml:"db,omitempty"`
}

// SnapshotMessage is a sent message. Embeds are stored as indented JSON, one entry per
// embed, and components likewise, one entry per action row (Discord's shape: type,
// style, custom_id ...).
type SnapshotMessage struct {
	ChannelID  int64      `yaml:"channel_id"`
	Content    snapText   `yaml:"content,omitempty"`
	Embeds     []snapText `yaml:"embeds,omitempty"`
	Components []snapText `yaml:"components,omitempty"`
	// SentAfterSeconds is omitted when zero, so an existing snapshot of a message sent
	// before any sleep stays unchanged.
	SentAfterSeconds int `yaml:"sent_after_seconds,omitempty"`
	// Ephemeral is an interaction response only the clicker sees
	Ephemeral bool `yaml:"ephemeral,omitempty"`
}

// SnapshotResponse is an interaction response: its kind (message, followup,
// deferred_edit, update, edit, followup_edit, modal) and the message it sent or edited,
// or the modal opened.
type SnapshotResponse struct {
	Kind      string `yaml:"kind"`
	Ephemeral bool   `yaml:"ephemeral,omitempty"`
	// MessageID is nil only for a modal, which has no message
	MessageID *int64 `yaml:"message_id,omitempty"`
	// Delay is a delete's delay (kind delete and followup_delete only)
	Delay   string   `yaml:"delay,omitempty"`
	Content snapText `yaml:"content,omitempty"`
	// Embeds and Components as SnapshotMessage's
	Embeds     []snapText `yaml:"embeds,omitempty"`
	Components []snapText `yaml:"components,omitempty"`
	// A modal's title, custom ID and field IDs (kind modal, which has no message)
	Title    snapText `yaml:"title,omitempty"`
	CustomID snapText `yaml:"custom_id,omitempty"`
	Fields   []string `yaml:"fields,omitempty"`
	// FieldValues and Placeholders are the text inputs' prefilled values and placeholders,
	// by field ID (only the non-empty ones)
	FieldValues  map[string]snapText `yaml:"field_values,omitempty"`
	Placeholders map[string]snapText `yaml:"placeholders,omitempty"`
}

// SnapshotFile is a file attached to a sent message (complexMessage's "file").
type SnapshotFile struct {
	ChannelID int64    `yaml:"channel_id"`
	Filename  snapText `yaml:"filename"`
	Content   snapText `yaml:"content"`
}

// SnapshotEntry is a database entry after the run. Values are stored as JSON.
type SnapshotEntry struct {
	UserID int64    `yaml:"user_id"`
	Key    snapText `yaml:"key"`
	Value  snapText `yaml:"value"`
}

// SnapshotPath is where snapshots for tests from sourceFile are kept:
// __snapshots__/<file>.snap.yaml next to the test file.
func SnapshotPath(sourceFile string) string {
	base := strings.TrimSuffix(filepath.Base(sourceFile), filepath.Ext(sourceFile))
	return filepath.Join(filepath.Dir(sourceFile), "__snapshots__", base+".snap.yaml")
}

func takeSnapshot(output string, ctx *runtime.ExecutionContext, db *state.MockDB) Snapshot {
	snap := Snapshot{Output: snapText(strings.TrimSpace(output))}
	snap.Messages = snapshotMessages(ctx.SentMessages)
	snap.Edits = snapshotMessages(ctx.EditedMessages)
	for _, f := range ctx.FileUploads {
		snap.Files = append(snap.Files, SnapshotFile{ChannelID: f.ChannelID, Filename: snapText(f.Filename), Content: snapText(f.Content)})
	}
	for _, rc := range ctx.RoleChanges {
		change := fmt.Sprintf("%s role %d for user %d", rc.Action, rc.RoleID, rc.UserID)
		if rc.Delay > 0 {
			change += fmt.Sprintf(" in %s", rc.Delay)
		}
		snap.RoleChanges = append(snap.RoleChanges, change)
	}
	for _, d := range ctx.Deletions {
		snap.Deletions = append(snap.Deletions, d.String())
	}
	for _, r := range ctx.Reactions {
		snap.Reactions = append(snap.Reactions, r.String())
	}
	for _, p := range ctx.Pins {
		snap.Pins = append(snap.Pins, p.String())
	}
	for _, e := range ctx.ChannelEdits {
		snap.ChannelEdits = append(snap.ChannelEdits, e.String())
	}
	for _, x := range ctx.Execs {
		snap.Execs = append(snap.Execs, x.String())
	}
	for _, r := range ctx.InteractionResponses {
		sr := SnapshotResponse{Kind: r.Kind, Ephemeral: r.Ephemeral, Content: snapText(r.Content),
			Title: snapText(r.Title), CustomID: snapText(r.CustomID), Fields: r.Fields,
			FieldValues: snapTexts(r.FieldValues), Placeholders: snapTexts(r.Placeholders)}
		if r.Kind != runtime.ResponseModal {
			id := r.MessageID
			sr.MessageID = &id
		}
		if r.IsDelete() {
			sr.Delay = r.Delay.String()
		}
		for _, e := range r.Embeds {
			sr.Embeds = append(sr.Embeds, snapText(embedJSON(e)))
		}
		for _, c := range r.Components {
			sr.Components = append(sr.Components, snapText(readableJSON(c)))
		}
		snap.InteractionResponses = append(snap.InteractionResponses, sr)
	}
	rows := db.GetAll()
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].UserID != rows[j].UserID {
			return rows[i].UserID < rows[j].UserID
		}
		return rows[i].Key < rows[j].Key
	})
	for _, row := range rows {
		snap.DB = append(snap.DB, SnapshotEntry{UserID: row.UserID, Key: snapText(row.Key), Value: snapText(snapshotValue(row))})
	}
	return snap
}

// snapshotValue is a row's value as a snapshot records it: compact JSON of the decoded value,
// or the reason it can't be read back.
func snapshotValue(row *customcommands.TemplatesUserDatabase) string {
	entry, err := customcommands.ToLightDBEntry(row)
	if err != nil {
		return CantBeReadBack(err)
	}
	return compactJSON(entry.Value)
}

// storedText is a row's value for a check's message: readable JSON of the decoded value, or
// the reason it can't be read back. Snapshot and message share the same reason text.
func storedText(row *customcommands.TemplatesUserDatabase) string {
	entry, err := customcommands.ToLightDBEntry(row)
	if err != nil {
		return CantBeReadBack(err)
	}
	return readableJSON(entry.Value)
}

// CantBeReadBack is the text shown in place of a stored value that does not decode.
func CantBeReadBack(err error) string {
	return fmt.Sprintf("<can't be read back: %v>", err)
}

func snapshotMessages(messages []runtime.SentMessage) []SnapshotMessage {
	var out []SnapshotMessage
	for _, msg := range messages {
		sm := SnapshotMessage{ChannelID: msg.ChannelID, Content: snapText(msg.Content),
			SentAfterSeconds: msg.SentAfterSeconds, Ephemeral: msg.Ephemeral}
		for _, e := range msg.Embeds {
			sm.Embeds = append(sm.Embeds, snapText(embedJSON(e)))
		}
		for _, c := range msg.Components {
			sm.Components = append(sm.Components, snapText(readableJSON(c)))
		}
		out = append(out, sm)
	}
	return out
}

func compactJSON(v interface{}) string {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprintf("<cannot encode as JSON: %v>", err)
	}
	return string(data)
}

// embedJSON is an embed as readableJSON writes it, but with its keys sorted: the embed is
// read back through a map, because MarshalJSON writes its fields in struct order and
// escapes "<" in a description, which a snapshot and embed_contains should show as written.
func embedJSON(e *types.MessageEmbed) string {
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Sprintf("<cannot encode as JSON: %v>", err)
	}
	var m map[string]interface{}
	if err := json.Unmarshal(data, &m); err != nil {
		return fmt.Sprintf("<cannot encode as JSON: %v>", err)
	}
	return readableJSON(m)
}

// readableJSON is indented JSON without HTML escaping, so mentions stay "<@id>".
func readableJSON(v interface{}) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Sprintf("<cannot encode as JSON: %v>", err)
	}
	return strings.TrimRight(buf.String(), "\n")
}

func readSnapshots(path string) (map[string]Snapshot, error) {
	snaps := map[string]Snapshot{}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return snaps, nil
	}
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(data, &snaps); err != nil {
		return nil, fmt.Errorf("parsing %s: %w", path, err)
	}
	return snaps, nil
}

// snapCacheEntry is a parsed snapshot file plus the stamp of the file it was parsed
// from. A cache entry is trusted only while the file still matches its stamp (size +
// mtime), so a rewrite of the file invalidates it on the next read. The stamp cannot
// distinguish a same-size rewrite landing within one mtime tick; no reachable flow
// produces one (parallel mode never writes, own writes drop the entry, and cross-Runner
// writes are sequential).
type snapCacheEntry struct {
	snaps   map[string]Snapshot
	modTime time.Time
	size    int64
}

// cachedSnapshots returns the snapshot entries at path, parsing the file once per
// Runner per file version and reusing the parse for every later read. The returned map
// must not be modified: later readers may hold the same one. Stamped per entry (see
// snapCacheEntry), so a file rewritten by this Runner, another one, or an outside
// process is re-parsed.
func (r *Runner) cachedSnapshots(path string) (map[string]Snapshot, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	parse := r.parseSnapshots
	if parse == nil {
		parse = readSnapshots
	}

	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	if entry, ok := r.snapshotCache[abs]; ok {
		if info, err := os.Stat(path); err == nil &&
			info.ModTime().Equal(entry.modTime) && info.Size() == entry.size {
			return entry.snaps, nil
		}
		delete(r.snapshotCache, abs)
	}
	snaps, err := parse(path)
	if err != nil {
		return nil, err
	}
	if r.snapshotCache == nil {
		r.snapshotCache = map[string]*snapCacheEntry{}
	}
	if info, err := os.Stat(path); err == nil {
		r.snapshotCache[abs] = &snapCacheEntry{snaps: snaps, modTime: info.ModTime(), size: info.Size()}
	}
	// A file that doesn't exist parses as empty and isn't cached: the stat above fails,
	// so every read until the file appears re-parses, and one that appears is fresh.
	return snaps, nil
}

// dropCachedSnapshot forgets path's parsed entries, after this Runner rewrites the file.
func (r *Runner) dropCachedSnapshot(path string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	r.snapshotMu.Lock()
	defer r.snapshotMu.Unlock()
	delete(r.snapshotCache, abs)
}

func (r *Runner) writeSnapshot(path, name string, snap Snapshot) error {
	snaps, err := r.cachedSnapshots(path)
	if err != nil {
		return err
	}
	// Copy before mutating: the cached map may be held by concurrent readers.
	updated := make(map[string]Snapshot, len(snaps)+1)
	for k, v := range snaps {
		updated[k] = v
	}
	updated[name] = snap
	if err := saveSnapshots(path, updated); err != nil {
		return err
	}
	r.dropCachedSnapshot(path)
	return nil
}

func saveSnapshots(path string, snaps map[string]Snapshot) error {
	data, err := encodeSnapshots(snaps)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	// Written through a temp file and renamed, so a reader (another test goroutine, or
	// the cache re-parsing on the file's new stamp) never sees a half-written file.
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// snapTexts is a text map as snapshot text, nil for a nil map (so omitempty leaves it out).
func snapTexts(m map[string]string) map[string]snapText {
	if m == nil {
		return nil
	}
	out := make(map[string]snapText, len(m))
	for k, v := range m {
		out[k] = snapText(v)
	}
	return out
}

// snapText is text in a snapshot. yaml.v3 writes some text as a block scalar that
// loses characters or that it can't parse at all (text starting with "\n" or "\t\n"
// comes out as "|4-"), so text that wouldn't read back is double-quoted.
type snapText string

func (s snapText) MarshalYAML() (interface{}, error) {
	if !yamlKeeps(string(s)) {
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Style: yaml.DoubleQuotedStyle, Value: string(s)}, nil
	}
	return string(s), nil
}

// yamlKeeps reports whether yaml.v3 reads s back as itself, in both places snapshot text
// sits: a test's field, and a field of a list item.
func yamlKeeps(s string) bool {
	type item struct {
		S string `yaml:"s"`
	}
	type doc struct {
		S     string `yaml:"s"`
		Items []item `yaml:"items"`
	}
	want := map[string]doc{"t": {S: s, Items: []item{{S: s}}}}
	data, err := yaml.Marshal(want)
	if err != nil {
		return false
	}
	var got map[string]doc
	if err := yaml.Unmarshal(data, &got); err != nil {
		return false
	}
	return got["t"].S == s && len(got["t"].Items) == 1 && got["t"].Items[0].S == s
}

// encodeSnapshots is the snapshot file's YAML, checked to read back as snaps.
func encodeSnapshots(snaps map[string]Snapshot) ([]byte, error) {
	data, err := yaml.Marshal(snaps)
	if err != nil {
		return nil, err
	}
	var back map[string]Snapshot
	if err := yaml.Unmarshal(data, &back); err != nil {
		return nil, fmt.Errorf("the snapshot YAML wouldn't read back: %w", err)
	}
	got, _ := yaml.Marshal(back)
	if !bytes.Equal(data, got) {
		return nil, errors.New("the snapshot YAML wouldn't read back as written")
	}
	return data, nil
}

// checkSnapshot compares a run with its saved snapshot. A missing snapshot is written,
// except in CI, where it fails. With UpdateSnapshots, the snapshot is always rewritten.
func (r *Runner) checkSnapshot(tc *TestCase, output string, ctx *runtime.ExecutionContext, db *state.MockDB) ([]string, bool) {
	if tc.SourceFile == "" {
		return []string{"snapshot: the test has no source file to store its snapshot next to"}, false
	}
	if r.duplicateNames[snapshotKey(tc)] {
		return []string{fmt.Sprintf("snapshot: another test in %s is also named %q; snapshots are stored by name, so rename one",
			tc.SourceFile, tc.Name)}, false
	}
	path := SnapshotPath(tc.SourceFile)
	got := takeSnapshot(output, ctx, db)

	snaps, err := r.cachedSnapshots(path)
	if err != nil {
		return []string{fmt.Sprintf("snapshot: %v", err)}, false
	}
	want, exists := snaps[tc.Name]

	if r.config.UpdateSnapshots || !exists {
		if !exists && r.config.CI && !r.config.UpdateSnapshots {
			return []string{fmt.Sprintf("snapshot: none saved for %q in %s (run yagtest test -update-snapshots and commit it)", tc.Name, path)}, false
		}
		if err := r.writeSnapshot(path, tc.Name, got); err != nil {
			return []string{fmt.Sprintf("snapshot: writing %s: %v", path, err)}, false
		}
		return nil, true
	}

	wantYAML, _ := yaml.Marshal(want)
	gotYAML, _ := yaml.Marshal(got)
	if string(wantYAML) == string(gotYAML) {
		return nil, false
	}
	return []string{fmt.Sprintf("snapshot mismatch (%s); if the change is intended, rerun with -update-snapshots\n%s",
		path, lineDiff(string(wantYAML), string(gotYAML)))}, false
}

// lineDiff returns the changed lines between two texts, "-" for removed and "+" for added.
func lineDiff(a, b string) string {
	x := strings.Split(strings.TrimRight(a, "\n"), "\n")
	y := strings.Split(strings.TrimRight(b, "\n"), "\n")

	// Longest common subsequence table
	lcs := make([][]int, len(x)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(y)+1)
	}
	for i := len(x) - 1; i >= 0; i-- {
		for j := len(y) - 1; j >= 0; j-- {
			if x[i] == y[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else if lcs[i+1][j] >= lcs[i][j+1] {
				lcs[i][j] = lcs[i+1][j]
			} else {
				lcs[i][j] = lcs[i][j+1]
			}
		}
	}

	const maxLines = 40
	var out []string
	i, j := 0, 0
	for (i < len(x) || j < len(y)) && len(out) < maxLines {
		switch {
		case i < len(x) && j < len(y) && x[i] == y[j]:
			i++
			j++
		case j < len(y) && (i == len(x) || lcs[i][j+1] >= lcs[i+1][j]):
			out = append(out, "    + "+y[j])
			j++
		default:
			out = append(out, "    - "+x[i])
			i++
		}
	}
	if len(out) == maxLines {
		out = append(out, "    ...")
	}
	return strings.Join(out, "\n")
}

func snapshotKey(tc *TestCase) string {
	return tc.SourceFile + "\x00" + tc.Name
}

// findDuplicateNames marks snapshot tests that share a name with another test in the
// same file.
func findDuplicateNames(tests []*TestCase) map[string]bool {
	seen := map[string]int{}
	for _, tc := range tests {
		seen[snapshotKey(tc)]++
	}
	dups := map[string]bool{}
	for key, n := range seen {
		if n > 1 {
			dups[key] = true
		}
	}
	return dups
}

// PruneSnapshots removes saved snapshots whose test no longer exists or no longer has
// snapshot: true, for every test file among tests. Returns how many were removed.
func PruneSnapshots(tests []*TestCase) (int, error) {
	removed := 0
	err := forStaleSnapshots(tests, func(path string, snaps map[string]Snapshot, stale []string) error {
		for _, name := range stale {
			delete(snaps, name)
		}
		removed += len(stale)
		return saveSnapshots(path, snaps)
	})
	return removed, err
}

// StaleSnapshots lists the snapshot entries of the tests' files that no snapshot test
// has any more (a renamed or deleted test, or one without snapshot: true), as
// "<snapshot file>: <name>", without changing anything.
func StaleSnapshots(tests []*TestCase) ([]string, error) {
	var found []string
	err := forStaleSnapshots(tests, func(path string, _ map[string]Snapshot, stale []string) error {
		for _, name := range stale {
			found = append(found, fmt.Sprintf("%s: %s", path, name))
		}
		return nil
	})
	sort.Strings(found)
	return found, err
}

// forStaleSnapshots calls fn for each of the tests' snapshot files that holds entries no
// snapshot test in that file has, with the file's entries and the stale names (sorted).
func forStaleSnapshots(tests []*TestCase, fn func(path string, snaps map[string]Snapshot, stale []string) error) error {
	keep := map[string]map[string]bool{}
	for _, tc := range tests {
		if tc.SourceFile == "" {
			continue
		}
		if keep[tc.SourceFile] == nil {
			keep[tc.SourceFile] = map[string]bool{}
		}
		if tc.Snapshot {
			keep[tc.SourceFile][tc.Name] = true
		}
	}

	// Files in order, and an unreadable one doesn't stop the others being checked
	sources := make([]string, 0, len(keep))
	for source := range keep {
		sources = append(sources, source)
	}
	sort.Strings(sources)
	var errs []error
	for _, source := range sources {
		names := keep[source]
		path := SnapshotPath(source)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			continue
		}
		snaps, err := readSnapshots(path)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var stale []string
		for name := range snaps {
			if !names[name] {
				stale = append(stale, name)
			}
		}
		if len(stale) == 0 {
			continue
		}
		sort.Strings(stale)
		if err := fn(path, snaps, stale); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
