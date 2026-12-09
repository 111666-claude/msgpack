package msgpack_test

import (
	"bytes"
	"fmt"

	"github.com/vmihailenco/msgpack/v5"
)

// fidelityExampleItem implements the text conversion interface, but its text
// form only carries Label.
type fidelityExampleItem struct {
	Label    string
	Checksum int
}

func (i fidelityExampleItem) MarshalText() ([]byte, error) {
	return []byte(i.Label), nil
}

func (i *fidelityExampleItem) UnmarshalText(data []byte) error {
	i.Label = string(data)
	return nil
}

// ExampleEncoder_UseStructFields shows the paired field-fidelity mode: the
// Encoder and Decoder are both switched to exported-struct-field round-trip so
// fields omitted by the text representation are preserved.
func ExampleEncoder_UseStructFields() {
	in := fidelityExampleItem{Label: "x", Checksum: 7}

	var buf bytes.Buffer
	enc := msgpack.NewEncoder(&buf)
	enc.UseStructFields(true)

	dec := msgpack.NewDecoder(&buf)
	dec.UseStructFields(true)

	if err := enc.Encode(in); err != nil {
		panic(err)
	}

	var out fidelityExampleItem
	if err := dec.Decode(&out); err != nil {
		panic(err)
	}

	fmt.Printf("%s %d\n", out.Label, out.Checksum)
	// Output: x 7
}
