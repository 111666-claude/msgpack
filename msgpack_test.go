package msgpack_test

import (
	"bufio"
	"bytes"
	"fmt"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"github.com/vmihailenco/msgpack/v5"
)

type nameStruct struct {
	Name string
}

type MsgpackTest struct {
	suite.Suite

	buf *bytes.Buffer
	enc *msgpack.Encoder
	dec *msgpack.Decoder
}

func (t *MsgpackTest) SetupTest() {
	t.buf = &bytes.Buffer{}
	t.enc = msgpack.NewEncoder(t.buf)
	t.dec = msgpack.NewDecoder(bufio.NewReader(t.buf))
}

func TestMsgpackTestSuite(t *testing.T) {
	suite.Run(t, new(MsgpackTest))
}

func (t *MsgpackTest) TestDecodeNil() {
	t.NotNil(t.dec.Decode(nil))
}

func (t *MsgpackTest) TestTime() {
	in := time.Now()
	var out time.Time

	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.True(out.Equal(in))

	var zero time.Time
	t.Nil(t.enc.Encode(zero))
	t.Nil(t.dec.Decode(&out))
	t.True(out.Equal(zero))
	t.True(out.IsZero())
}

func (t *MsgpackTest) TestLargeBytes() {
	N := int(1e6)

	src := bytes.Repeat([]byte{'1'}, N)
	t.Nil(t.enc.Encode(src))
	var dst []byte
	t.Nil(t.dec.Decode(&dst))
	t.Equal(dst, src)
}

func (t *MsgpackTest) TestLargeString() {
	N := int(1e6)

	src := string(bytes.Repeat([]byte{'1'}, N))
	t.Nil(t.enc.Encode(src))
	var dst string
	t.Nil(t.dec.Decode(&dst))
	t.Equal(dst, src)
}

func (t *MsgpackTest) TestSliceOfStructs() {
	in := []*nameStruct{{"hello"}}
	var out []*nameStruct
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out, in)
}

func (t *MsgpackTest) TestMap() {
	for _, i := range []struct {
		m map[string]string
		b []byte
	}{
		{map[string]string{}, []byte{0x80}},
		{map[string]string{"hello": "world"}, []byte{0x81, 0xa5, 0x68, 0x65, 0x6c, 0x6c, 0x6f, 0xa5, 0x77, 0x6f, 0x72, 0x6c, 0x64}},
	} {
		t.Nil(t.enc.Encode(i.m))
		t.Equal(t.buf.Bytes(), i.b, fmt.Errorf("err encoding %v", i.m))
		var m map[string]string
		t.Nil(t.dec.Decode(&m))
		t.Equal(m, i.m)
	}
}

func (t *MsgpackTest) TestStructNil() {
	var dst *nameStruct

	t.Nil(t.enc.Encode(nameStruct{Name: "foo"}))
	t.Nil(t.dec.Decode(&dst))
	t.NotNil(dst)
	t.Equal(dst.Name, "foo")
}

func (t *MsgpackTest) TestStructUnknownField() {
	in := struct {
		Field1 string
		Field2 string
		Field3 string
	}{
		Field1: "value1",
		Field2: "value2",
		Field3: "value3",
	}
	t.Nil(t.enc.Encode(in))

	out := struct {
		Field2 string
	}{}
	t.Nil(t.dec.Decode(&out))
	t.Equal(out.Field2, "value2")
}

//------------------------------------------------------------------------------

type coderStruct struct {
	name string
}

type wrapperStruct struct {
	coderStruct
}

var (
	_ msgpack.CustomEncoder = (*coderStruct)(nil)
	_ msgpack.CustomDecoder = (*coderStruct)(nil)
)

func (s *coderStruct) Name() string {
	return s.name
}

func (s *coderStruct) EncodeMsgpack(enc *msgpack.Encoder) error {
	return enc.Encode(s.name)
}

func (s *coderStruct) DecodeMsgpack(dec *msgpack.Decoder) error {
	return dec.Decode(&s.name)
}

func (t *MsgpackTest) TestCoder() {
	in := &coderStruct{name: "hello"}
	var out coderStruct
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out.Name(), "hello")
}

func (t *MsgpackTest) TestNilCoder() {
	in := &coderStruct{name: "hello"}
	var out *coderStruct
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out.Name(), "hello")
}

func (t *MsgpackTest) TestNilCoderValue() {
	in := &coderStruct{name: "hello"}
	var out *coderStruct
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.DecodeValue(reflect.ValueOf(&out)))
	t.Equal(out.Name(), "hello")
}

func (t *MsgpackTest) TestPtrToCoder() {
	in := &coderStruct{name: "hello"}
	var out coderStruct
	out2 := &out
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out2))
	t.Equal(out.Name(), "hello")
}

func (t *MsgpackTest) TestWrappedCoder() {
	in := &wrapperStruct{coderStruct: coderStruct{name: "hello"}}
	var out wrapperStruct
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out.Name(), "hello")
}

//------------------------------------------------------------------------------

type struct2 struct {
	Name string
}

type struct1 struct {
	Name    string
	Struct2 struct2
}

func (t *MsgpackTest) TestNestedStructs() {
	in := &struct1{Name: "hello", Struct2: struct2{Name: "world"}}
	var out struct1
	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out.Name, in.Name)
	t.Equal(out.Struct2.Name, in.Struct2.Name)
}

type Struct4 struct {
	Name2 string
}

type Struct3 struct {
	Struct4
	Name1 string
}

func TestEmbedding(t *testing.T) {
	in := &Struct3{
		Name1: "hello",
		Struct4: Struct4{
			Name2: "world",
		},
	}
	var out Struct3

	b, err := msgpack.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}

	err = msgpack.Unmarshal(b, &out)
	if err != nil {
		t.Fatal(err)
	}
	if out.Name1 != in.Name1 {
		t.Fatalf("")
	}
	if out.Name2 != in.Name2 {
		t.Fatalf("")
	}
}

func TestEmptyTimeMarshalWithInterface(t *testing.T) {
	a := time.Time{}
	b, err := msgpack.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var out interface{}
	err = msgpack.Unmarshal(b, &out)
	if err != nil {
		t.Fatal(err)
	}
	name, _ := out.(time.Time).Zone()
	if name != "UTC" {
		t.Fatal("Got wrong timezone")
	}

	var out2 time.Time
	err = msgpack.Unmarshal(b, &out2)
	if err != nil {
		t.Fatal(err)
	}
	name, _ = out2.Zone()
	if name != "UTC" {
		t.Fatal("Got wrong timezone")
	}
}

func (t *MsgpackTest) TestSliceNil() {
	in := [][]*int{nil}
	var out [][]*int

	t.Nil(t.enc.Encode(in))
	t.Nil(t.dec.Decode(&out))
	t.Equal(out, in)
}

//------------------------------------------------------------------------------

//------------------------------------------------------------------------------

func TestNoPanicOnUnsupportedKey(t *testing.T) {
	data := []byte{0x81, 0x81, 0xa1, 0x78, 0xc3, 0xc3}

	_, err := msgpack.NewDecoder(bytes.NewReader(data)).DecodeTypedMap()
	require.EqualError(t, err, "msgpack: unsupported map key: map[string]interface {}")
}

func TestMapDefault(t *testing.T) {
	in := map[string]interface{}{
		"foo": "bar",
		"hello": map[string]interface{}{
			"foo": "bar",
		},
	}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	var out map[string]interface{}
	err = msgpack.Unmarshal(b, &out)
	require.Nil(t, err)
	require.Equal(t, in, out)
}

func TestRawMessage(t *testing.T) {
	type In struct {
		Foo map[string]interface{}
	}

	type Out struct {
		Foo msgpack.RawMessage
	}

	type Out2 struct {
		Foo interface{}
	}

	b, err := msgpack.Marshal(&In{
		Foo: map[string]interface{}{
			"hello": "world",
		},
	})
	require.Nil(t, err)

	var out Out
	err = msgpack.Unmarshal(b, &out)
	require.Nil(t, err)

	var m map[string]string
	err = msgpack.Unmarshal(out.Foo, &m)
	require.Nil(t, err)
	require.Equal(t, map[string]string{
		"hello": "world",
	}, m)

	msg := new(msgpack.RawMessage)
	out2 := Out2{
		Foo: msg,
	}
	err = msgpack.Unmarshal(b, &out2)
	require.Nil(t, err)
	require.Equal(t, out.Foo, *msg)
}

func TestInterface(t *testing.T) {
	type Interface struct {
		Foo interface{}
	}

	in := Interface{Foo: "foo"}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	var str string
	out := Interface{Foo: &str}
	err = msgpack.Unmarshal(b, &out)
	require.Nil(t, err)
	require.Equal(t, "foo", str)
}

func TestNaN(t *testing.T) {
	in := float64(math.NaN())
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	var out float64
	err = msgpack.Unmarshal(b, &out)
	require.Nil(t, err)
	require.True(t, math.IsNaN(out))
}

func TestSetSortMapKeys(t *testing.T) {
	in := map[string]interface{}{
		"a": "a",
		"b": "b",
		"c": "c",
		"d": "d",
	}

	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.SetSortMapKeys(true)
	dec := msgpack.NewDecoder(&buf)

	err := enc.Encode(in)
	require.Nil(t, err)

	wanted := make([]byte, buf.Len())
	copy(wanted, buf.Bytes())
	buf.Reset()

	for i := 0; i < 100; i++ {
		err := enc.Encode(in)
		require.Nil(t, err)
		require.Equal(t, wanted, buf.Bytes())

		out, err := dec.DecodeMap()
		require.Nil(t, err)
		require.Equal(t, in, out)
	}
}

func TestSetOmitEmpty(t *testing.T) {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.SetOmitEmpty(true)
	err := enc.Encode(EmbeddingPtrTest{})
	require.Nil(t, err)

	var t2 *EmbeddingPtrTest
	dec := msgpack.NewDecoder(&buf)
	err = dec.Decode(&t2)
	require.Nil(t, err)
	require.Nil(t, t2.Exported)

	type Nested struct {
		Foo string
		Bar string
	}
	type Item struct {
		X Nested
		Y *Nested
	}
	i := Item{}
	buf.Reset()
	err = enc.Encode(i)
	require.Nil(t, err)
	require.NotContains(t, buf.Bytes(), byte('X'))
	require.NotContains(t, buf.Bytes(), byte('Y'))

	i = Item{Y: &Nested{}}
	buf.Reset()
	err = enc.Encode(i)
	require.Nil(t, err)
	require.NotContains(t, buf.Bytes(), byte('X'))
	require.Contains(t, buf.Bytes(), byte('Y'))
}

type omitEmptyByValueSample struct {
	A any  `msgpack:"a,omitempty"`
	B *any `msgpack:"b,omitempty"`
	C int  `msgpack:"c,omitempty"`
}

func marshalWith(t *testing.T, fn func(*msgpack.Encoder), v any) map[string]any {
	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	if fn != nil {
		fn(enc)
	}
	require.Nil(t, enc.Encode(v))

	dec := msgpack.NewDecoder(&buf)
	out, err := dec.DecodeMap()
	require.Nil(t, err)
	return out
}

func TestOmitEmptyByValueSample(t *testing.T) {
	empty := any("")
	sample := omitEmptyByValueSample{
		A: empty,
		B: &empty,
		C: 0,
	}

	// Default behavior: the non-nil pointer is kept, so only "b" is emitted.
	require.Equal(t,
		map[string]any{"b": ""},
		marshalWith(t, nil, sample),
	)

	// Value-based emptiness: both empty strings are omitted, while the
	// zero scalar is kept, so only "c" is emitted.
	require.Equal(t,
		map[string]any{"c": int8(0)},
		marshalWith(t, func(enc *msgpack.Encoder) {
			enc.SetOmitEmptyByValue(true)
		}, sample),
	)

	// Turning the option off restores the default bytes.
	require.Equal(t,
		map[string]any{"b": ""},
		marshalWith(t, func(enc *msgpack.Encoder) {
			enc.SetOmitEmptyByValue(true)
			enc.SetOmitEmptyByValue(false)
		}, sample),
	)
}

func TestOmitEmptyByValueNilAndContainers(t *testing.T) {
	type sample struct {
		Nil    any            `msgpack:"nil,omitempty"`
		PtrNil *any           `msgpack:"ptr_nil,omitempty"`
		Slice  []string       `msgpack:"slice,omitempty"`
		Array  [0]string      `msgpack:"array,omitempty"`
		Map    map[string]int `msgpack:"map,omitempty"`
		Bytes  []byte         `msgpack:"bytes,omitempty"`
		Full   []int          `msgpack:"full,omitempty"`
		False  bool           `msgpack:"false,omitempty"`
		Zero   float64        `msgpack:"zero,omitempty"`
	}

	withMode := func(byValue bool) map[string]any {
		v := sample{
			Nil:    nil,
			PtrNil: nil,
			Slice:  []string{},
			Array:  [0]string{},
			Map:    map[string]int{},
			Bytes:  []byte{},
			Full:   []int{0},
			False:  false,
			Zero:   0,
		}
		return marshalWith(t, func(enc *msgpack.Encoder) {
			if byValue {
				enc.SetOmitEmptyByValue(true)
			}
		}, v)
	}

	// Value-based: nil and every empty container (including an empty byte
	// slice and the zero-length fixed array) disappear; non-empty containers
	// and zero scalars stay.
	require.Equal(t,
		map[string]any{
			"full":  []any{int8(0)},
			"false": false,
			"zero":  float64(0),
		},
		withMode(true),
	)

	// Historical semantics: false and 0 are empty and are omitted, while
	// the non-empty slice (even though its only element is zero) stays.
	require.Equal(t,
		map[string]any{
			"full": []any{int8(0)},
		},
		withMode(false),
	)
}

func TestOmitEmptyByValueNested(t *testing.T) {
	type leaf struct {
		S string `msgpack:"s,omitempty"`
	}
	type inner struct {
		L   leaf  `msgpack:"l,omitempty"`
		PL  *leaf `msgpack:"pl,omitempty"`
		Any any   `msgpack:"any,omitempty"`
	}
	type outer struct {
		In  inner  `msgpack:"in,omitempty"`
		Pin *inner `msgpack:"pin,omitempty"`
	}

	withMode := func(byValue bool, v outer) map[string]any {
		return marshalWith(t, func(enc *msgpack.Encoder) {
			if byValue {
				enc.SetOmitEmptyByValue(true)
			}
		}, v)
	}

	// Every leaf is an empty string/nil, so all branches are pruned through
	// the non-nil pointer and interface wrappers.
	emptyAny := any("")
	v := outer{
		In:  inner{L: leaf{S: ""}, PL: &leaf{S: ""}, Any: &emptyAny},
		Pin: &inner{L: leaf{S: ""}, PL: &leaf{S: ""}, Any: &emptyAny},
	}
	require.Equal(t, map[string]any{}, withMode(true, v))
	// Default mode keeps every non-nil wrapper regardless of its contents;
	// the zero-value (non-pointer) leaf struct is still omitted as before.
	require.Equal(t,
		map[string]any{
			"in":  map[string]any{"pl": map[string]any{}, "any": ""},
			"pin": map[string]any{"pl": map[string]any{}, "any": ""},
		},
		withMode(false, v),
	)

	// Zero scalars inside a nested struct are non-empty and keep the whole
	// branch; the sibling branches whose leaves are all empty stay pruned.
	type scalarInner struct {
		N int  `msgpack:"n,omitempty"`
		F bool `msgpack:"f,omitempty"`
	}
	type scalarOuter struct {
		In scalarInner `msgpack:"in,omitempty"`
	}
	require.Equal(t,
		map[string]any{
			"in": map[string]any{"n": int8(0), "f": false},
		},
		marshalWith(t, func(enc *msgpack.Encoder) {
			enc.SetOmitEmptyByValue(true)
		}, scalarOuter{}),
	)
}

func TestOmitEmptyByValueComposesWithSetOmitEmpty(t *testing.T) {
	type sample struct {
		A any
		B *any
		C int
	}
	emptyAny := any("")
	v := sample{
		A: emptyAny,
		B: &emptyAny,
		C: 0,
	}

	// SetOmitEmpty applies to every field, but emptiness is still judged
	// by encoded value when both options are enabled.
	require.Equal(t,
		map[string]any{"C": int8(0)},
		marshalWith(t, func(enc *msgpack.Encoder) {
			enc.SetOmitEmpty(true)
			enc.SetOmitEmptyByValue(true)
		}, v),
	)
}

type countedCustomEncoder struct {
	calls *int
}

func (c countedCustomEncoder) EncodeMsgpack(enc *msgpack.Encoder) error {
	*c.calls++
	return enc.EncodeString("custom")
}

func TestOmitEmptyByValueDoesNotInvokeCustomEncoder(t *testing.T) {
	type sample struct {
		V countedCustomEncoder `msgpack:"v,omitempty"`
	}
	calls := 0
	v := sample{V: countedCustomEncoder{calls: &calls}}

	out := marshalWith(t, func(enc *msgpack.Encoder) {
		enc.SetOmitEmptyByValue(true)
	}, v)

	// The custom encoder is used for the actual encoding, not the
	// emptiness check, so it runs exactly once and the field is kept.
	require.Equal(t, 1, calls)
	require.Equal(t, map[string]any{"v": "custom"}, out)
}

func TestOmitEmptyByValueInterfaceContainersAndExt(t *testing.T) {
	type sample struct {
		NilSlice  any       `msgpack:"nil_slice,omitempty"`
		EmptyMap  any       `msgpack:"empty_map,omitempty"`
		FullSlice any       `msgpack:"full_slice,omitempty"`
		When      time.Time `msgpack:"when,omitempty"`
		WhenIface any       `msgpack:"when_iface,omitempty"`
	}

	var nilSlice []string
	v := sample{
		NilSlice:  nilSlice,
		EmptyMap:  map[string]int{},
		FullSlice: []int{1},
		When:      time.Time{},
		WhenIface: time.Time{},
	}

	out := marshalWith(t, func(enc *msgpack.Encoder) {
		enc.SetOmitEmptyByValue(true)
	}, v)

	// Nil and empty containers hidden behind an interface are pruned; the
	// non-empty slice stays. time.Time is an extension type whose encoder is
	// not invoked for the emptiness check, so it is retained even when zero.
	require.Equal(t,
		map[string]any{
			"full_slice": []any{int8(1)},
			"when":       time.Time{}.UTC(),
			"when_iface": time.Time{}.UTC(),
		},
		out,
	)
}

func TestOmitEmptyByValueDoesNotChangeEmittedBytes(t *testing.T) {
	type sample struct {
		A any  `msgpack:"a,omitempty"`
		B *any `msgpack:"b,omitempty"`
		C int  `msgpack:"c,omitempty"`
		S string
	}
	empty := any("x")
	v := sample{A: empty, B: &empty, C: 0, S: "kept"}

	encode := func(byValue bool) []byte {
		var buf bytes.Buffer
		enc := msgpack.NewEncoder(&buf)
		if byValue {
			enc.SetOmitEmptyByValue(true)
		}
		require.Nil(t, enc.Encode(v))
		return buf.Bytes()
	}

	// The mode changes only which fields are omitted: the field that is
	// omitted by default ("c", a zero scalar) is additionally present in
	// value mode, while the shared fields are emitted with identical bytes.
	require.Equal(t,
		[]byte{0x83, 0xa1, 0x61, 0xa1, 0x78, 0xa1, 0x62, 0xa1, 0x78, 0xa1, 0x53, 0xa4, 0x6b, 0x65, 0x70, 0x74},
		encode(false),
	)
	require.Equal(t,
		[]byte{0x84, 0xa1, 0x61, 0xa1, 0x78, 0xa1, 0x62, 0xa1, 0x78, 0xa1, 0x63, 0x00, 0xa1, 0x53, 0xa4, 0x6b, 0x65, 0x70, 0x74},
		encode(true),
	)

	// With only non-empty values, the output is byte-identical in both modes.
	nonEmpty := sample{A: any("a"), C: 1, S: "kept"}
	var b0, b1 bytes.Buffer
	enc0 := msgpack.NewEncoder(&b0)
	enc1 := msgpack.NewEncoder(&b1)
	enc1.SetOmitEmptyByValue(true)
	require.Nil(t, enc0.Encode(nonEmpty))
	require.Nil(t, enc1.Encode(nonEmpty))
	require.Equal(t, b0.Bytes(), b1.Bytes())
}

func TestOmitEmptyByValueIsEncoderLocal(t *testing.T) {
	type sample struct {
		A any `msgpack:"a,omitempty"`
		C int `msgpack:"c,omitempty"`
	}
	v := sample{A: "", C: 0}

	var bufDefault, bufScoped bytes.Buffer
	require.Nil(t, msgpack.NewEncoder(&bufDefault).Encode(v))

	scoped := msgpack.NewEncoder(&bufScoped)
	scoped.SetOmitEmptyByValue(true)
	require.Nil(t, scoped.Encode(v))

	// A fresh encoder still uses the default behavior.
	var bufFresh bytes.Buffer
	require.Nil(t, msgpack.NewEncoder(&bufFresh).Encode(v))
	require.Equal(t, bufDefault.Bytes(), bufFresh.Bytes())
	require.NotEqual(t, bufDefault.Bytes(), bufScoped.Bytes())
}

type NullInt struct {
	Valid bool
	Int   int
}

func (i *NullInt) Set(j int) {
	i.Int = j
	i.Valid = true
}

func (i NullInt) IsZero() bool {
	return !i.Valid
}

func (i NullInt) MarshalMsgpack() ([]byte, error) {
	return msgpack.Marshal(i.Int)
}

func (i *NullInt) UnmarshalMsgpack(b []byte) error {
	if err := msgpack.Unmarshal(b, &i.Int); err != nil {
		return err
	}
	i.Valid = true
	return nil
}

type Secretive struct {
	Visible bool
	hidden  bool
}

type T struct {
	I NullInt `msgpack:",omitempty"`
	J NullInt
	// Secretive is not a "simple" struct because it has an hidden field.
	S Secretive `msgpack:",omitempty"`
}

func ExampleMarshal_ignore_simple_zero_structs_when_tagged_with_omitempty() {
	var t1 T
	raw, err := msgpack.Marshal(t1)
	if err != nil {
		panic(err)
	}
	var t2 T
	if err = msgpack.Unmarshal(raw, &t2); err != nil {
		panic(err)
	}
	fmt.Printf("%#v\n", t2)

	t2.I.Set(42)
	t2.S.hidden = true // won't be included because it is a hidden field
	raw, err = msgpack.Marshal(t2)
	if err != nil {
		panic(err)
	}
	var t3 T
	if err = msgpack.Unmarshal(raw, &t3); err != nil {
		panic(err)
	}
	fmt.Printf("%#v\n", t3)
	// Output: msgpack_test.T{I:msgpack_test.NullInt{Valid:false, Int:0}, J:msgpack_test.NullInt{Valid:true, Int:0}, S:msgpack_test.Secretive{Visible:false, hidden:false}}
	// msgpack_test.T{I:msgpack_test.NullInt{Valid:true, Int:42}, J:msgpack_test.NullInt{Valid:true, Int:0}, S:msgpack_test.Secretive{Visible:false, hidden:false}}
}

type (
	Value   interface{}
	Wrapper struct {
		Value Value `msgpack:"v,omitempty"`
	}
)

func TestEncodeWrappedValue(t *testing.T) {
	v := (*time.Time)(nil)
	c := &Wrapper{
		Value: v,
	}
	var buf bytes.Buffer
	require.Nil(t, msgpack.NewEncoder(&buf).Encode(v))
	require.Nil(t, msgpack.NewEncoder(&buf).Encode(c))
}

func TestPtrValueDecode(t *testing.T) {
	type Foo struct {
		Bar *int
	}

	b, err := msgpack.Marshal(Foo{})
	require.Nil(t, err)

	bar1 := 123
	foo := Foo{Bar: &bar1}

	err = msgpack.Unmarshal(b, &foo)
	require.Nil(t, err)
	require.Nil(t, foo.Bar)

	bar2 := 456
	b, err = msgpack.Marshal(Foo{Bar: &bar2})
	require.Nil(t, err)

	err = msgpack.Unmarshal(b, &foo)
	require.Nil(t, err)
	require.NotNil(t, foo.Bar)
	require.Equal(t, *foo.Bar, bar2)
}
