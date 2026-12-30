// SPDX-License-Identifier: Apache-2.0

package amqp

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

func op(b *fakeBroker, channel string, binding map[string]string) transport.Operation {
	return transport.Operation{Server: b.url(), Channel: channel, Binding: binding}
}

func header(m transport.Message, name string) string {
	for _, h := range m.Headers {
		if h.Name == name {
			return h.Value
		}
	}
	return ""
}

func bodies(ms []transport.Message) []string {
	var out []string
	for _, m := range ms {
		out = append(out, string(m.Body))
	}
	return out
}

func TestRun_Given_a_message_for_the_default_exchange_When_the_broker_confirms_Then_it_is_sent_and_waits_in_the_queue(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "jobs")
	o := op(broker, "jobs", nil)
	o.Send = &transport.Message{Body: []byte("run it"), Headers: []transport.Header{{Name: "trace", Value: "t-1"}}}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if res.Sent == nil || res.Sent.Direction != transport.DirectionSent || string(res.Sent.Body) != "run it" {
		t.Fatalf("sent %+v", res.Sent)
	}
	if got := broker.queueBodies("jobs"); !slices.Equal(got, []string{"run it"}) {
		t.Fatalf("queue holds %v", got)
	}
	published, _, _ := broker.stats()
	if len(published) != 1 || published[0].headers["trace"] != "t-1" || !strings.HasPrefix(published[0].messageID, "flowi-") {
		t.Fatalf("the broker saw %+v", published)
	}
}

func TestRun_Given_a_queue_with_a_message_When_receiving_Then_the_message_comes_with_its_headers_and_is_acknowledged(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "orders")
	broker.seed("orders", fakeMsg{body: []byte(`{"id":1}`), messageID: "m-7", contentType: "application/json", typ: "order.placed",
		headers: map[string]string{"tenant": "acme"}})
	o := op(broker, "orders", map[string]string{"queue": "orders"})
	o.Receive = &transport.Receive{Timeout: 5 * time.Second}

	// Act
	res, err := New().Run(t.Context(), o)
	broker.waitClosed(t)

	// Assert
	if err != nil || len(res.Received) != 1 {
		t.Fatalf("err %v received %v", err, bodies(res.Received))
	}
	m := res.Received[0]
	if string(m.Body) != `{"id":1}` || m.Direction != transport.DirectionReceived || m.Type != "order.placed" {
		t.Errorf("message %+v", m)
	}
	for name, want := range map[string]string{"routing_key": "orders", "message_id": "m-7", "content_type": "application/json", "tenant": "acme"} {
		if got := header(m, name); got != want {
			t.Errorf("header %s = %q, want %q", name, got, want)
		}
	}
	_, acks, _ := broker.stats()
	if acks != 1 || len(broker.queueBodies("orders")) != 0 {
		t.Errorf("acks %d, queue %v: a message that was kept is consumed", acks, broker.queueBodies("orders"))
	}
}

func TestRun_Given_an_exchange_When_sending_and_receiving_Then_its_own_message_is_skipped_and_the_reply_is_returned(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	broker.reply = &fakeMsg{body: []byte("reply"), messageID: "svc-1"}
	o := op(broker, "orders.placed", map[string]string{"exchange": "events"})
	o.Send = &transport.Message{Body: []byte("request")}
	o.Receive = &transport.Receive{Timeout: 5 * time.Second}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got := bodies(res.Received); !slices.Equal(got, []string{"reply"}) {
		t.Fatalf("received %v: the run's own message must not count as the reply", got)
	}
	if res.Received[0].Type != "orders.placed" || header(res.Received[0], "exchange") != "events" {
		t.Errorf("message %+v", res.Received[0])
	}
	if res.Sent == nil || string(res.Sent.Body) != "request" {
		t.Errorf("sent %+v", res.Sent)
	}
}

func TestRun_Given_a_filter_When_receiving_Then_only_the_messages_it_accepts_count(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "q")
	broker.seed("q", fakeMsg{body: []byte("noise")})
	broker.seed("q", fakeMsg{body: []byte("signal")})
	o := op(broker, "q", map[string]string{"queue": "q"})
	o.Receive = &transport.Receive{Timeout: 5 * time.Second, Match: func(m transport.Message) (bool, error) { return string(m.Body) == "signal", nil }}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err != nil || !slices.Equal(bodies(res.Received), []string{"signal"}) {
		t.Fatalf("err %v received %v", err, bodies(res.Received))
	}
}

func TestRun_Given_more_messages_than_asked_for_When_receiving_Then_the_rest_stay_in_the_queue(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "q")
	for _, b := range []string{"one", "two", "three"} {
		broker.seed("q", fakeMsg{body: []byte(b)})
	}
	o := op(broker, "q", map[string]string{"queue": "q"})
	o.Receive = &transport.Receive{Count: 2, Timeout: 5 * time.Second}

	// Act
	res, err := New().Run(t.Context(), o)
	broker.waitClosed(t)

	// Assert
	if err != nil || !slices.Equal(bodies(res.Received), []string{"one", "two"}) {
		t.Fatalf("err %v received %v", err, bodies(res.Received))
	}
	if left := broker.queueBodies("q"); !slices.Equal(left, []string{"three"}) {
		t.Errorf("queue holds %v: only the messages that were kept are consumed", left)
	}
}

func TestRun_Given_an_empty_queue_When_nothing_arrives_Then_it_times_out_with_no_messages(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "quiet")
	o := op(broker, "quiet", map[string]string{"queue": "quiet"})
	o.Receive = &transport.Receive{Timeout: 50 * time.Millisecond}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if !errors.Is(err, transport.ErrTimeout) || len(res.Received) != 0 {
		t.Fatalf("err %v received %v", err, bodies(res.Received))
	}
}

func TestRun_Given_a_run_that_is_cancelled_When_waiting_Then_it_returns_the_cancellation(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "quiet")
	o := op(broker, "quiet", map[string]string{"queue": "quiet"})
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

func TestRun_Given_a_queue_the_broker_does_not_have_When_receiving_Then_the_error_names_the_queue(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t)
	o := op(broker, "missing", map[string]string{"queue": "missing"})
	o.Receive = &transport.Receive{Timeout: time.Second}

	// Act
	_, err := New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "queue missing") || !strings.Contains(err.Error(), "NOT_FOUND") {
		t.Fatalf("err %v", err)
	}
}

func TestRun_Given_a_broker_that_refuses_the_message_When_publishing_Then_the_send_fails(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "jobs")
	broker.nackAll = true
	o := op(broker, "jobs", nil)
	o.Send = &transport.Message{Body: []byte("x")}

	// Act
	res, err := New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "did not accept") || res.Sent != nil {
		t.Fatalf("err %v sent %+v", err, res.Sent)
	}
}

func TestRun_Given_receiving_with_no_queue_or_exchange_When_run_Then_it_is_refused_before_connecting(t *testing.T) {
	// Arrange
	o := transport.Operation{Server: "amqp://127.0.0.1:1/", Channel: "k", Receive: &transport.Receive{Timeout: time.Second}}

	// Act
	_, err := New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "binding named queue") {
		t.Fatalf("err %v: it must say what the binding lacks, not that the connection failed", err)
	}
}

func TestRun_Given_the_wrong_password_When_run_Then_it_fails_and_the_password_is_not_in_the_error(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "jobs")
	broker.user, broker.pass = "ada", "right-pw-1234567"
	o := op(broker, "jobs", map[string]string{"username": "ada", "password": "wrong-pw-1234567"})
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
	if published, _, _ := broker.stats(); len(published) != 0 {
		t.Errorf("nothing may be published after a refused sign-in, saw %d", len(published))
	}
}

func TestRun_Given_the_right_password_in_the_server_url_When_run_Then_it_signs_in(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "jobs")
	broker.user, broker.pass = "ada", "pw-1234567"
	o := transport.Operation{Server: "amqp://ada:pw-1234567@" + broker.addr + "/", Channel: "jobs", Send: &transport.Message{Body: []byte("x")}}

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
	o := transport.Operation{Server: "amqp://ada:pw-1234567@" + addr + "/", Channel: "jobs", Send: &transport.Message{Body: []byte("x")}}

	// Act
	_, err = New().Run(t.Context(), o)

	// Assert
	if err == nil || !strings.Contains(err.Error(), "connecting to") || strings.Contains(err.Error(), "pw-1234567") {
		t.Fatalf("err %v", err)
	}
}

func TestProbe_Given_good_and_bad_credentials_When_probed_Then_it_signs_in_without_publishing(t *testing.T) {
	// Arrange
	broker := startFakeBroker(t, "jobs")
	broker.user, broker.pass = "ada", "pw-1234567"
	withSend := func(binding map[string]string) transport.Operation {
		o := op(broker, "jobs", binding)
		o.Send = &transport.Message{Body: []byte("must not be published")}
		return o
	}

	// Act
	good := transport.Probe(t.Context(), New(), withSend(map[string]string{"username": "ada", "password": "pw-1234567"}))
	bad := transport.Probe(t.Context(), New(), withSend(map[string]string{"username": "ada", "password": "nope-1234567"}))

	// Assert
	if good != nil || bad == nil {
		t.Fatalf("good %v, bad %v", good, bad)
	}
	if published, _, _ := broker.stats(); len(published) != 0 {
		t.Errorf("a probe published %d messages", len(published))
	}
}

func TestRun_Given_a_server_that_is_not_amqp_When_run_Then_the_scheme_is_refused(t *testing.T) {
	// Act
	_, err := New().Run(t.Context(), transport.Operation{Server: "mqtt://h", Channel: "k", Send: &transport.Message{}})

	// Assert
	if err == nil || !strings.Contains(err.Error(), "scheme") {
		t.Fatalf("err %v", err)
	}
}
