// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// StreamsBackend is what keeping recorded messages and sending them on need of the workspace. It is part of Backend;
// its methods block (disk, network): call them only through a Worker.
type StreamsBackend interface {
	// SaveMessages writes messages as a capture file (a CSV) inside the collection and returns its path.
	SaveMessages(collection model.ID, into string, msgs []flowi.CapturedMessage) (string, error)
	// ReadMessages reads the messages of a capture file of the collection (relative to its folder).
	ReadMessages(collection model.ID, from string) ([]flowi.CapturedMessage, error)
	// PublishMessages sends messages with a message request of the collection, one at a time, in order.
	PublishMessages(ctx context.Context, o flowi.PublishOptions) (flowi.Replay, error)
}
