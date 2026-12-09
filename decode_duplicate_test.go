package msgpack_test

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

// duplicateKeysPayload is a two-entry map {"k": 1, "k": 2}.
var duplicateKeysPayload = []byte{0x82, 0xa1, 0x6b, 0x01, 0xa1, 0x6b, 0x02}

// duplicateStringKeysPayload is a two-entry map {"k": "1", "k": "2"}.
var duplicateStringKeysPayload = []byte{0x82, 0xa1, 0x6b, 0xa1, 0x31, 0xa1, 0x6b, 0xa1, 0x32}

type dupKeyStruct struct {
	K int `msgpack:"k"`
}

func decodeDup(t *testing.T, strict bool, payload []byte, v interface{}) error {
	t.Helper()
	dec := msgpack.NewDecoder(bytes.NewReader(payload))
	dec.DisallowDuplicateKeys(strict)
	return dec.Decode(v)
}

func TestDuplicateKeysDefaultLastWins(t *testing.T) {
	var m map[string]interface{}
	require.NoError(t, decodeDup(t, false, duplicateKeysPayload, &m))
	require.Equal(t, int8(2), m["k"])

	var ms map[string]string
	require.NoError(t, decodeDup(t, false, duplicateStringKeysPayload, &ms))
	require.Equal(t, map[string]string{"k": "2"}, ms)

	var s dupKeyStruct
	require.NoError(t, decodeDup(t, false, duplicateKeysPayload, &s))
	require.Equal(t, 2, s.K)
}

func TestDuplicateKeysStrictRejectsMap(t *testing.T) {
	var m map[string]interface{}
	err := decodeDup(t, true, duplicateKeysPayload, &m)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)

	var ms map[string]string
	err = decodeDup(t, true, duplicateStringKeysPayload, &ms)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
	// The duplicate was detected before any value was committed.
	require.Nil(t, ms)
}

func TestDuplicateKeysStrictAcceptsUniqueMap(t *testing.T) {
	data := []byte{0x82, 0xa1, 0x61, 0x01, 0xa1, 0x62, 0x02}

	var m map[string]interface{}
	require.NoError(t, decodeDup(t, true, data, &m))
	require.Equal(t, map[string]interface{}{"a": int8(1), "b": int8(2)}, m)
}

func TestDuplicateKeysStrictRejectsStruct(t *testing.T) {
	var s dupKeyStruct
	err := decodeDup(t, true, duplicateKeysPayload, &s)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)

	var s2 dupKeyStruct
	require.NoError(t, decodeDup(t, false, duplicateKeysPayload, &s2))
	require.Equal(t, 2, s2.K)
}

func TestDuplicateKeysStrictRejectsDecodeMap(t *testing.T) {
	dec := msgpack.NewDecoder(bytes.NewReader(duplicateKeysPayload))
	dec.DisallowDuplicateKeys(true)

	m, err := dec.DecodeMap()
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
	require.Nil(t, m)
}

// The same string can be encoded as a fixstr and as a str8; both decode to the
// same key and must be treated as duplicates.
func TestDuplicateKeysStrictDifferentEncodings(t *testing.T) {
	// {"k": 1, "\x01k": 2} where the second key is str8 with length 1.
	data := []byte{
		0x82,
		0xa1, 0x6b, 0x01,
		0xd9, 0x01, 0x6b, 0x02,
	}

	var m map[string]interface{}
	require.NoError(t, decodeDup(t, false, data, &m))
	require.Equal(t, int8(2), m["k"])

	err := decodeDup(t, true, data, &m)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
}

func TestDuplicateKeysStrictNestedScopes(t *testing.T) {
	// {"k": 1, "inner": {"k": 2}} - the same key appears once per level.
	data := []byte{
		0x82,
		0xa1, 0x6b, 0x01,
		0xa5, 'i', 'n', 'n', 'e', 'r', 0x81, 0xa1, 0x6b, 0x02,
	}

	var m map[string]interface{}
	require.NoError(t, decodeDup(t, true, data, &m))
	require.Equal(t, int8(1), m["k"])
	require.Equal(t, map[string]interface{}{"k": int8(2)}, m["inner"])
}

func TestDuplicateKeysStrictNestedDuplicate(t *testing.T) {
	// {"inner": {"k": 1, "k": 2}} - the duplicate is in the nested level.
	data := []byte{
		0x81,
		0xa5, 'i', 'n', 'n', 'e', 'r', 0x82, 0xa1, 0x6b, 0x01, 0xa1, 0x6b, 0x02,
	}

	var m map[string]interface{}
	err := decodeDup(t, true, data, &m)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
}

func TestDuplicateKeysExistingDestinationNotDuplicate(t *testing.T) {
	// A key that already exists in the destination map is not an input
	// duplicate, so strict mode must accept it.
	dst := map[string]string{"k": "old"}

	dec := msgpack.NewDecoder(bytes.NewReader([]byte{0x81, 0xa1, 0x6b, 0xa1, 0x31}))
	dec.DisallowDuplicateKeys(true)
	require.NoError(t, dec.Decode(&dst))
	require.Equal(t, map[string]string{"k": "1"}, dst)
}

func TestDuplicateKeysStrictAliasStruct(t *testing.T) {
	type aliasStruct struct {
		F string `msgpack:"foo,alias:bar"`
	}
	// {"foo": "a", "bar": "b"} - both names resolve to the same field.
	data := []byte{
		0x82,
		0xa3, 'f', 'o', 'o', 0xa1, 'a',
		0xa3, 'b', 'a', 'r', 0xa1, 'b',
	}

	var s aliasStruct
	require.NoError(t, decodeDup(t, false, data, &s))
	require.Equal(t, "b", s.F)

	err := decodeDup(t, true, data, &s)
	require.EqualError(t, err, `msgpack: duplicate key "bar"`)
}

func TestDuplicateKeysStrictDisabledAfterToggle(t *testing.T) {
	dec := msgpack.NewDecoder(bytes.NewReader(duplicateKeysPayload))
	dec.DisallowDuplicateKeys(true)
	dec.DisallowDuplicateKeys(false)

	var m map[string]interface{}
	require.NoError(t, dec.Decode(&m))
	require.Equal(t, int8(2), m["k"])
}

func TestDuplicateKeysStrictLeavesDestinationUntouched(t *testing.T) {
	data := []byte{
		0x82,
		0xa1, 0x6b, 0x01,
		0xa1, 0x6b, 0x02,
	}

	// A struct that already has values must stay untouched on rejection.
	s := dupKeyStruct{K: 7}
	err := decodeDup(t, true, data, &s)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
	require.Equal(t, 7, s.K)

	// A typed map that already has entries must stay untouched.
	m := map[string]int{"existing": 1}
	dec := msgpack.NewDecoder(bytes.NewReader(data))
	dec.DisallowDuplicateKeys(true)
	err = dec.Decode(&m)
	require.EqualError(t, err, `msgpack: duplicate key "k"`)
	require.Equal(t, map[string]int{"existing": 1}, m)
}

func TestDuplicateKeysStrictShortReadNoPanic(t *testing.T) {
	// A truncated duplicate map must return an error rather than panic.
	for _, data := range [][]byte{
		{0x82, 0xa1, 0x6b, 0x01, 0xa1},
		{0x82, 0xa1, 0x6b, 0x01},
	} {
		var m map[string]interface{}
		err := decodeDup(t, true, data, &m)
		require.Error(t, err)
		require.NotPanics(t, func() {
			_ = decodeDup(t, true, data, &m)
		})
	}
}
