package msgpack_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/vmihailenco/msgpack/v5"
)

type Record struct {
	TimeFormat string
}

// fixedMessage returns the message that used to panic with
// "reflect.Value.SetString using unaddressable value" when decoded into an
// already populated []any: a struct value nested in slices stored in interfaces.
func fixedMessage(t testing.TB) ([]any, []byte) {
	t.Helper()

	in := []any{
		"name",
		[]any{[]any{0, Record{TimeFormat: "DateTime"}}},
		Record{TimeFormat: "DateTime"},
	}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	return in, b
}

func TestDecodeIntoExistingAnySlice(t *testing.T) {
	in, b := fixedMessage(t)

	out := []any{
		"name",
		[]any{[]any{0, Record{TimeFormat: "DateTime"}}},
		Record{TimeFormat: "DateTime"},
	}
	require.NotPanics(t, func() {
		require.Nil(t, msgpack.Unmarshal(b, &out))
	})
	require.Equal(t, in, out)

	// The concrete struct types must be preserved instead of being replaced
	// with generic map[string]interface{} values.
	require.IsType(t, Record{}, out[2])

	nested, ok := out[1].([]any)
	require.True(t, ok)
	inner, ok := nested[0].([]any)
	require.True(t, ok)
	require.IsType(t, Record{}, inner[1])
	require.Equal(t, "DateTime", inner[1].(Record).TimeFormat)
}

func TestDecodeIntoExistingAnySliceChangedInput(t *testing.T) {
	in := []any{
		"other",
		[]any{[]any{1, Record{TimeFormat: "Unix"}}},
		Record{TimeFormat: "Unix"},
	}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	out := []any{
		"name",
		[]any{[]any{0, Record{TimeFormat: "DateTime"}}},
		Record{TimeFormat: "DateTime"},
	}
	require.Nil(t, msgpack.Unmarshal(b, &out))
	require.Equal(t, in, out)

	require.IsType(t, Record{}, out[2])
	require.Equal(t, "Unix", out[2].(Record).TimeFormat)
}

func TestDecodeIntoExistingAnyNestedMap(t *testing.T) {
	in := []any{
		"name",
		map[string]any{"record": Record{TimeFormat: "Unix"}},
	}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	out := []any{
		"name",
		map[string]any{"record": Record{TimeFormat: "DateTime"}},
	}
	require.Nil(t, msgpack.Unmarshal(b, &out))

	m, ok := out[1].(map[string]any)
	require.True(t, ok)
	// Map values are decoded as generic interface values, so the nested
	// struct becomes a map, matching the behavior of a fresh decode.
	wanted := map[string]any{"TimeFormat": "Unix"}
	require.Equal(t, wanted, m["record"])
}

func TestDecodeIntoEmptyAnyTarget(t *testing.T) {
	_, b := fixedMessage(t)

	var out []any
	require.Nil(t, msgpack.Unmarshal(b, &out))

	// A nil target has no seeded types, so it decodes generically: structs
	// become maps, exactly like a fresh decode.
	wanted := []any{
		"name",
		[]any{[]any{int8(0), map[string]any{"TimeFormat": "DateTime"}}},
		map[string]any{"TimeFormat": "DateTime"},
	}
	require.Equal(t, wanted, out)

	var dst any
	require.Nil(t, msgpack.Unmarshal(b, &dst))
	require.Equal(t, wanted, dst)

	// Round-tripping the generically decoded value must still work.
	b2, err := msgpack.Marshal(out)
	require.Nil(t, err)

	var out2 []any
	require.Nil(t, msgpack.Unmarshal(b2, &out2))
	require.Equal(t, out, out2)
}

func TestDecodeIntoExistingAnyPtrValue(t *testing.T) {
	r := Record{TimeFormat: "DateTime"}
	out := []any{&r}
	b, err := msgpack.Marshal([]any{Record{TimeFormat: "Unix"}})
	require.Nil(t, err)

	require.Nil(t, msgpack.Unmarshal(b, &out))
	require.IsType(t, &Record{}, out[0])
	require.Equal(t, Record{TimeFormat: "Unix"}, *out[0].(*Record))

	// A typed nil pointer stored in an interface has to be allocated by the
	// decoder without panicking on the unaddressable interface value.
	var ptr *Record
	out = []any{ptr}
	require.Nil(t, msgpack.Unmarshal(b, &out))
	require.IsType(t, &Record{}, out[0])
	require.NotNil(t, out[0].(*Record))
	require.Equal(t, Record{TimeFormat: "Unix"}, *out[0].(*Record))
}

func TestDecodeIntoExistingAnyStructField(t *testing.T) {
	type holder struct {
		Value any
	}

	in := holder{Value: Record{TimeFormat: "Unix"}}
	b, err := msgpack.Marshal(in)
	require.Nil(t, err)

	out := holder{Value: Record{TimeFormat: "DateTime"}}
	require.Nil(t, msgpack.Unmarshal(b, &out))
	require.IsType(t, Record{}, out.Value)
	require.Equal(t, in, out)
}

func TestDecodeNilIntoExistingPtrField(t *testing.T) {
	type Foo struct {
		Bar *int
	}

	b, err := msgpack.Marshal(Foo{})
	require.Nil(t, err)

	bar := 123
	foo := Foo{Bar: &bar}

	require.Nil(t, msgpack.Unmarshal(b, &foo))
	require.Nil(t, foo.Bar)

	bar = 456
	b, err = msgpack.Marshal(Foo{Bar: &bar})
	require.Nil(t, err)

	require.Nil(t, msgpack.Unmarshal(b, &foo))
	require.NotNil(t, foo.Bar)
	require.Equal(t, bar, *foo.Bar)
}

func BenchmarkDecodeFixedMessageReuseTarget(b *testing.B) {
	_, data := fixedMessage(b)
	out := []any{
		"name",
		[]any{[]any{0, Record{TimeFormat: "DateTime"}}},
		Record{TimeFormat: "DateTime"},
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if err := msgpack.Unmarshal(data, &out); err != nil {
			b.Fatal(err)
		}
	}

	if out[2].(Record).TimeFormat != "DateTime" {
		b.Fatal(reflect.TypeOf(out[2]))
	}
}
