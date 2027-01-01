// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/dataset"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// The calls of vm.RequestsBackend, over the state in Backend.

func (f *Backend) SaveRequest(t flowi.RequestTarget, r model.Request, drop bool) error {
	f.record("SaveRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SaveErr != nil && !drop {
		return f.SaveErr
	}
	f.Saved = append(f.Saved, r)
	for ci := range f.Cols {
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri] = r
			}
		}
	}
	return nil
}

func (f *Backend) StoreEdit(t flowi.RequestTarget, base, overlay string, v model.RequestVersion) error {
	f.record("StoreEdit")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.EditErr != nil {
		return f.EditErr
	}
	f.Edits = append(f.Edits, StoredEdit{Target: t, Base: base, Overlay: overlay, Version: v})
	f.setEdit(t, &v, base)
	f.setEditOverlay(t, overlay)
	return nil
}

func (f *Backend) DiscardEdit(t flowi.RequestTarget) error {
	f.record("DiscardEdit")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.setEdit(t, nil, "")
	f.setEditOverlay(t, "")
	return nil
}

func (f *Backend) PreviewRequest(_ flowi.RequestTarget, v model.RequestVersion, o flowi.SendOptions, include bool) (engine.Preview, error) {
	f.record("PreviewRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.PreviewOpts = append(f.PreviewOpts, o)
	f.PreviewVersions = append(f.PreviewVersions, v)
	if f.PreviewRequestErr != nil {
		return engine.Preview{}, f.PreviewRequestErr
	}
	if include && f.PreviewRealErr != nil {
		return engine.Preview{}, f.PreviewRealErr
	}
	out := f.PreviewResult
	if !include {
		out.Real = nil
	}
	return out, nil
}

// MoveRequest moves the request between the fake's collections.
func (f *Backend) MoveRequest(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	f.record("MoveRequest")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	f.Moves = append(f.Moves, [2]string{string(t.Collection) + "/" + string(t.Request), string(to) + "/" + path})
	var moved model.Request
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for ri, r := range f.Cols[ci].Requests {
			if r.ID == t.Request {
				moved = r
				f.Cols[ci].Requests = slices.Delete(slices.Clone(f.Cols[ci].Requests), ri, ri+1)
				break
			}
		}
	}
	moved.Path = path
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == to {
			f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), moved)
		}
	}
	return flowi.RequestTarget{Collection: to, Request: t.Request}, nil
}

// DuplicateRequest adds a copy of the request to the fake's collection.
func (f *Backend) DuplicateRequest(t flowi.RequestTarget, path string) (flowi.RequestTarget, error) {
	f.record("DuplicateRequest " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	copyID := t.Request + "-copy"
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, r := range f.Cols[ci].Requests {
			if r.ID == t.Request {
				r.ID, r.Path, r.Name = copyID, path, path
				f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), r)
				break
			}
		}
	}
	return flowi.RequestTarget{Collection: t.Collection, Request: copyID}, nil
}

// DuplicateRequestTo records the call and adds the copy to the destination collection.
func (f *Backend) DuplicateRequestTo(t flowi.RequestTarget, to model.ID, path string) (flowi.RequestTarget, error) {
	f.record("DuplicateRequestTo " + string(to) + " " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	copyID := t.Request + "-copy"
	var source model.Request
	for _, c := range f.Cols {
		if c.Manifest.ID != t.Collection {
			continue
		}
		for _, r := range c.Requests {
			if r.ID == t.Request {
				source = r
			}
		}
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == to {
			source.ID, source.Path, source.Name = copyID, path, path
			f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), source)
		}
	}
	return flowi.RequestTarget{Collection: to, Request: copyID}, nil
}

// DeleteRequest removes the request from the fake's collection.
func (f *Backend) DeleteRequest(t flowi.RequestTarget) error {
	f.record("DeleteRequest " + string(t.Request))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == t.Collection {
			f.Cols[ci].Requests = slices.DeleteFunc(slices.Clone(f.Cols[ci].Requests), func(r model.Request) bool { return r.ID == t.Request })
		}
	}
	return nil
}

// DeleteRequestToTrash removes the request and keeps it in Trash, as the real backend does.
func (f *Backend) DeleteRequestToTrash(t flowi.RequestTarget) (flowi.TrashedItem, error) {
	f.record("DeleteRequestToTrash " + string(t.Request))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return flowi.TrashedItem{}, err
	}
	var item flowi.TrashedItem
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, r := range f.Cols[ci].Requests {
			if r.ID == t.Request && !f.Fresh[r.ID] {
				item = flowi.TrashedItem{ID: "trash-" + string(r.ID), Kind: flowi.TrashRequest, Name: r.Name, Path: r.Path, Collection: t.Collection}
				f.Trash = append(f.Trash, item)
				if f.trashedReqs == nil {
					f.trashedReqs = map[string]model.Request{}
				}
				f.trashedReqs[item.ID] = r
			}
		}
		f.Cols[ci].Requests = slices.DeleteFunc(slices.Clone(f.Cols[ci].Requests), func(r model.Request) bool { return r.ID == t.Request })
	}
	return item, nil
}

// SetRequestLabels records the call and keeps the tags and status in the fake's request.
func (f *Backend) SetRequestLabels(t flowi.RequestTarget, tags []string, status string, _ bool) error {
	f.record("SetRequestLabels " + string(t.Request) + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		if err := labelError(f.Cols[ci], status); err != nil {
			return err
		}
		for ri := range f.Cols[ci].Requests {
			if f.Cols[ci].Requests[ri].ID == t.Request {
				f.Cols[ci].Requests[ri].Tags, f.Cols[ci].Requests[ri].Status = model.CleanTags(tags), status
			}
		}
	}
	return nil
}

// LastResponse returns SavedRecord, when set.
func (f *Backend) LastResponse(flowi.RequestTarget, string) (engine.Record, bool) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SavedRecord == nil {
		return engine.Record{}, false
	}
	return *f.SavedRecord, true
}

func (f *Backend) NewRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewAsyncRequest records the call and fails like NewRequest.
func (f *Backend) NewAsyncRequest(collection model.ID, path, protocol string) (flowi.RequestTarget, error) {
	f.record("NewAsyncRequest " + path + " " + protocol)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewGraphQLRequest records the call and fails like NewRequest.
func (f *Backend) NewGraphQLRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewGraphQLRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewGRPCRequest records the call and fails like NewRequest.
func (f *Backend) NewGRPCRequest(collection model.ID, path string) (flowi.RequestTarget, error) {
	f.record("NewGRPCRequest " + path)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewFileRequest records the call and fails like NewRequest.
func (f *Backend) NewFileRequest(collection model.ID, path, format string) (flowi.RequestTarget, error) {
	f.record("NewFileRequest " + path + " " + format)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewFileRequestOver records the call and fails like NewRequest.
func (f *Backend) NewFileRequestOver(_ context.Context, collection model.ID, path, format, file string) (flowi.RequestTarget, error) {
	f.record("NewFileRequestOver " + path + " " + format + " " + file)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// NewDatasetRequest records the call and fails like NewRequest.
func (f *Backend) NewDatasetRequest(collection model.ID, path, driver string) (flowi.RequestTarget, error) {
	f.record("NewDatasetRequest " + path + " " + driver)
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: collection, Request: "new"}, nil
}

// SeedRequestHooks records the call and fails with SeedErr when it is set.
func (f *Backend) SeedRequestHooks(t flowi.RequestTarget) error {
	f.record("SeedRequestHooks " + string(t.Request))
	return f.SeedErr
}

func (f *Backend) Send(_ context.Context, _ flowi.RequestTarget, o flowi.SendOptions) (vm.Sending, error) {
	f.record("Send")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.SendOpts = append(f.SendOpts, o)
	if f.SendFor != nil {
		s, err := f.SendFor(o)
		if err != nil {
			return nil, err
		}
		return s, nil
	}
	if f.SendErr != nil {
		return nil, f.SendErr
	}
	return f.NextSend, nil
}

// DataFileTables answers with Tables, or TablesErr.
func (f *Backend) DataFileTables(context.Context, model.ID, string, string) ([]dataset.TableInfo, error) {
	f.record("DataFileTables")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Tables, f.TablesErr
}

// RequestActivity returns ActivityResult.
func (f *Backend) RequestActivity(_ flowi.RequestTarget) (flowi.Activity, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ActivityResult, nil
}

func (f *Backend) KeptNames(flowi.RequestTarget) []flowi.KeptName {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.KeptList)
}

func (f *Backend) SavedValues(flowi.RequestTarget) []flowi.SavedValue {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.SavedList)
}

func (f *Backend) ForgetSaved(scope string, _ flowi.RequestTarget, name string) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	before := len(f.SavedList)
	f.SavedList = slices.DeleteFunc(f.SavedList, func(v flowi.SavedValue) bool { return v.Scope == scope && v.Name == name })
	return len(f.SavedList) != before
}

func (f *Backend) ClearSaved(model.ID) int {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	n := len(f.SavedList)
	f.SavedList = nil
	return n
}

func (f *Backend) ResponseFields(flowi.RequestTarget, string) ([]flowi.Completion, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.FieldList), nil
}
