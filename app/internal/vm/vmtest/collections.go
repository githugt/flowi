// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"context"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.CollectionsBackend, over the state in Backend.

// SessionDir is empty unless a test sets Session.
func (f *Backend) SessionDir() string { return f.Session }

// WorkspaceName is "default-workspace" unless the test sets Name.
func (f *Backend) WorkspaceName() string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Name == "" {
		return "default-workspace"
	}
	return f.Name
}

func (f *Backend) Collections() []model.Collection {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Cols)
}

func (f *Backend) Missing() []model.ID {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.MissingIDs
}

func (f *Backend) MountedPaths() map[model.ID]string {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Paths
}

func (f *Backend) Validate() diag.List {
	f.record("Validate")
	f.Mu.Lock()
	diags := f.Diags
	f.Mu.Unlock()
	return f.WithoutIgnored(diags)
}

// SetCollectionDetails sets the name and description of the fake's collection.
func (f *Backend) SetCollectionDetails(collection model.ID, name, description string, _ flowi.SaveOptions) error {
	f.record("SetCollectionDetails " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == collection {
			f.Cols[ci].Manifest.Name, f.Cols[ci].Manifest.Description = name, description
		}
	}
	return nil
}

func (f *Backend) Mount(dir string) (model.Manifest, error) {
	f.record("Mount " + dir)
	return model.Manifest{}, f.MountErr
}

func (f *Backend) OpenArazzo(_ context.Context, ref string) error {
	f.record("OpenArazzo " + ref)
	return f.Check.Err
}

func (f *Backend) OpenExample() error {
	f.record("OpenExample")
	return f.Check.Err
}

func (f *Backend) OpenBundle(path string) error {
	f.record("OpenBundle " + path)
	return nil
}

func (f *Backend) Unmount(id model.ID) error {
	f.record("Unmount " + string(id))
	return nil
}

func (f *Backend) Relocate(id model.ID, dir string) error {
	f.record("Relocate " + string(id) + " " + dir)
	return nil
}

func (f *Backend) InitCollection(dir, name string) (model.Manifest, error) {
	f.record("InitCollection " + dir + " " + name)
	return model.Manifest{}, nil
}

func (f *Backend) Watch(ctx context.Context) (<-chan flowi.Change, error) {
	f.record("Watch")
	if f.WatchErr != nil {
		return nil, f.WatchErr
	}
	if f.Changes == nil {
		return nil, nil
	}
	// Each watch gets its own channel fed from Changes until ctx ends.
	out := make(chan flowi.Change)
	go func() {
		defer close(out)
		for {
			select {
			case <-ctx.Done():
				return
			case ch, ok := <-f.Changes:
				if !ok {
					return
				}
				select {
				case out <- ch:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return out, nil
}

func (f *Backend) Reload(flowi.Change) (diag.List, error) {
	f.record("Reload")
	return nil, nil
}

func (f *Backend) NewDraft(name string) (model.Manifest, error) {
	f.record("NewDraft " + name)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return model.Manifest{}, f.NewErr
	}
	m := model.Manifest{Meta: model.Meta{ID: model.ID("D-" + name), Name: name}, File: "/drafts/" + name + "/flowi.yaml"}
	f.Cols = append(slices.Clone(f.Cols), model.Collection{Root: "/drafts/" + name, Manifest: m})
	return m, nil
}

func (f *Backend) Scratch() (model.Manifest, error) {
	f.record("Scratch")
	return model.Manifest{Meta: model.Meta{ID: ScratchID, Name: "Scratch"}}, nil
}

func (f *Backend) NewScratchRequest() (flowi.RequestTarget, error) {
	f.record("NewScratchRequest")
	if f.NewErr != nil {
		return flowi.RequestTarget{}, f.NewErr
	}
	return flowi.RequestTarget{Collection: ScratchID, Request: "new"}, nil
}

func (f *Backend) IsDraft(id model.ID) bool {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.DraftIDs[id]
}

func (f *Backend) SaveDraft(id model.ID, dir string) error {
	f.record("SaveDraft " + string(id) + " " + dir)
	return nil
}

func (f *Backend) TrashDraft(id model.ID) (flowi.TrashedItem, error) {
	f.record("TrashDraft " + string(id))
	if f.NewErr != nil {
		return flowi.TrashedItem{}, f.NewErr
	}
	item := flowi.TrashedItem{ID: "trash-draft-" + string(id), Kind: flowi.TrashCollection, Name: string(id), Path: string(id), Collection: id, DraftDir: string(id)}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = append(f.Trash, item)
	return item, nil
}
