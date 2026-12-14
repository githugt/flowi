// SPDX-License-Identifier: Apache-2.0

// Package schemareg talks to a Confluent-compatible Schema Registry and reads and writes the wire format Kafka
// messages use with it: a zero magic byte, the 4-byte big-endian id of the schema, then the payload.
package schemareg

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// magicByte starts every message in the registry wire format.
const magicByte = 0

// headerLen is the magic byte and the schema id.
const headerLen = 5

// Frame puts the registry header before payload.
func Frame(id int, payload []byte) []byte {
	out := make([]byte, headerLen, headerLen+len(payload))
	out[0] = magicByte
	binary.BigEndian.PutUint32(out[1:], uint32(id)) //nolint:gosec // registry ids are positive and fit 32 bits
	return append(out, payload...)
}

// ErrNotFramed means a message does not start with the registry header.
var ErrNotFramed = errors.New("the message is not in the Schema Registry wire format (it does not start with a zero byte and a schema id)")

// Unframe splits a message into the schema id and the payload.
func Unframe(msg []byte) (id int, payload []byte, err error) {
	if len(msg) < headerLen || msg[0] != magicByte {
		return 0, nil, ErrNotFramed
	}
	raw := binary.BigEndian.Uint32(msg[1:headerLen])
	if raw > 1<<31-1 {
		return 0, nil, fmt.Errorf("%w: the schema id %d is too large", ErrNotFramed, raw)
	}
	return int(raw), msg[headerLen:], nil
}
