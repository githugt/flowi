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
	"github.com/githugt/flowi/lib/openapi"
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

func TestSync_Given_a_description_that_is_not_kept_or_is_not_openapi_Then_it_is_refused(t *testing.T) {
	w, c := syncedCollection(t)

	_, errUnknown := w.Specs().Sync(c, "nothing", newerPetstore(t))
	_, errOther := w.Specs().Sync(c, keptName, []byte("asyncapi: 3.0.0\ninfo: {title: t, version: '1'}\n"))

	if !errors.Is(errUnknown, ErrNoKeptSpec) || errOther == nil || !strings.Contains(errOther.Error(), "the new description") {
		t.Errorf("unknown: %v, not OpenAPI: %v", errUnknown, errOther)
	}
}

// swaggerCollection is a collection that imported the Swagger 2.0 fixture, kept as "imported".
func swaggerCollection(t *testing.T) (*Workspace, model.ID) {
	t.Helper()
	w, c := petsCollection(t)
	plan, err := w.previewImport(ImportOpenAPI, readFixture(t, "openapi/testdata/swagger2.yaml"), c)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}
	return w, c
}

// newerSwagger is the Swagger fixture after its owner made the verbose parameter of getExample required.
func newerSwagger(t *testing.T) []byte {
	t.Helper()
	text := string(readFixture(t, "openapi/testdata/swagger2.yaml"))
	const edit = "{name: verbose, in: query, type: boolean}"
	if strings.Count(text, edit) != 1 {
		t.Fatalf("%q is in the fixture %d times", edit, strings.Count(text, edit))
	}
	return []byte(strings.Replace(text, edit, "{name: verbose, in: query, type: boolean, required: true}", 1))
}

func TestSync_Given_a_kept_swagger_2_description_and_a_newer_one_When_asked_Then_it_says_what_changed(t *testing.T) {
	// Before: a Swagger 2.0 description on either side was refused with "convert it to OpenAPI 3 first", though the
	// importer reads Swagger, so a collection imported from one could not be synced.
	w, c := swaggerCollection(t)
	before := treeOf(t, rootOf(t, w, c))

	s, err := w.Specs().Sync(c, "", newerSwagger(t))

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"param_now_required"}; !slices.Equal(kindsOfSync(s), want) || s.Breaking != 1 {
		t.Errorf("changes %v, breaking %d; want %v", kindsOfSync(s), s.Breaking, want)
	}
	if !maps.Equal(before, treeOf(t, rootOf(t, w, c))) {
		t.Error("Sync wrote to the collection")
	}
	if len(s.Plan.Files) == 0 {
		t.Error("the sync has no plan to write")
	}
}

func TestSync_Given_a_kept_swagger_2_description_and_the_same_one_When_asked_Then_nothing_changed(t *testing.T) {
	w, c := swaggerCollection(t)

	s, err := w.Specs().Sync(c, "", readFixture(t, "openapi/testdata/swagger2.yaml"))

	if err != nil || len(s.Changes) != 0 {
		t.Errorf("err %v, changes %v", err, kindsOfSync(s))
	}
}

func TestSync_Given_a_kept_openapi_3_description_and_a_newer_swagger_2_one_When_asked_Then_the_same_changes_are_found(t *testing.T) {
	// Before: the newer description was refused whenever it was Swagger, even when the kept one was OpenAPI 3.
	w, c := petsCollection(t)
	converted, err := openapi.ToOpenAPI3(readFixture(t, "openapi/testdata/swagger2.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	plan, err := w.previewImport(ImportOpenAPI, converted, c)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}

	s, err := w.Specs().Sync(c, "", newerSwagger(t))

	if want := []string{"param_now_required"}; err != nil || !slices.Equal(kindsOfSync(s), want) {
		t.Errorf("err %v, changes %v; want %v", err, kindsOfSync(s), want)
	}
}

func TestApplySync_Given_a_swagger_2_description_and_it_was_confirmed_Then_the_new_one_is_kept(t *testing.T) {
	w, c := swaggerCollection(t)
	next := newerSwagger(t)
	s, err := w.Specs().Sync(c, "", next)
	if err != nil {
		t.Fatal(err)
	}

	if err := w.Specs().ApplySync(s, true); err != nil {
		t.Fatal(err)
	}

	again, err := w.Specs().Sync(c, "", next)
	if err != nil || len(again.Changes) != 0 {
		t.Errorf("err %v, changes left after applying: %v", err, kindsOfSync(again))
	}
}

func TestSync_Given_no_name_and_one_kept_description_Then_it_is_the_one_compared(t *testing.T) {
	w, c := syncedCollection(t)

	s, err := w.Specs().Sync(c, "", newerPetstore(t))

	if err != nil || s.Name != keptName || len(s.Changes) == 0 {
		t.Errorf("err %v name %q changes %d", err, s.Name, len(s.Changes))
	}
}

func TestSync_Given_a_newer_description_with_another_version_When_asked_Then_both_versions_are_reported(t *testing.T) {
	// Before: the result named the description only, so a review could not say which version it moved to.
	w, c := syncedCollection(t)
	next := strings.Replace(string(newerPetstore(t)), "  version: 1.4.0\n", "  version: 1.5.0\n", 1)

	s, err := w.Specs().Sync(c, keptName, []byte(next))

	if err != nil || s.FromVersion != "1.4.0" || s.ToVersion != "1.5.0" {
		t.Errorf("err %v, versions %q to %q; want 1.4.0 to 1.5.0", err, s.FromVersion, s.ToVersion)
	}
}

func TestSync_Given_a_swagger_2_description_When_asked_Then_its_version_is_read_too(t *testing.T) {
	// Before: n/a. A Swagger description is converted to compare, and the version must survive the reading.
	w, c := swaggerCollection(t)

	s, err := w.Specs().Sync(c, "", newerSwagger(t))

	if err != nil || s.FromVersion != "1.0" || s.ToVersion != "1.0" {
		t.Errorf("err %v, versions %q to %q; want 1.0 to 1.0", err, s.FromVersion, s.ToVersion)
	}
}

func TestSync_Given_a_newer_description_without_a_version_When_asked_Then_its_version_is_empty(t *testing.T) {
	// Before: n/a. A description may give no version, and a caller must be able to tell.
	w, c := syncedCollection(t)
	next := strings.Replace(string(newerPetstore(t)), "  version: 1.4.0\n", "", 1)

	s, err := w.Specs().Sync(c, keptName, []byte(next))

	if err != nil || s.FromVersion != "1.4.0" || s.ToVersion != "" {
		t.Errorf("err %v, versions %q to %q; want 1.4.0 to empty", err, s.FromVersion, s.ToVersion)
	}
}

func TestSpecSyncTitle_Given_versions_Then_the_arrow_is_shown_only_when_both_are_known_and_differ(t *testing.T) {
	// Before: n/a. A heading showed the name only.
	for _, tc := range []struct{ from, to, want string }{
		{"1.0", "1.1", "petstore 1.0 → 1.1"},
		{"1.0", "1.0", "petstore 1.0"},
		{"1.0", "", "petstore"},
		{"", "1.1", "petstore"},
		{"", "", "petstore"},
	} {
		got := SpecSync{Name: "petstore", FromVersion: tc.from, ToVersion: tc.to}.Title()
		if got != tc.want {
			t.Errorf("from %q to %q: Title = %q, want %q", tc.from, tc.to, got, tc.want)
		}
	}
}
