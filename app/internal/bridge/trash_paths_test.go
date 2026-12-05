// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// hardDeletes lists the calls that remove a request, flow or environment for good, with no trash.
func hardDeletes(b *vmtest.Backend) []string {
	var out []string
	for _, c := range b.CallLog() {
		if strings.HasPrefix(c, "DeleteRequest ") || strings.HasPrefix(c, "DeleteFlow ") {
			out = append(out, c)
		}
	}
	return out
}

func TestDeletePaths_Given_a_request_deleted_from_the_tree_menu_or_the_Delete_key_Then_it_goes_to_the_trash(t *testing.T) {
	// Before: nothing pinned that each way of deleting a request ended in the trash, not in a hard delete.
	// The right-click menu, the Delete key and the tab's menu all run the same "delete" entry through Do.
	app, _, b := twoCollections(t)
	login := rowOf(t, app, "request", "Login")
	entry := deleteEntry(t, app, login)

	app.Workspace().Do(entry.Action, []string{login}, "", "")

	if !b.Called("DeleteRequestToTrash R1") || len(hardDeletes(b)) != 0 {
		t.Fatalf("calls %v", b.CallLog())
	}
	if trash := app.Trash().State(); len(trash.Items) != 1 || trash.Items[0].Kind != "request" {
		t.Fatalf("trash %+v", trash.Items)
	}
}

func TestDeletePaths_Given_a_flow_deleted_Then_it_goes_to_the_trash(t *testing.T) {
	app, _, b := twoCollections(t)
	signup := rowOf(t, app, "flow", "signup")

	app.Workspace().Do(deleteEntry(t, app, signup).Action, []string{signup}, "", "")

	if !b.Called("DeleteFlowToTrash F1") || len(hardDeletes(b)) != 0 {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestDeletePaths_Given_several_rows_selected_Then_each_goes_to_the_trash_and_one_Undo_brings_all_back(t *testing.T) {
	app, pub, b := twoCollections(t)
	ids := []string{rowOf(t, app, "request", "Login"), rowOf(t, app, "request", "Health"), rowOf(t, app, "flow", "signup")}

	app.Workspace().Do(deleteEntry(t, app, ids...).Action, ids, "", "")

	d, _ := pub.last["deleted"].(Deleted)
	if len(hardDeletes(b)) != 0 || len(d.IDs) != 3 || len(app.Trash().State().Items) != 3 {
		t.Fatalf("calls %v; told %+v", b.CallLog(), d)
	}
	if problem := app.Trash().Undo(d.IDs); problem != "" || len(app.Trash().State().Items) != 0 {
		t.Fatalf("undo %q, trash %+v", problem, app.Trash().State().Items)
	}
}

func TestDeletePaths_Given_a_folder_deleted_Then_it_goes_to_the_trash_whole(t *testing.T) {
	app, _, b := twoCollections(t)
	folder := rowOf(t, app, "folder", "auth")

	app.Workspace().Do(deleteEntry(t, app, folder).Action, []string{folder}, "", "")

	if !b.Called("DeleteFolderToTrash requests/auth") || len(hardDeletes(b)) != 0 {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestDeletePaths_Given_a_draft_collection_discarded_from_the_manager_Then_it_goes_to_the_trash(t *testing.T) {
	app, _, b := twoCollections(t)

	app.Manager().Discard("C2")

	if !b.Called("TrashDraft C2") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestDeletePaths_Given_a_request_nobody_touched_deleted_Then_it_is_gone_with_no_trash_item_and_no_Undo(t *testing.T) {
	// Before: a blank request made by a stray click on New waited in the Trash with an Undo toast, a thing to clean up.
	app, pub, b := twoCollections(t)
	b.Fresh = map[model.ID]bool{"R1": true}
	login := rowOf(t, app, "request", "Login")

	app.Workspace().Do(deleteEntry(t, app, login).Action, []string{login}, "", "")

	if trash := app.Trash().State(); len(trash.Items) != 0 {
		t.Fatalf("trash %+v", trash.Items)
	}
	if d, ok := pub.last["deleted"]; ok {
		t.Fatalf("told %+v: there is nothing to undo", d)
	}
	if !b.Called("DeleteRequestToTrash R1") {
		t.Fatalf("calls %v", b.CallLog())
	}
}
