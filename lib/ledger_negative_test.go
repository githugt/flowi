// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/report"
)

func TestCleanUp_Given_a_removal_the_server_refuses_Then_it_is_failed_with_why_and_stays_in_the_ledger_and_the_others_are_still_removed(t *testing.T) {
	// Before: n/a. One refused removal must not stop the ones after it, and must not be dropped from the ledger.
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	refused := report.Resource{Step: "undo", Label: "refused", Request: "auth/verify", When: "always", State: report.ResourcePending, With: map[string]string{"token": "not-a-token", "subject": "nobody", "code": "1"}}
	file := saveRun(t, w, c, "F1", "20260101a", time.Now(), []report.Resource{res("fine", "config", report.ResourcePending), refused})

	got, err := w.Runs().CleanUp(context.Background(), FlowTarget{Collection: c, Flow: "F1"}, "20260101a")

	if err != nil || got.Removed != 1 || got.Failed != 1 || len(got.Problems) != 1 || !strings.HasPrefix(got.Problems[0], "refused: ") {
		t.Fatalf("result %+v err %v", got, err)
	}
	left, _ := w.Runs().Ledger(c)
	if len(left) != 1 || left[0].Label != "refused" || left[0].State != report.ResourceFailed || left[0].Detail == "" || !left[0].Removable() {
		t.Errorf("the ledger should keep the refused removal, failed, with why, and still removable: %+v", left)
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), `"future_field":"kept"`) {
		t.Errorf("a field of the saved run was lost: %s", data)
	}
}

func TestCleanUp_Given_a_run_that_is_not_saved_Then_it_says_it_could_not_be_read(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID

	_, err := w.Runs().CleanUp(context.Background(), FlowTarget{Collection: c, Flow: "F1"}, "20260101a")

	if err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("err %v", err)
	}
}

func TestCleanUp_Given_the_caller_stops_Then_nothing_is_marked_removed(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	saveRun(t, w, c, "F1", "20260101a", time.Now(), []report.Resource{res("one", "config", report.ResourcePending)})
	ctx, stop := context.WithCancel(context.Background())
	stop()

	got, _ := w.Runs().CleanUp(ctx, FlowTarget{Collection: c, Flow: "F1"}, "20260101a")

	left, _ := w.Runs().Ledger(c)
	if got.Removed != 0 || len(left) != 1 {
		t.Fatalf("result %+v, ledger %+v", got, left)
	}
}

func TestLedger_Given_files_that_are_not_saved_runs_Then_they_are_left_out_and_the_rest_are_listed(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	saveRun(t, w, c, "F1", "20260102b", time.Now(), []report.Resource{res("real", "config", report.ResourcePending)})
	dir := filepath.Join(w.Collections().DataDir(c), "runs", "F1")
	for name, text := range map[string]string{"broken.json": "{not json", "noid.json": `{"resources":[{"label":"ghost","state":"pending"}]}`, "notes.txt": "x"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(dir), "stray-file"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := w.Runs().Ledger(c)

	if err != nil || len(got) != 1 || got[0].Label != "real" {
		t.Fatalf("ledger %+v err %v", got, err)
	}
}

func TestLedger_Given_an_entry_that_held_a_secret_Then_it_is_listed_and_cannot_be_removed(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	secret := res("with secret", "config", report.ResourceFailed)
	secret.Secret = true
	saveRun(t, w, c, "F1", "20260102b", time.Now(), []report.Resource{secret})

	got, err := w.Runs().Ledger(c)

	if err != nil || len(got) != 1 || got[0].Removable() {
		t.Fatalf("ledger %+v err %v", got, err)
	}
}
