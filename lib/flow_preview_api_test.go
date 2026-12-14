// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// previewChain is login then verify, the second reading what the first extracts, as a program that builds a flow from
// the links between requests would write it.
func previewChain(t *testing.T, w *Workspace) (model.ID, model.Flow) {
	t.Helper()
	var login, verify model.Request
	var id model.ID
	for _, c := range w.Collections().List() {
		for _, r := range c.Requests {
			switch r.Path {
			case "auth/login":
				login, id = r, c.Manifest.ID
			case "auth/verify":
				verify = r
			}
		}
	}
	if login.ID == "" || verify.ID == "" {
		t.Fatal("the demo collection has no auth/login and auth/verify")
	}
	return id, model.Flow{
		Meta:   model.Meta{Name: "reach-verify", Description: "Reaches verify."},
		Inputs: []model.Input{{Name: "email", Default: "a@example.test"}},
		Nodes: []model.Node{
			{ID: "login", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: login.ID, Path: login.Path}, With: []model.KeyValue{{Key: "email", Value: "{{inputs.email}}"}}}},
			{ID: "verify", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: verify.ID, Path: verify.Path}, With: []model.KeyValue{
				{Key: "token", Value: "{{nodes.login.body.data.token}}"}, {Key: "subject", Value: "{{nodes.login.body.data.sub}}"}, {Key: "code", Value: "123456"}}}},
		},
	}
}

func TestPreviewNewFlow_Given_a_flow_with_no_file_When_previewed_Then_it_shows_what_would_be_written_and_writes_nothing(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, f := previewChain(t, w)
	flows := len(w.Collections().List()[0].Flows)

	// Act
	got, err := w.Flows().PreviewNew(collection, "reach-verify", f)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if got.Path != "reach-verify" || got.File != "flows/reach-verify.arazzo.yaml" || got.Name != "reach-verify" {
		t.Fatalf("preview = %+v", got)
	}
	for _, want := range []string{"{{nodes.login.body.data.token}}", "{{inputs.email}}", "with:"} {
		if !strings.Contains(got.Text.Flow, want) {
			t.Errorf("the flow text lacks %q:\n%s", want, got.Text.Flow)
		}
	}
	if !strings.HasPrefix(got.Text.File, "arazzo:") || len(got.Problems) != 0 {
		t.Fatalf("file %q problems %v", got.Text.File[:min(20, len(got.Text.File))], got.Problems)
	}
	if _, statErr := os.Stat(w.Collections().List()[0].Root + "/flows/reach-verify.arazzo.yaml"); statErr == nil || len(w.Collections().List()[0].Flows) != flows {
		t.Fatal("a preview must not write the flow")
	}
}

func TestPreviewNewFlow_Given_a_step_that_calls_nothing_When_previewed_Then_validation_problems_come_back(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, f := previewChain(t, w)
	f.Nodes = append(f.Nodes, model.Node{ID: "ghost", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "01JZZZZZZZZZZZZZZZZZZZZZZZ"}}})

	// Act
	got, err := w.Flows().PreviewNew(collection, "reach-ghost", f)

	// Assert
	if err != nil || !slices.ContainsFunc(got.Problems, func(d diag.Diagnostic) bool { return d.Code == diag.CodeRefUnknownRequest }) {
		t.Fatalf("problems %v err %v", got.Problems, err)
	}
}

func TestPreviewNewFlow_Given_a_name_that_is_taken_When_previewed_Then_it_is_refused_as_NewFlow_refuses_it(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, f := previewChain(t, w)

	// Act
	_, err := w.Flows().PreviewNew(collection, "user-creation", f)
	_, newErr := w.Flows().New(collection, "user-creation")

	// Assert
	var list *diag.ListError
	if !errors.As(err, &list) || len(list.List) != 1 || list.List[0].Code != diag.CodeWriteRequestPath || newErr == nil || err.Error() != newErr.Error() {
		t.Fatalf("preview err = %v, NewFlow err = %v", err, newErr)
	}
}

// What the preview shows must be what the writer writes: Flows.New then Flows.Save keeps the steps and the with mappings, and
// the saved flow has no problems of its own.
func TestPreviewNewFlow_Given_the_same_flow_When_created_and_saved_Then_the_file_holds_what_the_preview_showed(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection, f := previewChain(t, w)
	preview, err := w.Flows().PreviewNew(collection, "reach-verify", f)
	if err != nil {
		t.Fatal(err)
	}

	// Act
	target, err := w.Flows().New(collection, "reach-verify")
	if err != nil {
		t.Fatal(err)
	}
	saveErr := w.Flows().Save(target, f, SaveOptions{})
	_, saved, flowErr := w.flowFor(target)

	// Assert
	if saveErr != nil || flowErr != nil {
		t.Fatalf("save %v, flow %v", saveErr, flowErr)
	}
	if len(saved.Nodes) != 2 || saved.Nodes[1].Request.With[0] != (model.KeyValue{Key: "token", Value: "{{nodes.login.body.data.token}}"}) {
		t.Fatalf("saved nodes = %+v", saved.Nodes)
	}
	if len(saved.Inputs) != 1 || saved.Inputs[0].Default != "a@example.test" {
		t.Fatalf("saved inputs = %+v", saved.Inputs)
	}
	text, _ := w.Flows().Source(target, saved)
	if strip(text.Flow) != strip(preview.Text.Flow) {
		t.Fatalf("the file differs from the preview:\n--- preview\n%s\n--- file\n%s", preview.Text.Flow, text.Flow)
	}
	if problems := w.Flows().CheckDraft(target, saved); len(problems) != 0 {
		t.Fatalf("problems %v", problems)
	}
}

// strip drops the lines that carry the id, which is new each time.
func strip(text string) string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "id: 01") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}
