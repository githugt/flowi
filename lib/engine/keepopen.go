// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

// Kept is a connection opened from a request and kept open until Close: the person sends over it and reads what
// arrives, as often as they like, instead of one send and a fixed count of messages.
type Kept struct {
	// Session is the connection: Send puts a message on it, Receive takes what arrived.
	Session transport.Session
	// Protocol is the request's protocol ("ws", "sse", ...), and Target where it connected, with secrets masked.
	Protocol, Target string
	// Prefill is the message the request itself would send, rendered, "" when it has none: the composer starts with it.
	Prefill string
	// CanSend says whether the protocol sends at all (an event stream only receives).
	CanSend bool
	x       *execution

	sent    SentRequest
	opened  time.Time
	mu      sync.Mutex // guards what follows: the reader notes received messages while the person sends
	log     []RecordMessage
	dropped int
	done    bool
}

// keptLogMax is how many messages a kept connection holds for its record: the newest, the older ones are counted.
const keptLogMax = 1000

// keptBodyMax is how much of one message's body the record keeps.
const keptBodyMax = 64 << 10

// Note adds a message sent or received over the connection to what its record will say. Safe to call from the
// goroutine that reads and the one that sends.
func (k *Kept) Note(m transport.Message) {
	if len(m.Body) > keptBodyMax {
		full := len(m.Body)
		m.Body = m.Body[:keptBodyMax]
		rm := recordMessage(m)
		rm.Body.Size = int64(full) // the record says how long it was, and holds the start of it
		k.add(rm)
		return
	}
	k.add(recordMessage(m))
}

func (k *Kept) add(rm RecordMessage) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.done {
		return
	}
	k.log = append(k.log, rm)
	if over := len(k.log) - keptLogMax; over > 0 {
		k.log = append([]RecordMessage(nil), k.log[over:]...)
		k.dropped += over
	}
}

// Finish ends the record of the connection: what was sent and received over it becomes the request's latest saved
// response (as the save setting says) and is returned, for the session's history. cause is why it ended, nil when the
// person closed it. A connection that carried no message has nothing to record and returns nil. Calling it again
// returns nil. It does not close the connection.
func (k *Kept) Finish(cause error) (*Record, error) {
	k.mu.Lock()
	if k.done || len(k.log) == 0 {
		k.done = true
		k.mu.Unlock()
		return nil, nil
	}
	k.done = true
	msgs := k.log
	k.mu.Unlock()

	x := k.x
	if x == nil { // a Kept made by hand, with no request behind it: the messages are returned and nothing is saved
		return &Record{Kind: KindAsync, Proto: k.Protocol, Outcome: outcomeOf(cause), Messages: msgs, Body: headlineBody(msgs)}, nil
	}
	now := x.r.deps.Clock()
	rec := &Record{
		ID: x.r.deps.NewID(), RunID: x.r.runID, CollectionID: x.c.collection.Manifest.ID, RequestID: x.c.request.ID,
		RequestPath: x.c.request.Path, Version: x.version.Label, VersionSource: x.source, At: k.opened,
		Request: k.sent, Kind: KindAsync, Proto: k.Protocol, Outcome: outcomeOf(cause), Overlay: x.c.overlayName(),
		Timings:  Timings{Total: now.Sub(k.opened)},
		Attempts: []AttemptRecord{{Duration: now.Sub(k.opened)}},
		Messages: msgs,
	}
	if cause != nil {
		rec.Attempts[0].Error = x.r.secrets.String(cause.Error())
	}
	rec.Body = headlineBody(rec.Messages)
	x.record = rec
	x.save()
	x.r.mu.Lock()
	defer x.r.mu.Unlock()
	return rec, x.r.err
}

// Mask hides the secrets of the request in text that came from the server or the person.
func (k *Kept) Mask(text string) string {
	if k == nil || k.x == nil {
		return text
	}
	return k.x.r.secrets.String(text)
}

// Close ends the connection. Closing twice is harmless.
func (k *Kept) Close() error { return k.Session.Close() }

// OpenKept connects the message request in in the way a send would (rendered, signed in with the credentials it names,
// to the server it names) and keeps the connection open. Nothing is recorded, saved or run as a hook, and what the
// request would send is not sent. A request whose protocol cannot be kept open (a queue service) says so.
func OpenKept(ctx context.Context, d Deps, in SendInput) (*Kept, error) {
	r := newRunState(d, in.Seed, nil)
	r.closed = true // nothing listens to the events of a connection the person is driving by hand
	r.in, r.kind, r.env, r.prefer = in, "send", in.Env, in.PreferVersion
	x, diags := r.prepare(sendCall(in))
	if diags.HasErrors() {
		return nil, &diag.ListError{List: diags}
	}
	if x.version.Async == nil {
		return nil, errors.New("only a message request (WebSocket, Server-Sent Events, MQTT, NATS and the like) can be kept open")
	}
	b, ok := x.buildAsync()
	if !ok || !x.authenticateAsync(ctx, &b) || !x.checkAsyncSecretDestination(b.op) {
		return nil, &diag.ListError{List: x.outcome().diags}
	}
	tr, ok := r.registry().Lookup(b.protocol)
	if !ok {
		return nil, &diag.ListError{List: diag.List{diag.New(diag.CodeAsyncProtocol, diag.Location{}, map[string]string{"protocol": b.protocol})}}
	}
	opener, ok := tr.(transport.Opener)
	if !ok {
		return nil, fmt.Errorf("a %s request cannot be kept open: send it, and wait for what it receives", b.protocol)
	}
	k := &Kept{Protocol: b.protocol, Target: r.secrets.String(b.sent.URL), CanSend: b.protocol != model.ProtocolSSE, x: x, sent: b.sent, opened: r.deps.Clock()}
	if b.op.Send != nil {
		k.Prefill = string(b.op.Send.Body)
	}
	b.op.Send, b.op.Receive = nil, nil
	openCtx, cancel := withBudget(ctx, x.cfg.timeout)
	defer cancel()
	sess, err := opener.Open(openCtx, b.op)
	if err != nil {
		return nil, errors.New(r.secrets.String(driverHint(err.Error())))
	}
	k.Session = sess
	return k, nil
}
