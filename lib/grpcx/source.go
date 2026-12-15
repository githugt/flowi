// SPDX-License-Identifier: Apache-2.0

package grpcx

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/bufbuild/protocompile"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

// CompileSource compiles a .proto file given as text (name is its path, which others import it by) together with the
// .proto files it imports, given as text too (by their import path). It reads nothing from disk: it is for a schema a
// Schema Registry holds. The well-known imports (google/protobuf/...) need no entry in imports.
func CompileSource(ctx context.Context, name string, imports map[string]string) (protoreflect.FileDescriptor, error) {
	resolver := &protocompile.SourceResolver{Accessor: func(p string) (io.ReadCloser, error) {
		text, ok := imports[p]
		if !ok {
			return nil, fmt.Errorf("%s: no such .proto file", p)
		}
		return io.NopCloser(strings.NewReader(text)), nil
	}}
	compiled, err := (&protocompile.Compiler{Resolver: protocompile.WithStandardImports(resolver)}).Compile(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("compiling %s: %w", name, err)
	}
	return compiled[0], nil
}

// MessageFromJSON reads body, JSON written for the message md describes, into a message. A field the message does not
// have is an error: a registry schema is the contract, so a misspelt field is a mistake and not something to skip.
func MessageFromJSON(md protoreflect.MessageDescriptor, body []byte) (*dynamicpb.Message, error) {
	if len(strings.TrimSpace(string(body))) == 0 {
		body = []byte("{}")
	}
	m := dynamicpb.NewMessage(md)
	if err := (protojson.UnmarshalOptions{}).Unmarshal(body, m); err != nil {
		return nil, &BadBodyError{Detail: strings.TrimPrefix(err.Error(), "proto: ")}
	}
	return m, nil
}

// MessageJSON is m as compact JSON with the proto field names and zero values included (what a gRPC response shows).
func MessageJSON(m *dynamicpb.Message) ([]byte, error) { return jsonOf(m) }
