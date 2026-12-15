// SPDX-License-Identifier: Apache-2.0

package schemareg

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	"github.com/githugt/flowi/lib/grpcx"
	"github.com/githugt/flowi/lib/internal/avro"
)

// Codec turns JSON into the payload of a message (what follows the registry header) and back.
type Codec interface {
	// Encode converts JSON to the payload.
	Encode(jsonText []byte) ([]byte, error)
	// Decode converts a payload to compact JSON.
	Decode(payload []byte) ([]byte, error)
}

// Codec is the codec of the schema. message names the Protobuf message to use, a full name such as shop.Order; empty
// is the first message of the file. It is ignored for other schema types (an Avro schema is one type).
func (s *Schema) Codec(ctx context.Context, message string) (Codec, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.codecs[message]; ok {
		return c, nil
	}
	c, err := s.newCodec(ctx, message)
	if err != nil {
		return nil, err
	}
	s.codecs[message] = c
	return c, nil
}

func (s *Schema) newCodec(ctx context.Context, message string) (Codec, error) {
	switch s.Type {
	case TypeAvro:
		schema, err := avro.ParseWith(s.Text, s.deps...)
		if err != nil {
			return nil, err
		}
		return avroCodec{schema}, nil
	case TypeProtobuf:
		return newProtoCodec(ctx, s, message)
	case TypeJSON:
		return jsonCodec{}, nil
	}
	return nil, fmt.Errorf("the schema type %q is not supported (Avro, Protobuf and JSON are)", s.Type)
}

type avroCodec struct{ schema *avro.Schema }

func (c avroCodec) Encode(text []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("the message body is not JSON: %w", err)
	}
	return c.schema.Encode(v)
}

func (c avroCodec) Decode(payload []byte) ([]byte, error) {
	v, err := c.schema.Decode(payload)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}

// jsonCodec is the registry's JSON Schema type: the payload is the JSON itself.
type jsonCodec struct{}

func (jsonCodec) Encode(text []byte) ([]byte, error) {
	if !json.Valid(text) {
		return nil, errors.New("the message body is not JSON")
	}
	return text, nil
}

func (jsonCodec) Decode(payload []byte) ([]byte, error) {
	if !json.Valid(payload) {
		return nil, errors.New("the message is not JSON")
	}
	return payload, nil
}

// protoCodec reads and writes one Protobuf message type, with the message-index array the registry format puts
// before the payload.
type protoCodec struct {
	file protoreflect.FileDescriptor
	msg  protoreflect.MessageDescriptor
	path []int // the message's position: its index among the file's messages, then among the nested ones
}

func newProtoCodec(ctx context.Context, s *Schema, message string) (Codec, error) {
	const name = "schema.proto"
	imports := map[string]string{name: s.Text}
	for k, v := range s.imports {
		imports[k] = v
	}
	file, err := grpcx.CompileSource(ctx, name, imports)
	if err != nil {
		return nil, err
	}
	msg, path, err := findMessage(file, message)
	if err != nil {
		return nil, err
	}
	return protoCodec{file: file, msg: msg, path: path}, nil
}

// findMessage looks a message up by full (or, when unambiguous, short) name; "" is the file's first message.
func findMessage(file protoreflect.FileDescriptor, name string) (protoreflect.MessageDescriptor, []int, error) {
	var found protoreflect.MessageDescriptor
	var foundPath []int
	var names []string
	var walk func(list protoreflect.MessageDescriptors, prefix []int)
	walk = func(list protoreflect.MessageDescriptors, prefix []int) {
		for i := range list.Len() {
			m := list.Get(i)
			path := append(append([]int(nil), prefix...), i)
			names = append(names, string(m.FullName()))
			full := string(m.FullName())
			match := name == "" && found == nil || name != "" && (full == name || m.Name() == protoreflect.Name(name)) && found == nil
			if match {
				found, foundPath = m, path
			}
			walk(m.Messages(), path)
		}
	}
	walk(file.Messages(), nil)
	if found == nil {
		if len(names) == 0 {
			return nil, nil, errors.New("the Protobuf schema defines no message")
		}
		return nil, nil, fmt.Errorf("the Protobuf schema has no message %q (it has %s)", name, strings.Join(names, ", "))
	}
	return found, foundPath, nil
}

func (c protoCodec) Encode(text []byte) ([]byte, error) {
	m, err := grpcx.MessageFromJSON(c.msg, text)
	if err != nil {
		return nil, err
	}
	body, err := proto.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("writing the Protobuf message: %w", err)
	}
	return append(encodeIndexes(c.path), body...), nil
}

// encodeIndexes writes the message-index array: the path as zigzag varints behind a count, and the common first message
// ([0]) as the single byte 0.
func encodeIndexes(path []int) []byte {
	if len(path) == 1 && path[0] == 0 {
		return []byte{0}
	}
	out := binary.AppendVarint(nil, int64(len(path)))
	for _, i := range path {
		out = binary.AppendVarint(out, int64(i))
	}
	return out
}

func (c protoCodec) Decode(payload []byte) ([]byte, error) {
	path, rest, err := decodeIndexes(payload)
	if err != nil {
		return nil, err
	}
	md, err := messageAt(c.file, path)
	if err != nil {
		return nil, err
	}
	m := dynamicpb.NewMessage(md)
	if err := proto.Unmarshal(rest, m); err != nil {
		return nil, fmt.Errorf("reading the Protobuf message %s: %w", md.FullName(), err)
	}
	return grpcx.MessageJSON(m)
}

// maxIndexDepth bounds the message-index array; real schemas nest a few levels.
const maxIndexDepth = 32

func decodeIndexes(b []byte) (path []int, rest []byte, err error) {
	r := bytes.NewReader(b)
	n, err := binary.ReadVarint(r)
	if err != nil || n < 0 || n > maxIndexDepth {
		return nil, nil, errors.New("the Protobuf message does not start with a message-index array")
	}
	if n == 0 {
		return []int{0}, b[len(b)-r.Len():], nil
	}
	for range n {
		i, err := binary.ReadVarint(r)
		if err != nil || i < 0 || i > 1<<20 {
			return nil, nil, errors.New("the Protobuf message-index array is cut short or invalid")
		}
		path = append(path, int(i))
	}
	return path, b[len(b)-r.Len():], nil
}

func messageAt(file protoreflect.FileDescriptor, path []int) (protoreflect.MessageDescriptor, error) {
	list := file.Messages()
	var md protoreflect.MessageDescriptor
	for _, i := range path {
		if i >= list.Len() {
			return nil, fmt.Errorf("the message index %v is not in the schema", path)
		}
		md = list.Get(i)
		list = md.Messages()
	}
	return md, nil
}
