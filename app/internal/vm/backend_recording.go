// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// RecordingBackend is what the recorder needs of the workspace: writing what a recording kept, and what a collection
// already has. It is part of Backend; its methods block (disk): call them only through a Worker.
type RecordingBackend interface {
	// KeepRecording writes the requests, examples and flow a recording kept into a collection. A request whose path the
	// collection has is left as it is.
	KeepRecording(collection model.ID, res importers.Result, changes ...importers.Change) (flowi.KeptRecording, error)
	// SavedEndpoints finds the request a collection has for an endpoint, with what a recording is compared with.
	SavedEndpoints(collection model.ID) func(method, host, template string) (recording.SavedRef, bool)
	// RequestPaths lists the paths the collection's requests have.
	RequestPaths(collection model.ID) []string
	// PreviewChanges says what changes to saved requests would do, before they are made.
	PreviewChanges(collection model.ID, changes []importers.Change) []flowi.ChangePreview
	// UndoChanges puts back what a keep replaced and takes away the versions it added.
	UndoChanges(collection model.ID, kept flowi.AppliedChanges) error
	// DeclareSecret adds name as a secret of the environment when it is not one, and stores its value.
	DeclareSecret(env, name, value string) error
	// KnownEndpoints says whether a collection already has a request for an endpoint (method, host, path with {{id}}).
	KnownEndpoints(collection model.ID) func(method, host, template string) bool
}
