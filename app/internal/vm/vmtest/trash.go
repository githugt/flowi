// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"errors"
	"slices"
	"strconv"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.TrashBackend, over the state in Backend.

// TrashStaleDrafts records the call and moves Trash-able drafts: those of the fake's Stale list.
func (f *Backend) TrashStaleDrafts(olderThan time.Duration, open func(string, model.ID) bool) ([]flowi.TrashedItem, error) {
	f.record("TrashStaleDrafts " + olderThan.String())
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var moved []flowi.TrashedItem
	for _, item := range f.StaleDrafts {
		if open != nil && open(item.Kind, model.ID(item.Name)) {
			continue
		}
		moved = append(moved, item)
		f.Trash = append(f.Trash, item)
	}
	f.StaleDrafts = nil
	return moved, nil
}

// ListTrash returns Trash.
func (f *Backend) ListTrash() ([]flowi.TrashedItem, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]flowi.TrashedItem(nil), f.Trash...), nil
}

// RestoreFromTrash removes the item from Trash and returns its path.
func (f *Backend) RestoreFromTrash(id string) (string, error) {
	f.record("RestoreFromTrash " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for i, item := range f.Trash {
		if item.ID == id {
			f.Trash = slices.Delete(f.Trash, i, i+1)
			for ci := range f.Cols {
				if f.Cols[ci].Manifest.ID != item.Collection {
					continue
				}
				if r, ok := f.trashedReqs[id]; ok {
					f.Cols[ci].Requests = append(slices.Clone(f.Cols[ci].Requests), r)
				}
				if fl, ok := f.trashedFlows[id]; ok {
					f.Cols[ci].Flows = append(slices.Clone(f.Cols[ci].Flows), fl)
				}
			}
			return item.Path, nil
		}
	}
	return "", errors.New("not in the trash")
}

// DeleteFromTrash removes the item from Trash.
func (f *Backend) DeleteFromTrash(id string) error {
	f.record("DeleteFromTrash " + id)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = slices.DeleteFunc(f.Trash, func(i flowi.TrashedItem) bool { return i.ID == id })
	return nil
}

// TrashExcessDrafts records the call and moves the first StaleDrafts items beyond limit, as the real backend does for
// the oldest drafts: the fake's Stale list holds the drafts in Scratch, oldest first.
func (f *Backend) TrashExcessDrafts(limit int, open func(string, model.ID) bool) ([]flowi.TrashedItem, error) {
	f.record("TrashExcessDrafts " + strconv.Itoa(limit))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	excess := len(f.StaleDrafts) - limit
	var moved []flowi.TrashedItem
	for _, item := range f.StaleDrafts {
		if len(moved) >= excess {
			break
		}
		if open != nil && open(item.Kind, model.ID(item.Name)) {
			continue
		}
		moved = append(moved, item)
		f.Trash = append(f.Trash, item)
	}
	f.StaleDrafts = slices.DeleteFunc(f.StaleDrafts, func(i flowi.TrashedItem) bool {
		return slices.ContainsFunc(moved, func(m flowi.TrashedItem) bool { return m.ID == i.ID })
	})
	return moved, nil
}

// PurgeTrashOlderThan records the call and removes the items of Trash moved before now minus age.
func (f *Backend) PurgeTrashOlderThan(age time.Duration) (int, error) {
	f.record("PurgeTrashOlderThan " + age.String())
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if age <= 0 {
		return 0, nil
	}
	before := len(f.Trash)
	cutoff := time.Now().Add(-age)
	f.Trash = slices.DeleteFunc(f.Trash, func(i flowi.TrashedItem) bool { return !i.TrashedAt.IsZero() && i.TrashedAt.Before(cutoff) })
	return before - len(f.Trash), nil
}

// EmptyTrash empties Trash.
func (f *Backend) EmptyTrash() error {
	f.record("EmptyTrash")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = nil
	return nil
}
