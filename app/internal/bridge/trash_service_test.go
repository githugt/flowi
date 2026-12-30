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
