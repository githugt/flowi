// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// TreeBackend is folders, labels and statuses of the request and flow trees. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type TreeBackend interface {
	// NewFolder creates a folder under tree ("requests" or "flows").
	NewFolder(collection model.ID, tree, path string) error
	// SetFolderOrder sets the order the entries of a folder are shown in (dir "" is the top of the tree).
	SetFolderOrder(collection model.ID, tree, dir string, order []string, dropComments bool) error
	SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, dropComments bool) error
	SetFlowLabels(t flowi.FlowTarget, tags []string, status string, dropComments bool) error
	// SaveStatuses replaces the statuses a collection adds to the defaults.
	SaveStatuses(collection model.ID, statuses []model.Status, dropComments bool) error
	MoveFolder(collection model.ID, tree, from, to string) error
	// DeleteFolderToTrash takes a folder of requests or of flows, with everything in it, into the trash as one item.
	DeleteFolderToTrash(collection model.ID, tree, path string) (flowi.TrashedItem, error)
}
