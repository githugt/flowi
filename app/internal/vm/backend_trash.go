// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// TrashBackend is the trash. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type TrashBackend interface {
	// TrashStaleDrafts moves old, unused try-out requests and flows of Scratch to the trash;
	// ListTrash, RestoreFromTrash, DeleteFromTrash and EmptyTrash are the rest of the trash.
	TrashStaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error)
	ListTrash() ([]flowi.TrashedItem, error)
	RestoreFromTrash(id string) (string, error)
	DeleteFromTrash(id string) error
	EmptyTrash() error
	// TrashExcessDrafts moves the oldest requests and flows of Scratch to the trash while it holds more than limit.
	// PurgeTrashOlderThan removes for good what has been in the trash longer than age and returns how many went.
	TrashExcessDrafts(limit int, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error)
	PurgeTrashOlderThan(age time.Duration) (int, error)
}
