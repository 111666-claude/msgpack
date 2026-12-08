package msgpack_test

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/vmihailenco/msgpack/v5"
)

// assertQueryThenSentinel runs the query and checks that the following Decode
// returns the sentinel value, i.e. Query consumed exactly one top-level value.
func assertQueryThenSentinel(t *testing.T, data []byte, query string, want []interface{}, sentinel int) {
	t.Helper()

	dec := msgpack.NewDecoder(bytes.NewReader(data))
	got, err := dec.Query(query)
	require.NoError(t, err)
	require.Equal(t, want, got)

	var n int
	require.NoError(t, dec.Decode(&n))
	require.Equal(t, sentinel, n)
}

func TestQueryConsumesWholeMap(t *testing.T) {
	// {"a": 1, "b": 2} followed by sentinel 3.
	data := []byte{0x82, 0xa1, 'a', 0x01, 0xa1, 'b', 0x02, 0x03}

	assertQueryThenSentinel(t, data, "a", []interface{}{int8(1)}, 3)
	assertQueryThenSentinel(t, data, "b", []interface{}{int8(2)}, 3)
	assertQueryThenSentinel(t, data, "missing", nil, 3)
	assertQueryThenSentinel(t, data, "", []interface{}{
		map[string]interface{}{"a": int8(1), "b": int8(2)},
	}, 3)
}

func TestQueryConsumesWholeArray(t *testing.T) {
	// [1, 2, 3] followed by sentinel 4.
	data := []byte{0x93, 0x01, 0x02, 0x03, 0x04}

	assertQueryThenSentinel(t, data, "0", []interface{}{int8(1)}, 4)
	assertQueryThenSentinel(t, data, "1", []interface{}{int8(2)}, 4)
	assertQueryThenSentinel(t, data, "2", []interface{}{int8(3)}, 4)
	assertQueryThenSentinel(t, data, "17", nil, 4)
	assertQueryThenSentinel(t, data, "*", []interface{}{int8(1), int8(2), int8(3)}, 4)
}

func TestQueryConsumesNestedContainers(t *testing.T) {
	// {"a": [1, 2], "b": 3} followed by sentinel 4.
	data := []byte{
		0x82, 0xa1, 'a', 0x92, 0x01, 0x02, 0xa1, 'b', 0x03, 0x04,
	}

	assertQueryThenSentinel(t, data, "a", []interface{}{
		[]interface{}{int8(1), int8(2)},
	}, 4)
	assertQueryThenSentinel(t, data, "a.0", []interface{}{int8(1)}, 4)
	assertQueryThenSentinel(t, data, "a.1", []interface{}{int8(2)}, 4)

	// [{"a": 1, "b": 2}, {"a": 3, "b": 4}] followed by sentinel 5.
	nested := []byte{
		0x92,
		0x82, 0xa1, 'a', 0x01, 0xa1, 'b', 0x02,
		0x82, 0xa1, 'a', 0x03, 0xa1, 'b', 0x04,
		0x05,
	}
	assertQueryThenSentinel(t, nested, "*.a", []interface{}{int8(1), int8(3)}, 5)
	assertQueryThenSentinel(t, nested, "*.b", []interface{}{int8(2), int8(4)}, 5)
	assertQueryThenSentinel(t, nested, "1.a", []interface{}{int8(3)}, 5)
}

func TestQueryTruncated(t *testing.T) {
	// {"a": 1, "b": <missing value>}: the hit must still consume the
	// remainder of the map, so the trailing key cannot be silently ignored.
	dec := msgpack.NewDecoder(bytes.NewReader([]byte{0x82, 0xa1, 'a', 0x01, 0xa1, 'b'}))
	vals, err := dec.Query("a")
	require.Error(t, err)
	require.Nil(t, vals)
	require.True(t, errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF))

	// {"a": <missing value>}
	dec = msgpack.NewDecoder(bytes.NewReader([]byte{0x82, 0xa1, 'a'}))
	_, err = dec.Query("a")
	require.Error(t, err)

	// [1, 2 truncated]
	dec = msgpack.NewDecoder(bytes.NewReader([]byte{0x92, 0x01}))
	_, err = dec.Query("*")
	require.Error(t, err)
}

func TestQueryInvalidCode(t *testing.T) {
	// {"a": <invalid code 0xc1>}
	dec := msgpack.NewDecoder(bytes.NewReader([]byte{0x81, 0xa1, 'a', 0xc1}))
	_, err := dec.Query("a")
	require.Error(t, err)
	require.Contains(t, err.Error(), "unknown code c1")
}
