// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.ResponsesBackend = (*Workspace)(nil)

func (b *Workspace) ExampleTaken(rec engine.Record, name string) (bool, error) {
	b.guard.Check("ExampleTaken")
	return b.w().Examples().Taken(rec, name)
}

func (b *Workspace) PinExample(rec engine.Record, name string) (string, error) {
	b.guard.Check("PinExample")
	return b.w().Examples().Pin(rec, name)
}

func (b *Workspace) StoredResponses(t flowi.RequestTarget) ([]flowi.StoredResponse, error) {
	b.guard.Check("StoredResponses")
	return b.w().Responses().Stored(t)
}

func (b *Workspace) DeleteStoredResponse(t flowi.RequestTarget, kind, version, name string) error {
	b.guard.Check("DeleteStoredResponse")
	return b.w().Responses().DeleteStored(t, kind, version, name)
}

func (b *Workspace) StoredRecord(t flowi.RequestTarget, version, name string) (engine.Record, error) {
	b.guard.Check("StoredRecord")
	return b.w().Responses().Record(t, version, name)
}

func (b *Workspace) StoredRecords(collection model.ID) ([]engine.Record, error) {
	b.guard.Check("StoredRecords")
	return b.w().Responses().Records(collection)
}
