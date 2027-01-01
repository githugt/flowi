// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func trashWith(items ...flowi.TrashedItem) *vmtest.Backend {
	return &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Trash: items}
}

func TestTrashService_State_Given_items_deleted_from_open_and_closed_collections_and_drafts_Then_each_says_where_Restore_puts_it(t *testing.T) {
	// Arrange: the open collection is called Shop, and its current name is the one shown as where an item lands
	at := time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)
	b := trashWith(
		flowi.TrashedItem{ID: "T1", Kind: flowi.TrashRequest, Name: "Login", Path: "auth/login", Collection: "C1", CollectionName: "Pets", TrashedAt: at},
		flowi.TrashedItem{ID: "T2", Kind: flowi.TrashRequest, Name: "Old", Path: "old", Collection: "C-gone", CollectionName: "Retired", TrashedAt: at},
		flowi.TrashedItem{ID: "T3", Kind: flowi.TrashRequest, Name: "untitled", Path: "untitled", TrashedAt: at},
		flowi.TrashedItem{ID: "T4", Kind: flowi.TrashCollection, Name: "Scratch work", TrashedAt: at},
	)
	svc := trashApp(t, b)

	// Act
	got := svc.State()

	// Assert
	if len(got.Items) != 4 || got.Error != "" {
		t.Fatalf("state %+v", got)
	}
	byID := map[string]string{}
	for _, it := range got.Items {
		byID[it.ID] = it.Lands + "|" + it.LandsNote
	}
	if byID["T1"] != "Shop|" {
		t.Errorf("an item of an open collection lands in it: %q", byID["T1"])
	}
	if lands, note, _ := strings.Cut(byID["T2"], "|"); lands != "Drafts" || !strings.Contains(note, "Retired is not open any more") {
		t.Errorf("an item of a closed collection lands in the Drafts and says why: %q", byID["T2"])
	}
	if lands, note, _ := strings.Cut(byID["T3"], "|"); lands != "Drafts" || note != "" {
		t.Errorf("a draft lands in the Drafts: %q", byID["T3"])
	}
	if lands, _, _ := strings.Cut(byID["T4"], "|"); lands != "Collections, as a draft" {
		t.Errorf("a collection lands as a draft: %q", byID["T4"])
	}
}

func TestTrashService_Restore_Given_an_item_Then_it_leaves_the_trash_and_its_path_comes_back_and_an_unknown_item_is_an_error(t *testing.T) {
	// Arrange
	svc := trashApp(t, trashWith(flowi.TrashedItem{ID: "T1", Kind: flowi.TrashRequest, Name: "Login", Path: "auth/login", Collection: "C1"}))

	// Act
	_, missingErr := svc.Restore("nope")
	path, err := svc.Restore("T1")

	// Assert
	if missingErr == nil || err != nil || path != "auth/login" || len(svc.State().Items) != 0 {
		t.Fatalf("missing %v; restored %q, %v; left %d", missingErr, path, err, len(svc.State().Items))
	}
}

func TestTrashService_Delete_and_Empty_Given_items_Then_they_are_removed_for_good_one_at_a_time_or_all_at_once(t *testing.T) {
	// Arrange
	svc := trashApp(t, trashWith(
		flowi.TrashedItem{ID: "T1", Kind: flowi.TrashRequest, Name: "A", Path: "a", Collection: "C1"},
		flowi.TrashedItem{ID: "T2", Kind: flowi.TrashRequest, Name: "B", Path: "b", Collection: "C1"},
		flowi.TrashedItem{ID: "T3", Kind: flowi.TrashFlow, Name: "C", Path: "c", Collection: "C1"},
	))

	// Act
	deleted := svc.Delete("T2")
	afterOne := svc.State().Items
	emptied := svc.Empty()
	afterAll := svc.State().Items

	// Assert
	if deleted != "" || len(afterOne) != 2 || afterOne[0].ID != "T1" || afterOne[1].ID != "T3" {
		t.Fatalf("delete %q left %+v", deleted, afterOne)
	}
	if emptied != "" || len(afterAll) != 0 {
		t.Fatalf("empty %q left %+v", emptied, afterAll)
	}
}

func TestTrashService_State_Given_an_item_in_a_folder_and_a_purge_age_Then_it_says_where_it_was_and_how_long_it_has(t *testing.T) {
	// Before: a row gave only the time it was moved, and nothing said when it would be gone.
	// The first item is a second old. Before: it was made "now", and the Windows clock could give the same time again
	// when the row was worked out, which leaves 100% and not the 99 expected here.
	svc := trashApp(t, trashWith(
		flowi.TrashedItem{ID: "T1", Kind: flowi.TrashRequest, Name: "Refund", Path: "orders/refund", Collection: "C1", TrashedAt: time.Now().Add(-time.Second)},
		flowi.TrashedItem{ID: "T2", Kind: flowi.TrashRequest, Name: "Old", Path: "old", TrashedAt: time.Now().Add(-27 * 24 * time.Hour)},
	))

	got := svc.State()

	first, second := got.Items[0], got.Items[1]
	if got.Purge != "30 days" || first.Day != "Today" || first.DaysLeft != 30 || first.Left != 99 || !strings.HasSuffix(first.Where, " › orders") {
		t.Errorf("first %+v, purge %q", first, got.Purge)
	}
	if second.Day != "Earlier" || second.DaysLeft != 3 || second.Where != "Drafts" {
		t.Errorf("second %+v", second)
	}
}

func TestTrashService_State_Given_nothing_is_purged_by_itself_Then_no_item_counts_down(t *testing.T) {
	b := trashWith(flowi.TrashedItem{ID: "T1", Kind: flowi.TrashRequest, Name: "A", Path: "a", TrashedAt: time.Now()})
	b.Values = map[string]any{"ui.trash_purge_after": time.Duration(0)}

	got := trashApp(t, b).State()

	if got.Purge != "" || got.Items[0].DaysLeft != -1 {
		t.Errorf("state %+v", got)
	}
}

func TestTrashService_State_Given_a_deleted_folder_Then_it_says_how_many_requests_went_with_it(t *testing.T) {
	// Before: a folder of many requests looked the same as an empty one.
	svc := trashApp(t, trashWith(flowi.TrashedItem{ID: "T1", Kind: flowi.TrashFolder, Name: "legacy", Path: "legacy", Collection: "C1",
		Files: []string{"requests/legacy/_folder.yaml", "requests/legacy/a.yaml", "requests/legacy/b.yaml"}}))

	got := svc.State().Items[0].What

	if got != "folder · 2 requests" {
		t.Errorf("what %q", got)
	}
}
