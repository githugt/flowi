// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"strings"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/vault"
)

// SavedMessages is one call of Streams.SaveMessages.
type SavedMessages struct {
	Collection model.ID
	Into       string
	Messages   []flowi.CapturedMessage
}

// Streams is a fake of vm.StreamsBackend: it keeps what it was asked to save and to send, and answers as a
// destination would. A message that holds the mask of a secret is skipped, as the library does; a message whose body
// is in StreamReject fails with the reason given, and one whose body is in StreamInvalid is not valid for the
// destination, with the reason given.
type Streams struct {
	mu        sync.Mutex
	saved     []SavedMessages
	published []flowi.PublishOptions

	// StreamSaveErr, StreamPublishErr and StreamReadErr are returned by the calls when set.
	StreamSaveErr, StreamPublishErr, StreamReadErr error
	// StreamReject maps a body to why the destination does not take it.
	StreamReject map[string]string
	// StreamInvalid maps a body to why it is not valid for what the destination sends.
	StreamInvalid map[string]string
	// StreamFiles maps a capture file (relative to the collection) to the messages ReadMessages gives.
	StreamFiles map[string][]flowi.CapturedMessage
	// StreamBefore, when set, runs before each message of a send is dealt with, with its place (from 0): a test stops
	// the send from it, as a person would with Stop. A send that has been stopped ends there, as the library's does.
	StreamBefore func(index int)
}

// SaveMessages keeps the call, or returns StreamSaveErr.
func (s *Streams) SaveMessages(collection model.ID, into string, msgs []flowi.CapturedMessage) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.StreamSaveErr != nil {
		return "", s.StreamSaveErr
	}
	s.saved = append(s.saved, SavedMessages{Collection: collection, Into: into, Messages: append([]flowi.CapturedMessage(nil), msgs...)})
	return "/collection/" + into, nil
}

// ReadMessages answers with the messages of StreamFiles for the file, or StreamReadErr.
func (s *Streams) ReadMessages(_ model.ID, from string) ([]flowi.CapturedMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.StreamReadErr != nil {
		return nil, s.StreamReadErr
	}
	return append([]flowi.CapturedMessage(nil), s.StreamFiles[from]...), nil
}

// PublishMessages keeps the call and answers as the library would, or returns StreamPublishErr.
func (s *Streams) PublishMessages(ctx context.Context, o flowi.PublishOptions) (flowi.Replay, error) {
	s.mu.Lock()
	if s.StreamPublishErr != nil {
		defer s.mu.Unlock()
		return flowi.Replay{}, s.StreamPublishErr
	}
	s.published = append(s.published, o)
	s.mu.Unlock()
	var out flowi.Replay
	for i, m := range o.Messages {
		if s.StreamBefore != nil {
			s.StreamBefore(i)
		}
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		s.dealWith(&out, m)
		if o.OnProgress != nil {
			o.OnProgress(i+1, len(o.Messages))
		}
	}
	return out, nil
}

func (s *Streams) dealWith(out *flowi.Replay, m flowi.CapturedMessage) {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch why, bad := s.StreamReject[m.Body]; {
	case strings.Contains(m.Body, vault.Mask):
		out.Skipped = append(out.Skipped, m.Seq)
	case s.StreamInvalid[m.Body] != "":
		out.Invalid = append(out.Invalid, flowi.ReplayFailure{Seq: m.Seq, Reason: s.StreamInvalid[m.Body]})
	case bad:
		out.Failed = append(out.Failed, flowi.ReplayFailure{Seq: m.Seq, Reason: why})
	default:
		out.Sent++
	}
}

// SavedStreams is what was saved, in order.
func (s *Streams) SavedStreams() []SavedMessages {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SavedMessages(nil), s.saved...)
}

// PublishedStreams is what was sent, in order.
func (s *Streams) PublishedStreams() []flowi.PublishOptions {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]flowi.PublishOptions(nil), s.published...)
}
