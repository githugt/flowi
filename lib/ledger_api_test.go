// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// saveRun writes a saved run of a flow with these resources, as the engine would have.
func saveRun(t *testing.T, w *Workspace, collection model.ID, flow model.ID, id string, started time.Time, resources []report.Resource) string {
	t.Helper()
	dir := filepath.Join(w.Collections().DataDir(collection), "runs", string(flow))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	doc := map[string]any{"id": id, "kind": "flow", "flow_path": "orders", "flow_name": "Orders", "env": "local", "status": "failed", "started": started, "nodes": []any{}, "future_field": "kept", "resources": resources}
	data, _ := json.Marshal(doc)
	file := filepath.Join(dir, id+".json")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func res(label, request, state string) report.Resource {
	return report.Resource{Step: "undo", Label: label, Request: request, When: "always", State: state, With: map[string]string{"id": label}}
}

func TestLedger_Given_saved_runs_Then_it_lists_only_what_is_not_removed_newest_run_first(t *testing.T) {
	// Before: n/a. What a run created and failed to remove was only in that run's report.
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	now := time.Now()
	saveRun(t, w, c, "F1", "20260101a", now.Add(-time.Hour), []report.Resource{res("old", "config", report.ResourcePending), res("done", "config", report.ResourceCleaned)})
	saveRun(t, w, c, "F1", "20260102b", now, []report.Resource{res("new", "config", report.ResourceFailed)})

	got, err := w.Runs().Ledger(c)

	if err != nil || len(got) != 2 || got[0].Label != "new" || got[1].Label != "old" || got[0].FlowName != "Orders" || got[0].Run != "20260102b" {
		t.Fatalf("ledger %+v err %v", got, err)
	}
}

func TestLedger_Given_a_collection_that_never_ran_Then_it_is_empty_without_an_error(t *testing.T) {
	w := demoWorkspace(t)

	got, err := w.Runs().Ledger(w.Collections().List()[0].Manifest.ID)

	if err != nil || len(got) != 0 {
		t.Fatalf("ledger %+v err %v", got, err)
	}
}

func TestCleanUp_Given_a_run_with_pending_entries_Then_they_are_removed_and_the_saved_run_says_so_keeping_its_other_fields(t *testing.T) {
	// Before: n/a. A run that left data behind could not be cleaned afterwards.
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	file := saveRun(t, w, c, "F1", "20260101a", time.Now(), []report.Resource{res("one", "config", report.ResourcePending), res("two", "config", report.ResourceFailed), res("kept", "config", report.ResourceCleaned)})

	got, err := w.Runs().CleanUp(context.Background(), FlowTarget{Collection: c, Flow: "F1"}, "20260101a")

	if err != nil || got.Removed != 2 || got.Failed != 0 {
		t.Fatalf("result %+v err %v", got, err)
	}
	left, _ := w.Runs().Ledger(c)
	if len(left) != 0 {
		t.Errorf("the ledger still lists %+v", left)
	}
	data, _ := os.ReadFile(file)
	if !strings.Contains(string(data), `"future_field":"kept"`) {
		t.Errorf("a field of the saved run was lost: %s", data)
	}
}

func TestCleanUp_Given_a_secret_or_a_request_that_is_gone_Then_they_are_reported_and_not_sent(t *testing.T) {
	// Before: n/a. A saved report masks secrets, so sending them would send the mask. A request deleted since the run
	// cannot be called.
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	secret := res("secret one", "config", report.ResourcePending)
	secret.Secret = true
	file := saveRun(t, w, c, "F1", "20260101a", time.Now(), []report.Resource{secret, res("lost", "orders/delete", report.ResourcePending)})

	got, err := w.Runs().CleanUp(context.Background(), FlowTarget{Collection: c, Flow: "F1"}, "20260101a")

	if err != nil || got.Removed != 0 || got.Skipped != 1 || got.Failed != 1 || len(got.Problems) != 2 {
		t.Fatalf("result %+v err %v", got, err)
	}
	if left, _ := w.Runs().Ledger(c); len(left) != 2 {
		t.Errorf("both must stay in the ledger: %+v", left)
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "no longer has the request orders/delete") {
		t.Errorf("the saved run does not say why: %s", data)
	}
}

func TestCleanUp_Given_an_id_that_is_not_a_run_id_Then_it_is_refused(t *testing.T) {
	w := demoWorkspace(t)

	_, err := w.Runs().CleanUp(context.Background(), FlowTarget{Collection: w.Collections().List()[0].Manifest.ID, Flow: "F1"}, "../x")

	if err == nil {
		t.Fatal("a path was accepted as a run id")
	}
}
