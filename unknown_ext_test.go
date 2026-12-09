package msgpack_test

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/vmihailenco/msgpack/v5/msgpcode"
)

func decodeWithPassthrough(t *testing.T, b []byte, fn func(*msgpack.Decoder)) interface{} {
	t.Helper()

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)
	if fn != nil {
		fn(dec)
	}

	v, err := dec.DecodeInterface()
	require.Nil(t, err)
	return v
}

func TestUnknownExtPassthroughFixExt(t *testing.T) {
	// d4 2a 7f = fixext1, id=42, payload=7f
	b := []byte{msgpcode.FixExt1, 42, 0x7f}

	// Default behavior is unchanged: unknown ext is still an error.
	var dst interface{}
	err := msgpack.Unmarshal(b, &dst)
	require.Error(t, err)
	require.Equal(t, "msgpack: unknown ext id=42", err.Error())

	v := decodeWithPassthrough(t, b, nil)
	ext, ok := v.(*msgpack.UnknownExt)
	require.True(t, ok, "got %T, wanted *msgpack.UnknownExt", v)
	require.Equal(t, int8(42), ext.ID)
	require.Equal(t, []byte{0x7f}, ext.Payload)

	// Re-encoding must preserve the ID, payload and legal wire format.
	out, err := msgpack.Marshal(ext)
	require.Nil(t, err)
	require.Equal(t, b, out)
}

func TestUnknownExtPassthroughAllLengths(t *testing.T) {
	cases := []struct {
		name      string
		header    []byte
		headerLen int
		extLen    int
		wireLen   int
		wireCode  byte
	}{
		{"fixext1", []byte{msgpcode.FixExt1, 5}, 2, 1, 1, msgpcode.FixExt1},
		{"fixext2", []byte{msgpcode.FixExt2, 5}, 2, 2, 2, msgpcode.FixExt2},
		{"fixext4", []byte{msgpcode.FixExt4, 5}, 2, 4, 4, msgpcode.FixExt4},
		{"fixext8", []byte{msgpcode.FixExt8, 5}, 2, 8, 8, msgpcode.FixExt8},
		{"fixext16", []byte{msgpcode.FixExt16, 5}, 2, 16, 16, msgpcode.FixExt16},
		{"ext8", []byte{msgpcode.Ext8, 3, 5}, 3, 3, 3, msgpcode.Ext8},
		{"ext16", []byte{msgpcode.Ext16, 0, 200, 5}, 3, 200, 200, msgpcode.Ext8},
		{"ext32", []byte{msgpcode.Ext32, 0, 0, 1, 0, 5}, 4, 256, 256, msgpcode.Ext16},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := make([]byte, tc.extLen)
			for i := range payload {
				payload[i] = byte(i + 1)
			}
			b := append(append([]byte{}, tc.header...), payload...)

			v := decodeWithPassthrough(t, b, nil)
			ext, ok := v.(*msgpack.UnknownExt)
			require.True(t, ok)
			require.Equal(t, int8(5), ext.ID)
			require.Equal(t, payload, ext.Payload)

			out, err := msgpack.Marshal(ext)
			require.Nil(t, err)
			require.Equal(t, tc.wireCode, out[0])
			require.Equal(t, payload, out[len(out)-tc.wireLen:])
			require.Equal(t, tc.headerLen+tc.extLen, len(out))

			// Round trip through the encoder-produced bytes.
			v2 := decodeWithPassthrough(t, out, nil)
			require.Equal(t, ext, v2)
		})
	}
}

func TestUnknownExtPassthroughNested(t *testing.T) {
	// Use ext IDs that no test in the package registers globally.
	// [100, {"k": fixext1(id=40, payload=01)}, fixext2(id=41, payload=0203)]
	b := []byte{
		msgpcode.FixedArrayLow | 3,
		100,
		msgpcode.FixedMapLow | 1,
		msgpcode.FixedStrLow | 1, 'k',
		msgpcode.FixExt1, 40, 1,
		msgpcode.FixExt2, 41, 2, 3,
	}

	v := decodeWithPassthrough(t, b, nil)
	arr, ok := v.([]interface{})
	require.True(t, ok)
	require.Equal(t, int8(100), arr[0])

	m, ok := arr[1].(map[string]interface{})
	require.True(t, ok)
	ext1 := m["k"].(*msgpack.UnknownExt)
	require.Equal(t, int8(40), ext1.ID)
	require.Equal(t, []byte{1}, ext1.Payload)

	ext2 := arr[2].(*msgpack.UnknownExt)
	require.Equal(t, int8(41), ext2.ID)
	require.Equal(t, []byte{2, 3}, ext2.Payload)

	// Re-encoding and re-decoding preserves every extension ID and payload.
	out, err := msgpack.Marshal(v)
	require.Nil(t, err)
	again := decodeWithPassthrough(t, out, nil)
	require.Equal(t, v, again)
}

func TestUnknownExtPassthroughRegisteredExt(t *testing.T) {
	// Registered extensions keep their normal decoder.
	b, err := msgpack.Marshal(&ExtTest{"world"})
	require.Nil(t, err)

	v := decodeWithPassthrough(t, b, nil)
	ext, ok := v.(*ExtTest)
	require.True(t, ok, "got %T, wanted *ExtTest", v)
	require.Equal(t, "hello world", ext.S)
}

func TestUnknownExtPassthroughTime(t *testing.T) {
	in := []interface{}{time.Unix(123456789, 123).UTC()}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)

	var out []interface{}
	require.Nil(t, dec.Decode(&out))
	tm, ok := out[0].(time.Time)
	require.True(t, ok, "got %T, wanted time.Time", out[0])
	require.Equal(t, in[0].(time.Time).Unix(), tm.Unix())
}

func TestUnknownExtPassthroughTruncated(t *testing.T) {
	cases := []struct {
		name string
		b    []byte
	}{
		{"truncated fixext id", []byte{msgpcode.FixExt1}},
		{"truncated fixext payload", []byte{msgpcode.FixExt1, 42}},
		{"truncated ext8 length", []byte{msgpcode.Ext8}},
		{"truncated ext16 length", []byte{msgpcode.Ext16, 0}},
		{"truncated ext32 length", []byte{msgpcode.Ext32, 0, 0, 1}},
		{"ext8 missing id", []byte{msgpcode.Ext8, 1}},
		{"ext16 missing id", []byte{msgpcode.Ext16, 0, 1}},
		{"ext32 missing id", []byte{msgpcode.Ext32, 0, 0, 0, 1}},
		{"ext8 truncated payload", []byte{msgpcode.Ext8, 4, 42, 1, 2, 3}},
		{"ext16 truncated payload", []byte{msgpcode.Ext16, 0, 5, 42, 1, 2, 3, 4}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dec := msgpack.NewDecoder(bytes.NewReader(tc.b))
			dec.UseUnknownExtPassthrough(true)
			_, err := dec.DecodeInterface()
			require.Error(t, err)
		})
	}
}

func TestUnknownExtPassthroughExplicitSizeLimit(t *testing.T) {
	// ext8 declares 4 bytes of payload.
	b := []byte{msgpcode.Ext8, 4, 42, 1, 2, 3, 4}

	v := decodeWithPassthrough(t, b, func(d *msgpack.Decoder) {
		d.SetUnknownExtSizeLimit(4)
	})
	ext := v.(*msgpack.UnknownExt)
	require.Equal(t, int8(42), ext.ID)
	require.Len(t, ext.Payload, 4)

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)
	dec.SetUnknownExtSizeLimit(3)
	_, err := dec.DecodeInterface()
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds the limit")
}

func TestUnknownExtPassthroughDefaultSizeLimit(t *testing.T) {
	// ext32 claiming a payload larger than the 1 MiB default limit must fail
	// without allocating the claimed buffer.
	declared := uint32(2 << 20)
	b := []byte{
		msgpcode.Ext32,
		byte(declared >> 24), byte(declared >> 16), byte(declared >> 8), byte(declared),
		42,
	}

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)
	_, err := dec.DecodeInterface()
	require.Error(t, err)
	require.Contains(t, err.Error(), "exceeds the limit")
}

func TestUnknownExtPassthroughPayloadLifetime(t *testing.T) {
	// Two unknown exts decoded back to back through the same Decoder must
	// keep independent payloads: the second decode reuses d.buf internally.
	b := []byte{
		msgpcode.FixExt2, 40, 0xaa, 0xbb,
		msgpcode.FixExt2, 41, 0xcc, 0xdd,
	}

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)

	first, err := dec.DecodeInterface()
	require.Nil(t, err)
	second, err := dec.DecodeInterface()
	require.Nil(t, err)

	require.Equal(t, []byte{0xaa, 0xbb}, first.(*msgpack.UnknownExt).Payload)
	require.Equal(t, []byte{0xcc, 0xdd}, second.(*msgpack.UnknownExt).Payload)
}

func TestUnknownExtPassthroughPayloadNoAlias(t *testing.T) {
	// The payload must not alias the input reader's buffer: mutating the
	// underlying byte slice after decoding must not change the payload.
	raw := []byte{msgpcode.FixExt1, 40, 0x77}
	dec := msgpack.NewDecoder(bufio.NewReader(bytes.NewReader(raw)))
	dec.UseUnknownExtPassthrough(true)

	v, err := dec.DecodeInterface()
	require.Nil(t, err)
	ext := v.(*msgpack.UnknownExt)

	raw[2] = 0x00
	require.Equal(t, []byte{0x77}, ext.Payload)
}

func TestUnknownExtPassthroughLooseDecoding(t *testing.T) {
	b := []byte{
		msgpcode.FixedArrayLow | 2,
		msgpcode.FixExt1, 42, 0x7f,
		1,
	}
	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)
	dec.UseLooseInterfaceDecoding(true)

	v, err := dec.DecodeInterface()
	require.Nil(t, err)
	arr := v.([]interface{})
	ext, ok := arr[0].(*msgpack.UnknownExt)
	require.True(t, ok)
	require.Equal(t, int8(42), ext.ID)
	require.Equal(t, []byte{0x7f}, ext.Payload)
}

func TestUnknownExtPassthroughStreamAndReset(t *testing.T) {
	// Reset turns the flag off again, restoring the default error.
	b := []byte{msgpcode.FixExt1, 42, 0x7f, msgpcode.FixExt1, 42, 0x7f}
	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)

	v, err := dec.DecodeInterface()
	require.Nil(t, err)
	require.IsType(t, (*msgpack.UnknownExt)(nil), v)

	dec.Reset(bytes.NewReader(b[3:]))
	_, err = dec.DecodeInterface()
	require.Error(t, err)
	require.Equal(t, "msgpack: unknown ext id=42", err.Error())
}

func TestUnknownExtPassthroughUnexpectedEOF(t *testing.T) {
	// EOF right after the header code is a deterministic error.
	dec := msgpack.NewDecoder(bytes.NewReader(nil))
	dec.UseUnknownExtPassthrough(true)
	_, err := dec.DecodeInterface()
	require.Error(t, err)
	require.True(t, err == io.EOF, "got %v, wanted io.EOF", err)
}

func TestUnknownExtPassthroughZeroLengthExt(t *testing.T) {
	b, err := hex.DecodeString("c7002a")
	require.Nil(t, err)

	v := decodeWithPassthrough(t, b, nil)
	ext := v.(*msgpack.UnknownExt)
	require.Equal(t, int8(42), ext.ID)
	require.Empty(t, ext.Payload)

	out, err := msgpack.Marshal(ext)
	require.Nil(t, err)
	require.Equal(t, b, out)
}

func TestUnknownExtPassthroughEncoderExt(t *testing.T) {
	ext := &msgpack.UnknownExt{ID: -123, Payload: []byte{1, 2, 3}}

	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	require.Nil(t, enc.Encode(ext))

	require.Equal(t, []byte{msgpcode.Ext8, 3, byte(ext.ID), 1, 2, 3}, buf.Bytes())
}

func TestUnknownExtPassthroughDoesNotAffectTypedDecode(t *testing.T) {
	// Decoding into a concrete registered type ignores passthrough entirely.
	b, err := msgpack.Marshal(&ExtTest{"world"})
	require.Nil(t, err)

	dec := msgpack.NewDecoder(bytes.NewReader(b))
	dec.UseUnknownExtPassthrough(true)

	var v ExtTest
	require.Nil(t, dec.Decode(&v))
	require.Equal(t, "hello world", v.S)
}
