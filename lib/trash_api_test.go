// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/workspace"
)

// scratchRequestAged makes a try-out request in Scratch and sets its file's age.
func scratchRequestAged(t *testing.T, w *Workspace, age time.Duration) (RequestTarget, string) {
	t.Helper()
	target, err := w.Drafts().NewScratchRequest()
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := w.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-age)
	if err := os.Chtimes(r.File, old, old); err != nil {
		t.Fatal(err)
	}
	return target, r.File
}

func scratchRequests(t *testing.T, w *Workspace) []model.Request {
	t.Helper()
	m, err := w.Drafts().Scratch()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range w.Collections().List() {
		if c.Manifest.ID == m.ID {
			return c.Requests
		}
	}
	return nil
}

func TestTrashStaleDrafts_should_move_old_unused_drafts_to_the_trash_and_keep_the_rest(t *testing.T) {
	w := demoWorkspace(t)
	_, oldFile := scratchRequestAged(t, w, 30*24*time.Hour)
	inUse, _ := scratchRequestAged(t, w, 30*24*time.Hour) // old, but open in a tab
	scratchRequestAged(t, w, time.Hour)
	openID := inUse.Request

	moved, err := w.Trash().StaleDrafts(7*24*time.Hour, func(kind string, id model.ID) bool { return kind == TrashRequest && id == openID })

	if err != nil || len(moved) != 1 || moved[0].Kind != TrashRequest || moved[0].Path == "" {
		t.Fatalf("moved %+v, %v", moved, err)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("the old draft is still in Scratch: %v", err)
	}
	left := scratchRequests(t, w)
	if len(left) != 2 {
		t.Fatalf("Scratch holds %d requests, want the open one and the fresh one", len(left))
	}
	trash, err := w.Trash().List()
	if err != nil || len(trash) != 1 || trash[0].ID != moved[0].ID {
		t.Fatalf("trash %+v, %v", trash, err)
	}
}

func TestTrashStaleDrafts_Given_no_limit_Then_moves_nothing(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestAged(t, w, 400*24*time.Hour)

	moved, err := w.Trash().StaleDrafts(0, nil)

	if err != nil || len(moved) != 0 || len(scratchRequests(t, w)) != 1 {
		t.Fatalf("moved %+v, %v", moved, err)
	}
}

func TestRestoreFromTrash_should_bring_the_draft_back_under_its_name_or_a_free_one(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestAged(t, w, 30*24*time.Hour)
	moved, _ := w.Trash().StaleDrafts(24*time.Hour, nil)
	if len(moved) != 1 {
		t.Fatalf("moved %+v", moved)
	}
	first, err := w.Trash().Restore(moved[0].ID)
	again, _ := w.Drafts().NewScratchRequest()
	_ = again

	if err != nil || first != moved[0].Path {
		t.Fatalf("restored as %q (was %q), %v", first, moved[0].Path, err)
	}
	if trash, _ := w.Trash().List(); len(trash) != 0 {
		t.Fatalf("the restored item is still in the trash: %+v", trash)
	}
	if got := scratchRequests(t, w); len(got) != 2 {
		t.Fatalf("Scratch holds %d requests, want the restored one and the new one", len(got))
	}
}

func TestDeleteFromTrash_and_EmptyTrash_should_remove_for_good_and_refuse_odd_ids(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestAged(t, w, 30*24*time.Hour)
	scratchRequestAged(t, w, 30*24*time.Hour)
	moved, _ := w.Trash().StaleDrafts(24*time.Hour, nil)
	if len(moved) != 2 {
		t.Fatalf("moved %+v", moved)
	}

	errOne := w.Trash().Delete(moved[0].ID)
	errOdd := w.Trash().Delete("../x")
	afterOne, _ := w.Trash().List()
	errAll := w.Trash().Empty()
	afterAll, _ := w.Trash().List()

	if errOne != nil || errOdd == nil || len(afterOne) != 1 || errAll != nil || len(afterAll) != 0 {
		t.Fatalf("errors %v %v %v, left %d then %d", errOne, errOdd, errAll, len(afterOne), len(afterAll))
	}
	if _, err := w.Trash().Restore("../x"); err == nil {
		t.Fatal("an odd id was restored")
	}
}

// Before: Trash.Restore joined the Files and Path of item.json into paths
// unchecked, so an edited item.json could write outside Scratch. Now such an
// item is left out of the trash list and refused on restore.
func TestRestoreFromTrash_Given_a_tampered_item_When_restoring_Then_refuses_and_writes_nothing(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*TrashedItem)
	}{
		{"file climbs out", func(i *TrashedItem) { i.Files = append(i.Files, "requests/../../../escape.txt") }},
		{"absolute file", func(i *TrashedItem) { i.Files = []string{"/tmp/escape.txt"} }},
		{"file outside the item's path", func(i *TrashedItem) { i.Files = []string{"requests/other.req.yaml"} }},
		{"path climbs out", func(i *TrashedItem) { i.Path = "../x" }},
		{"unknown kind", func(i *TrashedItem) { i.Kind = "secret" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := demoWorkspace(t)
			scratchRequestAged(t, w, 30*24*time.Hour)
			moved, _ := w.Trash().StaleDrafts(24*time.Hour, nil)
			if len(moved) != 1 {
				t.Fatalf("moved %+v", moved)
			}
			item := moved[0]
			tt.mutate(&item)
			data, _ := json.Marshal(item)
			if err := os.WriteFile(filepath.Join(w.trashDir(), item.ID, "item.json"), data, 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := w.Trash().Restore(item.ID)
			listed, _ := w.Trash().List()
			deleteErr := w.Trash().Delete(item.ID)

			if err == nil || len(listed) != 0 {
				t.Fatalf("restore error %v, %d listed", err, len(listed))
			}
			if deleteErr != nil {
				t.Fatalf("a refused item must still be deletable: %v", deleteErr)
			}
		})
	}
}

// Before: deleting a request or flow in the tree removed its files at once and nothing could bring them back.
func TestDeleteRequestToTrash_should_keep_the_files_and_restore_them_to_the_same_collection(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	source := requestOf(t, w, target)

	item, err := w.Trash().DeleteRequest(target)

	_, _, gone := w.requestFor(target)
	_, statErr := os.Stat(source.File)
	if err != nil || gone == nil || !os.IsNotExist(statErr) || item.Collection != target.Collection || item.Path != source.Path {
		t.Fatalf("err %v still found %v stat %v item %+v", err, gone == nil, statErr, item)
	}
	path, err := w.Trash().Restore(item.ID)
	back, backErr := os.Stat(source.File)
	if err != nil || path != source.Path || backErr != nil || back.Size() == 0 {
		t.Fatalf("restored as %q, %v; file %v", path, err, backErr)
	}
	if trash, _ := w.Trash().List(); len(trash) != 0 {
		t.Fatalf("the restored item is still in the trash: %+v", trash)
	}
}

func TestRestoreFromTrash_should_use_a_free_name_when_a_new_request_took_the_old_one(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	source := requestOf(t, w, target)
	item, err := w.Trash().DeleteRequest(target)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Requests().New(target.Collection, source.Path); err != nil {
		t.Fatalf("making a new request at the freed path: %v", err)
	}

	path, err := w.Trash().Restore(item.ID)

	if err != nil || path != source.Path+"-restored" {
		t.Fatalf("restored as %q, %v", path, err)
	}
}

func TestDeleteFlowToTrash_should_take_the_layout_along_and_bring_both_back(t *testing.T) {
	w := demoWorkspace(t)
	target, source := userCreation(t, w)
	layout := layoutFile(source.File)
	if err := os.WriteFile(layout, []byte("nodes: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteFlow(target)

	_, flowStat := os.Stat(source.File)
	_, layoutStat := os.Stat(layout)
	if err != nil || !os.IsNotExist(flowStat) || !os.IsNotExist(layoutStat) || len(item.Files) != 2 {
		t.Fatalf("err %v flow %v layout %v item %+v", err, flowStat, layoutStat, item)
	}
	if _, err := w.Trash().Restore(item.ID); err != nil {
		t.Fatal(err)
	}
	_, flowBack := os.Stat(source.File)
	_, layoutBack := os.Stat(layout)
	if flowBack != nil || layoutBack != nil {
		t.Fatalf("after restoring: flow %v layout %v", flowBack, layoutBack)
	}
}

func TestRestoreFromTrash_Given_the_collection_is_gone_Then_puts_the_deleted_request_in_Scratch(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	item, err := w.Trash().DeleteRequest(target)
	if err != nil {
		t.Fatal(err)
	}
	item.Collection = "no-such-collection"
	data, _ := json.Marshal(item)
	if err := os.WriteFile(filepath.Join(w.trashDir(), item.ID, "item.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	path, err := w.Trash().Restore(item.ID)

	if err != nil || path == "" || len(scratchRequests(t, w)) != 1 {
		t.Fatalf("restored %q, %v; Scratch holds %d", path, err, len(scratchRequests(t, w)))
	}
}

func TestDeleteRequestToTrash_Given_an_unknown_request_Then_nothing_is_trashed(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	target.Request = "nope"

	_, err := w.Trash().DeleteRequest(target)

	if err == nil {
		t.Fatal("an unknown request must be an error")
	}
	if trash, _ := w.Trash().List(); len(trash) != 0 {
		t.Fatalf("trash %+v", trash)
	}
}

// Before: a folder was removed for good, the one delete in the tree that had no Trash and no Undo.
func TestDeleteFolderToTrash_should_keep_the_whole_folder_and_bring_it_back(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	login := loginTarget(t, w)
	source := requestOf(t, w, login)
	folder := filepath.Dir(source.File)
	if err := os.WriteFile(filepath.Join(folder, "_folder.yaml"), []byte("name: Auth\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "auth")

	_, statErr := os.Stat(folder)
	_, found := w.Requests().Find("auth/login", "")
	if err != nil || !os.IsNotExist(statErr) || found == nil || item.Kind != TrashFolder || item.Tree != "requests" || item.Path != "auth" || item.CollectionName != c.Manifest.Name {
		t.Fatalf("err %v stat %v found %v item %+v", err, statErr, found, item)
	}
	path, err := w.Trash().Restore(item.ID)
	_, backErr := os.Stat(source.File)
	_, folderFile := os.Stat(filepath.Join(folder, "_folder.yaml"))
	if err != nil || path != "auth" || backErr != nil || folderFile != nil {
		t.Fatalf("restored as %q, %v; request %v, _folder.yaml %v", path, err, backErr, folderFile)
	}
	if trash, _ := w.Trash().List(); len(trash) != 0 {
		t.Fatalf("still in the trash: %+v", trash)
	}
}

func TestDeleteFolderToTrash_Given_a_folder_made_again_Then_the_restored_one_takes_a_free_name(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	item, err := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "auth")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Collections().NewFolder(c.Manifest.ID, "requests", "auth"); err != nil {
		t.Fatal(err)
	}

	path, err := w.Trash().Restore(item.ID)

	if err != nil || path != "auth-restored" {
		t.Fatalf("restored as %q, %v", path, err)
	}
}

func TestDeleteFolderToTrash_Given_a_bad_path_or_a_missing_folder_Then_nothing_is_trashed(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	_, bad := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "../x")
	_, missing := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "nowhere")

	trash, _ := w.Trash().List()
	if bad == nil || missing == nil || len(trash) != 0 {
		t.Fatalf("bad %v missing %v trash %+v", bad, missing, trash)
	}
}

func TestRestoreFromTrash_Given_a_tampered_folder_item_Then_refuses(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	item, err := w.Trash().DeleteFolder(c.Manifest.ID, "requests", "auth")
	if err != nil {
		t.Fatal(err)
	}
	item.Tree = "../.."
	data, _ := json.Marshal(item)
	if err := os.WriteFile(filepath.Join(w.trashDir(), item.ID, "item.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = w.Trash().Restore(item.ID)

	if err == nil {
		t.Fatal("restored an item whose tree points outside the collection")
	}
}

// Before: discarding a draft collection deleted it and its data on the spot.
func TestTrashDraft_should_keep_the_collection_and_its_data_and_mount_it_again_on_restore(t *testing.T) {
	w := demoWorkspace(t)
	draft, err := w.Drafts().New("Sketch")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Requests().New(draft.ID, "ping"); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(w.Collections().DataDir(draft.ID), 0o750); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(w.Collections().DataDir(draft.ID), "history.txt")
	if err := os.WriteFile(marker, []byte("sent"), 0o600); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(w.draftsDir(), string(draft.ID))

	item, err := w.Trash().Draft(draft.ID)

	if err != nil || item.Kind != TrashCollection || item.Name != "Sketch" || w.Drafts().Is(draft.ID) || workspace.DirExists(root) || workspace.DirExists(w.Collections().DataDir(draft.ID)) {
		t.Fatalf("err %v item %+v", err, item)
	}
	name, err := w.Trash().Restore(item.ID)
	data, readErr := os.ReadFile(marker)
	if err != nil || name != "Sketch" || !w.Drafts().Is(draft.ID) || readErr != nil || string(data) != "sent" {
		t.Fatalf("restored %q, %v; draft %v; data %q, %v", name, err, w.Drafts().Is(draft.ID), data, readErr)
	}
	kept := 0
	for _, c := range w.Collections().List() {
		if c.Manifest.ID == draft.ID {
			kept = len(c.Requests)
		}
	}
	if kept != 1 {
		t.Fatalf("the restored draft holds %d requests, want its one", kept)
	}
}

func TestTrashDraft_Given_a_collection_in_a_folder_of_the_users_Then_refuses_and_touches_nothing(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	_, err := w.Trash().Draft(c.Manifest.ID)

	if !errors.Is(err, ErrNotDraft) || !workspace.DirExists(c.Root) {
		t.Fatalf("err %v", err)
	}
}

// scratchRequestsAged makes n try-out requests in Scratch, the first one the oldest, and returns their targets.
func scratchRequestsAged(t *testing.T, w *Workspace, n int) []RequestTarget {
	t.Helper()
	var out []RequestTarget
	for i := range n {
		target, _ := scratchRequestAged(t, w, time.Duration(n-i)*time.Hour)
		out = append(out, target)
	}
	return out
}

func scratchPaths(t *testing.T, w *Workspace) map[string]bool {
	t.Helper()
	got := map[string]bool{}
	for _, r := range scratchRequests(t, w) {
		got[r.Path] = true
	}
	return got
}

func TestTrashExcessDrafts_Given_more_drafts_than_the_limit_Then_the_oldest_go_to_the_trash_not_away_for_good(t *testing.T) {
	// Before: nothing limited how many drafts piled up in Scratch.
	w := demoWorkspace(t)
	targets := scratchRequestsAged(t, w, 5)
	_, oldest, _ := w.requestFor(targets[0])
	_, second, _ := w.requestFor(targets[1])

	moved, err := w.Trash().ExcessDrafts(3, nil)

	trash, _ := w.Trash().List()
	if err != nil || len(moved) != 2 || len(trash) != 2 || len(scratchRequests(t, w)) != 3 {
		t.Fatalf("moved %+v, %v; trash %d, scratch %d", moved, err, len(trash), len(scratchRequests(t, w)))
	}
	if moved[0].Path != oldest.Path || moved[1].Path != second.Path {
		t.Fatalf("moved %q then %q, want the oldest %q then %q", moved[0].Path, moved[1].Path, oldest.Path, second.Path)
	}
	for _, it := range trash {
		if it.Collection != "" {
			t.Errorf("%s was recorded as deleted from a collection", it.Path)
		}
	}
}

func TestTrashExcessDrafts_Given_the_count_is_at_or_under_the_limit_or_the_limit_is_bad_Then_moves_nothing(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestsAged(t, w, 3)

	atLimit, err1 := w.Trash().ExcessDrafts(3, nil)
	zero, err2 := w.Trash().ExcessDrafts(0, nil)

	if err1 != nil || err2 != nil || len(atLimit)+len(zero) != 0 || len(scratchRequests(t, w)) != 3 {
		t.Fatalf("moved %+v %+v, %v %v", atLimit, zero, err1, err2)
	}
}

func TestTrashExcessDrafts_Given_a_draft_is_open_Then_it_stays_and_the_next_oldest_goes(t *testing.T) {
	w := demoWorkspace(t)
	targets := scratchRequestsAged(t, w, 3)
	openID := targets[0].Request

	moved, err := w.Trash().ExcessDrafts(2, func(kind string, id model.ID) bool { return kind == TrashRequest && id == openID })

	_, open, _ := w.requestFor(targets[0])
	if err != nil || len(moved) != 1 || !scratchPaths(t, w)[open.Path] {
		t.Fatalf("moved %+v, %v; the open draft %q left Scratch", moved, err, open.Path)
	}
}

func TestRestoreFromTrash_Given_a_draft_moved_by_the_count_rule_Then_the_count_rule_leaves_it_alone(t *testing.T) {
	// Before: a restored draft was the oldest in Scratch, so the very next sweep put it back in the trash.
	w := demoWorkspace(t)
	targets := scratchRequestsAged(t, w, 3)
	_, oldest, _ := w.requestFor(targets[0])
	moved, _ := w.Trash().ExcessDrafts(2, nil)
	if len(moved) != 1 || moved[0].Path != oldest.Path {
		t.Fatalf("moved %+v", moved)
	}
	restoredPath, err := w.Trash().Restore(moved[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	again, err := w.Trash().ExcessDrafts(2, nil)

	if err != nil || len(again) != 1 || again[0].Path == restoredPath {
		t.Fatalf("moved %+v, %v: the restored draft %q must stay", again, err, restoredPath)
	}
	if !scratchPaths(t, w)[restoredPath] {
		t.Fatalf("the restored draft %q is not in Scratch any more", restoredPath)
	}
}

func TestRestoreFromTrash_Given_a_restored_draft_Then_the_age_rule_leaves_it_alone(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestAged(t, w, 30*24*time.Hour)
	moved, _ := w.Trash().StaleDrafts(24*time.Hour, nil)
	restoredPath, err := w.Trash().Restore(moved[0].ID)
	if err != nil {
		t.Fatal(err)
	}

	again, err := w.Trash().StaleDrafts(24*time.Hour, nil)

	if err != nil || len(again) != 0 || !scratchPaths(t, w)[restoredPath] {
		t.Fatalf("moved %+v, %v", again, err)
	}
}

func TestRestoreFromTrash_Given_a_restored_draft_is_changed_Then_the_automatic_rules_apply_to_it_again(t *testing.T) {
	w := demoWorkspace(t)
	scratchRequestAged(t, w, 30*24*time.Hour)
	moved, _ := w.Trash().StaleDrafts(24*time.Hour, nil)
	restoredPath, _ := w.Trash().Restore(moved[0].ID)
	var file string
	for _, r := range scratchRequests(t, w) {
		if r.Path == restoredPath {
			file = r.File
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(file, old, old); err != nil { // written again, though still old enough to be stale
		t.Fatal(err)
	}

	again, err := w.Trash().StaleDrafts(24*time.Hour, nil)

	if err != nil || len(again) != 1 {
		t.Fatalf("moved %+v, %v", again, err)
	}
}

func TestRestoreFromTrash_Given_a_deleted_request_comes_back_to_its_collection_Then_nothing_is_kept_from_the_rules(t *testing.T) {
	w := demoWorkspace(t)
	target := touchedScratchRequest(t, w)
	item, _ := w.Trash().DeleteRequest(target)
	if _, err := w.Trash().Restore(item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(w.keptDraftsFile()); err != nil {
		t.Fatalf("a request restored into Scratch should be remembered: %v", err)
	}
}

func TestPurgeTrashOlderThan_Given_items_moved_before_and_after_the_cutoff_Then_only_the_old_ones_are_removed_for_good(t *testing.T) {
	// Before: the trash kept what it got until the person emptied it.
	w := demoWorkspace(t)
	var ids []string
	for range 3 {
		target := touchedScratchRequest(t, w)
		item, err := w.Trash().DeleteRequest(target)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	for i, ago := range []time.Duration{31 * 24 * time.Hour, 29 * 24 * time.Hour} { // the third was moved just now
		item, _ := w.readTrashed(ids[i])
		item.TrashedAt = time.Now().Add(-ago).UTC()
		if err := w.writeTrashed(item); err != nil {
			t.Fatal(err)
		}
	}

	removed, err := w.Trash().PurgeOlderThan(30 * 24 * time.Hour)

	left, _ := w.Trash().List()
	if err != nil || removed != 1 || len(left) != 2 {
		t.Fatalf("removed %d, %v; left %+v", removed, err, left)
	}
	if _, err := os.Stat(filepath.Join(w.trashDir(), ids[0])); !os.IsNotExist(err) {
		t.Fatalf("the 31 day old item is still on disk: %v", err)
	}
	if none, err := w.Trash().PurgeOlderThan(0); none != 0 || err != nil {
		t.Fatalf("an age of 0 removed %d, %v", none, err)
	}
}

func TestDeleteToTrash_Given_a_notebook_or_flow_that_is_not_there_or_a_name_that_leaves_the_folder_Then_nothing_is_trashed(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	cases := []struct {
		name string
		do   func() error
		want error
	}{
		{"unknown notebook", func() error { _, err := w.Trash().DeleteNotebook(c, "nope"); return err }, ErrNoNotebook},
		{"a name that climbs out", func() error { _, err := w.Trash().DeleteNotebook(c, "../flowi"); return err }, ErrNotebookName},
		{"unknown collection", func() error { _, err := w.Trash().DeleteNotebook("01JA0000000000000000000099", "sign-in"); return err }, nil},
		{"unknown flow", func() error {
			_, err := w.Trash().DeleteFlow(FlowTarget{Collection: c, Flow: "01JA0000000000000000000099"})
			return err
		}, nil},
	}

	for _, tc := range cases {
		err := tc.do()

		if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: got %v", tc.name, err)
		}
	}
	if items, err := w.Trash().List(); err != nil || len(items) != 0 {
		t.Fatalf("the trash holds %+v, %v", items, err)
	}
}
