package msgpack_test

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/vmihailenco/msgpack/v5/msgpcode"
)

// requireDepthError asserts that err is the stable depth-limit error.
func requireDepthError(t *testing.T, err error) {
	t.Helper()
	require.Error(t, err)
	require.True(t, errors.Is(err, msgpack.ErrDepthLimitExceeded))
}

// fixNestedArrays returns a msgpack message consisting of n nested
// single-element fixarrays around a nil value, e.g. n == 3 is [ [ [ nil ] ] ].
// Every fixarray counts as one nesting level, so the message depth is n.
func fixNestedArrays(n int) []byte {
	b := make([]byte, 0, n+1)
	for i := 0; i < n; i++ {
		b = append(b, msgpcode.FixedArrayLow|1)
	}
	b = append(b, msgpcode.Nil)
	return b
}

// fixInterleaved returns a msgpack message alternating fixmaps (one key) and
// fixarrays (one element) for n containers total, e.g. n == 4 is
// { "k": [ { "k": [ nil ] } ] }. Maps and arrays share the depth budget.
func fixInterleaved(n int) []byte {
	b := make([]byte, 0, n*3+1)
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			b = append(b, msgpcode.FixedMapLow|1, msgpcode.FixedStrLow|1, 'k')
		} else {
			b = append(b, msgpcode.FixedArrayLow|1)
		}
	}
	b = append(b, msgpcode.Nil)
	return b
}

// fixQueryChain returns a msgpack message of n nested containers whose
// innermost map holds key "k" = nil, so the whole chain is navigable with a
// "k.0.k.0..." query. Maps and arrays alternate, starting and ending with a
// map, and every container counts as one nesting level.
func fixQueryChain(n int) []byte {
	if n%2 == 0 {
		panic("fixQueryChain requires an odd number of containers")
	}
	b := make([]byte, 0, n*3+1)
	for i := 0; i < n; i++ {
		if i%2 == 0 {
			b = append(b, msgpcode.FixedMapLow|1, msgpcode.FixedStrLow|1, 'k')
		} else {
			b = append(b, msgpcode.FixedArrayLow|1)
		}
	}
	b = append(b, msgpcode.Nil)
	return b
}

func TestDecoderSetMaxDepthRejectsInvalidLimit(t *testing.T) {
	dec := msgpack.NewDecoder(bytes.NewReader(fixNestedArrays(8)))

	err := dec.SetMaxDepth(-1)
	require.Error(t, err)

	// An invalid limit must leave the decoder usable with the default.
	require.NoError(t, dec.Decode(new(interface{})))
}

func TestDecoderDepthDefaultIsUnlimited(t *testing.T) {
	// 256 nested arrays decode completely with the default settings, which
	// preserves the historical unlimited behavior.
	data := fixNestedArrays(256)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	var v interface{}
	require.NoError(t, dec.Decode(&v))
	require.NotNil(t, v)
}

func TestDecoderDepthLimitFixArrays(t *testing.T) {
	const depth = 64
	data := fixNestedArrays(depth)

	tests := []struct {
		name     string
		maxDepth int
		wantErr  bool
	}{
		{"limit equals depth succeeds", depth, false},
		{"limit above depth succeeds", depth + 1, false},
		{"limit one below depth fails", depth - 1, true},
		{"limit one fails", 1, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dec := msgpack.NewDecoder(bytes.NewReader(data))
			require.NoError(t, dec.SetMaxDepth(test.maxDepth))

			err := dec.Decode(new(interface{}))
			if test.wantErr {
				requireDepthError(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestDecoderDepthLimitInterleavedMapArray(t *testing.T) {
	const depth = 64
	data := fixInterleaved(depth)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(depth))

	var v interface{}
	require.NoError(t, dec.Decode(&v))

	dec = msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(depth - 1))
	requireDepthError(t, dec.Decode(new(interface{})))
}

func TestDecoderDepthLimitSkip(t *testing.T) {
	data := fixNestedArrays(64)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(64))
	require.NoError(t, dec.Skip())

	dec = msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(63))
	requireDepthError(t, dec.Skip())
}

func TestDecoderDepthLimitQuery(t *testing.T) {
	// 63 nested containers (32 maps and 31 arrays) with a nil leaf reachable
	// through the whole chain.
	data := fixQueryChain(63)
	query := strings.Repeat("k.0.", 31) + "k"

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(63))
	values, err := dec.Query(query)
	require.NoError(t, err)
	require.Len(t, values, 1)
	require.Nil(t, values[0])

	dec = msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(62))
	_, err = dec.Query(query)
	requireDepthError(t, err)
}

func TestDecoderDepthLimitTruncationReportsDepthFirst(t *testing.T) {
	// A 64-level message with the innermost value cut off. With a generous
	// limit the truncation surfaces as io.EOF; with the limit below the
	// nesting depth the depth error wins, before any missing byte is read.
	data := fixNestedArrays(64)

	dec := msgpack.NewDecoder(bytes.NewReader(data[:len(data)-1]))
	require.NoError(t, dec.SetMaxDepth(64))
	err := dec.Decode(new(interface{}))
	require.Error(t, err)
	require.True(t, errors.Is(err, io.EOF))

	dec = msgpack.NewDecoder(bytes.NewReader(data[:len(data)-1]))
	require.NoError(t, dec.SetMaxDepth(63))
	requireDepthError(t, dec.Decode(new(interface{})))
}

func TestDecoderDepthLimitConsecutiveObjects(t *testing.T) {
	// Two separate 32-level objects back to back in one stream.
	data := append(fixNestedArrays(32), fixNestedArrays(32)...)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(32))
	require.NoError(t, dec.Decode(new(interface{})))
	require.NoError(t, dec.Decode(new(interface{})))
}

func TestDecoderDepthLimitResetReuse(t *testing.T) {
	// A failure must not leak depth state into the next message after Reset.
	dec := msgpack.NewDecoder(bytes.NewReader(fixNestedArrays(64)))
	require.NoError(t, dec.SetMaxDepth(63))
	requireDepthError(t, dec.Decode(new(interface{})))

	dec.Reset(bytes.NewReader(fixNestedArrays(64)))
	// The configured limit is retained across Reset.
	requireDepthError(t, dec.Decode(new(interface{})))

	// Raising the limit makes the same fixed sample decodable.
	dec.Reset(bytes.NewReader(fixNestedArrays(64)))
	require.NoError(t, dec.SetMaxDepth(64))
	require.NoError(t, dec.Decode(new(interface{})))
}

func TestDecoderDepthLimitShallowData(t *testing.T) {
	data, err := msgpack.Marshal(struct {
		Name string
		Tags []string
	}{Name: "ok", Tags: []string{"a", "b"}})
	require.NoError(t, err)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(2))

	var v map[string]interface{}
	require.NoError(t, dec.Decode(&v))
	require.Equal(t, "ok", v["Name"])
}

func TestDecoderDepthLimitTypedSlicesAndMaps(t *testing.T) {
	data := fixNestedArrays(32)

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	require.NoError(t, dec.SetMaxDepth(32))
	var v []interface{}
	require.NoError(t, dec.Decode(&v))

	// map[string]interface{} decoding of interleaved map/array data.
	mdata := fixInterleaved(32)
	dec = msgpack.NewDecoder(bytes.NewReader(mdata))
	require.NoError(t, dec.SetMaxDepth(32))
	var m map[string]interface{}
	require.NoError(t, dec.Decode(&m))
}
