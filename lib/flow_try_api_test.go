// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

type reportNode = report.Node

// isolateTempDir points os.TempDir at an empty folder of the test: TMPDIR on Linux and macOS, TMP and TEMP on Windows.
func isolateTempDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, dir)
	}
}

// filesUnder lists every file below dir, relative, sorted: what a run left in a folder.
func filesUnder(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			out = append(out, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(out)
	return out
}

// tryDraft is the chain of previewChain with its mappings also declared as outputs, as the app reads what each one made.
func tryDraft(t *testing.T, w *Workspace) (model.ID, model.Flow) {
	t.Helper()
	collection, f := previewChain(t, w)
	f.Outputs = []model.Output{{Name: "token", Value: "{{nodes.login.body.data.token}}"}}
	return collection, f
}

// blockingTransport answers nothing: a request waits until its context ends, as a server that never replies would.
type blockingTransport struct{ started chan struct{} }

func (b blockingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	select {
	case b.started <- struct{}{}:
	default:
	}
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestTryFlow_Given_a_draft_that_is_not_saved_When_run_Then_it_sends_for_real_and_leaves_no_trace(t *testing.T) {
	// Before: Flows.Run needed a saved flow, so trying a flow a program built meant creating it first, and the run
	// stayed in a flow's history.
	// Arrange
	isolateTempDir(t) // where the run's own folder is made: it must be empty again afterwards
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	flows := len(w.Collections().List()[0].Flows)
	before := filesUnder(t, w.Collections().DataDir(collection))
	tmp := os.TempDir()

	// Act
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	res := drainTry(run)

	// Assert
	if res.Status != engine.StatusPassed {
		t.Fatalf("the run did not end: %+v", res)
	}
	if i := slices.IndexFunc(res.Report.Nodes, func(n reportNode) bool { return n.ID == "login" }); i < 0 || res.Report.Nodes[i].Status != "passed" {
		t.Fatalf("login did not run against the local server: %+v", res.Report.Nodes)
	}
	if len(res.Report.Outputs) != 1 || res.Report.Outputs[0].Name != "token" || res.Report.Outputs[0].Value == "" {
		t.Fatalf("the mapping's value was not worked out: %+v", res.Report.Outputs)
	}
	if res.ReportFile != "" || len(res.Saved) != 0 {
		t.Fatalf("a file that is gone was named: %q %v", res.ReportFile, res.Saved)
	}
	if got := len(w.Collections().List()[0].Flows); got != flows {
		t.Fatalf("the collection has %d flows, had %d", got, flows)
	}
	if after := filesUnder(t, w.Collections().DataDir(collection)); !slices.Equal(before, after) {
		t.Fatalf("the data folder changed:\nbefore %v\nafter  %v", before, after)
	}
	if entries, _ := os.ReadDir(tmp); len(entries) != 0 {
		t.Fatalf("the run's folder was not removed: %v", entries)
	}
}

func drainTry(r *TryRun) engine.RunResult {
	for range r.Events() {
	}
	return r.Wait()
}

func TestTryFlow_Given_a_draft_When_run_Then_no_flow_is_listed_and_no_run_or_activity_is_noted(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	flows := len(w.Collections().List()[0].Flows)
	existing := flowTargetOf(t, w, "user-creation")
	runsBefore := len(w.Runs().List(existing, 0))
	activityBefore, _ := w.Flows().Activity(existing)

	// Act
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	drainTry(run)

	// Assert
	if got := len(w.Collections().List()[0].Flows); got != flows {
		t.Fatalf("a flow was listed: %d flows, had %d", got, flows)
	}
	if got := len(w.Runs().List(existing, 0)); got != runsBefore {
		t.Fatalf("a flow has %d runs, had %d", got, runsBefore)
	}
	if after, _ := w.Flows().Activity(existing); after.Runs != activityBefore.Runs {
		t.Fatalf("activity moved: %+v -> %+v", activityBefore, after)
	}
	if got := runDirs(t, w, collection); len(got) != 0 {
		t.Fatalf("a run was kept for a flow that is not there: %v", got)
	}
}

// runDirs lists the flow ids that have saved runs in the collection's data folder.
func runDirs(t *testing.T, w *Workspace, collection model.ID) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(w.Collections().DataDir(collection), "runs"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestTryFlow_Given_a_run_in_progress_When_the_context_is_cancelled_Then_it_ends_cancelled_and_its_folder_is_gone(t *testing.T) {
	// Arrange
	isolateTempDir(t)
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	started := make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Act
	run, err := w.Flows().Try(ctx, collection, draft, RunOptions{Env: "local", Transport: blockingTransport{started: started}})
	if err != nil {
		t.Fatal(err)
	}
	<-started // the first request is in flight
	cancel()
	res := drainTry(run)

	// Assert
	if res.Status != engine.StatusCancelled {
		t.Fatalf("status = %q, want cancelled (diags %v)", res.Status, res.Diags)
	}
	if entries, _ := os.ReadDir(os.TempDir()); len(entries) != 0 {
		t.Fatalf("the run's folder was not removed: %v", entries)
	}
}

func TestTryFlow_Given_a_run_that_cannot_start_When_asked_Then_it_is_refused_before_anything_is_sent_and_no_folder_is_made(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	ghost := draft
	ghost.Nodes = append(slices.Clone(draft.Nodes), model.Node{ID: "ghost", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "01JZZZZZZZZZZZZZZZZZZZZZZZ"}}})
	missingInput := draft
	missingInput.Inputs = []model.Input{{Name: "email"}}
	cases := []struct {
		name  string
		flow  model.Flow
		opts  RunOptions
		coll  model.ID
		wants diag.Code
	}{
		{"an environment that does not exist", draft, RunOptions{Env: "nowhere"}, collection, diag.CodeRequestEnvUnknown},
		{"a step that calls nothing", ghost, RunOptions{Env: "local"}, collection, diag.CodeRefUnknownRequest},
		{"an input with no value", missingInput, RunOptions{Env: "local"}, collection, diag.CodeRunInputMissing},
		{"a collection that is not open", draft, RunOptions{Env: "local"}, "01JZZZZZZZZZZZZZZZZZZZZZZZ", diag.CodeWSUnknownCollection},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateTempDir(t)

			run, err := w.Flows().Try(context.Background(), tc.coll, tc.flow, tc.opts)

			if run != nil || !slices.Contains(codesOfErr(err), tc.wants) {
				t.Fatalf("run %v, codes %v (%v), want %s", run, codesOfErr(err), err, tc.wants)
			}
			if entries, _ := os.ReadDir(os.TempDir()); len(entries) != 0 {
				t.Fatalf("a folder was made for a run that never started: %v", entries)
			}
		})
	}
}

func TestDraftFlowWrites_Given_a_draft_When_asked_Then_the_writing_steps_are_listed_without_a_saved_flow(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)

	// Act
	got, err := w.Flows().DraftWrites(collection, draft)

	// Assert
	if err != nil || len(got) != 2 || got[0].Step != "login" || got[0].What != "POST" || got[1].Step != "verify" {
		t.Fatalf("writes %+v err %v", got, err)
	}
}

func TestTryFlow_Given_a_mapping_that_reads_nothing_When_run_Then_the_run_stops_at_that_step_and_earlier_values_are_still_reported(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	draft.Nodes = slices.Clone(draft.Nodes)
	call := *draft.Nodes[1].Request
	call.With = []model.KeyValue{{Key: "token", Value: "{{nodes.login.body.data.nope}}"}}
	draft.Nodes[1].Request = &call

	// Act
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	res := drainTry(run)

	// Assert
	i := slices.IndexFunc(res.Report.Nodes, func(n reportNode) bool { return n.ID == "verify" })
	if res.Status == engine.StatusPassed || i < 0 || res.Report.Nodes[i].Status == "passed" {
		t.Fatalf("the run should stop at verify: %+v", res)
	}
	if len(res.Report.Outputs) != 1 || res.Report.Outputs[0].Name != "token" {
		t.Fatalf("login's value should still be reported: %+v", res.Report.Outputs)
	}
}

func TestTryFlow_Given_only_and_prior_outputs_When_run_Then_only_those_steps_run_and_read_the_prior_results(t *testing.T) {
	// Before: Flows.Try ignored RunOptions.Only and Prior, so a try could not run just the steps after one that had
	// already gone through (the chain builder's cleanup after a try that stopped early).
	// Arrange
	w := demoWorkspace(t)
	collection, draft := tryDraft(t, w)
	prior := map[string]map[string]any{"login": {"body": map[string]any{"data": map[string]any{"token": "t-prior", "sub": "s-prior"}}}}

	// Act
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local", Only: []string{"verify"}, Prior: prior})
	if err != nil {
		t.Fatal(err)
	}
	res := drainTry(run)

	// Assert
	if len(res.Report.Nodes) != 1 || res.Report.Nodes[0].ID != "verify" {
		t.Fatalf("nodes %+v: only verify was asked for", res.Report.Nodes)
	}
	if len(res.Report.Outputs) == 1 && res.Report.Outputs[0].Value != "t-prior" {
		t.Errorf("the mapping read %v, not the prior result", res.Report.Outputs[0].Value)
	}
}

func TestTryFlow_Given_a_request_that_stands_in_for_a_saved_one_When_run_Then_it_is_sent_and_nothing_is_written(t *testing.T) {
	// Before: a try could only send the saved requests, so a program that was about to rewrite one to read a value by
	// name tried the flow against the old text and the value was never sent.
	// Arrange
	w := demoWorkspace(t)
	collection, draft := previewChain(t, w)
	draft.Nodes = draft.Nodes[:1]
	saved := w.Collections().List()[0]
	login := saved.Requests[slices.IndexFunc(saved.Requests, func(r model.Request) bool { return r.Path == "auth/login" })]
	standIn := login
	standIn.Versions = slices.Clone(login.Versions)
	for i := range standIn.Versions {
		standIn.Versions[i].Query = []model.KeyValue{{Key: "stand_in", Value: "yes"}}
	}
	before, err := os.ReadFile(login.File)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	run, err := w.Flows().Try(context.Background(), collection, draft, RunOptions{Env: "local", DraftRequests: []model.Request{standIn}})
	if err != nil {
		t.Fatal(err)
	}
	res := drainTry(run)

	// Assert
	if len(res.Captured) != 1 || !strings.Contains(res.Captured[0].Request.URL, "stand_in=yes") {
		t.Fatalf("the saved request was sent: %+v", res.Captured)
	}
	after, err := os.ReadFile(login.File)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the file changed: %v", err)
	}
	if again := w.Collections().List()[0]; len(again.Requests) != len(saved.Requests) || slices.ContainsFunc(again.Requests, func(r model.Request) bool {
		return r.ID == login.ID && len(r.Versions) > 0 && len(r.Versions[0].Query) != len(login.Versions[0].Query)
	}) {
		t.Fatal("the loaded request changed")
	}
}
