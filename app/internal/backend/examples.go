// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/replay"
)

// ListExamples lists the examples of a request.
func (b *Workspace) ListExamples(t flowi.RequestTarget) ([]flowi.ExampleInfo, error) {
	b.guard.Check("ListExamples")
	return b.w().Examples().List(t)
}

// ReadExample reads one example of a request.
func (b *Workspace) ReadExample(t flowi.RequestTarget, name string) (examplefile.File, error) {
	b.guard.Check("ReadExample")
	return b.w().Examples().Read(t, name)
}

// SaveExample writes an example of a request.
func (b *Workspace) SaveExample(t flowi.RequestTarget, name string, f examplefile.File) (string, error) {
	b.guard.Check("SaveExample")
	return b.w().Examples().Save(t, name, f)
}

// SetDefaultExample marks one example the default, or none for "".
func (b *Workspace) SetDefaultExample(t flowi.RequestTarget, name string) error {
	b.guard.Check("SetDefaultExample")
	return b.w().Examples().SetDefault(t, name)
}

// ExampleFromSaved copies a saved response into a new example.
func (b *Workspace) ExampleFromSaved(t flowi.RequestTarget, version, saved string, with examplefile.File) (string, error) {
	b.guard.Check("ExampleFromSaved")
	return b.w().Examples().FromSaved(t, version, saved, with)
}

// ExampleSamples reads the JSON bodies kept for an outcome, from examples and saved responses.
func (b *Workspace) ExampleSamples(t flowi.RequestTarget, status int, outcome string) ([]flowi.ExampleSample, error) {
	b.guard.Check("ExampleSamples")
	return b.w().Examples().Samples(t, status, outcome)
}

// TryExampleCall says which example the replayer would answer a sample call with, and why.
func (b *Workspace) TryExampleCall(t flowi.RequestTarget, version string, call flowi.ExampleCall) (replay.Explanation, error) {
	b.guard.Check("TryExampleCall")
	return b.w().Examples().TryCall(t, version, call)
}

// ExamplesOverview lists every request of every collection with its examples.
func (b *Workspace) ExamplesOverview() []flowi.RequestExamples {
	b.guard.Check("ExamplesOverview")
	return b.w().Examples().Overview()
}

// GenerateExample makes an example from the schema of a request.
func (b *Workspace) GenerateExample(t flowi.RequestTarget) (string, error) {
	b.guard.Check("GenerateExample")
	return b.w().Examples().Generate(t)
}

// PlanMockExamples plans an example for each response a kept description documents.
func (b *Workspace) PlanMockExamples(collection model.ID, name string) (flowi.SpecMock, error) {
	b.guard.Check("PlanMockExamples")
	return b.w().Specs().Mock(collection, name)
}

// ApplyMockExamples writes the examples of a plan from PlanMockExamples.
func (b *Workspace) ApplyMockExamples(plan flowi.SpecMock) error {
	b.guard.Check("ApplyMockExamples")
	return b.w().Specs().ApplyMock(plan)
}

// ReplaceSchema keeps a schema written by the person for a part of a request.
func (b *Workspace) ReplaceSchema(t flowi.RequestTarget, version string, part flowi.SchemaPart, s schemainfer.Schema) error {
	b.guard.Check("ReplaceSchema")
	return b.w().Schemas().Replace(t, version, part, s)
}
