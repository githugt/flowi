// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.StreamsBackend = (*Workspace)(nil)

// SaveMessages writes messages as a capture file inside the collection.
func (b *Workspace) SaveMessages(collection model.ID, into string, msgs []flowi.CapturedMessage) (string, error) {
	b.guard.Check("SaveMessages")
	return b.w().Streams().Save(collection, into, msgs)
}

// ReadMessages reads the messages of a capture file of the collection.
func (b *Workspace) ReadMessages(collection model.ID, from string) ([]flowi.CapturedMessage, error) {
	b.guard.Check("ReadMessages")
	return b.w().Streams().Messages(collection, from)
}

// PublishMessages sends messages with a message request, in order.
func (b *Workspace) PublishMessages(ctx context.Context, o flowi.PublishOptions) (flowi.Replay, error) {
	b.guard.Check("PublishMessages")
	return b.w().Streams().Publish(ctx, o)
}
