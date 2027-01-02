// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: only folders with settings of their own were counted, so a collection with an Invoices folder had none.
func TestFolderCount_Given_folders_made_by_paths_alone_Then_they_are_counted(t *testing.T) {
	c := model.Collection{
		Requests: []model.Request{{Path: "invoices/list"}, {Path: "invoices/old/get"}, {Path: "ping"}},
		Flows:    []model.Flow{{Path: "smoke/all"}},
		Folders:  []model.Folder{{Dir: "requests/invoices"}},
	}

	if got := vm.FolderCount(c); got != 3 {
		t.Errorf("folders %d, want 3", got)
	}
}
