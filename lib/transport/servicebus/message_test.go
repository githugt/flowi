// SPDX-License-Identifier: Apache-2.0

package servicebus

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/messaging/azservicebus"

	"github.com/githugt/flowi/lib/transport"
)

func TestOutgoing_Given_every_binding_When_the_message_is_made_Then_the_body_headers_and_properties_are_set(t *testing.T) {
	// Arrange
	op := transport.Operation{Send: &transport.Message{Body: []byte(`{"id":1}`), Headers: []transport.Header{{Name: "tenant", Value: "acme"}}}}
	props := sendProperties{messageID: "m-1", sessionID: "s-1", subject: "order.placed", ttl: 90 * time.Second}

	// Act
	got := outgoing(op, props)

	// Assert
	if string(got.Body) != `{"id":1}` || got.MessageID == nil || *got.MessageID != "m-1" {
		t.Fatalf("body %q id %v", got.Body, got.MessageID)
	}
	if got.ApplicationProperties["tenant"] != "acme" {
		t.Errorf("application properties %v", got.ApplicationProperties)
	}
	if got.SessionID == nil || *got.SessionID != "s-1" || got.Subject == nil || *got.Subject != "order.placed" || got.TimeToLive == nil || *got.TimeToLive != 90*time.Second {
		t.Errorf("session %v subject %v ttl %v", got.SessionID, got.Subject, got.TimeToLive)
	}
}

func TestOutgoing_Given_no_options_When_the_message_is_made_Then_only_the_body_and_id_are_set(t *testing.T) {
	// Arrange
	op := transport.Operation{Send: &transport.Message{Body: []byte("x")}}

	// Act
	got := outgoing(op, sendProperties{messageID: "m-1"})

	// Assert
	if got.ApplicationProperties != nil || got.SessionID != nil || got.Subject != nil || got.TimeToLive != nil {
		t.Errorf("unset options must stay unset: %+v", got)
	}
}

func TestSentMessage_Given_a_send_When_recorded_Then_it_carries_the_message_id_and_leaves_the_request_alone(t *testing.T) {
	// Arrange
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	op := transport.Operation{Clock: func() time.Time { return at }, Send: &transport.Message{Body: []byte("x"), Headers: []transport.Header{{Name: "a", Value: "1"}}}}

	// Act
	got := sentMessage(op, sendProperties{messageID: "m-1"})

	// Assert
	if got.Direction != transport.DirectionSent || !got.At.Equal(at) || got.HeaderValue("message_id") != "m-1" || got.HeaderValue("a") != "1" {
		t.Fatalf("message %+v", got)
	}
	if len(op.Send.Headers) != 1 {
		t.Errorf("the request's own headers were changed: %v", op.Send.Headers)
	}
}

func TestReceived_Given_a_message_with_everything_set_When_read_Then_the_headers_come_in_a_fixed_order(t *testing.T) {
	// Arrange
	subject, session, corr, ctype := "order.paid", "s-1", "c-1", "application/json"
	enqueued := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m := &azservicebus.ReceivedMessage{
		MessageID: "m-1", Subject: &subject, SessionID: &session, CorrelationID: &corr, ContentType: &ctype,
		DeliveryCount: 2, EnqueuedTime: &enqueued, Body: []byte("body"),
		ApplicationProperties: map[string]any{"b": 2, "a": "one"},
	}

	// Act
	got := received(m, enqueued)

	// Assert
	var names []string
	for _, h := range got.Headers {
		names = append(names, h.Name+"="+h.Value)
	}
	want := []string{"message_id=m-1", "subject=order.paid", "session_id=s-1", "correlation_id=c-1", "content_type=application/json",
		"delivery_count=2", "enqueued_time=2026-01-02T03:04:05Z", "a=one", "b=2"}
	if !slices.Equal(names, want) {
		t.Errorf("headers %v, want %v", names, want)
	}
	if string(got.Body) != "body" || got.Direction != transport.DirectionReceived || got.Type != "order.paid" {
		t.Errorf("message %+v", got)
	}
}

func TestReceived_Given_a_bare_message_When_read_Then_only_its_id_is_a_header(t *testing.T) {
	// Act
	got := received(&azservicebus.ReceivedMessage{MessageID: "m-1"}, time.Time{})

	// Assert
	if len(got.Headers) != 1 || got.Headers[0].Name != "message_id" || got.Type != "" {
		t.Errorf("message %+v", got)
	}
}

func TestRun_Given_a_binding_that_cannot_work_When_run_Then_it_is_refused_before_any_connection(t *testing.T) {
	// Arrange
	tests := []struct {
		name    string
		binding map[string]string
		want    string
	}{
		{name: "ttl", binding: map[string]string{"ttl": "soon"}, want: "ttl"},
		{name: "read_mode", binding: map[string]string{"read": "consume"}, want: "peek or lock"},
		{name: "auth_mode", binding: map[string]string{"auth": "magic"}, want: "explicit"},
		{name: "explicit_without_a_string", binding: map[string]string{"auth": "explicit"}, want: "connection_string"},
		{name: "explicit_with_a_wrong_string", binding: map[string]string{"auth": "explicit", "connection_string": "SharedAccessKey=top-s3cret-value"}, want: "connection_string"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op := transport.Operation{Server: "myns.servicebus.windows.net", Channel: "orders", Binding: tt.binding, Send: &transport.Message{Body: []byte("x")}}

			_, err := New().Run(t.Context(), op)

			if err == nil || !strings.Contains(err.Error(), tt.want) || strings.Contains(err.Error(), "s3cret") {
				t.Fatalf("err %v, want one naming %q that does not echo the secret", err, tt.want)
			}
		})
	}
}

func TestRun_Given_a_server_that_is_not_a_namespace_When_run_with_default_auth_Then_it_says_what_a_server_looks_like(t *testing.T) {
	// Arrange
	op := transport.Operation{Server: "https://myns.servicebus.windows.net", Channel: "orders", Send: &transport.Message{Body: []byte("x")}}

	// Act
	_, err := New().Run(t.Context(), op)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "sb://<namespace>") {
		t.Fatalf("err %v", err)
	}
}

func TestRun_Given_a_malformed_channel_When_sending_or_receiving_Then_it_is_refused_without_the_connection_string_in_the_error(t *testing.T) {
	// Arrange
	const key = "top-s3cret-key"
	binding := map[string]string{"auth": "explicit", "connection_string": "Endpoint=sb://127.0.0.1;SharedAccessKeyName=n;SharedAccessKey=" + key}
	send := transport.Operation{Server: "ns", Channel: "a/b/c", Binding: binding, Send: &transport.Message{Body: []byte("x")}}
	receive := transport.Operation{Server: "ns", Channel: "", Binding: binding, Receive: &transport.Receive{Timeout: time.Second}}

	// Act
	_, sendErr := New().Run(t.Context(), send)
	_, receiveErr := New().Run(t.Context(), receive)

	// Assert
	for name, err := range map[string]error{"send": sendErr, "receive": receiveErr} {
		if err == nil || !strings.Contains(err.Error(), "must be a queue") || strings.Contains(err.Error(), key) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestRun_Given_a_run_that_is_already_cancelled_When_sending_Then_it_stops_with_the_cancellation_and_leaks_no_key(t *testing.T) {
	// Arrange
	const key = "top-s3cret-key"
	op := transport.Operation{
		Server: "ns", Channel: "orders", Send: &transport.Message{Body: []byte("x")},
		Binding: map[string]string{"auth": "explicit", "connection_string": "Endpoint=sb://127.0.0.1;SharedAccessKeyName=n;SharedAccessKey=" + key},
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	// Act
	res, err := New().Run(ctx, op)

	// Assert
	if !errors.Is(err, context.Canceled) || res.Sent != nil {
		t.Fatalf("err %v sent %+v", err, res.Sent)
	}
	if strings.Contains(err.Error(), key) {
		t.Errorf("the key leaked: %v", err)
	}
}
