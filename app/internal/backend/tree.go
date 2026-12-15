// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.TreeBackend = (*Workspace)(nil)

// SetFlowLabels sets the tags and status of a flow.
func (b *Workspace) SetFlowLabels(t flowi.FlowTarget, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetFlowLabels")
	return b.w().Flows().SetLabels(t, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

// SetFolderLabels sets the tags and status of a folder.
func (b *Workspace) SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, dropComments bool) error {
	b.guard.Check("SetFolderLabels")
	return b.w().Collections().SetFolderLabels(collection, tree, dir, tags, status, flowi.SaveOptions{DropComments: dropComments})
}

// SaveStatuses replaces the statuses a collection adds to the defaults.
func (b *Workspace) SaveStatuses(collection model.ID, statuses []model.Status, dropComments bool) error {
	b.guard.Check("SaveStatuses")
	return b.w().Collections().SaveStatuses(collection, statuses, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) SetFolderOrder(collection model.ID, tree, dir string, order []string, dropComments bool) error {
	b.guard.Check("SetFolderOrder")
	return b.w().Collections().SetFolderOrder(collection, tree, dir, order, flowi.SaveOptions{DropComments: dropComments})
}

func (b *Workspace) NewFolder(collection model.ID, tree, path string) error {
	b.guard.Check("NewFolder")
	return b.w().Collections().NewFolder(collection, tree, path)
}

func (b *Workspace) MoveFolder(collection model.ID, tree, from, to string) error {
	b.guard.Check("MoveFolder")
	return b.w().Collections().MoveFolder(collection, tree, from, to)
}

func (b *Workspace) DeleteFolderToTrash(collection model.ID, tree, path string) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteFolderToTrash")
	return b.w().Trash().DeleteFolder(collection, tree, path)
}
