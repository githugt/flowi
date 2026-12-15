// SPDX-License-Identifier: Apache-2.0

package schemareg

import (
	"context"
	"fmt"
	"strings"
)

// WireOptions say how a request's messages use the registry.
type WireOptions struct {
	// Format is the schema type the request expects: "avro", "protobuf" or "json" ("" accepts whatever the schema is).
	Format string
	// Subject is where the schema to write with is looked up (its latest version); "" is "<topic>-value".
	Subject string
	// SchemaID, when positive, writes with that schema and looks no subject up.
	SchemaID int
	// Message names the Protobuf message to write, a full name such as shop.Order; "" is the first of the file.
	Message string
}

// Wire reads and writes message bodies in the registry wire format. It satisfies transport.BodyCodec.
type Wire struct {
	client *Client
	opts   WireOptions
}

// NewWire is the codec of a request.
func NewWire(c *Client, o WireOptions) *Wire { return &Wire{client: c, opts: o} }

// Encode turns a JSON body into the wire format, with the schema of the subject or id. An empty body stays empty (a
// tombstone).
func (w *Wire) Encode(ctx context.Context, channel string, body []byte) ([]byte, error) {
	if len(strings.TrimSpace(string(body))) == 0 {
		return body, nil
	}
	var s *Schema
	var err error
	if w.opts.SchemaID > 0 {
		s, err = w.client.ByID(ctx, w.opts.SchemaID)
	} else {
		s, err = w.client.Latest(ctx, w.subject(channel))
	}
	if err != nil {
		return nil, err
	}
	if err := w.checkType(s); err != nil {
		return nil, err
	}
	c, err := s.Codec(ctx, w.opts.Message)
	if err != nil {
		return nil, fmt.Errorf("schema %d: %w", s.ID, err)
	}
	payload, err := c.Encode(body)
	if err != nil {
		return nil, fmt.Errorf("schema %d (%s): %w", s.ID, s.Type, err)
	}
	return Frame(s.ID, payload), nil
}

func (w *Wire) subject(channel string) string {
	if w.opts.Subject != "" {
		return w.opts.Subject
	}
	return channel + "-value"
}

// Decode turns a message in the wire format into JSON, with the schema its header names.
func (w *Wire) Decode(ctx context.Context, _ string, body []byte) ([]byte, error) {
	if len(body) == 0 {
		return body, nil
	}
	id, payload, err := Unframe(body)
	if err != nil {
		return nil, err
	}
	s, err := w.client.ByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := w.checkType(s); err != nil {
		return nil, err
	}
	c, err := s.Codec(ctx, w.opts.Message)
	if err != nil {
		return nil, fmt.Errorf("schema %d: %w", id, err)
	}
	out, err := c.Decode(payload)
	if err != nil {
		return nil, fmt.Errorf("schema %d (%s): %w", id, s.Type, err)
	}
	return out, nil
}

func (w *Wire) checkType(s *Schema) error {
	if w.opts.Format != "" && !strings.EqualFold(w.opts.Format, s.Type) {
		return fmt.Errorf("schema %d is %s, but the request says value.format %s", s.ID, s.Type, w.opts.Format)
	}
	return nil
}
