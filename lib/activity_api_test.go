// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

func TestRequestActivity_Given_a_request_made_here_Then_it_says_created(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Requests().New(w.Collections().List()[0].Manifest.ID, "mine/one")
	if err != nil {
		t.Fatal(err)
	}

	a, err := w.Requests().Activity(target)

	if err != nil || a.Origin != OriginCreated || a.Created.IsZero() || a.Runs != 0 {
		t.Fatalf("activity %+v %v", a, err)
	}
}

func TestRequestActivity_Given_a_request_that_came_with_the_files_Then_this_client_starts_its_record(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	target := RequestTarget{Collection: c.Manifest.ID, Request: c.Requests[0].ID}
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(c.Requests[0].File, old, old); err != nil {
		t.Fatal(err)
	}

	first, err := w.Requests().Activity(target)
	second, _ := w.Requests().Activity(target)

	if err != nil || first.Origin != OriginFound || !first.Created.Equal(old.Truncate(0)) && first.Created.Sub(old).Abs() > time.Second {
		t.Fatalf("first look %+v %v", first, err)
	}
	if !second.Created.Equal(first.Created) {
		t.Fatalf("the record changed between looks: %+v then %+v", first, second)
	}
}

func TestRequestActivity_Given_a_damaged_record_Then_it_is_started_again_not_an_error(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	target := RequestTarget{Collection: c.Manifest.ID, Request: c.Requests[0].ID}
	file := w.activityFile(target.Collection, activityRequest, target.Request)
	_ = os.MkdirAll(filepath.Dir(file), 0o755)
	_ = os.WriteFile(file, []byte("{not json"), 0o644)

	a, err := w.Requests().Activity(target)

	if err != nil || a.Origin != OriginFound {
		t.Fatalf("activity %+v %v", a, err)
	}
}

func TestSendRequest_Then_the_last_run_and_last_success_are_kept(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	target := RequestTarget{Collection: c.Manifest.ID, Request: c.Requests[0].ID}

	w.noteRun(target.Collection, activityRequest, target.Request, "passed", c.Requests[0].File)
	w.noteRun(target.Collection, activityRequest, target.Request, "failed", c.Requests[0].File)
	a, _ := w.Requests().Activity(target)

	if a.Runs != 2 || a.LastStatus != "failed" || a.LastSuccess.IsZero() || a.LastFailure.IsZero() || a.LastRun.Before(a.LastSuccess) {
		t.Fatalf("activity %+v", a)
	}
}

func TestDuplicateRequest_Then_the_copy_says_what_it_is_a_copy_of(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	copied, err := w.Requests().Duplicate(RequestTarget{Collection: c.Manifest.ID, Request: c.Requests[0].ID}, "dup/copy")
	if err != nil {
		t.Fatal(err)
	}

	a, _ := w.Requests().Activity(copied)

	if a.Origin != OriginDuplicated || a.OriginDetail != "copy of "+c.Requests[0].Path {
		t.Fatalf("activity %+v", a)
	}
}

func TestFlowActivity_Given_a_flow_run_Then_the_run_is_counted(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	target, err := w.Flows().New(c.Manifest.ID, "mine/flow")
	if err != nil {
		t.Fatal(err)
	}

	run, err := w.Flows().Run(context.Background(), target, RunOptions{})
	if err == nil {
		for range run.Events() {
		}
		run.Wait()
	}
	// OnRun is called by the run's goroutine before it closes Events and releases Wait (engine.StartRun), so the
	// activity is written once the drain above returns: no polling.
	a, _ := w.Flows().Activity(target)

	if err == nil && a.Runs != 1 {
		t.Fatalf("activity %+v", a)
	}
	if a.Origin != OriginCreated {
		t.Fatalf("origin %+v", a)
	}
}

func TestRunFlow_Given_a_run_made_for_a_purpose_Then_it_is_labelled_and_not_counted(t *testing.T) {
	// Before: a run of one step, a debug segment, a matrix cell or an access check was saved and counted exactly like
	// the flow passing or failing, so it fed "last passed" and the run count.
	tests := []struct {
		name    string
		purpose string
		partial bool
		counted bool
	}{
		{name: "the flow itself", counted: true},
		{name: "one part of it", purpose: engine.PurposeStep, partial: true},
		{name: "a debug segment", purpose: engine.PurposeDebug, partial: true},
		{name: "a matrix cell", purpose: engine.PurposeMatrix},
		{name: "an access check", purpose: engine.PurposeAccess},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := demoWorkspace(t)
			target, err := w.Flows().Find("onboarding-check", "")
			if err != nil {
				t.Fatal(err)
			}
			opts := RunOptions{Env: "local", Seed: 7, Purpose: tt.purpose}
			if tt.partial {
				opts.Only = []string{firstNodeOf(t, w, target)}
			}

			run, err := w.Flows().Run(context.Background(), target, opts)
			if err != nil {
				t.Fatal(err)
			}
			res := drainRun(run)

			saved := w.Runs().List(target, 0)
			if len(saved) != 1 || saved[0].Partial != tt.partial || saved[0].Purpose != tt.purpose || saved[0].Counted() != tt.counted {
				t.Fatalf("saved %+v, want partial %v purpose %q counted %v", saved, tt.partial, tt.purpose, tt.counted)
			}
			if engine.Counted(res.Report) != tt.counted {
				t.Fatalf("report partial %v purpose %q", res.Report.Partial, res.Report.Purpose)
			}
			// The hook runs synchronously in the run's goroutine before Events closes (engine.StartRun), so the
			// activity is already written here. Before: a 50ms sleep waited for something that cannot be late.
			a, _ := w.Flows().Activity(target)
			if tt.counted && a.Runs != 1 || !tt.counted && a.Runs != 0 {
				t.Fatalf("activity %+v, counted %v", a, tt.counted)
			}
		})
	}
}

// firstNodeOf is the id of the first top-level step of the flow.
func firstNodeOf(t *testing.T, w *Workspace, target FlowTarget) string {
	t.Helper()
	for _, c := range w.Collections().List() {
		for _, f := range c.Flows {
			if f.ID == target.Flow && len(f.Nodes) > 0 {
				return f.Nodes[0].ID
			}
		}
	}
	t.Fatal("the flow has no steps")
	return ""
}

// Before: writeActivity dropped every error without a trace. It still must not fail the caller, but it now says so.
func TestWriteActivityFile_Given_an_unwritable_folder_Then_it_returns_the_error(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := writeActivityFile(filepath.Join(blocker, "sub", "a.json"), Activity{Kind: activityFlow, ID: "x"})

	if err == nil {
		t.Fatal("want an error when the folder cannot be made")
	}
}
