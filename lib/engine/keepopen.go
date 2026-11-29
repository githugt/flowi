// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"errors"
	"fmt"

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
	k := &Kept{Protocol: b.protocol, Target: r.secrets.String(b.sent.URL), CanSend: b.protocol != model.ProtocolSSE, x: x}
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
