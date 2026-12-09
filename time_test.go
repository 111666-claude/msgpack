package msgpack_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/vmihailenco/msgpack/v5/msgpcode"
)

// decodeRawTime decodes a raw MessagePack document as a time.Time the same
// way an explicit DecodeTime call would.
func decodeRawTime(t *testing.T, b []byte) (time.Time, error) {
	t.Helper()
	dec := msgpack.NewDecoder(bytes.NewReader(b))
	return dec.DecodeTime()
}

// buildTimeExt wraps a timestamp payload in an ext frame using the given code
// (fixext/ext8/ext16/ext32) with the time extension id (-1).
func buildTimeExt(t *testing.T, code byte, payload []byte) []byte {
	t.Helper()
	b := []byte{code}
	switch code {
	case msgpcode.Ext8:
		b = append(b, byte(len(payload)))
	case msgpcode.Ext16:
		b = binary.BigEndian.AppendUint16(b, uint16(len(payload)))
	case msgpcode.Ext32:
		b = binary.BigEndian.AppendUint32(b, uint32(len(payload)))
	default:
		switch code {
		case msgpcode.FixExt1, msgpcode.FixExt2, msgpcode.FixExt4,
			msgpcode.FixExt8, msgpcode.FixExt16:
		default:
			t.Fatalf("unknown ext code %x", code)
		}
	}
	b = append(b, 0xff) // time ext id = -1
	return append(b, payload...)
}

// marshalMapWithRawValue builds a one-entry map document whose value is the
// raw, already-encoded MessagePack bytes in raw.
func marshalMapWithRawValue(t *testing.T, key string, raw []byte) []byte {
	t.Helper()
	keyBytes, err := msgpack.Marshal(key)
	require.NoError(t, err)
	doc := []byte{msgpcode.FixedMapLow | 1}
	doc = append(doc, keyBytes...)
	return append(doc, raw...)
}

func TestDecodeTimeInvalidNsec(t *testing.T) {
	// Both records encode nanoseconds = 1,000,000,000, which time.Unix would
	// silently normalize into the next second. They must be rejected instead.
	cases := map[string][]byte{
		"timestamp64": buildTimeExt(t, msgpcode.FixExt8,
			[]byte{0xee, 0x6b, 0x28, 0x00, 0x00, 0x00, 0x00, 0x00}),
		"timestamp96": buildTimeExt(t, msgpcode.Ext8,
			[]byte{
				0x3b, 0x9a, 0xca, 0x00, // nsec = 1,000,000,000
				0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, // sec = 0
			}),
	}

	for name, b := range cases {
		t.Run(name, func(t *testing.T) {
			tm, err := decodeRawTime(t, b)
			require.Error(t, err)
			require.Contains(t, err.Error(), "nanoseconds")
			require.True(t, tm.IsZero(), "no fabricated time must be delivered: %v", tm)

			// Top-level time.Time decoding must report the same error.
			var top time.Time
			err = msgpack.Unmarshal(b, &top)
			require.Error(t, err)
			require.Contains(t, err.Error(), "nanoseconds")
			require.True(t, top.IsZero())

			// Struct field decoding must report the same error.
			type event struct {
				At time.Time
			}
			var ev event
			err = msgpack.Unmarshal(marshalMapWithRawValue(t, "At", b), &ev)
			require.Error(t, err)
			require.Contains(t, err.Error(), "nanoseconds")
			require.True(t, ev.At.IsZero())
		})
	}
}

func TestDecodeTimeInvalidLength(t *testing.T) {
	// Only 4, 8 and 12 byte payloads are defined by the timestamp extension.
	specs := []struct {
		code byte
		n    int
	}{
		{msgpcode.FixExt1, 1},
		{msgpcode.FixExt2, 2},
		{msgpcode.Ext8, 3},
		{msgpcode.Ext8, 5},
		{msgpcode.FixExt16, 16},
	}

	for _, spec := range specs {
		spec := spec
		t.Run("len"+strconv.Itoa(spec.n), func(t *testing.T) {
			doc := buildTimeExt(t, spec.code, make([]byte, spec.n))
			tm, err := decodeRawTime(t, doc)
			require.Error(t, err)
			require.Contains(t, err.Error(), "invalid time ext len")
			require.True(t, tm.IsZero())
		})
	}
}

func TestDecodeTimeTruncated(t *testing.T) {
	// A complete header promising 12 bytes, followed by a truncated body, must
	// surface the read error instead of a fabricated time.
	full := buildTimeExt(t, msgpcode.Ext8, make([]byte, 12))
	for cut := 0; cut < len(full)-1; cut++ {
		tm, err := decodeRawTime(t, full[:cut])
		require.Error(t, err)
		require.True(t, tm.IsZero())
	}

	// A cut inside the (valid-length, 12-byte) payload must report EOF.
	tm, err := decodeRawTime(t, full[:len(full)-1])
	require.True(t, errors.Is(err, io.ErrUnexpectedEOF), "got %v", err)
	require.True(t, tm.IsZero())

	// A declared length larger than any valid timestamp payload must be
	// rejected up front, so the bogus length can never drive an unbounded
	// allocation before the truncated read fails.
	huge := []byte{msgpcode.Ext32, 0x7f, 0xff, 0xff, 0xff, 0xff}
	tm, err = decodeRawTime(t, huge)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid time ext len")
	require.True(t, tm.IsZero())
}

func TestDecodeTimeWrongExtID(t *testing.T) {
	// ext id 5 is not a timestamp extension.
	wrong := []byte{
		msgpcode.FixExt4,
		0x05,
		0x00, 0x00, 0x00, 0x01,
	}
	tm, err := decodeRawTime(t, wrong)
	require.Error(t, err)
	require.Contains(t, err.Error(), "invalid time ext id")
	require.True(t, tm.IsZero())

	// NodeJS-style id 13 remains accepted and decodes as timestamp32.
	ok := []byte{
		msgpcode.FixExt4,
		0x0d,
		0x00, 0x00, 0x00, 0x01,
	}
	tm, err = decodeRawTime(t, ok)
	require.NoError(t, err)
	require.True(t, tm.Equal(time.Unix(1, 0)), "got %v", tm)
}

func TestDecodeTimeValidRoundtrip(t *testing.T) {
	// timestamp32: 32-bit unsigned seconds.
	t.Run("timestamp32", func(t *testing.T) {
		payload := make([]byte, 4)
		binary.BigEndian.PutUint32(payload, math.MaxUint32)
		doc := buildTimeExt(t, msgpcode.FixExt4, payload)

		tm, err := decodeRawTime(t, doc)
		require.NoError(t, err)
		require.True(t, tm.Equal(time.Unix(math.MaxUint32, 0)), "got %v", tm)

		// Re-encoding preserves the 4-byte wire format.
		out, err := msgpack.Marshal(tm)
		require.NoError(t, err)
		require.Equal(t, doc, out)
	})

	// timestamp64: 30-bit nanoseconds | 34-bit seconds, including the nsec
	// boundary value 999,999,999.
	t.Run("timestamp64", func(t *testing.T) {
		payload := make([]byte, 8)
		binary.BigEndian.PutUint64(payload,
			uint64(999_999_999)<<34|uint64(1<<34-1))
		doc := buildTimeExt(t, msgpcode.FixExt8, payload)

		tm, err := decodeRawTime(t, doc)
		require.NoError(t, err)
		require.True(t, tm.Equal(time.Unix(1<<34-1, 999_999_999)), "got %v", tm)

		out, err := msgpack.Marshal(tm)
		require.NoError(t, err)
		require.Equal(t, doc, out)
	})

	// timestamp96: 32-bit nanoseconds | 64-bit signed seconds. Covers the nsec
	// boundary and negative seconds (pre-1970 dates).
	t.Run("timestamp96", func(t *testing.T) {
		secs := int64(-1234567890)
		payload := make([]byte, 12)
		binary.BigEndian.PutUint32(payload, 999_999_999)
		binary.BigEndian.PutUint64(payload[4:], uint64(secs))
		doc := buildTimeExt(t, msgpcode.Ext8, payload)

		tm, err := decodeRawTime(t, doc)
		require.NoError(t, err)
		require.True(t, tm.Equal(time.Unix(secs, 999_999_999)), "got %v", tm)

		out, err := msgpack.Marshal(tm)
		require.NoError(t, err)
		require.Equal(t, doc, out)
	})

	// A negative second does not fit the 34-bit timestamp64 seconds field, so
	// it must round-trip through the 12-byte timestamp96 wire form.
	t.Run("negativeSeconds", func(t *testing.T) {
		in := time.Unix(-1, 500).UTC()
		out, err := msgpack.Marshal(in)
		require.NoError(t, err)
		require.Equal(t, msgpcode.Ext8, out[0])
		require.Equal(t, 12, int(out[1]))

		var got time.Time
		require.NoError(t, msgpack.Unmarshal(out, &got))
		require.True(t, got.Equal(in))
	})
}

func TestDecodeTimeLegacyFormats(t *testing.T) {
	// Legacy fixed array [sec, nsec].
	t.Run("array", func(t *testing.T) {
		var buf []byte
		buf = append(buf, msgpcode.FixedArrayLow|2)
		buf = append(buf, msgpcode.Int64)
		buf = binary.BigEndian.AppendUint64(buf, 123)
		buf = append(buf, msgpcode.Int64)
		buf = binary.BigEndian.AppendUint64(buf, 456)

		tm, err := decodeRawTime(t, buf)
		require.NoError(t, err)
		require.True(t, tm.Equal(time.Unix(123, 456)), "got %v", tm)
	})

	// Legacy RFC3339Nano string.
	t.Run("string", func(t *testing.T) {
		in := time.Date(2020, 1, 2, 3, 4, 5, 678901234, time.UTC)
		b, err := msgpack.Marshal(in.Format(time.RFC3339Nano))
		require.NoError(t, err)

		tm, err := decodeRawTime(t, b)
		require.NoError(t, err)
		require.True(t, tm.Equal(in))
	})
}

func TestDecodeTimePathsConsistency(t *testing.T) {
	// A valid timestamp96 document decodes identically through every path:
	// DecodeTime, top-level time.Time and a struct field.
	payload := make([]byte, 12)
	binary.BigEndian.PutUint32(payload, 42)
	secs := int64(-77)
	binary.BigEndian.PutUint64(payload[4:], uint64(secs))
	doc := buildTimeExt(t, msgpcode.Ext8, payload)
	want := time.Unix(-77, 42).UTC()

	direct, err := decodeRawTime(t, doc)
	require.NoError(t, err)
	require.True(t, direct.Equal(want), "got %v", direct)

	var top time.Time
	require.NoError(t, msgpack.Unmarshal(doc, &top))
	require.True(t, top.Equal(want), "got %v", top)

	type wrapper struct {
		At time.Time
	}
	var w wrapper
	require.NoError(t, msgpack.Unmarshal(marshalMapWithRawValue(t, "At", doc), &w))
	require.True(t, w.At.Equal(want), "got %v", w.At)
}
