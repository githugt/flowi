// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.TrashBackend = (*Workspace)(nil)

func (b *Workspace) TrashStaleDrafts(olderThan time.Duration, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error) {
	b.guard.Check("TrashStaleDrafts")
	return b.w().Trash().StaleDrafts(olderThan, open)
}

func (b *Workspace) ListTrash() ([]flowi.TrashedItem, error) {
	b.guard.Check("ListTrash")
	return b.w().Trash().List()
}

func (b *Workspace) RestoreFromTrash(id string) (string, error) {
	b.guard.Check("RestoreFromTrash")
	return b.w().Trash().Restore(id)
}

func (b *Workspace) DeleteFromTrash(id string) error {
	b.guard.Check("DeleteFromTrash")
	return b.w().Trash().Delete(id)
}

func (b *Workspace) TrashExcessDrafts(limit int, open func(kind string, id model.ID) bool) ([]flowi.TrashedItem, error) {
	b.guard.Check("TrashExcessDrafts")
	return b.w().Trash().ExcessDrafts(limit, open)
}

func (b *Workspace) PurgeTrashOlderThan(age time.Duration) (int, error) {
	b.guard.Check("PurgeTrashOlderThan")
	return b.w().Trash().PurgeOlderThan(age)
}

func (b *Workspace) EmptyTrash() error {
	b.guard.Check("EmptyTrash")
	return b.w().Trash().Empty()
}
