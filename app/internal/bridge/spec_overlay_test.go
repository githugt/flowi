// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
)

// fakeSpecs is SpecOverlays with canned answers; it records what was applied.
type fakeSpecs struct {
	origin    flowi.SpecOrigin
	originErr error
	plan      flowi.OverlayPlan
	update    flowi.ImportPlan
	applied   [][]int // chosen changes, per ApplySpecOverlay
	imported  []flowi.ImportPlan
	saw       model.RequestVersion // the version PreviewSpecOverlay was given
	texts     []flowi.SpecText
	textsErr  error
	texted    [][5]string // SetSpecText's arguments
	sync      flowi.SpecSync
	syncErr   error
	synced    [][]byte // what SyncSpec was given to compare with
	syncWrote []bool   // the confirmed argument of each ApplySpecSync
}

func (f *fakeSpecs) SpecOrigin(flowi.RequestTarget, string) (flowi.SpecOrigin, error) {
	return f.origin, f.originErr
}

func (f *fakeSpecs) PreviewSpecOverlay(_ flowi.RequestTarget, v model.RequestVersion) (flowi.OverlayPlan, error) {
	f.saw = v
	return f.plan, nil
}

func (f *fakeSpecs) ApplySpecOverlay(_ flowi.OverlayPlan, chosen []int) error {
	f.applied = append(f.applied, chosen)
	return nil
}

func (f *fakeSpecs) KeptSpecs(model.ID) ([]flowi.KeptSpec, error) {
	return []flowi.KeptSpec{{Name: "pets", Rel: "descriptions/pets.openapi.yaml", Overlays: []string{"/c/descriptions/pets.overlay.yaml"}, Edits: "/c/descriptions/pets.edits.overlay.yaml"}}, nil
}

func (f *fakeSpecs) PreviewSpecUpdate(model.ID, string, []byte) (flowi.ImportPlan, error) {
	return f.update, nil
}

func (f *fakeSpecs) SyncSpec(_ model.ID, _ string, next []byte) (flowi.SpecSync, error) {
	f.synced = append(f.synced, next)
	return f.sync, f.syncErr
}

func (f *fakeSpecs) ApplySpecSync(_ flowi.SpecSync, confirmed bool) error {
	f.syncWrote = append(f.syncWrote, confirmed)
	return nil
}

func (f *fakeSpecs) ApplyImport(p flowi.ImportPlan, _ flowi.ApplyOptions) error {
	f.imported = append(f.imported, p)
	return nil
}

func (f *fakeSpecs) SpecTexts(model.ID, string) ([]flowi.SpecText, error) {
	return f.texts, f.textsErr
}

func (f *fakeSpecs) SetSpecText(_ model.ID, name, item, field, value string) error {
	f.texted = append(f.texted, [5]string{"", name, item, field, value})
	return f.textsErr
}

func TestRequestService_SpecOrigin_should_list_the_fields_overlays_set(t *testing.T) {
	tests := []struct {
		name     string
		specs    *fakeSpecs
		wantSpec string
		wantN    int
	}{
		{name: "from a kept spec", specs: &fakeSpecs{origin: flowi.SpecOrigin{Spec: "descriptions/pets.openapi.yaml", Name: "pets",
			Fields: []flowi.OverlayField{{Section: "query", Key: "page", File: "descriptions/pets.edits.overlay.yaml"}}}},
			wantSpec: "descriptions/pets.openapi.yaml", wantN: 1},
		{name: "from no spec", specs: &fakeSpecs{originErr: flowi.ErrNotFromSpec}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqs, v, _, _, _ := openLoginOptions(t, bridge.WithSpecOverlays(tt.specs))

			got := reqs.SpecOrigin(v.Node)

			if got.Spec != tt.wantSpec || len(got.Fields) != tt.wantN {
				t.Fatalf("origin %+v", got)
			}
		})
	}
}

func TestRequestService_SaveToOverlay_should_save_then_write_the_chosen_changes(t *testing.T) {
	specs := &fakeSpecs{plan: flowi.OverlayPlan{Spec: flowi.KeptSpec{Rel: "descriptions/pets.openapi.yaml", Edits: "/c/descriptions/pets.edits.overlay.yaml"},
		Changes: []flowi.OverlayChange{{What: "the docs"}, {What: "the body example"}}}}
	reqs, v, pub, _, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	edit := v.Current
	edit.Docs = "mine"
	reqs.Edit(v.Node, edit)

	err := reqs.SaveToOverlay(v.Node, []int{1})

	if err != nil || len(specs.applied) != 1 || !slices.Equal(specs.applied[0], []int{1}) || specs.saw.Docs != "mine" {
		t.Fatalf("err %v applied %v saw docs %q", err, specs.applied, specs.saw.Docs)
	}
	if got, _ := reqs.Open(v.Node); got.Dirty || !slices.Contains(pub.names, "spec-origin") {
		t.Fatalf("dirty %v events %v", got.Dirty, pub.names)
	}
}

func TestRequestService_PreviewOverlay_Given_no_specs_Then_an_error(t *testing.T) {
	reqs, v, _, _, _ := openLoginOptions(t)

	_, err := reqs.PreviewOverlay(v.Node)

	if err == nil {
		t.Fatal("want an error without specs")
	}
}

func TestManagerService_PreviewSpecUpdate_should_leave_out_files_it_writes_back_unchanged(t *testing.T) {
	specs := &fakeSpecs{update: flowi.ImportPlan{Files: []flowi.PlannedFile{
		{Rel: "requests/pets/getPet.req.yaml", Exists: true, Same: true},
		{Rel: "requests/pets/listPets.req.yaml", Exists: true},
		{Rel: "requests/owners/listOwners.req.yaml"},
		{Rel: "requests/pets/getPet.schemas/1-404.json", Exists: true, Remove: true},
	}}}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	mgr := app.Manager()

	got, err := mgr.PreviewSpecUpdate("C1", "pets", "")

	if err != nil || len(got.Changed) != 1 || len(got.Added) != 1 || len(got.Removed) != 1 {
		t.Fatalf("view %+v err %v", got, err)
	}
	if err := mgr.ApplySpecUpdate("C1", "pets", "", false); err != nil || len(specs.imported) != 1 {
		t.Fatalf("apply err %v imported %d", err, len(specs.imported))
	}
}

func TestManagerService_ApplySpecUpdate_Given_no_preview_Then_an_error(t *testing.T) {
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(&fakeSpecs{}))

	err := app.Manager().ApplySpecUpdate("C1", "pets", "", false)

	if err == nil || errors.Is(err, flowi.ErrNoKeptSpec) {
		t.Fatalf("err %v, want: preview first", err)
	}
}

func TestManagerService_KeptSpecs_should_name_the_overlays_relative_to_the_collection(t *testing.T) {
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(&fakeSpecs{}))

	got, err := app.Manager().KeptSpecs("C1")

	if err != nil || len(got) != 1 || !slices.Equal(got[0].Overlays, []string{"descriptions/pets.overlay.yaml"}) {
		t.Fatalf("specs %+v err %v (the edits overlay does not exist, so it is not listed)", got, err)
	}
}

func newerSpec(t *testing.T) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "pets-v2.yaml")
	if err := os.WriteFile(file, []byte("openapi: 3.0.3\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// breakingSync is a newer description with a break on GET /pets, a safe change on it, a deprecation and a break that a
// flow step might feel.
func breakingSync() flowi.SpecSync {
	return flowi.SpecSync{
		Name: "pets", Breaking: 2, Safe: 1, Info: 1,
		Changes: []flowi.SpecChange{
			{Severity: flowi.SpecInfo, Operation: "GET /pets/findByTags", Text: "Operation deprecated"},
			{Severity: flowi.SpecSafe, Operation: "GET /pets", Text: "Response field nickname added"},
			{Severity: flowi.SpecBreaking, Operation: "GET /pets", Text: "Query parameter limit is now required"},
			{Severity: flowi.SpecBreaking, Operation: "POST /pets", Text: "Request field category is now required"},
		},
		Hits: []flowi.SpecHit{
			{Change: 2, Request: "pets/listPets", Via: "sends no limit", Certain: true},
			{Change: 2, Request: "pets/listPets", Flow: "flows/nightly", Node: "fetch", Via: "runs pets/listPets", Certain: true},
			{Change: 2, Request: "pets/listPets", Flow: "flows/adopt", Node: "find", Via: "limit is {{vars.limit}}"},
		},
		Requests: []string{"pets/listPets"}, Flows: []string{"flows/adopt", "flows/nightly"},
		Plan: flowi.ImportPlan{Files: []flowi.PlannedFile{
			{Rel: "descriptions/pets.openapi.yaml", Exists: true, Kind: flowi.PlannedDocument},
			{Rel: "requests/pets/listPets.req.yaml", Exists: true, Kind: flowi.PlannedRequest},
			{Rel: "requests/pets/getPet.req.yaml", Exists: true, Same: true, Kind: flowi.PlannedRequest},
			{Rel: "requests/pets/addPet.req.yaml", Kind: flowi.PlannedRequest},
			{Rel: "requests/pets/oldPet.req.yaml", Exists: true, Remove: true, Kind: flowi.PlannedRequest},
		}},
	}
}

func TestManagerService_PreviewSpecUpdate_Given_a_newer_spec_Then_the_review_lists_the_changes_breaking_first_with_what_they_reach(t *testing.T) {
	// Arrange
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	file := newerSpec(t)

	// Act
	got, err := app.Manager().PreviewSpecUpdate("C1", "pets", file)

	// Assert
	// Before: the preview listed files, and what the new spec would break was a separate list of flows with no word on
	// which change broke them or whether a caller was reached for certain.
	if err != nil || got.Source != file || !got.Review.Compared || got.Review.Breaking != 2 || got.Review.Safe != 1 || got.Review.Info != 1 {
		t.Fatalf("view %+v err %v", got, err)
	}
	var texts []string
	for _, c := range got.Review.Changes {
		texts = append(texts, c.Severity+" "+c.Operation)
	}
	want := []string{"breaking GET /pets", "safe GET /pets", "breaking POST /pets", "info GET /pets/findByTags"}
	if !slices.Equal(texts, want) {
		t.Errorf("changes %v, want a breaking operation first and its changes breaking before safe: %v", texts, want)
	}
	first := got.Review.Changes[0]
	if first.Method != "GET" || first.Path != "/pets" || len(first.Reach) != 3 {
		t.Fatalf("first change %+v", first)
	}
	if first.Reach[0].Kind != "request" || first.Reach[1].Kind != "flow" || first.Reach[1].Name != "flows/nightly · step fetch" || !first.Reach[1].Certain || first.Reach[2].Certain {
		t.Errorf("reach %+v: a flow step is reached through its request, and a {{template}} value is only a maybe", first.Reach)
	}
}

func TestManagerService_PreviewSpecUpdate_Given_a_newer_spec_Then_it_says_what_updating_does(t *testing.T) {
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	got, err := app.Manager().PreviewSpecUpdate("C1", "pets", newerSpec(t))

	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, r := range got.Review.Summary {
		rows[r.Label] = r.Text
	}
	if rows["Requests"] != "1 refreshed, 1 added, 1 removed. Your edits are kept." || rows["Reaches"] != "1 request and 2 flows through breaking changes" ||
		rows["Files"] != "1 added, 2 rewritten, 1 removed" || rows["Description"] != "pets is replaced by pets-v2.yaml" {
		t.Errorf("summary %v", rows)
	}
	if got.Review.Action != "Update 2 requests" || got.Review.Done != "Updated from pets-v2.yaml. 1 refreshed, 1 added, 1 removed." {
		t.Errorf("action %q done %q", got.Review.Action, got.Review.Done)
	}
}

func TestManagerService_PreviewSpecUpdate_Given_the_kept_copy_Then_nothing_is_compared(t *testing.T) {
	specs := &fakeSpecs{}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	got, err := app.Manager().PreviewSpecUpdate("C1", "pets", "")

	if err != nil || got.Review.Compared || len(got.Review.Changes) != 0 || len(specs.synced) != 0 {
		t.Fatalf("view %+v err %v synced %d", got, err, len(specs.synced))
	}
}

func TestManagerService_PreviewSpecUpdate_Given_a_swagger_or_unreadable_spec_Then_the_error_is_the_librarys(t *testing.T) {
	specs := &fakeSpecs{syncErr: errors.New("the new description: not an OpenAPI 3 description")}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	_, err := app.Manager().PreviewSpecUpdate("C1", "pets", newerSpec(t))

	if err == nil || !strings.Contains(err.Error(), "not an OpenAPI 3 description") {
		t.Fatalf("err %v", err)
	}
}

func TestManagerService_CheckSpecChanges_Given_a_newer_spec_Then_it_reviews_it_and_prepares_nothing_to_write(t *testing.T) {
	// Arrange
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	file := newerSpec(t)

	// Act
	got, err := app.Manager().CheckSpecChanges("C1", "pets", file)

	// Assert
	// Before: n/a. Looking at what a newer spec does meant starting an update.
	if err != nil || got.Review.Breaking != 2 {
		t.Fatalf("view %+v err %v", got, err)
	}
	if err := app.Manager().ApplySpecUpdate("C1", "pets", file, true); err == nil || len(specs.syncWrote) != 0 || len(specs.imported) != 0 {
		t.Errorf("a check must leave nothing to apply: err %v wrote %v imported %d", err, specs.syncWrote, len(specs.imported))
	}
}

func TestManagerService_CheckSpecChanges_Given_no_source_Then_an_error(t *testing.T) {
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(&fakeSpecs{}))

	_, err := app.Manager().CheckSpecChanges("C1", "pets", " ")

	if err == nil {
		t.Fatal("the kept copy has nothing to be compared with")
	}
}

func TestManagerService_ApplySpecUpdate_Given_breaking_changes_that_were_not_confirmed_Then_nothing_is_written(t *testing.T) {
	// Arrange
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	file := newerSpec(t)
	if _, err := app.Manager().PreviewSpecUpdate("C1", "pets", file); err != nil {
		t.Fatal(err)
	}

	// Act
	err := app.Manager().ApplySpecUpdate("C1", "pets", file, false)

	// Assert
	// Before: a breaking update was written by the one press of Update.
	if err == nil || len(specs.syncWrote) != 0 {
		t.Fatalf("err %v wrote %v", err, specs.syncWrote)
	}
	if err := app.Manager().ApplySpecUpdate("C1", "pets", file, true); err != nil || !slices.Equal(specs.syncWrote, []bool{true}) {
		t.Errorf("once confirmed it is written, through the library's sync: err %v wrote %v", err, specs.syncWrote)
	}
}

func TestManagerService_ApplySpecUpdate_Given_nothing_breaking_Then_it_is_written_without_confirmation(t *testing.T) {
	sync := breakingSync()
	sync.Breaking, sync.Changes, sync.Hits = 0, sync.Changes[:2], nil
	specs := &fakeSpecs{sync: sync}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	file := newerSpec(t)
	if _, err := app.Manager().PreviewSpecUpdate("C1", "pets", file); err != nil {
		t.Fatal(err)
	}

	err := app.Manager().ApplySpecUpdate("C1", "pets", file, false)

	if err != nil || len(specs.syncWrote) != 1 {
		t.Fatalf("err %v wrote %v", err, specs.syncWrote)
	}
}

func TestManagerService_PreviewSpecUpdate_Given_two_versions_of_a_request_are_reached_Then_the_version_is_named(t *testing.T) {
	sync := breakingSync()
	sync.Hits = []flowi.SpecHit{
		{Change: 2, Request: "pets/listPets", Version: "1", Via: "sends no limit", Certain: true},
		{Change: 2, Request: "pets/listPets", Version: "2", Via: "sends no limit", Certain: true},
	}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(&fakeSpecs{sync: sync}))

	got, err := app.Manager().PreviewSpecUpdate("C1", "pets", newerSpec(t))

	if err != nil {
		t.Fatal(err)
	}
	reach := got.Review.Changes[0].Reach
	if len(reach) != 2 || reach[0].Name != "pets/listPets (version 1)" || reach[1].Name != "pets/listPets (version 2)" {
		t.Errorf("reach %+v", reach)
	}
}

func TestManagerService_ApplySpecUpdate_Given_a_source_other_than_the_previewed_one_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	// Arrange
	specs := &fakeSpecs{}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	file := newerSpec(t)
	if _, err := app.Manager().PreviewSpecUpdate("C1", "pets", file); err != nil {
		t.Fatal(err)
	}

	// Act
	err := app.Manager().ApplySpecUpdate("C1", "pets", "https://example.test/other.yaml", false)

	// Assert
	// Before: Apply took only the spec's name, so the document written could differ from the one in the preview.
	if err == nil || len(specs.syncWrote) != 0 {
		t.Fatalf("err %v wrote %v", err, specs.syncWrote)
	}
	if err := app.Manager().ApplySpecUpdate("C1", "pets", file, false); err != nil || len(specs.syncWrote) != 1 {
		t.Fatalf("the previewed source should still apply: err %v wrote %v", err, specs.syncWrote)
	}
}

func TestManagerService_PreviewSpecUpdate_Given_both_versions_Then_the_heading_and_the_done_sentence_name_them(t *testing.T) {
	// Before: the heading was the description's name alone, and the sentence after an update did not say which version it
	// moved to.
	sync := breakingSync()
	sync.FromVersion, sync.ToVersion = "1.0", "1.1"
	specs := &fakeSpecs{sync: sync}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	got, err := app.Manager().PreviewSpecUpdate("C1", "pets", newerSpec(t))

	if err != nil || got.Review.Heading != "pets 1.0 → 1.1" || !strings.HasPrefix(got.Review.Done, "Updated pets 1.0 → 1.1 from pets-v2.yaml. ") {
		t.Errorf("err %v heading %q done %q", err, got.Review.Heading, got.Review.Done)
	}
}

func TestManagerService_CheckSpecChanges_Given_a_version_that_is_unknown_Then_the_heading_is_the_name_without_an_arrow(t *testing.T) {
	// Before: n/a. A description may give no version, and "pets 1.0 → " would be a heading with nothing after the arrow.
	sync := breakingSync()
	sync.FromVersion = "1.0"
	specs := &fakeSpecs{sync: sync}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	got, err := app.Manager().CheckSpecChanges("C1", "pets", newerSpec(t))

	if err != nil || got.Review.Heading != "pets" || !strings.HasPrefix(got.Review.Done, "Updated from pets-v2.yaml. ") {
		t.Errorf("err %v heading %q done %q", err, got.Review.Heading, got.Review.Done)
	}
}

func TestManagerService_Health_Given_a_collection_with_a_kept_spec_When_read_Then_counts_and_changes_are_said(t *testing.T) {
	// Before: a card showed a name and a path, and the spec had to be checked by hand.
	specs := &fakeSpecs{update: flowi.ImportPlan{Files: []flowi.PlannedFile{{Kind: flowi.PlannedRequest}, {Kind: flowi.PlannedRequest, Same: true}}}}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))
	collection := app.Manager().State().Collections[0].ID

	got := app.Manager().Health(collection)

	if got.State != "changes" || got.Text != "1 change in spec" || got.Requests == 0 || len(got.Runs) != 8 {
		t.Fatalf("got %+v", got)
	}
}
