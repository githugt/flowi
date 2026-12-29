// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// syncedCollection is a collection that imported the petstore description (kept as "imported") and the workflow that
// reads the name of a pet.
func syncedCollection(t *testing.T) (*Workspace, model.ID) {
	t.Helper()
	w, c := petsCollection(t)
	importPetstore(t, w, c)
	plan, err := w.previewImport(ImportArazzo, []byte(fetchNameWorkflow), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	return w, c
}

const keptName = "imported"

// newerPetstore is the description after its owner removed the name of a pet and made the limit of the list required.
func newerPetstore(t *testing.T) []byte {
	t.Helper()
	text := string(readFixture(t, "openapi/testdata/petstore30.yaml"))
	for _, edit := range [][2]string{
		{"        name: { type: string }\n        age:", "        age:"},
		{"        - name: limit\n          in: query\n", "        - name: limit\n          in: query\n          required: true\n"},
	} {
		if strings.Count(text, edit[0]) != 1 {
			t.Fatalf("%q is in the fixture %d times", edit[0], strings.Count(text, edit[0]))
		}
		text = strings.Replace(text, edit[0], edit[1], 1)
	}
	return []byte(text)
}

// treeOf is every file under a collection and what it holds, to say nothing was written.
func treeOf(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		out[p] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func rootOf(t *testing.T, w *Workspace, c model.ID) string {
	t.Helper()
	for _, col := range w.Collections().List() {
		if col.Manifest.ID == c {
			return col.Root
		}
	}
	t.Fatalf("no collection %s", c)
	return ""
}

func kindsOfSync(s SpecSync) []string {
	var out []string
	for _, c := range s.Changes {
		out = append(out, c.Kind)
	}
	return out
}

func TestSync_Given_a_newer_description_When_asked_Then_it_says_what_changed_and_what_it_reaches_and_writes_nothing(t *testing.T) {
	// Before: n/a. A newer description could only be imported blind, and the first sign of a break was a failing run.
	w, c := syncedCollection(t)
	before := treeOf(t, rootOf(t, w, c))

	s, err := w.Specs().Sync(c, keptName, newerPetstore(t))

	if err != nil {
		t.Fatal(err)
	}
	want := []string{"param_now_required", "response_field_removed", "response_field_removed", "response_field_removed", "body_field_removed", "response_field_removed"}
	if !slices.Equal(kindsOfSync(s), want) || s.Breaking != 6 || s.Safe != 0 {
		t.Errorf("changes %v, breaking %d, safe %d; want %v", kindsOfSync(s), s.Breaking, s.Safe, want)
	}
	if slices.Contains(s.Requests, "pets/listPets") {
		t.Error("listPets already sends the limit that became required, so it must not be reached")
	}
	if !slices.Contains(s.Flows, "arazzo/fetchName") || !slices.Contains(s.Requests, "pets/getPet") {
		t.Errorf("a flow that reads the removed name and the request it runs must be reached: flows %v requests %v", s.Flows, s.Requests)
	}
	if len(s.Plan.Files) == 0 {
		t.Error("the sync has no plan to write")
	}
	if after := treeOf(t, rootOf(t, w, c)); !maps.Equal(before, after) {
		t.Error("Sync wrote to the collection")
	}
}

func TestSync_Given_the_description_that_is_kept_When_asked_Then_nothing_changed(t *testing.T) {
	w, c := syncedCollection(t)

	s, err := w.Specs().Sync(c, keptName, readFixture(t, "openapi/testdata/petstore30.yaml"))

	if err != nil || len(s.Changes) != 0 || len(s.Hits) != 0 || len(s.Requests) != 0 {
		t.Errorf("err %v, changes %v, hits %d", err, kindsOfSync(s), len(s.Hits))
	}
}

func TestApplySync_Given_it_was_not_confirmed_Then_nothing_is_written(t *testing.T) {
	w, c := syncedCollection(t)
	s, err := w.Specs().Sync(c, keptName, newerPetstore(t))
	if err != nil {
		t.Fatal(err)
	}
	before := treeOf(t, rootOf(t, w, c))

	err = w.Specs().ApplySync(s, false)

	if !errors.Is(err, ErrSyncNotConfirmed) || !maps.Equal(before, treeOf(t, rootOf(t, w, c))) {
		t.Errorf("err %v, or the collection changed", err)
	}
}

func TestApplySync_Given_it_was_confirmed_Then_a_second_sync_of_the_same_description_has_nothing_to_change(t *testing.T) {
	w, c := syncedCollection(t)
	next := newerPetstore(t)
	s, err := w.Specs().Sync(c, keptName, next)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Specs().ApplySync(s, true); err != nil {
		t.Fatal(err)
	}
	again, err := w.Specs().Sync(c, keptName, next)

	if err != nil || len(again.Changes) != 0 {
		t.Errorf("err %v, changes left after applying: %v", err, kindsOfSync(again))
	}
	kept, err := w.Specs().Kept(c)
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept %v err %v", kept, err)
	}
	if got := readFixture(t, kept[0].File); string(got) != string(next) {
		t.Error("the kept description is not the new one")
	}
}

func TestApplySync_Given_a_request_was_edited_Then_the_edit_survives_the_sync(t *testing.T) {
	w, c := syncedCollection(t)
	edited := requestAt(t, w, c, "pets/getPet")
	edited.Description = "mine"
	if err := w.Requests().Save(RequestTarget{Collection: c, Request: edited.ID}, edited, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	s, err := w.Specs().Sync(c, keptName, newerPetstore(t))
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Specs().ApplySync(s, true); err != nil {
		t.Fatal(err)
	}

	got := requestAt(t, w, c, "pets/getPet")
	if got.Description != "mine" || got.ID != edited.ID {
		t.Errorf("description %q id %s, want mine and %s", got.Description, got.ID, edited.ID)
	}
}

func TestSync_Given_a_description_that_is_not_kept_or_is_swagger_2_Then_it_is_refused(t *testing.T) {
	w, c := syncedCollection(t)

	_, errUnknown := w.Specs().Sync(c, "nothing", newerPetstore(t))
	_, errOld := w.Specs().Sync(c, keptName, []byte("swagger: '2.0'\ninfo: {title: t, version: '1'}\npaths: {}\n"))

	if !errors.Is(errUnknown, ErrNoKeptSpec) || errOld == nil {
		t.Errorf("unknown: %v, swagger 2: %v", errUnknown, errOld)
	}
}

func TestSync_Given_no_name_and_one_kept_description_Then_it_is_the_one_compared(t *testing.T) {
	w, c := syncedCollection(t)

	s, err := w.Specs().Sync(c, "", newerPetstore(t))

	if err != nil || s.Name != keptName || len(s.Changes) == 0 {
		t.Errorf("err %v name %q changes %d", err, s.Name, len(s.Changes))
	}
}
