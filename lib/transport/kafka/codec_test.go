// SPDX-License-Identifier: Apache-2.0

package kafka

import (
	"context"
	"errors"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/githugt/flowi/lib/transport"
)

type upperCodec struct{}

func (upperCodec) Encode(_ context.Context, _ string, b []byte) ([]byte, error) { return b, nil }
func (upperCodec) Decode(_ context.Context, _ string, b []byte) ([]byte, error) {
	if string(b) == "bad" {
		return nil, errors.New("no schema")
	}
	return []byte("decoded:" + string(b)), nil
}

func TestPoller_decoded_should_run_the_body_through_the_codec_and_name_the_record_on_failure(t *testing.T) {
	p := &poller{codec: upperCodec{}}
	ok := &kgo.Record{Topic: "t", Value: []byte("x")}
	bad := &kgo.Record{Topic: "t", Partition: 2, Offset: 9, Value: []byte("bad")}

	m, err := p.decoded(context.Background(), ok)
	_, failed := p.decoded(context.Background(), bad)

	var ce *transport.CodecError
	if err != nil || string(m.Body) != "decoded:x" || !errors.As(failed, &ce) {
		t.Fatalf("got %q, %v, %v", m.Body, err, failed)
	}
	if want := "reading the message at t partition 2 offset 9: no schema"; failed.Error() != want {
		t.Fatalf("got %q, want %q", failed, want)
	}
}

func TestPoller_decoded_should_leave_the_body_alone_without_a_codec(t *testing.T) {
	m, err := (&poller{}).decoded(context.Background(), &kgo.Record{Topic: "t", Value: []byte("x")})

	if err != nil || string(m.Body) != "x" {
		t.Fatalf("got %q, %v", m.Body, err)
	}
}
