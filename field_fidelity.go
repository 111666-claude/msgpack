package msgpack

import "reflect"

// fidelityStructTarget resolves the struct value that field-fidelity mode
// should use when a text conversion codec is reached.
//
// Text conversion codecs can be invoked with a struct value, a pointer to a
// struct (for pointer-receiver methods and explicit pointer codecs), or an
// interface value holding either. Pointer and interface indirection is
// unwrapped. The returned bool is false when v does not denote a struct
// (for example a named scalar type that implements encoding.TextMarshaler),
// in which case the caller keeps the historical text conversion behavior.
//
// A nil pointer or nil interface is reported as non-struct; the text codecs
// already encode such values as nil, and the decoder wrappers handle nil
// codes before reaching the text decoder.
func fidelityStructTarget(v reflect.Value) (reflect.Value, bool) {
	for v.Kind() == reflect.Interface {
		if v.IsNil() {
			return v, false
		}
		v = v.Elem()
	}

	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return v, false
		}
		v = v.Elem()
	}

	if v.Kind() == reflect.Struct {
		return v, true
	}
	return v, false
}
