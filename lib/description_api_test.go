// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: the page listed a kept description with nothing to say whether any request still came from it.
func TestDescriptionRequests_should_count_the_requests_a_kept_description_makes_and_say_0_once_they_are_gone(t *testing.T) {
	w, c := petsCollection(t)
	importPetstore(t, w, c)
	kept, err := w.Specs().Kept(c)
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %+v err %v", kept, err)
	}

	got, err := w.Collections().DescriptionRequests(c)

	if err != nil || got[kept[0].Rel] == 0 {
		t.Fatalf("counts %v err %v, want the imported requests counted", got, err)
	}
	for _, col := range w.Collections().List() {
		for _, r := range col.Requests {
			if err := w.Requests().Delete(RequestTarget{Collection: c, Request: r.ID}); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, _ = w.Collections().DescriptionRequests(c)
	if n, ok := got[kept[0].Rel]; !ok || n != 0 {
		t.Fatalf("counts %v, want 0 for the description left over", got)
	}
}

// Before: a description kept by an import could not be removed from the window.
func TestRemoveDescription_should_remove_the_description_with_its_overlays_and_files_and_refuse_any_other_path(t *testing.T) {
	w, c := petsCollection(t)
	importPetstore(t, w, c)
	root := collectionRoot(t, w, c)
	kept, _ := w.Specs().Kept(c)
	spec := kept[0]
	extra := []string{spec.Edits, filepath.Join(filepath.Dir(spec.File), spec.Name+".overlay.yaml")}
	for _, f := range extra {
		if err := os.WriteFile(f, []byte("overlay: 1.0.0\nactions: []\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(spec.FilesDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(spec.FilesDir(), "a.yaml"), []byte("a: 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(root, "flowi.yaml")

	for _, bad := range []string{"flowi.yaml", "descriptions/nope.openapi.yaml", "../flowi.yaml", "descriptions/../flowi.yaml", ""} {
		if err := w.Collections().RemoveDescription(c, bad); !errors.Is(err, ErrNoDescription) {
			t.Fatalf("%q: %v, want ErrNoDescription", bad, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("a refused path must touch nothing: %v", err)
	}

	if err := w.Collections().RemoveDescription(c, spec.Rel); err != nil {
		t.Fatal(err)
	}

	for _, gone := range append([]string{spec.File, spec.FilesDir()}, extra...) {
		if _, err := os.Stat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s should be gone: %v", gone, err)
		}
	}
	if left, _ := w.Specs().Kept(c); len(left) != 0 {
		t.Fatalf("still kept: %+v", left)
	}
	if len(w.Collections().List()[0].Requests) == 0 {
		t.Fatal("the requests it made stay")
	}
}

// Before: a description imported into a folder ("Messaging") counted none of its requests, because the paths it
// imports to have no folder, and the page told the person that nothing was left of it.
func TestCountMade_should_match_a_request_in_any_folder_and_count_each_request_once(t *testing.T) {
	paths := []string{"kafkaSendInbox", "kafkaReceiveTicks", "pets/list"}
	requests := []model.Request{
		{Path: "Messaging/kafkaSendInbox"},
		{Path: "kafkaReceiveTicks"},
		{Path: "a/b/pets/list"},
		{Path: "Messaging/other"},
		{Path: "Messaging/kafkaSendInbox2"},
		{Path: "list"},
	}

	if got := countMade(paths, requests); got != 3 {
		t.Fatalf("got %d, want 3 (a folder in front is fine, a different name or a shorter end is not)", got)
	}
	if got := countMade(nil, requests); got != 0 {
		t.Fatalf("no paths: %d", got)
	}
}
