// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/transport"
)

// Session is a transport.Session a test drives: Push makes a message arrive, Sent lists what was sent, End makes the
// connection fail as a lost one does.
type Session struct {
	inbox   *transport.Inbox
	mu      sync.Mutex
	sent    []transport.Message
	closed  bool
	SendErr error // Send fails with it
}

// NewSession returns a session with nothing in it.
func NewSession() *Session { return &Session{inbox: transport.NewInbox(0)} }

// Kept wraps the session as the connection a backend opens.
func (s *Session) Kept(protocol, target string, canSend bool) *engine.Kept {
	return &engine.Kept{Session: s, Protocol: protocol, Target: target, CanSend: canSend}
}

// Push makes a message arrive.
func (s *Session) Push(body string) {
	s.inbox.Push(transport.Message{Direction: "received", At: time.Now(), Body: []byte(body), Type: "text"})
}

// End makes the connection fail with why.
func (s *Session) End(why string) { s.inbox.Fail(errors.New(why)) }

// Sent lists what was sent over the session.
func (s *Session) Sent() []transport.Message {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]transport.Message(nil), s.sent...)
}

// Closed says whether the session was closed.
func (s *Session) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// Send records the message, or fails with SendErr.
func (s *Session) Send(_ context.Context, m transport.Message) (transport.Message, error) {
	if s.SendErr != nil {
		return m, s.SendErr
	}
	m.Direction, m.At, m.Type = "sent", time.Now(), "text"
	s.mu.Lock()
	s.sent = append(s.sent, m)
	s.mu.Unlock()
	return m, nil
}

// Receive takes what arrived.
func (s *Session) Receive(ctx context.Context, r transport.Receive) ([]transport.Message, error) {
	return s.inbox.Wait(ctx, r)
}

// Close notes the close and ends a Receive that waits.
func (s *Session) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	return nil
}
