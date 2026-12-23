package customcommands

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
	"github.com/lbds137/shamash/tools/emulator/internal/dstate"
	yagstd "github.com/lbds137/shamash/tools/emulator/internal/yagstd"
)

// TestGolden checks serializeValue and ToLightDBEntry against testdata/golden.json, which
// YAGPDB's own code wrote for the same 48 values. The cases are the table of the probe that
// wrote it (testdata/golden_probe.go.txt, which says how to run it), with this module's types
// in place of YAGPDB's. The JSON column is not checked: its times are in the recording
// machine's zone.
func TestGolden(t *testing.T) {
	data, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var golden []goldenRow
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	cases := goldenCases()
	if len(cases) != len(golden) {
		t.Fatalf("%d cases, but %d golden rows", len(cases), len(golden))
	}
	for i, c := range cases {
		want := golden[i]
		t.Run(c.name, func(t *testing.T) {
			if want.Name != c.name {
				t.Fatalf("golden row %d is %q, the case is %q", i, want.Name, c.name)
			}
			got := probeValue(c.v)
			if got.Msgpack != want.Msgpack {
				t.Errorf("Msgpack: got %q, want %q", got.Msgpack, want.Msgpack)
			}
			if got.Size != want.Size {
				t.Errorf("Size: got %d, want %d", got.Size, want.Size)
			}
			if got.EncodeErr != want.EncodeErr {
				t.Errorf("EncodeErr: got %q, want %q", got.EncodeErr, want.EncodeErr)
			}
			if got.Decoded != want.Decoded {
				t.Errorf("Decoded: got %q, want %q", got.Decoded, want.Decoded)
			}
			if got.DecodeErr != want.DecodeErr {
				t.Errorf("DecodeErr: got %q, want %q", got.DecodeErr, want.DecodeErr)
			}
		})
	}
}

// goldenRow is one row of testdata/golden.json.
type goldenRow struct {
	Name      string
	Msgpack   string
	Size      int
	EncodeErr string
	Decoded   string
	DecodeErr string
	JSON      string
}

// probeValue is the row the probe wrote for v.
func probeValue(v interface{}) goldenRow {
	r := goldenRow{}
	var raw []byte
	func() {
		defer func() {
			if p := recover(); p != nil {
				r.EncodeErr = fmt.Sprint("PANIC ", p)
			}
		}()
		var err error
		raw, err = SerializeValue(v)
		if err != nil {
			r.EncodeErr = err.Error()
		}
	}()
	r.Size = len(raw)
	if len(raw) < 5000 {
		r.Msgpack = hex.EncodeToString(raw)
	}
	if r.EncodeErr == "" {
		e, err := ToLightDBEntry(&TemplatesUserDatabase{
			UserID: 5, Key: "k", ValueRaw: raw, ValueNum: yagstd.ToFloat64(v),
		})
		if err != nil {
			r.DecodeErr = err.Error()
		} else {
			d := describe(e.Value)
			if len(d) > 5000 {
				d = fmt.Sprintf("%T of %d", e.Value, len(d))
			}
			r.Decoded = d
		}
	}
	return r
}

// describe writes a value with the type of every part, map keys sorted, times in UTC.
func describe(v interface{}) string {
	switch t := v.(type) {
	case nil:
		return "nil"
	case time.Time:
		return "time.Time(" + t.UTC().Format(time.RFC3339Nano) + ")"
	case *time.Time:
		return "*time.Time(" + t.UTC().Format(time.RFC3339Nano) + ")"
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Ptr:
		if rv.IsNil() {
			return fmt.Sprintf("%T(nil)", v)
		}
		return "*" + describe(rv.Elem().Interface())
	case reflect.Map:
		var parts []string
		for it := rv.MapRange(); it.Next(); {
			parts = append(parts, describe(it.Key().Interface())+": "+describe(it.Value().Interface()))
		}
		sort.Strings(parts)
		return fmt.Sprintf("%T{%s}", v, strings.Join(parts, ", "))
	case reflect.Slice:
		if b, ok := v.([]byte); ok {
			return fmt.Sprintf("[]byte(%x)", b)
		}
		var parts []string
		for i := 0; i < rv.Len(); i++ {
			parts = append(parts, describe(rv.Index(i).Interface()))
		}
		return fmt.Sprintf("%T[%s]", v, strings.Join(parts, ", "))
	}
	return fmt.Sprintf("%T(%#v)", v, v)
}

type goldenCase struct {
	name string
	v    interface{}
}

// goldenCases is the probe's case table, in its order.
func goldenCases() []goldenCase {
	at := time.Date(2026, 1, 2, 3, 4, 5, 6000, time.UTC)
	u := discordgo.User{ID: 5, Username: "Mock", Discriminator: "0"}
	ms := &dstate.MemberState{User: u, GuildID: 1, Member: &dstate.MemberFields{
		JoinedAt: "2026-01-02T03:04:05Z", Roles: []int64{8}, Nick: "N",
	}}
	embed := &discordgo.MessageEmbed{Title: "T", Color: 3,
		Fields: []*discordgo.MessageEmbedField{{Name: "n", Value: "v", Inline: true}}}
	msg := &discordgo.Message{ID: 7, ChannelID: 2, GuildID: 1, Content: "hi",
		Timestamp: "2026-01-02T03:04:05.000000+00:00", Author: &u,
		Embeds: []*discordgo.MessageEmbed{embed}, Member: ms.DgoMember()}
	entry := &LightDBEntry{ID: 3, GuildID: 1, UserID: 5, CreatedAt: at, UpdatedAt: at,
		Key: "k", Value: &yagstd.SDict{"a": int64(1)}, ValueSize: 15,
		User: discordgo.User{ID: 5}}
	var nilMember *discordgo.Member
	return []goldenCase{
		{"nil", nil}, {"nil_member", nilMember}, {"bool", true}, {"string", "x"},
		{"string_number", "5"}, {"bytes", []byte("ab")},
		{"int", 5}, {"int64", int64(5)}, {"int8", int8(5)}, {"uint8", uint8(5)},
		{"uint64", uint64(5)}, {"float32", float32(1.5)}, {"float64", 32.5},
		{"duration", time.Minute}, {"month", time.March},
		{"channel_type", discordgo.ChannelTypeGuildForum},
		{"timestamp", discordgo.Timestamp("2026-01-02T03:04:05Z")},
		{"time", at}, {"time_pointer", &at},
		{"sdict", yagstd.SDict{"a": 1}}, {"sdict_pointer", &yagstd.SDict{"a": 1}},
		{"sdict_nested", yagstd.SDict{"a": yagstd.SDict{"b": yagstd.Slice{1, yagstd.Dict{2: "x"}}}}},
		{"dict_int_key", yagstd.Dict{1: "x"}}, {"dict_string_key", yagstd.Dict{"a": 1}},
		{"cslice", yagstd.Slice{1, "a", nil, at}},
		{"plain_map", map[string]interface{}{"a": 1}},
		{"plain_map_mixed", map[interface{}]interface{}{1: map[string]interface{}{"b": 2}}},
		{"map_string_string", map[string]string{"a": "b"}},
		{"sdict_plain_map", yagstd.SDict{"a": map[string]interface{}{"b": 1}}},
		{"sdict_plain_int_map", yagstd.SDict{"a": map[interface{}]interface{}{1: 2}}},
		{"cslice_plain_map", yagstd.Slice{map[string]interface{}{"b": 1}}},
		{"map_slice_key", map[interface{}]interface{}{&[]int{1}: 1}},
		{"dict_dict_key", yagstd.Dict{&yagstd.Slice{1}: 1}},
		{"int64_slice", []int64{1, 2}}, {"string_slice", []string{"a"}},
		{"array", [2]int{1, 2}},
		{"user", &u}, {"member", ms.DgoMember()}, {"member_state", ms},
		{"message", msg}, {"embed", embed}, {"entry", entry},
		{"sdict_member", yagstd.SDict{"m": ms.DgoMember()}},
		{"func", func() {}},
		{"spaces_over", strings.Repeat("x", 99990) + strings.Repeat(" ", 20)},
		{"spaces_over_in_sdict", yagstd.SDict{"a": strings.Repeat("x", 99980) + strings.Repeat(" ", 30)}},
		{"exact", strings.Repeat("x", 99995)}, {"over", strings.Repeat("x", 99996)},
	}
}
