// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import "testing"

func newFolderEntry(t *testing.T, app *App, row string) MenuEntry {
	t.Helper()
	for _, e := range app.Workspace().Menu([]string{row}) {
		if e.Action == "newFolder" {
			return e
		}
	}
	t.Fatalf("no New folder entry for %s", row)
	return MenuEntry{}
}

func TestMenu_Given_the_same_folder_name_can_exist_in_both_trees_Then_New_folder_says_which_tree(t *testing.T) {
	// Before: the entry and its prompt said "New folder" on a collection, in Requests and in Flows alike.
	app, _, _ := twoCollections(t)
	collection := rowOf(t, app, "collection", "Shop")
	flows := firstRow(t, app, "flows")
	inRequests := newFolderEntry(t, app, collection)
	inFlows := newFolderEntry(t, app, flows)

	if inRequests.Label != "New request folder…" || inRequests.Prompt == nil || inRequests.Prompt.Title != "New request folder" {
		t.Errorf("requests: %q %+v", inRequests.Label, inRequests.Prompt)
	}
	if inFlows.Label != "New flow folder…" || inFlows.Prompt == nil || inFlows.Prompt.Title != "New flow folder" {
		t.Errorf("flows: %q %+v", inFlows.Label, inFlows.Prompt)
	}
}
