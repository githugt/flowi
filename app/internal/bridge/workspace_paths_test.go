// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"path/filepath"
	"testing"
)

// The fixture's fake backend gives Unix-style paths ("/c/requests/..."), which are not absolute on Windows, so the test
// looks at what the path names, not at the host's idea of an absolute path.

func TestWorkspaceService_PathOf_Given_rows_Then_the_file_or_folder_each_lives_in(t *testing.T) {
	// Before: only the collection's folder could be shown, and no row could copy its path.
	app, _ := fixture(t)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	coll, _ := findNode(app.Workspace().Tree().Roots, "collection")

	got := app.Workspace().PathOf(req.ID)
	collPath := app.Workspace().PathOf(coll.ID)
	none := app.Workspace().PathOf("screen:welcome")

	if filepath.Base(got) != "login.req.yaml" || collPath == "" || none != "" {
		t.Fatalf("request %q, collection %q, a screen %q", got, collPath, none)
	}
}

func TestWorkspaceService_RevealNode_Given_a_row_without_a_place_Then_it_says_so(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())

	err := app.Workspace().RevealNode("screen:welcome")

	if err == nil {
		t.Fatal("a screen has no folder to show")
	}
}
