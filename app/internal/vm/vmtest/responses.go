// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"errors"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.ResponsesBackend, over the state in Backend.

// StoredResponses returns Stored.
func (f *Backend) StoredResponses(flowi.RequestTarget) ([]flowi.StoredResponse, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]flowi.StoredResponse(nil), f.Stored...), nil
}

// DeleteStoredResponse removes the response from Stored and remembers the call.
func (f *Backend) DeleteStoredResponse(_ flowi.RequestTarget, kind, version, name string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Calls = append(f.Calls, "DeleteStoredResponse "+kind+" "+version+" "+name)
	f.Stored = slices.DeleteFunc(f.Stored, func(s flowi.StoredResponse) bool { return s.Kind == kind && s.Version == version && s.Name == name })
	if kind == flowi.StoredExample {
		delete(f.Examples.Files, name)
		f.Examples.Order = slices.DeleteFunc(f.Examples.Order, func(n string) bool { return n == name })
	}
	return nil
}

// StoredRecord returns SavedRecord, when set.
func (f *Backend) StoredRecord(flowi.RequestTarget, string, string) (engine.Record, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SavedRecord == nil {
		return engine.Record{}, errors.New("no such saved response")
	}
	return *f.SavedRecord, nil
}

// ExampleTaken says the names in TakenExamples are taken.
func (f *Backend) ExampleTaken(_ engine.Record, name string) (bool, error) {
	f.record("ExampleTaken " + name)
	return f.TakenExamples[name], nil
}

func (f *Backend) PinExample(_ engine.Record, name string) (string, error) {
	f.record("PinExample " + name)
	return "/c/requests/x.examples/" + name + ".json", nil
}

func (f *Backend) StoredRecords(collection model.ID) ([]engine.Record, error) {
	f.record("StoredRecords " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Records), f.Check.Err
}
