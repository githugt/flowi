// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"context"
	"fmt"
	"os"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.CollectionsBackend = (*Workspace)(nil)

func (b *Workspace) Collections() []model.Collection {
	b.guard.Check("Collections")
	return b.w().Collections().List()
}

func (b *Workspace) Missing() []model.ID {
	b.guard.Check("Missing")
	return b.w().Collections().Missing()
}

// MountedPaths maps each mounted collection id to its path as written in
// workspace.yaml (missing ones included).
func (b *Workspace) MountedPaths() map[model.ID]string {
	b.guard.Check("MountedPaths")
	out := map[model.ID]string{}
	for _, m := range b.w().Model().Collections {
		out[m.ID] = m.Path
	}
	return out
}

func (b *Workspace) Validate() diag.List {
	b.guard.Check("Validate")
	return b.w().Maintenance().Validate()
}

// WorkspaceName is the open workspace's display name.
//
// It never waits (the tree view asks for it on the UI goroutine): until the workspace is open it is "".
func (b *Workspace) WorkspaceName() string {
	if ws := b.open.Peek(); ws != nil {
		return ws.Model().Name
	}
	return ""
}

func (b *Workspace) SessionDir() string {
	b.guard.Check("SessionDir")
	if b.open.sessionDir != "" {
		return b.open.sessionDir // known without the workspace: the window's first calls do not wait for it
	}
	return b.w().Drafts().SessionDir()
}

func (b *Workspace) SetCollectionDetails(collection model.ID, name, description string, o flowi.SaveOptions) error {
	b.guard.Check("SetCollectionDetails")
	return b.w().Collections().SetDetails(collection, name, description, o)
}

func (b *Workspace) Mount(dir string) (model.Manifest, error) {
	b.guard.Check("Mount")
	return b.w().Collections().Mount(dir)
}

// OpenArazzo opens an Arazzo document as a collection of flows that lasts until the app quits.
func (b *Workspace) OpenArazzo(ctx context.Context, ref string) error {
	b.guard.Check("OpenArazzo")
	_, err := b.w().Runs().KeepArazzo(ctx, ref)
	return err
}

// OpenExample opens the bundled example collection with its own demo server, until the app quits.
func (b *Workspace) OpenExample() error {
	b.guard.Check("OpenExample")
	_, err := b.w().Examples().Open()
	return err
}

// OpenBundle reads the run bundle at path and keeps it open as a collection of replays.
func (b *Workspace) OpenBundle(path string) error {
	b.guard.Check("OpenBundle")
	data, err := os.ReadFile(path) //nolint:gosec // the person chose the file in the window
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	_, err = b.w().Runs().KeepBundle(data)
	return err
}

func (b *Workspace) Unmount(id model.ID) error {
	b.guard.Check("Unmount")
	return b.w().Collections().Unmount(id)
}

func (b *Workspace) Relocate(id model.ID, dir string) error {
	b.guard.Check("Relocate")
	return b.w().Collections().Relocate(id, dir)
}

func (b *Workspace) InitCollection(dir, name string) (model.Manifest, error) {
	b.guard.Check("InitCollection")
	return b.w().Collections().Init(dir, name, true)
}

func (b *Workspace) NewDraft(name string) (model.Manifest, error) {
	b.guard.Check("NewDraft")
	return b.w().Drafts().New(name)
}

func (b *Workspace) Scratch() (model.Manifest, error) {
	b.guard.Check("Scratch")
	return b.w().Drafts().Scratch()
}

func (b *Workspace) NewScratchRequest() (flowi.RequestTarget, error) {
	b.guard.Check("NewScratchRequest")
	return b.w().Drafts().NewScratchRequest()
}

func (b *Workspace) IsDraft(id model.ID) bool {
	b.guard.Check("IsDraft")
	return b.w().Drafts().Is(id)
}

func (b *Workspace) SaveDraft(id model.ID, dir string) error {
	b.guard.Check("SaveDraft")
	return b.w().Drafts().Save(id, dir)
}

func (b *Workspace) TrashDraft(id model.ID) (flowi.TrashedItem, error) {
	b.guard.Check("TrashDraft")
	return b.w().Trash().Draft(id)
}

func (b *Workspace) Watch(ctx context.Context) (<-chan flowi.Change, error) {
	b.guard.Check("Watch")
	return b.w().Watch(ctx)
}

func (b *Workspace) Reload(ch flowi.Change) (diag.List, error) {
	b.guard.Check("Reload")
	return b.w().Reload(ch)
}
