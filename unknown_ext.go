package msgpack

import "fmt"

// UnknownExt is the value a Decoder produces for a MessagePack extension
// whose ID has no registered decoder when unknown extension passthrough is
// enabled (see Decoder.UseUnknownExtPassthrough).
//
// ID is the extension type ID carried on the wire and Payload is the raw
// extension data. Payload is a freshly allocated copy owned by the caller:
// it does not alias the Decoder's internal buffer nor the input reader's
// buffer, and stays valid after the Decode call returns and the Decoder is
// reused or returned to a pool.
//
// Encoding an UnknownExt writes the extension back using the smallest legal
// wire format for its payload length, preserving ID and Payload exactly.
type UnknownExt struct {
	ID      int8
	Payload []byte
}

var _ CustomEncoder = (*UnknownExt)(nil)

// EncodeMsgpack implements CustomEncoder. It writes a legal MessagePack
// extension header for ext.ID followed by ext.Payload.
func (ext *UnknownExt) EncodeMsgpack(e *Encoder) error {
	return e.EncodeExt(ext.ID, ext.Payload)
}

// EncodeExt writes data as a MessagePack extension with the given ext ID,
// choosing fixext/ext8/ext16/ext32 according to len(data).
func (e *Encoder) EncodeExt(extID int8, data []byte) error {
	if err := e.EncodeExtHeader(extID, len(data)); err != nil {
		return err
	}
	return e.write(data)
}

// UseUnknownExtPassthrough changes how the Decoder handles an extension
// whose ID has no registered decoder (unknown ext) when decoding into an
// interface value, including unknown exts nested inside arrays and maps.
//
// By default (on == false) such an extension fails decoding with
// "msgpack: unknown ext id=<id>".
//
// When enabled, the extension is delivered as an *UnknownExt holding its ID
// and a copy of its raw payload instead of failing. Registered extensions
// (including the built-in time.Time extension, ID -1) keep their usual
// decoding and are never delivered as UnknownExt.
func (d *Decoder) UseUnknownExtPassthrough(on bool) {
	if on {
		d.flags |= unknownExtPassthroughFlag
	} else {
		d.flags &= ^unknownExtPassthroughFlag
	}
}

// SetUnknownExtSizeLimit caps the payload size, in bytes, of an unknown
// extension delivered via UseUnknownExtPassthrough. A declared payload
// length above the limit makes decoding fail before the payload buffer is
// allocated, so a malicious length header can never trigger an unbounded
// allocation.
//
// A limit <= 0 restores the default limit, which is 1 MiB.
func (d *Decoder) SetUnknownExtSizeLimit(limit int) {
	d.unknownExtSizeLimit = limit
}

func (d *Decoder) unknownExtLimit() int {
	if d.unknownExtSizeLimit > 0 {
		return d.unknownExtSizeLimit
	}
	return bytesAllocLimit
}

// unknownExtPayload reads the extLen-byte payload of an unknown extension
// whose header has already been decoded and returns it as an *UnknownExt.
// The payload is copied into a new slice so that it does not share storage
// with the Decoder's scratch buffer.
func (d *Decoder) unknownExtPayload(extID int8, extLen int) (*UnknownExt, error) {
	limit := d.unknownExtLimit()
	if extLen > limit {
		return nil, fmt.Errorf(
			"msgpack: ext id=%d payload length=%d exceeds the limit of %d bytes",
			extID, extLen, limit,
		)
	}
	if extLen < 0 {
		return nil, fmt.Errorf("msgpack: invalid ext len=%d decoding ext id=%d", extLen, extID)
	}

	// Allocate and fill a dedicated buffer instead of handing out d.buf,
	// which is reused by subsequent readN calls on the same Decoder.
	payload := make([]byte, extLen)
	if err := d.readFull(payload); err != nil {
		return nil, err
	}

	return &UnknownExt{
		ID:      extID,
		Payload: payload,
	}, nil
}
