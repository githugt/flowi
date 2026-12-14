// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func textOfItem(t *testing.T, w *Workspace, c model.ID, item string) SpecText {
	t.Helper()
	texts, err := w.Specs().Texts(c, "pets")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(texts, func(s SpecText) bool { return s.Item == item })
	if i < 0 {
		t.Fatalf("no item %q in %+v", item, texts)
	}
	return texts[i]
}

func fieldOf(t *testing.T, s SpecText, name string) SpecTextField {
	t.Helper()
	i := slices.IndexFunc(s.Fields, func(f SpecTextField) bool { return f.Name == name })
	if i < 0 {
		t.Fatalf("no field %q in %+v", name, s)
	}
	return s.Fields[i]
}

// listPetsItem is the item of the listPets operation.
func listPetsItem(t *testing.T, w *Workspace, c model.ID) string {
	t.Helper()
	texts, err := w.Specs().Texts(c, "pets")
	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(texts, func(s SpecText) bool { return s.OperationID == "listPets" })
	if i < 0 {
		t.Fatalf("no listPets in %+v", texts)
	}
	return texts[i].Item
}

func TestSpecTexts_should_list_the_API_then_each_operation(t *testing.T) {
	w, c := keptPets(t)

	texts, err := w.Specs().Texts(c, "pets")

	if err != nil || len(texts) < 2 || texts[0].Item != SpecTextInfo {
		t.Fatalf("err %v texts %+v", err, texts)
	}
	if got := fieldOf(t, texts[0], "title"); got.Value != "Petstore" || got.Edited {
		t.Fatalf("the title: %+v", got)
	}
}

func TestSetSpecText_should_show_the_edit_and_what_it_said_before(t *testing.T) {
	w, c := keptPets(t)
	item := listPetsItem(t, w, c)

	err := w.Specs().SetText(c, "pets", item, "summary", "All the pets")

	if err != nil {
		t.Fatal(err)
	}
	got := fieldOf(t, textOfItem(t, w, c, item), "summary")
	if got.Value != "All the pets" || !got.Edited || got.Original == "All the pets" {
		t.Fatalf("the summary: %+v", got)
	}
	if again := fieldOf(t, textOfItem(t, w, c, item), "description"); again.Edited {
		t.Fatalf("the description was not edited: %+v", again)
	}
}

func TestSetSpecText_Given_the_original_text_again_Then_no_overlay_is_left(t *testing.T) {
	w, c := keptPets(t)
	item := listPetsItem(t, w, c)
	original := fieldOf(t, textOfItem(t, w, c, item), "summary").Value
	if err := w.Specs().SetText(c, "pets", item, "summary", "Changed"); err != nil {
		t.Fatal(err)
	}

	err := w.Specs().SetText(c, "pets", item, "summary", original)

	kept, _ := keptSpecNamed(collectionRoot(t, w, c), "pets")
	if _, statErr := os.Stat(kept.Edits); err != nil || !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("err %v, the overlay is still there: %v", err, statErr)
	}
}

func TestSetSpecText_Given_two_fields_of_one_operation_Then_one_action_keeps_both(t *testing.T) {
	w, c := keptPets(t)
	item := listPetsItem(t, w, c)
	if err := w.Specs().SetText(c, "pets", item, "summary", "S"); err != nil {
		t.Fatal(err)
	}

	err := w.Specs().SetText(c, "pets", item, "description", "D")

	got := textOfItem(t, w, c, item)
	if err != nil || fieldOf(t, got, "summary").Value != "S" || fieldOf(t, got, "description").Value != "D" {
		t.Fatalf("err %v texts %+v", err, got)
	}
	m, err := w.keptMatch(c, "pets")
	if err != nil || len(m.editActions()) != 1 {
		t.Fatalf("err %v actions %+v", err, m.editActions())
	}
}

func TestSetSpecText_Given_the_API_description_Then_the_linter_stops_asking_for_one(t *testing.T) {
	w, c := keptPets(t)
	has := func() bool {
		list, err := w.Specs().Lint(c)
		if err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(list, func(d diag.Diagnostic) bool { return d.Code == diag.CodeSpecInfo })
	}
	if !has() {
		t.Skip("the fixture already has an API description")
	}

	err := w.Specs().SetText(c, "pets", SpecTextInfo, "description", "Pets for sale.")

	if err != nil || has() {
		t.Fatalf("err %v, the finding is still there", err)
	}
}

func TestSetSpecText_should_survive_saving_a_request_of_the_same_operation(t *testing.T) {
	w, c := keptPets(t)
	item := listPetsItem(t, w, c)
	if err := w.Specs().SetText(c, "pets", item, "summary", "All the pets"); err != nil {
		t.Fatal(err)
	}
	r := requestAt(t, w, c, "pets/listPets")
	v := r.Versions[0]
	v.Docs = "Lists the pets."
	p, err := w.Specs().PreviewOverlay(RequestTarget{Collection: c, Request: r.ID}, v)
	if err != nil {
		t.Fatal(err)
	}

	err = w.Specs().ApplyOverlay(p, all(p))

	got := fieldOf(t, textOfItem(t, w, c, item), "summary")
	if err != nil || got.Value != "All the pets" {
		t.Fatalf("err %v summary %+v", err, got)
	}
}

func TestSetSpecText_should_leave_a_request_save_to_the_overlay_when_text_was_edited_later(t *testing.T) {
	w, c := keptPets(t)
	item := listPetsItem(t, w, c)
	r := requestAt(t, w, c, "pets/listPets")
	v := r.Versions[0]
	v.Docs = "from the request"
	p, _ := w.Specs().PreviewOverlay(RequestTarget{Collection: c, Request: r.ID}, v)
	if err := w.Specs().ApplyOverlay(p, all(p)); err != nil {
		t.Fatal(err)
	}

	err := w.Specs().SetText(c, "pets", item, "description", "from the editor")

	got := fieldOf(t, textOfItem(t, w, c, item), "description")
	if err != nil || got.Value != "from the editor" {
		t.Fatalf("err %v description %+v", err, got)
	}
}

func TestSetSpecText_Given_a_text_that_does_not_exist_Then_ErrSpecText(t *testing.T) {
	w, c := keptPets(t)
	tests := []struct{ name, item, field string }{
		{"unknown operation", "GET /nowhere", "summary"},
		{"unknown operation field", listPetsItem(t, w, c), "operationId"},
		{"unknown API field", SpecTextInfo, "version"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := w.Specs().SetText(c, "pets", tc.item, tc.field, "x")

			if !errors.Is(err, ErrSpecText) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

func TestSpecTexts_Given_a_description_not_kept_Then_ErrNotFromSpec(t *testing.T) {
	w, c := keptPets(t)

	_, err := w.Specs().Texts(c, "other")

	if !errors.Is(err, ErrNotFromSpec) {
		t.Fatalf("err %v", err)
	}
}

func TestOperationLabel_should_name_an_operation_as_its_request_is_named(t *testing.T) {
	tests := []struct{ summary, id, want string }{
		{"Listen to the event stream", "sseStreamEvents", "Listen to the event stream (GET /events)"},
		{"", "sseStreamEvents", "sseStreamEvents (GET /events)"},
		{"  ", "", "GET /events"},
		{"GET /events", "", "GET /events"},
	}
	for _, tc := range tests {
		if got := operationLabel(tc.summary, tc.id, "GET /events"); got != tc.want {
			t.Errorf("%q %q: %q, want %q", tc.summary, tc.id, got, tc.want)
		}
	}
}
