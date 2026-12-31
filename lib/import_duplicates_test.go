// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/recording"
)

// importCurl previews and returns the plan of a curl command that posts body to /orders.
func importCurl(t *testing.T, w *Workspace, body string) ImportPlan {
	t.Helper()
	id := w.Collections().List()[0].Manifest.ID
	cmd := `curl -X POST https://shop.test/orders -H 'Content-Type: application/json' -d '` + body + `'`
	plan, err := w.Imports().Preview(ImportSource{Kind: ImportCurl, Name: "pasted text", Data: []byte(cmd)}, id)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

// withOrders keeps a recorded POST /orders in the collection, the request an import then duplicates.
func withOrders(t *testing.T) *Workspace {
	t.Helper()
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	plan, _ := recordCalls(t, w, [3]string{"POST", "/orders", `{"item":"mug","priority":"normal"}`}).Plan(recording.KeepOptions{Folder: "rec"})
	if _, err := w.KeepRecording(id, plan.Result); err != nil {
		t.Fatal(err)
	}
	return w
}

// Before: an import of an endpoint the collection had at another path was written as a second request, and nothing said so.
func TestPreviewImport_Given_a_request_that_calls_what_a_saved_one_calls_Then_the_plan_names_it_a_duplicate_and_proposes_what_to_do(t *testing.T) {
	w := withOrders(t)

	plan := importCurl(t, w, `{"item":"mug","priority":"vip"}`)

	if len(plan.Duplicates) != 1 {
		t.Fatalf("duplicates = %+v", plan.Duplicates)
	}
	d := plan.Duplicates[0]
	if d.SamePath || d.BaseName == "" || d.Proposed != recording.ActionScenario || !strings.Contains(d.Why, "priority") {
		t.Errorf("duplicate = %+v, want a scenario of the saved request, saying priority", d)
	}
	same := importCurl(t, w, `{"item":"mug","priority":"normal"}`)
	if len(same.Duplicates) != 1 || same.Duplicates[0].Proposed != recording.ActionLeave {
		t.Errorf("one that sends the same: %+v, want it left out", same.Duplicates)
	}
}

// Before: ApplyOptions had only Overwrite and SkipExisting, for every file at once, so a request that duplicated one you had
// could not be left out, added as a version or a scenario, or replace what the saved one sends while keeping what you wrote.
func TestApplyReport_Given_actions_for_a_duplicate_Then_it_is_left_out_made_a_scenario_or_a_version_or_replaces_and_can_be_undone(t *testing.T) {
	w := withOrders(t)
	id := w.Collections().List()[0].Manifest.ID
	base := w.Collections().List()[0].Requests
	n := len(base)
	var orders string
	for _, r := range base {
		if strings.Contains(r.Versions[0].URL, "/orders") {
			orders = r.Path
		}
	}

	plan := importCurl(t, w, `{"item":"mug","priority":"vip"}`)
	rel := plan.Duplicates[0].Rel
	if left, err := w.Imports().ApplyReport(plan, ApplyOptions{Actions: map[string]string{rel: recording.ActionLeave}}); err != nil || len(left.Left) != 1 || len(w.Collections().List()[0].Requests) != n {
		t.Fatalf("left out: %+v, %v, %d requests (want %d)", left, err, len(w.Collections().List()[0].Requests), n)
	}

	scenario, err := w.Imports().ApplyReport(plan, ApplyOptions{Actions: map[string]string{rel: recording.ActionScenario}})
	if err != nil || len(scenario.Applied.Scenarios) != 1 || len(w.Collections().List()[0].Requests) != n {
		t.Fatalf("scenario: %+v, %v", scenario, err)
	}

	version, err := w.Imports().ApplyReport(plan, ApplyOptions{Actions: map[string]string{rel: recording.ActionVersion}})
	if err != nil || len(version.Applied.AddedVersions) != 1 || len(savedAt(t, w, orders).Versions) != 2 {
		t.Fatalf("version: %+v, %v", version, err)
	}
	if err := w.Imports().UndoActions(id, version.Applied); err != nil || len(savedAt(t, w, orders).Versions) != 1 {
		t.Fatalf("undo: %v, %d versions", err, len(savedAt(t, w, orders).Versions))
	}

	if lines := w.Imports().PreviewActions(plan, map[string]string{rel: recording.ActionOverwrite}); len(lines) != 1 || !slices.ContainsFunc(lines[0].Lines, func(l string) bool { return strings.Contains(l, "body") }) {
		t.Errorf("the preview of a replacement = %+v, want it to say the body changes", lines)
	}
	replaced, err := w.Imports().ApplyReport(plan, ApplyOptions{Actions: map[string]string{rel: recording.ActionOverwrite}})
	if err != nil || len(replaced.Applied.Overwritten) != 1 || !strings.Contains(savedAt(t, w, orders).Versions[0].Body.JSON, "vip") {
		t.Fatalf("replace: %+v, %v", replaced, err)
	}

	// Without an action the import is as it was: a second request is written.
	if _, err := w.Imports().ApplyReport(plan, ApplyOptions{}); err != nil || len(w.Collections().List()[0].Requests) != n+1 {
		t.Fatalf("no action: %v, %d requests (want %d)", err, len(w.Collections().List()[0].Requests), n+1)
	}
}

// Before: saving a request of the same method and path as one in the collection wrote a second request, and nothing offered
// to make it a version or a scenario of the first.
func TestDuplicateOf_Given_a_request_about_to_be_saved_Then_the_one_the_collection_has_is_found_and_ApplyChange_adds_it_as_a_version(t *testing.T) {
	w := withOrders(t)
	id := w.Collections().List()[0].Manifest.ID
	mine := model.Request{Meta: model.Meta{ID: "01HZZZZZZZZZZZZZZZZZZZZZZZ", Name: "My order"}, Path: "scratch/mine", Versions: []model.RequestVersion{
		{Label: "1", Method: "post", URL: "https://shop.test/orders", Body: model.Body{JSON: `{"item":"mug","priority":"vip"}`}}}}

	d, ok := w.DuplicateOf(id, mine, "mine")

	if !ok || d.SamePath || d.Proposed != recording.ActionScenario || !strings.Contains(d.Why, "priority") {
		t.Fatalf("duplicate = %+v, %v", d, ok)
	}
	other := mine
	other.Versions = []model.RequestVersion{{Label: "1", Method: "GET", URL: "https://shop.test/nothing"}}
	if _, ok := w.DuplicateOf(id, other, "other"); ok {
		t.Error("a request that does something else is not a duplicate")
	}
	applied, baseID := w.ApplyChange(id, importers.Change{Action: importers.ChangeVersion, Base: d.Base, Name: mine.Name, Title: "vip", Version: mine.Versions[0], Source: importers.SourceSave})
	if len(applied.AddedVersions) != 1 || baseID == "" || len(savedAt(t, w, d.Base).Versions) != 2 || savedAt(t, w, d.Base).Versions[1].Name != "vip" {
		t.Fatalf("applied = %+v, id %q", applied, baseID)
	}
}

func TestApplyReport_Given_leave_for_a_request_that_duplicates_nothing_Then_it_is_not_written_and_the_rest_is(t *testing.T) {
	// Before: only a duplicate could be left out, so an import wrote every other request of a document.
	w := demoWorkspace(t)
	n := len(w.Collections().List()[0].Requests)
	plan := importCurl(t, w, `{"item":"mug"}`)
	i := slices.IndexFunc(plan.Files, func(f PlannedFile) bool { return f.Kind == PlannedRequest })

	report, err := w.Imports().ApplyReport(plan, ApplyOptions{Actions: map[string]string{plan.Files[i].Rel: recording.ActionLeave}})

	if err != nil || len(report.Left) != 1 || len(w.Collections().List()[0].Requests) != n {
		t.Fatalf("report %+v err %v, %d requests (want %d)", report, err, len(w.Collections().List()[0].Requests), n)
	}
}
