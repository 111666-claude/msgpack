package msgpack

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"
)

// fidelityRegisteredType is a text-converting struct whose codec is installed
// through the low-level Register API. Field-fidelity mode must not override
// an explicitly registered encoder/decoder.
type fidelityRegisteredType struct {
	Label    string
	Checksum int
}

func (t fidelityRegisteredType) MarshalText() ([]byte, error) {
	return []byte(t.Label), nil
}

func (t *fidelityRegisteredType) UnmarshalText([]byte) error { return nil }

func TestFieldFidelityRegisterPrecedence(t *testing.T) {
	Register(fidelityRegisteredType{},
		func(e *Encoder, v reflect.Value) error {
			return e.EncodeInt(99)
		},
		func(d *Decoder, v reflect.Value) error {
			n, err := d.DecodeInt64()
			if err != nil {
				return err
			}
			v.FieldByName("Checksum").SetInt(n)
			return nil
		},
	)

	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	enc.UseStructFields(true)
	dec := NewDecoder(&buf)
	dec.UseStructFields(true)

	in := fidelityRegisteredType{Label: "x", Checksum: 7}
	require.NoError(t, enc.Encode(in))
	require.Equal(t, []byte{0x63}, buf.Bytes()) // positive fixint 99

	var out fidelityRegisteredType
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, 99, out.Checksum)
	require.Equal(t, "", out.Label, "registered decoder fully owns decoding")
}

// fidelityHiddenType has an unexported field that must never be emitted or
// restored by the struct-field path.
type fidelityHiddenType struct {
	Label    string
	Checksum int
	hidden   int
}

func (t fidelityHiddenType) MarshalText() ([]byte, error) {
	return []byte(t.Label), nil
}

func (t *fidelityHiddenType) UnmarshalText(data []byte) error {
	t.Label = string(data)
	return nil
}

func TestFieldFidelityUnexportedFields(t *testing.T) {
	in := fidelityHiddenType{Label: "x", Checksum: 7, hidden: 42}

	var buf bytes.Buffer
	enc := NewEncoder(&buf)
	enc.UseStructFields(true)
	dec := NewDecoder(&buf)
	dec.UseStructFields(true)

	require.NoError(t, enc.Encode(in))
	wire := buf.String()
	require.Contains(t, wire, "Label")
	require.Contains(t, wire, "Checksum")
	require.NotContains(t, wire, "hidden")

	var out fidelityHiddenType
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, "x", out.Label)
	require.Equal(t, 7, out.Checksum)
	require.Equal(t, 0, out.hidden, "unexported fields do not round-trip")
}

// TestFieldFidelityFlagIsInstanceState checks the flag bit is set/cleared on
// the encoder and decoder independently and that the default is off.
func TestFieldFidelityFlagToggle(t *testing.T) {
	var enc Encoder
	require.Equal(t, uint32(0), enc.flags&fieldFidelityFlag)
	enc.UseStructFields(true)
	require.NotEqual(t, uint32(0), enc.flags&fieldFidelityFlag)
	enc.UseStructFields(false)
	require.Equal(t, uint32(0), enc.flags&fieldFidelityFlag)

	var dec Decoder
	require.Equal(t, uint32(0), dec.flags&fieldFidelityFlag)
	dec.UseStructFields(true)
	require.NotEqual(t, uint32(0), dec.flags&fieldFidelityFlag)
	dec.UseStructFields(false)
	require.Equal(t, uint32(0), dec.flags&fieldFidelityFlag)
}
