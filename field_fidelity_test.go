package msgpack_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
	"github.com/vmihailenco/msgpack/v5/msgpcode"
)

// fidelityLabeled is the fixed scenario from the task: its text conversion
// only carries Label, while Checksum is a real exported field that the text
// representation drops.
type fidelityLabeled struct {
	Label    string
	Checksum int
}

func (f fidelityLabeled) MarshalText() ([]byte, error) {
	return []byte(f.Label), nil
}

func (f *fidelityLabeled) UnmarshalText(data []byte) error {
	f.Label = string(data)
	return nil
}

// fidelityPtrText has the text methods on the pointer receiver only, so the
// default encoder selects the addressable text codec.
type fidelityPtrText struct {
	Label    string
	Checksum int
}

func (t *fidelityPtrText) MarshalText() ([]byte, error) { return []byte(t.Label), nil }

func (t *fidelityPtrText) UnmarshalText(data []byte) error {
	t.Label = string(data)
	return nil
}

// Golden wire bytes: the historical text path encodes MarshalText output as
// a bin value ("x" -> c4 01 78), so Checksum is absent.
const fidelityDefaultTextHex = "c40178"

// Golden wire bytes for explicit field fidelity: a two-field msgpack map
// {"Label":"x","Checksum":7}.
const fidelityStructMapHex = "82a54c6162656ca178a8436865636b73756d07"

func newFidelityPair(t *testing.T) (*bytes.Buffer, *msgpack.Encoder, *msgpack.Decoder) {
	t.Helper()
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	dec := msgpack.NewDecoder(&buf)
	enc.UseStructFields(true)
	dec.UseStructFields(true)
	return &buf, enc, dec
}

// TestStructFieldsFidelityFixedScenario covers the acceptance example:
// default round-trip loses Checksum; the paired fidelity mode preserves 7.
func TestStructFieldsFidelityFixedScenario(t *testing.T) {
	in := fidelityLabeled{Label: "x", Checksum: 7}

	// Default package-level encoding keeps the historical text format and
	// the default round-trip silently drops Checksum.
	defaultBytes, err := msgpack.Marshal(in)
	require.NoError(t, err)
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(defaultBytes))

	var defaultOut fidelityLabeled
	require.NoError(t, msgpack.Unmarshal(defaultBytes, &defaultOut))
	require.Equal(t, "x", defaultOut.Label)
	require.Equal(t, 0, defaultOut.Checksum, "default text round-trip must lose Checksum")

	// Enabling the paired mode encodes and decodes every exported field.
	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(in))
	require.Equal(t, fidelityStructMapHex, hex.EncodeToString(buf.Bytes()))

	var out fidelityLabeled
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, in, out)

	// The toggle is reversible on the same Encoder instance.
	buf.Reset()
	enc.UseStructFields(false)
	require.NoError(t, enc.Encode(in))
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(buf.Bytes()))

	// Re-enabling restores the faithful map encoding.
	enc.UseStructFields(true)
	buf.Reset()
	require.NoError(t, enc.Encode(in))
	require.Equal(t, fidelityStructMapHex, hex.EncodeToString(buf.Bytes()))
}

// TestStructFieldsFidelityPointerReceiverText covers types whose text
// conversion is implemented on the pointer receiver. In default mode encoding
// a non-addressable value keeps the historical addressability error; with
// fidelity enabled the struct fields are encoded directly, and pointer and
// slice-nested values round-trip.
func TestStructFieldsFidelityPointerReceiverText(t *testing.T) {
	in := fidelityPtrText{Label: "x", Checksum: 7}

	var defaultBuf bytes.Buffer
	defaultEnc := msgpack.NewEncoder(&defaultBuf)
	err := defaultEnc.Encode(in)
	require.Error(t, err)
	require.Contains(t, err.Error(), "non-addressable")

	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(in))
	require.Equal(t, fidelityStructMapHex, hex.EncodeToString(buf.Bytes()))

	var out fidelityPtrText
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, in, out)

	// Pointer value path.
	buf.Reset()
	require.NoError(t, enc.Encode(&in))
	var outPtr fidelityPtrText
	require.NoError(t, dec.Decode(&outPtr))
	require.Equal(t, in, outPtr)

	// Same type nested as slice values.
	type wrap struct {
		Items []fidelityPtrText
	}
	w := wrap{Items: []fidelityPtrText{{Label: "a", Checksum: 3}}}
	buf.Reset()
	require.NoError(t, enc.Encode(w))
	var wOut wrap
	require.NoError(t, dec.Decode(&wOut))
	require.Equal(t, w.Items, wOut.Items)
}

// fidelityNested is the container matrix for the propagation test.
type fidelityNested struct {
	Items []fidelityLabeled
	Ptrs  []*fidelityLabeled
	Table map[string]fidelityLabeled
	Ptr   *fidelityLabeled
	Arr   [2]fidelityLabeled
	Any   interface{}
}

// TestStructFieldsFidelityNestedContainers verifies the same config propagates
// to values of the text-converting type nested in slices, arrays, maps,
// pointers, and interfaces.
func TestStructFieldsFidelityNestedContainers(t *testing.T) {
	in := fidelityNested{
		Items: []fidelityLabeled{
			{Label: "a", Checksum: 1},
			{Label: "b", Checksum: 2},
		},
		Ptrs: []*fidelityLabeled{
			{Label: "p1", Checksum: 11},
			nil,
			{Label: "p2", Checksum: 12},
		},
		Table: map[string]fidelityLabeled{
			"k": {Label: "c", Checksum: 3},
		},
		Ptr: &fidelityLabeled{Label: "d", Checksum: 4},
		Arr: [2]fidelityLabeled{
			{Label: "e", Checksum: 5},
			{Label: "f", Checksum: 6},
		},
		// Encode through an interface: the dynamic type is the text struct,
		// so the fidelity dispatch must still apply.
		Any: fidelityLabeled{Label: "g", Checksum: 7},
	}

	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(in))

	wire := buf.Bytes()
	// The root struct has six fields, so the faithful encoding starts with
	// a fixmap of size 6 and carries the exported field names.
	require.Equal(t, msgpcode.FixedMapLow|6, wire[0])
	require.Contains(t, string(wire), "Checksum")
	require.Contains(t, string(wire), "Label")

	// Decode into a matching structure. The interface field is pre-populated
	// with a concrete pointer so the decoder has a target type.
	var out fidelityNested
	out.Any = &fidelityLabeled{}
	require.NoError(t, dec.Decode(&out))

	require.Equal(t, in.Items, out.Items)
	require.Len(t, out.Ptrs, len(in.Ptrs))
	require.Equal(t, in.Ptrs[0], out.Ptrs[0])
	require.Nil(t, out.Ptrs[1])
	require.Equal(t, in.Ptrs[2], out.Ptrs[2])
	require.Equal(t, in.Table, out.Table)
	require.Equal(t, in.Ptr, out.Ptr)
	require.Equal(t, in.Arr, out.Arr)

	anyGot, ok := out.Any.(*fidelityLabeled)
	require.True(t, ok, "interface value must decode into the concrete struct pointer")
	require.Equal(t, &fidelityLabeled{Label: "g", Checksum: 7}, anyGot)
}

// TestStructFieldsFidelityMapStringInterface shows that fidelity output is a
// ordinary self-describing msgpack map that a generic decoder can read even
// without the concrete type.
func TestStructFieldsFidelityMapStringInterface(t *testing.T) {
	buf, enc, _ := newFidelityPair(t)
	require.NoError(t, enc.Encode(fidelityLabeled{Label: "x", Checksum: 7}))

	var generic map[string]interface{}
	require.NoError(t, msgpack.Unmarshal(buf.Bytes(), &generic))
	require.Equal(t, "x", generic["Label"])
	// Positive fixint 7 decodes as int8 via the default interface codec.
	require.Equal(t, int8(7), generic["Checksum"])
}

// TestStructFieldsFidelityDefaultBytesCompatibility asserts that leaving the
// mode off on dedicated instances reproduces the historical bytes for the
// text-converting type, and that plain structs encode identically either way.
func TestStructFieldsFidelityDefaultBytesCompatibility(t *testing.T) {
	in := fidelityLabeled{Label: "x", Checksum: 7}

	var textBuf bytes.Buffer
	defaultEnc := msgpack.NewEncoder(&textBuf) // mode disabled
	require.NoError(t, defaultEnc.Encode(in))
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(textBuf.Bytes()))

	// Default decoder still understands the text frame and loses Checksum.
	defaultDec := msgpack.NewDecoder(&textBuf)
	var out fidelityLabeled
	require.NoError(t, defaultDec.Decode(&out))
	require.Equal(t, fidelityLabeled{Label: "x"}, out)

	// A plain struct without any text interface keeps its standard map bytes
	// regardless of the flag on the Encoder.
	plain := struct {
		Label    string
		Checksum int
	}{Label: "x", Checksum: 7}

	var plainOn bytes.Buffer
	encOn := msgpack.NewEncoder(&plainOn)
	encOn.UseStructFields(true)
	require.NoError(t, encOn.Encode(plain))

	var plainOff bytes.Buffer
	encOff := msgpack.NewEncoder(&plainOff)
	require.NoError(t, encOff.Encode(plain))
	require.Equal(t, plainOff.Bytes(), plainOn.Bytes())
	require.Equal(t, fidelityStructMapHex, hex.EncodeToString(plainOn.Bytes()))
}

// fidelityCustomText implements the msgpack CustomEncoder/CustomDecoder
// interfaces together with the partial text conversion interface.
type fidelityCustomText struct {
	Value int
}

var _ msgpack.CustomEncoder = (*fidelityCustomText)(nil)
var _ msgpack.CustomDecoder = (*fidelityCustomText)(nil)

func (c *fidelityCustomText) EncodeMsgpack(enc *msgpack.Encoder) error {
	return enc.EncodeInt(int64(c.Value))
}

func (c *fidelityCustomText) DecodeMsgpack(dec *msgpack.Decoder) error {
	n, err := dec.DecodeInt64()
	if err != nil {
		return err
	}
	c.Value = int(n)
	return nil
}

// MarshalText is partial and must lose to CustomEncoder priority.
func (c fidelityCustomText) MarshalText() ([]byte, error) {
	return []byte("text"), nil
}

func (c *fidelityCustomText) UnmarshalText([]byte) error {
	c.Value = -1
	return nil
}

// TestStructFieldsFidelityCustomEncoderPriority verifies that the msgpack
// CustomEncoder/CustomDecoder interfaces keep priority over the text
// conversion interfaces even when fidelity mode is on.
func TestStructFieldsFidelityCustomEncoderPriority(t *testing.T) {
	in := &fidelityCustomText{Value: 42}
	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(in))
	require.Equal(t, []byte{0x2a}, buf.Bytes()) // positive fixint 42

	var out fidelityCustomText
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, 42, out.Value)
}

// fidelityExtText is registered as a msgpack extension type and also implements
// the partial text conversion interface.
type fidelityExtText struct {
	Label    string
	Checksum int
}

var _ msgpack.Marshaler = (*fidelityExtText)(nil)
var _ msgpack.Unmarshaler = (*fidelityExtText)(nil)

func (e *fidelityExtText) MarshalMsgpack() ([]byte, error) {
	return msgpack.Marshal(e.Label)
}

func (e *fidelityExtText) UnmarshalMsgpack(b []byte) error {
	return msgpack.Unmarshal(b, &e.Label)
}

func (e fidelityExtText) MarshalText() ([]byte, error) {
	return []byte(e.Label), nil
}

func (e *fidelityExtText) UnmarshalText([]byte) error { return nil }

// TestStructFieldsFidelityExtPriority verifies that extension types registered
// via RegisterExt keep their ext framing and registered codec under the mode.
func TestStructFieldsFidelityExtPriority(t *testing.T) {
	const extID int8 = 127

	msgpack.RegisterExt(extID, (*fidelityExtText)(nil))
	t.Cleanup(func() { msgpack.UnregisterExt(extID) })

	in := &fidelityExtText{Label: "x", Checksum: 7}
	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(in))

	// Capture the wire bytes before the decoder advances the buffer's read
	// offset (bytes.Buffer.Bytes reports the unread portion).
	wire := append([]byte(nil), buf.Bytes()...)

	// Payload is msgpack string "x" (a1 78), so the frame is FixExt2 + id.
	require.Equal(t, []byte{msgpcode.FixExt2, byte(extID), 0xa1, 'x'}, wire)

	// Typed decode uses the registered ext decoder; the registered behavior
	// (which only carries Label) is preserved rather than field fidelity.
	var out fidelityExtText
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, "x", out.Label)
	require.Equal(t, 0, out.Checksum)

	// Generic interface decoding resolves the registered extension type.
	var anyOut interface{}
	require.NoError(t, msgpack.NewDecoder(bytes.NewReader(wire)).Decode(&anyOut))
	extOut, ok := anyOut.(*fidelityExtText)
	require.True(t, ok)
	require.Equal(t, "x", extOut.Label)
}

// TestStructFieldsFidelityNilAndEmpty covers nil pointers, nil codes into
// value structs, and empty structs.
func TestStructFieldsFidelityNilAndEmpty(t *testing.T) {
	// Nil pointer encodes as nil and decodes back to a nil pointer.
	var nilPtr *fidelityLabeled
	buf, enc, dec := newFidelityPair(t)
	require.NoError(t, enc.Encode(nilPtr))
	require.Equal(t, []byte{msgpcode.Nil}, buf.Bytes())

	var outPtr *fidelityLabeled
	require.NoError(t, dec.Decode(&outPtr))
	require.Nil(t, outPtr)

	// A nil msgpack code decoded into a non-pointer struct resets it.
	nilBuf := &bytes.Buffer{}
	nilEnc := msgpack.NewEncoder(nilBuf)
	nilEnc.UseStructFields(true)
	require.NoError(t, nilEnc.Encode((*fidelityLabeled)(nil)))
	nilDec := msgpack.NewDecoder(nilBuf)
	nilDec.UseStructFields(true)
	value := fidelityLabeled{Label: "old", Checksum: 9}
	require.NoError(t, nilDec.Decode(&value))
	require.Equal(t, fidelityLabeled{}, value)

	// Empty struct round-trips with both exported fields present as zeros.
	emptyBuf, emptyEnc, emptyDec := newFidelityPair(t)
	require.NoError(t, emptyEnc.Encode(fidelityLabeled{}))
	require.Equal(t,
		"82a54c6162656ca0a8436865636b73756d00",
		hex.EncodeToString(emptyBuf.Bytes()))
	var emptyOut fidelityLabeled
	require.NoError(t, emptyDec.Decode(&emptyOut))
	require.Equal(t, fidelityLabeled{}, emptyOut)
}

// fidelityBadText's text conversion always fails.
type fidelityBadText struct {
	X int
}

func (fidelityBadText) MarshalText() ([]byte, error) {
	return nil, errors.New("text conversion failed")
}

// fidelityUnsupportedField has a field type the struct encoder cannot encode;
// its text conversion is partial and would otherwise hide the problem.
type fidelityUnsupportedField struct {
	Label string
	Ch    chan int
}

func (f fidelityUnsupportedField) MarshalText() ([]byte, error) {
	return []byte("partial"), nil
}

// TestStructFieldsFidelityErrors checks predictable error behavior: mixing
// modes yields a decoding error, text-marshaler errors propagate by default,
// and unsupported fields surface under fidelity struct encoding.
func TestStructFieldsFidelityErrors(t *testing.T) {
	// Fidelity decoder cannot consume the legacy text bin frame: it reports
	// a clear code error instead of silently misinterpreting it.
	textBytes, err := msgpack.Marshal(fidelityLabeled{Label: "x", Checksum: 7})
	require.NoError(t, err)

	dec := msgpack.NewDecoder(bytes.NewReader(textBytes))
	dec.UseStructFields(true)
	var out fidelityLabeled
	err = dec.Decode(&out)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unexpected code")

	// Default mode propagates errors from the text conversion unchanged.
	_, err = msgpack.Marshal(fidelityBadText{X: 1})
	require.EqualError(t, err, "text conversion failed")

	// With fidelity mode the faulty/partial text method is bypassed and the
	// struct is encoded field-wise; an unsupported field type still errors.
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.UseStructFields(true)
	err = enc.Encode(fidelityUnsupportedField{Label: "x", Ch: make(chan int)})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsupported chan int")

	// Without the mode the partial text path succeeds, demonstrating the
	// behavior change is opt-in. MarshalText returns the 7-byte "partial"
	// payload, framed as Bin8 (c4 07 ...).
	var textBuf bytes.Buffer
	defaultEnc := msgpack.NewEncoder(&textBuf)
	require.NoError(t, defaultEnc.Encode(fidelityUnsupportedField{Label: "x"}))
	require.Equal(t, "c4077061727469616c", hex.EncodeToString(textBuf.Bytes()))
}

// TestStructFieldsFidelityWithArrayEncoding verifies fidelity mode composes
// with UseArrayEncodedStructs: the text-converting struct is emitted as an
// array of its exported fields and the paired decoder accepts it.
func TestStructFieldsFidelityWithArrayEncoding(t *testing.T) {
	in := fidelityLabeled{Label: "x", Checksum: 7}

	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.UseStructFields(true)
	enc.UseArrayEncodedStructs(true)
	dec := msgpack.NewDecoder(&buf)
	dec.UseStructFields(true)

	require.NoError(t, enc.Encode(in))
	// fixarray(2) [fixstr("x"), fixint(7)]
	wire := append([]byte(nil), buf.Bytes()...)
	require.Equal(t, "92a17807", hex.EncodeToString(wire))

	var out fidelityLabeled
	require.NoError(t, dec.Decode(&out))
	require.Equal(t, in, out)

	// A default (text-only) decoder cannot consume the faithful array form;
	// the paired mode is opt-in on both sides and fails predictably otherwise.
	defaultDec := msgpack.NewDecoder(bytes.NewReader(wire))
	var mismatch fidelityLabeled
	err := defaultDec.Decode(&mismatch)
	require.Error(t, err)
}

// TestStructFieldsFidelityMapIntoDefaultTextDecoder checks the reverse
// mismatch: faithful map bytes fed to a default decoder hit the text codec
// and return a decoding error rather than corrupting the value.
func TestStructFieldsFidelityMapIntoDefaultTextDecoder(t *testing.T) {
	buf, enc, _ := newFidelityPair(t)
	require.NoError(t, enc.Encode(fidelityLabeled{Label: "x", Checksum: 7}))

	dec := msgpack.NewDecoder(buf) // mode disabled
	var out fidelityLabeled
	err := dec.Decode(&out)
	require.Error(t, err)
}

// TestStructFieldsFidelityInstanceIsolation ensures the flag lives on the
// Encoder/Decoder instance and never leaks to other instances or the
// package-level Marshal/Unmarshal helpers.
func TestStructFieldsFidelityInstanceIsolation(t *testing.T) {
	in := fidelityLabeled{Label: "x", Checksum: 7}

	var onBuf, offBuf bytes.Buffer
	encOn := msgpack.NewEncoder(&onBuf)
	encOn.UseStructFields(true)
	encOff := msgpack.NewEncoder(&offBuf) // defaults to disabled

	require.NoError(t, encOn.Encode(in))
	require.NoError(t, encOff.Encode(in))
	require.Equal(t, fidelityStructMapHex, hex.EncodeToString(onBuf.Bytes()))
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(offBuf.Bytes()))

	decOn := msgpack.NewDecoder(&onBuf)
	decOn.UseStructFields(true)
	var onOut fidelityLabeled
	require.NoError(t, decOn.Decode(&onOut))
	require.Equal(t, in, onOut)

	decOff := msgpack.NewDecoder(&offBuf)
	var offOut fidelityLabeled
	require.NoError(t, decOff.Decode(&offOut))
	require.Equal(t, fidelityLabeled{Label: "x"}, offOut)

	// Package-level helpers use pooled, Reset-ed encoders and stay default.
	pkgBytes, err := msgpack.Marshal(in)
	require.NoError(t, err)
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(pkgBytes))
	var pkgOut fidelityLabeled
	require.NoError(t, msgpack.Unmarshal(pkgBytes, &pkgOut))
	require.Equal(t, fidelityLabeled{Label: "x"}, pkgOut)

	// A freshly created instance starts in the default mode.
	var freshBuf bytes.Buffer
	freshEnc := msgpack.NewEncoder(&freshBuf)
	require.NoError(t, freshEnc.Encode(in))
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(freshBuf.Bytes()))

	// Reset clears the mode on a reused instance, matching the other flags.
	var resetBuf bytes.Buffer
	encOn.Reset(&resetBuf)
	require.NoError(t, encOn.Encode(in))
	require.Equal(t, fidelityDefaultTextHex, hex.EncodeToString(resetBuf.Bytes()))
}
