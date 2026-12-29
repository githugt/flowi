// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/replay"
)

// ExamplesBackend is what the Examples tab and the replayer feed use of the workspace. It is part of Backend; the
// methods block (disk): call them off the UI goroutine.
type ExamplesBackend interface {
	// ListExamples lists the examples of a request: facts, with a short preview of a small body.
	ListExamples(t flowi.RequestTarget) ([]flowi.ExampleInfo, error)
	ReadExample(t flowi.RequestTarget, name string) (examplefile.File, error)
	// SaveExample writes an example; an empty name makes a new one and returns the name it got.
	SaveExample(t flowi.RequestTarget, name string, f examplefile.File) (string, error)
	// SetDefaultExample marks the example served when nothing else decides; "" clears the mark.
	SetDefaultExample(t flowi.RequestTarget, name string) error
	// ExampleFromSaved copies a saved response into a new example, with the title and scenario of with.
	ExampleFromSaved(t flowi.RequestTarget, version, saved string, with examplefile.File) (string, error)
	// ExampleSamples reads the JSON bodies of the examples and saved responses that end in a status (or outcome).
	ExampleSamples(t flowi.RequestTarget, status int, outcome string) ([]flowi.ExampleSample, error)
	// TryExampleCall says which example the replayer would answer a call with, and why.
	TryExampleCall(t flowi.RequestTarget, version string, call flowi.ExampleCall) (replay.Explanation, error)
	// ExamplesOverview lists every request of every collection with its examples, for the replayer feed.
	ExamplesOverview() []flowi.RequestExamples
	// GenerateExample makes an example for a request from its stored schema; "" when it has none.
	GenerateExample(t flowi.RequestTarget) (string, error)
	// PlanMockExamples plans an example for each response the kept description called name documents, without writing
	// anything; an example the request already has for a response is listed as kept. ApplyMockExamples writes a plan.
	PlanMockExamples(collection model.ID, name string) (flowi.SpecMock, error)
	ApplyMockExamples(plan flowi.SpecMock) error
	// ReplaceSchema stores a schema written by hand, which later sends leave alone.
	ReplaceSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart, s schemainfer.Schema) error
}
