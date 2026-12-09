package msgpack_test

import (
	"encoding/hex"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

var errEmptyBinary = errors.New("empty binary")

// Role is a named uint8 type with value-receiver CustomEncoder and
// pointer-receiver CustomDecoder.
type Role uint8

var roleNames = map[Role]string{1: "R1", 2: "R2"}

func (r Role) EncodeMsgpack(enc *msgpack.Encoder) error {
	return enc.EncodeString(roleNames[r])
}

func (r *Role) DecodeMsgpack(dec *msgpack.Decoder) error {
	s, err := dec.DecodeString()
	if err != nil {
		return err
	}
	for v, name := range roleNames {
		if name == s {
			*r = v
			return nil
		}
	}
	*r = 0
	return nil
}

type roleHolder struct {
	Roles []Role
}

// ptrRole only implements the custom interfaces on the pointer receiver.
type ptrRole uint8

func (r *ptrRole) EncodeMsgpack(enc *msgpack.Encoder) error {
	return enc.EncodeUint(uint64(*r) + 100)
}

func (r *ptrRole) DecodeMsgpack(dec *msgpack.Decoder) error {
	n, err := dec.DecodeUint()
	if err != nil {
		return err
	}
	*r = ptrRole(n - 100)
	return nil
}

// binRole exercises the encoding.BinaryMarshaler / BinaryUnmarshaler
// interfaces instead of the msgpack-specific ones.
type binRole uint8

func (r binRole) MarshalBinary() ([]byte, error) {
	return []byte{byte(r) + 10}, nil
}

func (r *binRole) UnmarshalBinary(b []byte) error {
	if len(b) == 0 {
		return errEmptyBinary
	}
	*r = binRole(b[0] - 10)
	return nil
}

// plainRole has no custom interfaces and must keep using the bin encoding.
type plainRole uint8

func TestCustomUint8SliceWireFormat(t *testing.T) {
	tests := []struct {
		name   string
		in     interface{}
		wanted string
	}{
		{"single value still a string", Role(1), "a25231"},
		{"slice encoded element-wise", []Role{1, 2}, "92a25231a25232"},
		{"empty slice is an empty array", []Role{}, "90"},
		{"plain []byte stays bin", []byte{1, 2}, "c4020102"},
		{"empty []byte stays bin", []byte{}, "c400"},
		{"plain named uint8 slice stays bin", []plainRole{1, 2}, "c4020102"},
		{"pointer-receiver element slice", []ptrRole{1, 2}, "926566"},
		{"binary-marshaler element slice", []binRole{1, 2}, "92c4010bc4010c"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			b, err := msgpack.Marshal(test.in)
			require.Nil(t, err)
			require.Equal(t, test.wanted, hex.EncodeToString(b))
		})
	}
}

func TestCustomUint8SliceNil(t *testing.T) {
	b, err := msgpack.Marshal([]Role(nil))
	require.Nil(t, err)
	require.Equal(t, "c0", hex.EncodeToString(b))

	var roles []Role
	require.Nil(t, msgpack.Unmarshal(b, &roles))
	require.Nil(t, roles)
}

func TestCustomUint8SliceRoundtrip(t *testing.T) {
	t.Run("Role", func(t *testing.T) {
		in := []Role{1, 2, 1}
		b, err := msgpack.Marshal(in)
		require.Nil(t, err)
		require.Equal(t, "93a25231a25232a25231", hex.EncodeToString(b))

		var out []Role
		require.Nil(t, msgpack.Unmarshal(b, &out))
		require.Equal(t, in, out)
	})

	t.Run("pointer receiver", func(t *testing.T) {
		in := []ptrRole{1, 2}
		b, err := msgpack.Marshal(in)
		require.Nil(t, err)

		var out []ptrRole
		require.Nil(t, msgpack.Unmarshal(b, &out))
		require.Equal(t, in, out)
	})

	t.Run("binary marshaler", func(t *testing.T) {
		in := []binRole{1, 2}
		b, err := msgpack.Marshal(in)
		require.Nil(t, err)

		var out []binRole
		require.Nil(t, msgpack.Unmarshal(b, &out))
		require.Equal(t, in, out)
	})

	t.Run("nested struct field", func(t *testing.T) {
		in := &roleHolder{Roles: []Role{1, 2}}
		b, err := msgpack.Marshal(in)
		require.Nil(t, err)
		require.Equal(t, "81a5526f6c657392a25231a25232", hex.EncodeToString(b))

		var out roleHolder
		require.Nil(t, msgpack.Unmarshal(b, &out))
		require.Equal(t, in, &out)
	})

	t.Run("single value still invokes interface", func(t *testing.T) {
		var r Role
		require.Nil(t, msgpack.Unmarshal(mustMarshal(t, Role(2)), &r))
		require.Equal(t, Role(2), r)
	})
}

func TestCustomUint8SliceRejectsBinBlob(t *testing.T) {
	// The old wire format for []Role was a bin blob (c4 02 01 02). Decoding it
	// into []Role must now fail: elements are strings, not bytes.
	var roles []Role
	err := msgpack.Unmarshal([]byte{0xc4, 0x02, 0x01, 0x02}, &roles)
	require.Error(t, err)
}

func TestCustomUint8SliceShortRead(t *testing.T) {
	// Array header announces two elements but only one is present.
	truncated, err := hex.DecodeString("92a25231")
	require.Nil(t, err)

	var roles []Role
	err = msgpack.Unmarshal(truncated, &roles)
	require.Error(t, err)
}

func TestPlainUint8SlicesKeepBinEncoding(t *testing.T) {
	// Requirement: nil, empty and populated byte slices (including named
	// aliases without custom interfaces) remain on the bin format.
	for _, in := range []interface{}{
		[]byte(nil),
		[]byte{},
		[]byte{1, 2, 3},
		[]plainRole(nil),
		[]plainRole{},
		[]plainRole{1, 2, 3},
	} {
		b, err := msgpack.Marshal(in)
		require.Nil(t, err)

		switch v := in.(type) {
		case []byte:
			var out []byte
			require.Nil(t, msgpack.Unmarshal(b, &out))
			if v == nil {
				require.Nil(t, out)
			} else {
				require.Equal(t, v, out)
			}
		case []plainRole:
			var out []plainRole
			require.Nil(t, msgpack.Unmarshal(b, &out))
			if v == nil {
				require.Nil(t, out)
			} else {
				require.Equal(t, v, out)
			}
		}
	}
}

func TestCustomUint8SliceReuseBackingArray(t *testing.T) {
	// Decoding into an existing slice reuses its capacity, like other slices.
	roles := make([]Role, 0, 4)
	b := mustMarshal(t, []Role{2, 1})
	require.Nil(t, msgpack.Unmarshal(b, &roles))
	require.Equal(t, []Role{2, 1}, roles)
	require.Equal(t, 4, cap(roles))
}

func mustMarshal(t *testing.T, v interface{}) []byte {
	t.Helper()
	b, err := msgpack.Marshal(v)
	require.Nil(t, err)
	return b
}
