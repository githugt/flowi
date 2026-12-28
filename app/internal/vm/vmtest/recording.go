// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// The calls of vm.RecordingBackend.

// KeepRecording records the result it was given in KeptRecordings and says each request was new.
func (f *Backend) KeepRecording(collection model.ID, res importers.Result, changes ...importers.Change) (flowi.KeptRecording, error) {
	f.record("KeepRecording " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.KeepErr != nil {
		return flowi.KeptRecording{}, f.KeepErr
	}
	f.KeptRecordings = append(f.KeptRecordings, res)
	f.KeptChanges = append(f.KeptChanges, changes)
	kept := flowi.KeptRecording{Examples: len(res.Examples), Flows: len(res.Flows)}
	for _, r := range res.Requests {
		kept.Requests++
		kept.Paths = append(kept.Paths, r.Path)
	}
	for _, c := range changes {
		if c.Action == importers.ChangeOverwrite {
			kept.Overwritten = append(kept.Overwritten, flowi.ChangedBefore{Path: c.Base})
		}
	}
	return kept, nil
}

// KnownEndpoints knows the endpoints in KnownEndpointList, written "GET /orders".
func (f *Backend) KnownEndpoints(collection model.ID) func(method, host, template string) bool {
	f.record("KnownEndpoints " + string(collection))
	f.Mu.Lock()
	known := map[string]bool{}
	for _, k := range f.KnownEndpointList {
		known[k] = true
	}
	f.Mu.Unlock()
	return func(method, _, template string) bool { return known[method+" "+template] }
}

// SavedEndpoints knows the requests in SavedList, by "GET /orders".
func (f *Backend) SavedEndpoints(collection model.ID) func(method, host, template string) (recording.SavedRef, bool) {
	f.record("SavedEndpoints " + string(collection))
	f.Mu.Lock()
	saved := map[string]recording.SavedRef{}
	for k, v := range f.SavedEndpointList {
		saved[k] = v
	}
	f.Mu.Unlock()
	return func(method, _, template string) (recording.SavedRef, bool) {
		ref, ok := saved[method+" "+template]
		return ref, ok
	}
}

// RequestPaths is PathList.
func (f *Backend) RequestPaths(collection model.ID) []string {
	f.record("RequestPaths " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]string(nil), f.PathList...)
}

// PreviewChanges says each change would do what ChangeLines says.
func (f *Backend) PreviewChanges(collection model.ID, changes []importers.Change) []flowi.ChangePreview {
	f.record("PreviewChanges " + string(collection))
	var out []flowi.ChangePreview
	for _, c := range changes {
		out = append(out, flowi.ChangePreview{Request: c.Base, Action: c.Action, Lines: f.ChangeLines})
	}
	return out
}

// UndoChanges records the call.
func (f *Backend) UndoChanges(collection model.ID, kept flowi.AppliedChanges) error {
	f.record("UndoChanges " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.UndoneRecordings = append(f.UndoneRecordings, kept)
	return f.UndoErr
}
