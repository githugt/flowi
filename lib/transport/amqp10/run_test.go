// SPDX-License-Identifier: Apache-2.0

package amqp10

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
)

func opOf(b *fakeBroker, channel string, binding map[string]string) transport.Operation {
	return transport.Operation{Server: b.url(), Channel: channel, Binding: binding}
}

func headerOf(m transport.Message, name string) string {
	for _, h := range m.Headers {
		if h.Name == name {
			return h.Value
		}
	}
	return ""
}

func bodiesOf(ms []transport.Message) []string {
	var out []string
	for _, m := range ms {
		out = append(out, string(m.Body))
	}
	return out
}

func TestRun_Given_a_message_to_send_When_the_broker_accepts_Then_it_is_sent_with_its_properties(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	o := opOf(broker, "jobs", map[string]string{"subject": "run", "content_type": "text/plain", "durable": "true", "ttl": "2500"})
	o.Send = &transport.Message{Body: []byte("do it"), Headers: []transport.Header{{Name: "trace", Value: "t-1"}}}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if res.Sent == nil || string(res.Sent.Body) != "do it" || res.Sent.Direction != transport.DirectionSent {
		t.Fatalf("sent %+v", res.Sent)
	}
	got, _ := broker.stats()
	if len(got) != 1 {
		t.Fatalf("the broker was sent %d messages", len(got))
	}
	m := got[0]
	if string(m.body) != "do it" || m.subject != "run" || m.contentType != "text/plain" || !m.durable || m.ttl != 2500 || m.props["trace"] != "t-1" || !strings.HasPrefix(m.messageID, "flowi-") {
		t.Errorf("the broker saw %+v", m)
	}
}

func TestRun_Given_a_queue_with_a_message_When_receiving_Then_the_message_comes_with_its_headers_and_is_accepted(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.seed("orders", fakeMsg{body: []byte(`{"id":1}`), messageID: "m-7", subject: "order.placed", contentType: "application/json",
		props: map[string]string{"tenant": "acme"}})
	o := opOf(broker, "orders", nil)
	o.Receive = &transport.Receive{Timeout: 5 * time.Second}

	// Act
	res, err := New().Run(t.Context(), o)
	broker.waitClosed(t)

	// Assert
	if err != nil || len(res.Received) != 1 {
		t.Fatalf("err %v received %v", err, bodiesOf(res.Received))
	}
	m := res.Received[0]
	if string(m.Body) != `{"id":1}` || m.Direction != transport.DirectionReceived {
		t.Errorf("message %+v", m)
	}
	for name, want := range map[string]string{"message-id": "m-7", "subject": "order.placed", "content-type": "application/json", "tenant": "acme"} {
		if got := headerOf(m, name); got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
	if _, accepted := broker.stats(); accepted != 1 || len(broker.queueBodies("orders")) != 0 {
		t.Errorf("accepted %d, queue %v: a message that was kept is consumed", accepted, broker.queueBodies("orders"))
	}
}

func TestRun_Given_a_send_and_a_receive_on_one_address_When_run_Then_its_own_message_is_skipped_and_the_reply_returned(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.reply = &fakeMsg{body: []byte("reply"), messageID: "svc-1"}
	o := opOf(broker, "rpc", nil)
	o.Send = &transport.Message{Body: []byte("request")}
	o.Receive = &transport.Receive{Timeout: 5 * time.Second}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got := bodiesOf(res.Received); !slices.Equal(got, []string{"reply"}) {
		t.Fatalf("received %v: the run's own message must not count as the reply", got)
	}
	if res.Sent == nil || string(res.Sent.Body) != "request" {
		t.Errorf("sent %+v", res.Sent)
	}
}

func TestRun_Given_a_filter_When_receiving_Then_only_the_messages_it_accepts_count(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.seed("q", fakeMsg{body: []byte("noise")})
	broker.seed("q", fakeMsg{body: []byte("signal")})
	o := opOf(broker, "q", nil)
	o.Receive = &transport.Receive{Timeout: 5 * time.Second, Match: func(m transport.Message) (bool, error) { return string(m.Body) == "signal", nil }}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil || !slices.Equal(bodiesOf(res.Received), []string{"signal"}) {
		t.Fatalf("err %v received %v", err, bodiesOf(res.Received))
	}
}

func TestRun_Given_an_empty_queue_When_nothing_arrives_Then_it_times_out_with_no_messages(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	o := opOf(broker, "quiet", nil)
	o.Receive = &transport.Receive{Timeout: 50 * time.Millisecond}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if !errors.Is(err, transport.ErrTimeout) || len(res.Received) != 0 {
		t.Fatalf("err %v received %v", err, bodiesOf(res.Received))
	}
}

func TestRun_Given_a_run_that_is_cancelled_When_waiting_Then_it_returns_the_cancellation(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	o := opOf(broker, "quiet", nil)
	o.Receive = &transport.Receive{Timeout: time.Minute}
	ctx, cancel := context.WithCancel(t.Context())
	time.AfterFunc(50*time.Millisecond, cancel)

	// Act
	_, err := New().Run(ctx, o)

	// Assert
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err %v", err)
	}
}

func TestRun_Given_a_broker_that_rejects_the_message_When_sending_Then_the_send_fails_with_the_reason(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.reject = true
	o := opOf(broker, "jobs", nil)
	o.Send = &transport.Message{Body: []byte("x")}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "sending to jobs") || res.Sent != nil {
		t.Fatalf("err %v sent %+v", err, res.Sent)
	}
}

func TestRun_Given_an_address_the_broker_refuses_When_sending_and_receiving_Then_the_error_names_the_address(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.refuse = "forbidden"
	send := opOf(broker, "forbidden", nil)
	send.Send = &transport.Message{Body: []byte("x")}
	receive := opOf(broker, "forbidden", nil)
	receive.Receive = &transport.Receive{Timeout: time.Second}

	// Act
	_, sendErr := New().Run(t.Context(), send)
	_, receiveErr := New().Run(t.Context(), receive)

	// Assert
	for name, err := range map[string]error{"send": sendErr, "receive": receiveErr} {
		if err == nil || !strings.Contains(err.Error(), "forbidden") || !strings.Contains(err.Error(), "not-found") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestRun_Given_the_wrong_password_When_run_Then_it_fails_and_the_password_is_not_in_the_error(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.user, broker.pass = "ada", "right-pw-1234567"
	o := opOf(broker, "jobs", map[string]string{"username": "ada", "password": "wrong-pw-1234567"})
	o.Send = &transport.Message{Body: []byte("x")}

	// Act
	_, err := New().Run(t.Context(), o)

	// Assert
	if err == nil {
		t.Fatal("a broker that refuses the sign-in must fail the run")
	}
	if strings.Contains(err.Error(), "wrong-pw-1234567") || strings.Contains(err.Error(), "right-pw-1234567") {
		t.Fatalf("the password leaked: %v", err)
	}
	if got, _ := broker.stats(); len(got) != 0 {
		t.Errorf("nothing may be sent after a refused sign-in, broker saw %d", len(got))
	}
}

func TestRun_Given_the_right_password_in_the_server_url_When_run_Then_it_signs_in_with_SASL_PLAIN(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.user, broker.pass = "ada", "pw-1234567"
	o := transport.Operation{Server: "amqp://ada:pw-1234567@" + broker.addr, Channel: "jobs", Send: &transport.Message{Body: []byte("x")}}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil || res.Sent == nil {
		t.Fatalf("err %v sent %+v", err, res.Sent)
	}
}

func TestRun_Given_nothing_listening_When_run_Then_the_error_says_where_and_hides_the_password(t *testing.T) {
	// Arrange
	ln, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close() // the port is free again: nothing answers there
	o := transport.Operation{Server: "amqp://ada:pw-1234567@" + addr, Channel: "jobs", Send: &transport.Message{Body: []byte("x")}}

	// Act
	_, err = New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "connecting to amqp://"+addr) || strings.Contains(err.Error(), "pw-1234567") {
		t.Fatalf("err %v", err)
	}
}

func TestRun_Given_a_bad_binding_When_run_Then_it_is_refused_before_connecting(t *testing.T) {
	// Arrange
	tests := []struct {
		name    string
		binding map[string]string
		channel string
		want    string
	}{
		{name: "durable", binding: map[string]string{"durable": "maybe"}, channel: "q", want: "durable"},
		{name: "ttl", binding: map[string]string{"ttl": "soon"}, channel: "q", want: "ttl"},
		{name: "no_address", channel: "", want: "needs a channel"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := transport.Operation{Server: "amqp://127.0.0.1:1", Channel: tt.channel, Binding: tt.binding, Send: &transport.Message{}}

			_, err := New().Run(t.Context(), o)

			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("err %v", err)
			}
		})
	}
}
