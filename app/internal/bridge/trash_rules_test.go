// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func trashApp(t *testing.T, b *vmtest.Backend) *bridge.TrashService {
	t.Helper()
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	return app.Trash()
}

func drafts(n int) []flowi.TrashedItem {
	var out []flowi.TrashedItem
	for i := range n { // oldest first
		out = append(out, flowi.TrashedItem{ID: "T" + string(rune('1'+i)), Kind: flowi.TrashRequest, Name: "RQ" + string(rune('1'+i)), Path: "untitled-" + string(rune('1'+i))})
	}
	return out
}

func TestTrashService_Sweep_Given_the_count_rule_is_off_by_default_Then_many_drafts_are_left_alone(t *testing.T) {
	// Before: there was no count rule, and the age rule was on by default.
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, StaleDrafts: drafts(30)}
	svc := trashApp(t, b)

	moved := svc.Sweep(nil)

	if moved != 0 || len(svc.State().Items) != 0 {
		t.Fatalf("moved %d with every rule at its default", moved)
	}
}

func TestTrashService_Sweep_Given_the_count_rule_is_on_Then_the_oldest_beyond_the_limit_go_to_the_trash(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()},
		Values:      map[string]any{"ui.drafts_trash_over_enabled": true, "ui.drafts_trash_over": int64(3)},
		StaleDrafts: drafts(5)}
	svc := trashApp(t, b)

	moved := svc.Sweep(nil)

	view := svc.State()
	if moved != 2 || len(view.Items) != 2 || view.Items[0].Path != "untitled-1" || view.Items[1].Path != "untitled-2" {
		t.Fatalf("moved %d, trash %+v, want the two oldest", moved, view.Items)
	}
}

func TestTrashService_Sweep_Given_the_count_rule_is_on_but_the_drafts_fit_Then_nothing_moves(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()},
		Values:      map[string]any{"ui.drafts_trash_over_enabled": true},
		StaleDrafts: drafts(20)} // the limit is its default, 20
	svc := trashApp(t, b)

	moved := svc.Sweep(nil)

	if moved != 0 {
		t.Fatalf("moved %d with 20 drafts and a limit of 20", moved)
	}
}

func TestTrashService_Sweep_Given_an_item_older_than_the_purge_age_Then_it_is_deleted_for_good(t *testing.T) {
	// Before: the trash kept everything until the person emptied it.
	now := time.Now()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Values: map[string]any{"ui.trash_purge_after": 720 * time.Hour}, Trash: []flowi.TrashedItem{
		{ID: "OLD", Kind: flowi.TrashRequest, Name: "old", Path: "old", TrashedAt: now.Add(-31 * 24 * time.Hour)},
		{ID: "NEW", Kind: flowi.TrashRequest, Name: "new", Path: "new", TrashedAt: now.Add(-29 * 24 * time.Hour)},
	}}
	svc := trashApp(t, b)

	svc.Sweep(nil)

	view := svc.State()
	if len(view.Items) != 1 || view.Items[0].ID != "NEW" {
		t.Fatalf("trash %+v, want only the item moved 29 days ago", view.Items)
	}
}

func TestTrashService_Sweep_Given_the_purge_age_is_zero_Then_nothing_is_deleted_for_good(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Values: map[string]any{"ui.trash_purge_after": time.Duration(0)}, Trash: []flowi.TrashedItem{
		{ID: "OLD", Kind: flowi.TrashRequest, Name: "old", Path: "old", TrashedAt: time.Now().Add(-400 * 24 * time.Hour)},
	}}
	svc := trashApp(t, b)

	svc.Sweep(nil)

	if len(svc.State().Items) != 1 {
		t.Fatalf("trash %+v", svc.State().Items)
	}
}

func TestTrashService_Sweep_Given_the_defaults_Then_the_purge_age_is_30_days(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Trash: []flowi.TrashedItem{
		{ID: "OLD", Kind: flowi.TrashRequest, Name: "old", Path: "old", TrashedAt: time.Now().Add(-31 * 24 * time.Hour)},
		{ID: "NEW", Kind: flowi.TrashRequest, Name: "new", Path: "new", TrashedAt: time.Now().Add(-29 * 24 * time.Hour)},
	}}
	svc := trashApp(t, b)

	svc.Sweep(nil)

	if got := svc.State().Items; len(got) != 1 || got[0].ID != "NEW" {
		t.Fatalf("trash %+v", got)
	}
}
