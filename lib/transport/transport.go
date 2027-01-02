// SPDX-License-Identifier: Apache-2.0

package transport

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/internal/netwatch"
	"github.com/githugt/flowi/lib/model"
)

// Header is one message header (or connection header), kept in order.
type Header struct {
	Name, Value string
	// Carried marks, on a received message, a header its sender set (a header, attribute or application property),
	// apart from the ones the transport adds to describe the message (its topic, id, delivery count).
	Carried bool
}

// Message directions: Message.Direction is one of these.
const (
	DirectionSent     = "sent"
	DirectionReceived = "received"
)

// Message is one message, sent or received. Fields a protocol has no word for
// stay zero.
type Message struct {
	Direction string // DirectionSent or DirectionReceived
	At        time.Time
	Headers   []Header
	Body      []byte
	// Type is the protocol's own name for what kind of message this is, when it has one: an SSE event name
	// ("message" when the event has none), a WebSocket frame kind ("text" or "binary"), a gRPC message's full name.
	// Empty when the protocol says nothing of the kind. It is not what the body looks like (the body decides that).
	Type string
	// Channel, on a message sent over a Session, is where to send it; empty
	// means the channel the connection was opened on.
	Channel   string
	Key       string // Kafka key
	Partition int32  // Kafka partition
	Offset    int64  // Kafka offset
	Sequence  uint64 // JetStream stream sequence
}

// Receive says what to wait for. Zero Count means 1, zero Timeout 30s. A negative Count (ReceiveAll) keeps every
// message that arrives until the timeout, which then ends the receive without an error: "listen for this long".
type Receive struct {
	Count   int
	Timeout time.Duration
	// NoTimeout, with a negative Count, listens with no timeout: only the context ending (the send being stopped)
	// ends the receive, and it ends it without an error, with the messages kept so far.
	NoTimeout bool
	// Match, when set, decides whether a message counts; a message that does
	// not match is dropped. An error stops the receive.
	Match func(Message) (bool, error)
	// MaxBytes, when positive, stops the receive once the bodies it kept add
	// up to more than this.
	MaxBytes int64
	// OnMessage, when set, is called with each message kept, as it is kept
	// (so a caller can show progress while Count is still being waited for).
	// It runs on the goroutine that called Wait and must return quickly.
	OnMessage func(Message)
	// OnKept, when set, is called after OnMessage with each message kept. An
	// error stops the receive: Wait returns the messages kept so far, this one
	// included, and the error. It is how a hook can stop a run at the first
	// message that fails its check. It runs on the goroutine that called Wait.
	OnKept func(Message) error
	// Confirm, when set, is asked once, when the receive has ended and before the source is told that any message was
	// consumed, with the messages kept. It answers one for one which of them to acknowledge (delete, complete, commit);
	// the others, and every message the receive did not keep, are left on the source. It may take a long time. A
	// transport whose source holds nothing to acknowledge (a WebSocket, a pub/sub channel) never calls it.
	Confirm func(kept []Message) []bool
}

// Acknowledge asks Confirm which of the kept messages to acknowledge, and answers one for one: all of them without a
// Confirm, and none it says nothing about.
func (r Receive) Acknowledge(kept []Message) []bool {
	out := make([]bool, len(kept))
	if r.Confirm == nil {
		for i := range out {
			out[i] = true
		}
		return out
	}
	if len(kept) > 0 {
		copy(out, r.Confirm(kept))
	}
	return out
}

// Operation is one run: where to go and what to do there.
type Operation struct {
	Server  string
	Channel string
	Send    *Message
	Receive *Receive
	// Headers are connection headers (the WebSocket handshake, the SSE
	// request); message headers are Send.Headers.
	Headers []Header
	// Binding holds the protocol's options by name.
	Binding map[string]string
	TLS     *tls.Config
	Clock   func() time.Time // nil → time.Now
	// Root is the collection folder a file named by a binding (Pub/Sub's credentials_json) is read from; "" reads
	// a path as written. AllowOutsideRoot (the personal setting files.allow_outside_collection) lets such a file
	// live outside Root.
	Root             string
	AllowOutsideRoot bool
	// Codec, when set, converts message bodies between what the request shows and what is on the wire: a Kafka
	// request with a Schema Registry schema shows JSON and sends Avro or Protobuf. Only the Kafka transport uses it.
	Codec BodyCodec
	// Watch, when set, notes the address the run connected to and what its TLS handshake agreed on. A transport dials
	// through it (Watch.DialContext) and takes its TLS settings from Operation.TLS, which the caller has wrapped; one
	// that cannot (a cloud SDK) leaves it empty and the run simply has nothing noted.
	Watch *netwatch.Watch
}

// BodyCodec converts the body of a message. Encode takes the body as the request has it and returns what goes on the
// wire; Decode does the reverse for a message received. Both may call out (a registry lookup), so they take the
// context of the run.
type BodyCodec interface {
	Encode(ctx context.Context, channel string, body []byte) ([]byte, error)
	Decode(ctx context.Context, channel string, body []byte) ([]byte, error)
}

// CodecError is a failure of a BodyCodec: the body did not fit its schema, or the schema could not be had.
type CodecError struct{ Err error }

func (e *CodecError) Error() string { return e.Err.Error() }
func (e *CodecError) Unwrap() error { return e.Err }

// Result is what a run did. It is also returned with ErrTimeout and ErrTooLarge,
// holding what was collected before the receive stopped.
type Result struct {
	Sent     *Message
	Received []Message
	// Ended is set when the server finished the stream itself (a "complete" message, a normal close) before the receive
	// was satisfied, so Received holds fewer messages than were asked for.
	Ended   bool
	Connect time.Duration
	Total   time.Duration
}

// Transport runs operations for one protocol. Run must return promptly when
// ctx ends and leave no goroutine behind.
type Transport interface {
	Run(ctx context.Context, op Operation) (Result, error)
}

// Prober is a Transport that can check a connection without sending or receiving anything: it connects, signs in
// with the operation's credentials and disconnects. Send and Receive of the operation are ignored. Probe must return
// promptly when ctx ends. Transports that cannot do this safely do not implement it (a queue service has no
// connection to make apart from a call that would also take a message).
type Prober interface {
	Probe(ctx context.Context, op Operation) error
}

// ErrNoProbe means the transport has no connection test.
var ErrNoProbe = errors.New("this protocol has no connection test")

// Probe checks the connection of op with tr, or says ErrNoProbe.
func Probe(ctx context.Context, tr Transport, op Operation) error {
	p, ok := tr.(Prober)
	if !ok {
		return ErrNoProbe
	}
	op.Send, op.Receive = nil, nil
	return p.Probe(ctx, op)
}

var (
	// ErrTimeout means the receive timed out before enough messages arrived.
	ErrTimeout = errors.New("receive timed out")
	// ErrTooLarge means the messages kept exceeded Receive.MaxBytes.
	ErrTooLarge = errors.New("received messages exceed the size limit")
)

// Registry looks transports up by protocol name.
type Registry map[string]Transport

// Lookup returns the transport for a protocol.
func (r Registry) Lookup(protocol string) (Transport, bool) {
	t, ok := r[protocol]
	return t, ok
}

// ReceiveAll is the Count of a receive that keeps every message until its timeout.
const ReceiveAll = -1

// Defaults for a receive with no count or timeout.
const (
	DefaultCount   = 1
	DefaultTimeout = 30 * time.Second
)

// Untimed reports whether r listens until it is stopped: it keeps everything and has no timeout.
func (r Receive) Untimed() bool { return r.Count < 0 && r.NoTimeout }

// Normalized returns r with its defaults filled in.
func (r Receive) Normalized() Receive {
	if r.Count == 0 {
		r.Count = DefaultCount
	}
	if r.Timeout <= 0 {
		r.Timeout = DefaultTimeout
	}
	return r
}

// Now is the operation's clock.
func (op Operation) Now() time.Time {
	if op.Clock != nil {
		return op.Clock()
	}
	return time.Now()
}

// HeaderValue returns the value of the first message header called name (an exact match), or "".
func (m Message) HeaderValue(name string) string {
	for _, h := range m.Headers {
		if h.Name == name {
			return h.Value
		}
	}
	return ""
}

// HeaderValue returns the value of the first connection header called name
// (case-insensitive).
func (op Operation) HeaderValue(name string) string {
	for _, h := range op.Headers {
		if strings.EqualFold(h.Name, name) {
			return h.Value
		}
	}
	return ""
}

// JoinURL puts a channel after a server URL: "wss://h" and "events" give
// "wss://h/events"; an empty channel leaves the server alone.
func JoinURL(server, channel string) string { return model.JoinURL(server, channel) }

// IsText reports whether a body should be sent as a text frame.
func IsText(b []byte) bool { return utf8.Valid(b) }

// Wait collects messages from in until the receive is satisfied, the timeout
// passes, fail reports an error, or ctx ends. The result is the messages
// kept; with ErrTimeout or ErrTooLarge it is the partial list. in must be
// fed by a goroutine the caller stops after Wait returns.
func Wait(ctx context.Context, r Receive, in <-chan Message, fail <-chan error) ([]Message, error) {
	return Collect(ctx, r, func(ctx context.Context) (Message, error) {
		select {
		case <-ctx.Done():
			return Message{}, context.Cause(ctx)
		case err := <-fail:
			return Message{}, err
		case m := <-in:
			return m, nil
		}
	})
}

// Collect keeps what next hands over until r is satisfied. next is called only while r wants another message, with a
// context that ends at r's timeout; it blocks for the next and returns the error that ends the receive (the context's
// cause, a lost connection).
func Collect(ctx context.Context, r Receive, next func(context.Context) (Message, error)) ([]Message, error) {
	r = r.Normalized()
	all := r.Count < 0
	untimed := r.Untimed()
	if !untimed {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, r.Timeout, ErrTimeout)
		defer cancel()
	}
	var kept []Message
	var size int64
	for all || len(kept) < r.Count {
		m, err := next(ctx)
		if err != nil {
			if all && errors.Is(err, ErrTimeout) {
				return kept, nil // listening for the whole time: the time passing is how it ends
			}
			if untimed && errors.Is(err, context.Canceled) {
				return kept, nil // listening until stopped: the stop is how it ends
			}
			return kept, err
		}
		ok, err := matches(r, m)
		if err != nil {
			return kept, fmt.Errorf("matching a message: %w", err)
		}
		if !ok {
			continue
		}
		kept = append(kept, m)
		if r.OnMessage != nil {
			r.OnMessage(m)
		}
		if r.OnKept != nil {
			if err := r.OnKept(m); err != nil {
				return kept, err
			}
		}
		size += int64(len(m.Body))
		if r.MaxBytes > 0 && size > r.MaxBytes {
			return kept, ErrTooLarge
		}
	}
	return kept, nil
}

func matches(r Receive, m Message) (bool, error) {
	if r.Match == nil {
		return true, nil
	}
	return r.Match(m)
}
