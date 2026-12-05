// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

func TestWorkspace_withHeld_Given_a_value_the_files_do_not_say_When_listing_kept_names_Then_it_is_known(t *testing.T) {
	// Before: only the saved files named kept values, so an unsaved extract row that kept a value left the name
	// "not set" in the editor and without completion, although the send read it fine.
	w := &Workspace{saved: engine.NewSaved()}
	w.saved.Keep(model.KeepCollection, "c1", "", "example_id", 55)
	w.saved.Keep(model.KeepRequest, "c1", "other", "hidden", 1)
	target := RequestTarget{Collection: "c1", Request: "r1"}

	got := w.withHeld(nil, target)

	if len(got) != 1 || got[0].Name != "example_id" || got[0].Scope != model.KeepCollection || got[0].Source != heldSource {
		t.Fatalf("kept names = %+v, want only example_id kept for the collection", got)
	}
}

func TestWorkspace_withHeld_Given_a_name_the_files_already_say_When_listing_Then_it_is_listed_once(t *testing.T) {
	w := &Workspace{saved: engine.NewSaved()}
	w.saved.Keep(model.KeepGlobal, "", "", "page", 3)
	known := []KeptName{{Name: "page", Scope: model.KeepGlobal, Source: "list.yaml"}}

	got := w.withHeld(known, RequestTarget{Collection: "c1", Request: "r1"})

	if len(got) != 1 || got[0].Source != "list.yaml" {
		t.Fatalf("kept names = %+v, want the one the file names", got)
	}
}
