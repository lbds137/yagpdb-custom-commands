// Copied from YAGPDB (github.com/botlabs-gg/yagpdb, commit c579722), customcommands/
// tmplextensions.go 806-811 (serializeValue) and 867-978 (LightDBEntry, ToLightDBEntry,
// newDecoder), with common/goutil.go's IsNumber as isNumber. The init that registers the
// msgpack extensions was this module's, in state/serialize.go, and moves here with its
// comment. MIT license, see ../yagstd/LICENSE-YAGPDB. Left out: the database queries and the
// template functions around these, and tmplResultSetToLightDBEntries, which is in
// funcs/database.go here. Changes: YAGPDB's models.TemplatesUserDatabase is the row type
// TemplatesUserDatabase, with a zero ExpiresAt in place of a null.Time for no expiry;
// serializeValue is exported as SerializeValue and writes through yagstd.LimitWriter; the
// user is this module's discordgo.User; the errors are the standard library's.

package customcommands

import (
	"bytes"
	"errors"
	"fmt"
	"time"

	"github.com/vmihailenco/msgpack"

	"github.com/lbds137/shamash/tools/emulator/internal/discordgo"
	yagstd "github.com/lbds137/shamash/tools/emulator/internal/yagstd"
)

// YAGPDB registers its template types so they come back as themselves
// (common/templates/context.go); the extensions also count towards a value's size.
func init() {
	msgpack.RegisterExt(1, (*yagstd.SDict)(nil))
	msgpack.RegisterExt(2, (*yagstd.Dict)(nil))
	msgpack.RegisterExt(3, (*yagstd.Slice)(nil))
}

// TemplatesUserDatabase is a row of YAGPDB's templates_user_database table. ValueRaw is
// the msgpack bytes dbSet stored; ValueNum is the numeric column. A zero ExpiresAt is no
// expiry.
type TemplatesUserDatabase struct {
	ID        int64
	GuildID   int64
	UserID    int64
	CreatedAt time.Time
	UpdatedAt time.Time
	ExpiresAt time.Time
	Key       string
	ValueRaw  []byte
	ValueNum  float64
}

// SerializeValue is YAGPDB's serializeValue: the value as stored, msgpack-encoded, at most
// 100000 bytes (yagstd.LimitWriter). A bigger value fails with "short write".
func SerializeValue(v interface{}) ([]byte, error) {
	var b bytes.Buffer
	enc := msgpack.NewEncoder(yagstd.LimitWriter(&b, 100000))
	err := enc.Encode(v)
	return b.Bytes(), err
}

type LightDBEntry struct {
	ID      int64
	GuildID int64
	UserID  int64

	CreatedAt time.Time
	UpdatedAt time.Time

	Key   string
	Value interface{}

	ValueSize int

	User discordgo.User

	ExpiresAt time.Time
}

func ToLightDBEntry(m *TemplatesUserDatabase) (*LightDBEntry, error) {
	var dst interface{}
	dec := newDecoder(bytes.NewBuffer(m.ValueRaw))

	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = errors.New(fmt.Sprint("panic decoding db entry: ", r))
			}
		}()
		err = dec.Decode(&dst)
	}()

	if err != nil {
		return nil, err
	}

	decodedValue := dst
	if isNumber(dst) {
		decodedValue = m.ValueNum
	}

	entry := &LightDBEntry{
		ID:      m.ID,
		GuildID: m.GuildID,
		UserID:  m.UserID,

		CreatedAt: m.CreatedAt,
		UpdatedAt: m.UpdatedAt,

		Key:   m.Key,
		Value: decodedValue,

		ValueSize: len(m.ValueRaw),

		ExpiresAt: m.ExpiresAt,
	}
	entry.User.ID = entry.UserID

	return entry, nil
}

// isNumber is YAGPDB's common.IsNumber.
func isNumber(v any) bool {
	switch v.(type) {
	case int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, float32, float64:
		return true
	}

	return false
}

func newDecoder(buf *bytes.Buffer) *msgpack.Decoder {
	dec := msgpack.NewDecoder(buf)

	dec.SetDecodeMapFunc(func(d *msgpack.Decoder) (interface{}, error) {
		n, err := d.DecodeMapLen()
		if err != nil {
			return nil, err
		}

		isStringKeysOnly := true
		mi := make(map[interface{}]interface{}, n)
		ms := make(map[string]interface{})

		for range n {
			mk, err := d.DecodeInterface()
			if err != nil {
				return nil, err
			}

			mv, err := d.DecodeInterface()
			if err != nil {
				return nil, err
			}

			// if the map only has string keys, use a map[string]interface{}
			if isStringKeysOnly {
				if s, ok := mk.(string); ok {
					// so far only string keys
					ms[s] = mv
				} else {
					// copy over the map to the interface{} keyed one
					isStringKeysOnly = false
					for jk, jv := range ms {
						mi[jk] = jv
					}
					mi[mk] = mv
				}
			} else {
				mi[mk] = mv
			}
		}

		if isStringKeysOnly {
			return ms, nil
		}

		return mi, nil
	})

	return dec
}
