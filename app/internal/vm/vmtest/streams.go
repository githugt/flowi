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
// is in StreamReject fails with the reason given.
type Streams struct {
	mu        sync.Mutex
	saved     []SavedMessages
	published []flowi.PublishOptions

	// StreamSaveErr and StreamPublishErr are returned by the calls when set.
	StreamSaveErr, StreamPublishErr error
	// StreamReject maps a body to why the destination does not take it.
	StreamReject map[string]string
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

// PublishMessages keeps the call and answers as the library would, or returns StreamPublishErr.
func (s *Streams) PublishMessages(_ context.Context, o flowi.PublishOptions) (flowi.Replay, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.StreamPublishErr != nil {
		return flowi.Replay{}, s.StreamPublishErr
	}
	s.published = append(s.published, o)
	var out flowi.Replay
	for _, m := range o.Messages {
		if strings.Contains(m.Body, vault.Mask) {
			out.Skipped = append(out.Skipped, m.Seq)
			continue
		}
		if why, bad := s.StreamReject[m.Body]; bad {
			out.Failed = append(out.Failed, flowi.ReplayFailure{Seq: m.Seq, Reason: why})
			continue
		}
		out.Sent++
	}
	return out, nil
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
