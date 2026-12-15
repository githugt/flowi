// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// ResponsesBackend is the responses kept for a request: saved ones, pinned examples. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type ResponsesBackend interface {
	PinExample(rec engine.Record, name string) (string, error)
	// StoredRecords reads every response the collection's requests have stored, with the request as it was sent. The
	// values can be secrets: they are for comparing, never for showing.
	StoredRecords(collection model.ID) ([]engine.Record, error)
	// ExampleTaken says whether pinning rec as name (empty: its status) would replace an example that is already there.
	ExampleTaken(rec engine.Record, name string) (bool, error)
	// StoredResponses lists what is kept for a request: pinned examples and saved responses.
	StoredResponses(t flowi.RequestTarget) ([]flowi.StoredResponse, error)
	DeleteStoredResponse(t flowi.RequestTarget, kind, version, name string) error
	// StoredRecord reads a saved response back, to show it.
	StoredRecord(t flowi.RequestTarget, version, name string) (engine.Record, error)
}
