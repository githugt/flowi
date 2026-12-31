// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func importFixture(t *testing.T, plan flowi.ImportPlan) (*bridge.ImportService, *vmtest.Backend, *published) {
	t.Helper()
	c := vmtest.SampleCollection()
	plan.Collection = c.Manifest.ID
	b := &vmtest.Backend{Cols: []model.Collection{c}, Plan: plan}
	pub := &published{}
	return bridge.NewApp(b, bridge.NewInlineActor(), pub.emit).Import(), b, pub
}

func TestImportService_SetFile_Given_a_file_of_curl_commands_When_chosen_Then_the_kind_is_recognised_and_said(t *testing.T) {
	// Arrange
	svc, _, pub := importFixture(t, flowi.ImportPlan{})
	file := filepath.Join(t.TempDir(), "calls.txt")
	if err := os.WriteFile(file, []byte("curl -X POST https://example.test/orders -d '{}'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.State()
	svc.SetKind("openapi")

	// Act
	svc.SetFile(file)

	// Assert
	got := pub.last["import"].(bridge.ImportView)
	if got.Kind != "curl" || got.Detected == "" || got.File != file {
		t.Fatalf("kind %q detected %q file %q: the screen must say what the file is", got.Kind, got.Detected, got.File)
	}
}

func TestImportService_Preview_Given_new_same_changed_and_removed_files_When_previewed_Then_each_row_says_what_the_import_does_to_it(t *testing.T) {
	// Arrange
	svc, _, pub := importFixture(t, flowi.ImportPlan{Files: []flowi.PlannedFile{
		{Rel: "requests/new.req.yaml", Kind: flowi.PlannedRequest, Name: "new"},
		{Rel: "requests/same.req.yaml", Kind: flowi.PlannedRequest, Name: "same", Exists: true, Same: true},
		{Rel: "requests/changed.req.yaml", Kind: flowi.PlannedRequest, Name: "changed", Exists: true},
		{Rel: "requests/gone.schemas/1-200.json", Kind: flowi.PlannedSchema, Exists: true, Remove: true},
	}})
	svc.State()
	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/a")

	// Act
	svc.Preview()

	// Assert
	got := pub.last["import"].(bridge.ImportView)
	status := map[string]string{}
	for _, f := range got.Files {
		status[f.Rel] = f.Status
	}
	want := map[string]string{"requests/new.req.yaml": "new", "requests/same.req.yaml": "same", "requests/changed.req.yaml": "differs", "requests/gone.schemas/1-200.json": "remove"}
	for rel, s := range want {
		if status[rel] != s {
			t.Errorf("%s is %q, want %q (all: %v)", rel, status[rel], s, status)
		}
	}
	if got.Existing != 3 {
		t.Errorf("existing %d, want the 3 files that are already there", got.Existing)
	}
}

func TestImportService_Import_Given_each_choice_for_existing_files_When_imported_Then_the_backend_gets_it_and_the_outcome_is_shown(t *testing.T) {
	tests := []struct {
		choice        string
		wantOverwrite bool
		wantSkip      bool
	}{
		{choice: "refuse"},
		{choice: "overwrite", wantOverwrite: true},
		{choice: "skip", wantSkip: true},
	}
	for _, tt := range tests {
		t.Run(tt.choice, func(t *testing.T) {
			svc, b, pub := importFixture(t, flowi.ImportPlan{Files: []flowi.PlannedFile{{Rel: "requests/a.req.yaml", Kind: flowi.PlannedRequest, Name: "a"}}})
			svc.State()
			svc.SetKind("curl")
			svc.SetPaste("curl https://example.test/a")
			svc.Preview()

			svc.Import(tt.choice, false)

			got := pub.last["import"].(bridge.ImportView)
			if len(b.ApplyOpts) != 1 || b.ApplyOpts[0].Overwrite != tt.wantOverwrite || b.ApplyOpts[0].SkipExisting != tt.wantSkip {
				t.Fatalf("options %+v", b.ApplyOpts)
			}
			if got.Done == "" || got.Wrote != 1 {
				t.Errorf("done %q wrote %d: the screen must say what was written", got.Done, got.Wrote)
			}
		})
	}
}

func TestImportService_StartOver_Given_a_finished_import_When_started_over_Then_the_source_and_result_are_cleared(t *testing.T) {
	// Arrange
	svc, _, pub := importFixture(t, flowi.ImportPlan{Files: []flowi.PlannedFile{{Rel: "requests/a.req.yaml", Kind: flowi.PlannedRequest, Name: "a"}}})
	svc.State()
	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/a")
	svc.Preview()
	svc.Import("refuse", false)

	// Act
	svc.StartOver()

	// Assert
	got := pub.last["import"].(bridge.ImportView)
	if got.Done != "" || got.Paste != "" || got.CanImport || len(got.Files) != 0 {
		t.Fatalf("view after starting over: %+v", got)
	}
}

func TestImportService_SetCollection_Given_another_collection_When_chosen_Then_the_import_goes_there_and_the_preview_is_dropped(t *testing.T) {
	// Arrange
	first, second := vmtest.SampleCollection(), vmtest.SampleCollection()
	second.Manifest.ID, second.Manifest.Name = "01JA0000000000000000000099", "Billing"
	b := &vmtest.Backend{Cols: []model.Collection{first, second}, Plan: flowi.ImportPlan{Collection: first.Manifest.ID,
		Files: []flowi.PlannedFile{{Rel: "requests/a.req.yaml", Kind: flowi.PlannedRequest, Name: "a"}}}}
	pub := &published{}
	svc := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit).Import()
	svc.State()
	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/a")
	svc.Preview()
	previewed := pub.last["import"].(bridge.ImportView).CanImport

	// Act
	svc.SetCollection(string(second.Manifest.ID))

	// Assert
	got := pub.last["import"].(bridge.ImportView)
	if !previewed || got.Collection != string(second.Manifest.ID) || got.CanImport {
		t.Fatalf("previewed %v, then collection %q can import %v: a changed target needs a new preview", previewed, got.Collection, got.CanImport)
	}
}

func TestImportService_SetLeftOut_Given_a_request_of_the_preview_When_left_out_Then_the_import_leaves_it(t *testing.T) {
	// Before: every request of the preview was imported.
	svc, b, pub := importFixture(t, flowi.ImportPlan{Files: []flowi.PlannedFile{
		{Rel: "requests/a.req.yaml", Kind: flowi.PlannedRequest, Name: "a"}, {Rel: "requests/b.req.yaml", Kind: flowi.PlannedRequest, Name: "b"}}})
	svc.State()
	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/a")
	svc.Preview()

	svc.SetLeftOut("requests/b.req.yaml", true)

	got := pub.last["import"].(bridge.ImportView)
	if got.Files[0].Left || !got.Files[1].Left {
		t.Fatalf("files %+v", got.Files)
	}
	svc.Import("skip", false)
	if len(b.ApplyOpts) != 1 || b.ApplyOpts[0].Actions["requests/b.req.yaml"] != "leave" {
		t.Fatalf("options %+v", b.ApplyOpts)
	}
}

func TestImportService_Drop_Given_the_text_of_a_dropped_file_Then_it_is_recognised_and_used_as_pasted_text(t *testing.T) {
	// Before: n/a. A file could only be chosen by its path, or its text pasted.
	svc, _, pub := importFixture(t, flowi.ImportPlan{})
	svc.State()

	err := svc.Drop("calls.sh", "curl -X POST https://example.test/orders -d '{}'\n")

	got := pub.last["import"].(bridge.ImportView)
	if err != nil || got.Kind != "curl" || !got.Pasted {
		t.Fatalf("kind %q pasted %v err %v", got.Kind, got.Pasted, err)
	}
	if err := svc.Drop("big.json", strings.Repeat("x", 17<<20)); err == nil {
		t.Fatal("a file over the limit was taken")
	}
}
