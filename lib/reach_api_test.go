// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// secondID is the id of the second collection: the demo's own, with the first letter after JA changed in every id.
const secondID = "01JB0000000000000000000001"

// mountSecondCollection mounts a copy of the demo collection under other ids and another name, and returns it. Ids are
// unique across the workspace, so every id of the copy is changed.
func mountSecondCollection(t *testing.T, w *Workspace) model.Collection {
	t.Helper()
	dir := copyDir(t, filepath.Join("examples", "user-creation"))
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".yaml") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		text := strings.ReplaceAll(string(data), "01JA0000", "01JB0000")
		text = strings.Replace(text, "name: User creation", "name: Second shop", 1)
		return os.WriteFile(p, []byte(text), 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	mustMount(t, w, dir)
	for _, c := range w.Collections().List() {
		if c.Manifest.ID == secondID {
			return c
		}
	}
	t.Fatal("the second collection is not loaded")
	return model.Collection{}
}

// loginOf is the request auth/login of collection c.
func loginOf(t *testing.T, c model.Collection) model.Request {
	t.Helper()
	for _, r := range c.Requests {
		if r.Path == "auth/login" {
			return r
		}
	}
	t.Fatalf("%s has no auth/login", c.Manifest.Name)
	return model.Request{}
}

// reachDraft sends auth/login of the first collection, then auth/login of the other by that collection's id.
func reachDraft(t *testing.T, w *Workspace, other model.Collection) (model.ID, model.Flow) {
	t.Helper()
	var home model.Collection
	for _, c := range w.Collections().List() {
		if c.Manifest.ID != other.Manifest.ID {
			home = c
		}
	}
	mine, theirs := loginOf(t, home), loginOf(t, other)
	with := []model.KeyValue{{Key: "email", Value: "a@example.test"}}
	return home.Manifest.ID, model.Flow{
		Meta: model.Meta{Name: "two-shops"},
		Nodes: []model.Node{
			{ID: "home", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: mine.ID, Path: mine.Path}, With: with}},
			{ID: "other", Type: "request", Request: &model.RequestCall{Request: model.Ref{Collection: string(other.Manifest.ID), ID: theirs.ID, Path: theirs.Path}, With: with}},
		},
	}
}

func TestTryFlow_Given_requests_of_two_collections_When_run_with_reach_Then_each_is_sent_from_its_own_collection(t *testing.T) {
	// Before: a draft named only requests of its own collection and the ones it declared in depends_on, so the Runner
	// could not run requests of two collections together.
	// Arrange
	w := demoWorkspace(t)
	other := mountSecondCollection(t, w)
	home, draft := reachDraft(t, w, other)

	// Act
	run, err := w.Flows().Try(context.Background(), home, draft, RunOptions{Env: "local", Reach: []model.ID{other.Manifest.ID}})
	if err != nil {
		t.Fatal(err)
	}
	res := drainTry(run)

	// Assert
	if res.Status != engine.StatusPassed {
		t.Fatalf("the run did not pass: %+v", res)
	}
	for _, id := range []string{"home", "other"} {
		got := -1
		for i, n := range res.Report.Nodes {
			if n.ID == id {
				got = i
			}
		}
		if got < 0 || res.Report.Nodes[got].Status != "passed" {
			t.Fatalf("step %s did not pass: %+v", id, res.Report.Nodes)
		}
	}
}

func TestTryFlow_Given_a_request_of_a_collection_not_in_reach_When_run_Then_it_is_refused_before_anything_is_sent(t *testing.T) {
	// The reach is a decision of the caller, not a default: without it the collection boundary holds as before.
	w := demoWorkspace(t)
	other := mountSecondCollection(t, w)
	home, draft := reachDraft(t, w, other)

	_, err := w.Flows().Try(context.Background(), home, draft, RunOptions{Env: "local"})

	if err == nil {
		t.Fatal("a request of a collection that is not a dependency was run")
	}
}

func TestTryFlow_Given_a_reach_When_run_Then_no_collection_file_declares_the_dependency(t *testing.T) {
	// The reach lasts for the run: nothing is written, and the collection in the workspace is as it was.
	w := demoWorkspace(t)
	other := mountSecondCollection(t, w)
	home, draft := reachDraft(t, w, other)
	run, err := w.Flows().Try(context.Background(), home, draft, RunOptions{Env: "local", Reach: []model.ID{other.Manifest.ID}})
	if err != nil {
		t.Fatal(err)
	}
	drainTry(run)

	for _, c := range w.Collections().List() {
		if len(c.Manifest.DependsOn) != 0 {
			t.Fatalf("%s now depends on %v", c.Manifest.Name, c.Manifest.DependsOn)
		}
	}
}
