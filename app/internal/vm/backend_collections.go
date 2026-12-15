// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// CollectionsBackend is the workspace itself: its collections, what is mounted and what is validated. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type CollectionsBackend interface {
	WorkspaceName() string
	// SessionDir is where what carries over between sessions is kept.
	SessionDir() string
	Collections() []model.Collection
	Missing() []model.ID
	MountedPaths() map[model.ID]string
	Validate() diag.List
	Mount(dir string) (model.Manifest, error)
	// OpenBundle opens a run bundle file as a collection whose runs play the recording back. It lasts until
	// the app quits.
	OpenBundle(path string) error
	// OpenArazzo opens an Arazzo document (a file or URL) as a collection whose flows run against its own server.
	OpenArazzo(ctx context.Context, ref string) error
	// OpenExample copies the bundled example into a collection and starts a demo server for it to call, in this
	// process, on a free port; the "demo" environment holds that server's address. Asking again opens nothing new.
	OpenExample() error
	Unmount(id model.ID) error
	Relocate(id model.ID, dir string) error
	InitCollection(dir, name string) (model.Manifest, error)
	NewDraft(name string) (model.Manifest, error)
	Scratch() (model.Manifest, error)
	NewScratchRequest() (flowi.RequestTarget, error)
	IsDraft(id model.ID) bool
	SaveDraft(id model.ID, dir string) error
	// TrashDraft takes a draft collection and its data into the trash; RestoreFromTrash mounts it again.
	TrashDraft(id model.ID) (flowi.TrashedItem, error)
	// SetCollectionDetails writes the name and the description of a collection.
	SetCollectionDetails(collection model.ID, name, description string, o flowi.SaveOptions) error
	Watch(ctx context.Context) (<-chan flowi.Change, error)
	Reload(ch flowi.Change) (diag.List, error)
}
