// SPDX-License-Identifier: Apache-2.0

package sse

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/githugt/flowi/lib/transport"
)

// Open connects to the event stream and keeps it open: events are held in the session's inbox until something asks
// for them, so a window can show them as they come and a flow can collect them in a later step.
//
// Goroutine ownership: Open starts one reader goroutine; Close ends the request and waits for it. ctx bounds only
// the connecting: the stream outlives the call that opened it.
func (Transport) Open(ctx context.Context, op transport.Operation) (transport.Session, error) {
	readCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stop := context.AfterFunc(ctx, cancel) // the handshake gives up with ctx; once connected the stream does not
	resp, err := open(readCtx, op)         //nolint:bodyclose // closed by the reader, or just below
	if !stop() && err == nil {
		// ctx ended while the handshake finished: nobody is waiting for this stream any more.
		_ = resp.Body.Close() // see above
		err = context.Cause(ctx)
	}
	if err != nil {
		cancel()
		return nil, err
	}
	s := &session{inbox: transport.NewInbox(0), cancel: cancel}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer resp.Body.Close()
		push := func(m transport.Message) bool {
			s.inbox.Push(m)
			return readCtx.Err() == nil
		}
		if err := readEvents(resp, op, push); err != nil && readCtx.Err() == nil {
			s.inbox.Fail(fmt.Errorf("receiving: %w", err))
			return
		}
		if readCtx.Err() == nil {
			s.inbox.Fail(errors.New("the server closed the event stream"))
		}
	}()
	return s, nil
}

var _ transport.Opener = Transport{}

type session struct {
	inbox  *transport.Inbox
	cancel context.CancelFunc
	wg     sync.WaitGroup
	once   sync.Once
}

// Send refuses: an event stream only receives.
func (*session) Send(_ context.Context, m transport.Message) (transport.Message, error) {
	return m, errors.New("sse cannot send: it is a one-way stream")
}

func (s *session) Receive(ctx context.Context, r transport.Receive) ([]transport.Message, error) {
	return s.inbox.Wait(ctx, r)
}

// Unread is how many received messages no step has collected.
func (s *session) Unread() int { return s.inbox.Held() }

func (s *session) Close() error {
	s.once.Do(func() {
		s.cancel()
		s.wg.Wait()
	})
	return nil
}
