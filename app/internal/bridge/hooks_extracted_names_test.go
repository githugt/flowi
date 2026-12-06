// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// hooksWithExtracts opens the hook editor of a request that extracts the given names.
func hooksWithExtracts(t *testing.T, names ...string) (*App, HooksView) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := NewApp(b, NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req := firstRow(t, app, "request")
	if _, err := app.Requests().Open(req); err != nil {
		t.Fatal(err)
	}
	var rows []model.Extraction
	for _, n := range names {
		rows = append(rows, model.Extraction{Name: n, From: "body", Path: "$.id"})
	}
	app.Requests().SetExtract(req, rows)
	v, err := app.Hooks().Open(req)
	if err != nil {
		t.Fatal(err)
	}
	return app, v
}

func suggested(items []SuggestionView, insert string) bool {
	return slices.ContainsFunc(items, func(i SuggestionView) bool { return i.Insert == insert })
}

// Before: a post-hook could not read the request's extracted values and the editor did not offer them either.
func TestFlowService_ExpressionNames_Given_a_requests_extracts_Then_its_post_hooks_are_offered_them(t *testing.T) {
	app, v := hooksWithExtracts(t, "token", "example-id")

	post := app.Flows().ExpressionNames(v.Post)

	if !suggested(post, "extracted.token") || !suggested(post, `extracted["example-id"]`) {
		t.Fatalf("post-hook names %v", post)
	}
}

func TestFlowService_ExpressionNames_Given_a_requests_extracts_Then_its_pre_hooks_are_not_offered_them(t *testing.T) {
	// Nothing is extracted before the response is read.
	app, v := hooksWithExtracts(t, "token")

	pre := app.Flows().ExpressionNames(v.Pre)

	if suggested(pre, "extracted.token") {
		t.Fatalf("pre-hook names %v", pre)
	}
}

func TestFlowService_Complete_Given_a_post_hook_template_Then_extracted_values_complete_as_typed(t *testing.T) {
	app, v := hooksWithExtracts(t, "token")

	got := app.Flows().Complete(v.Post, "value {{ extr", len("value {{ extr"))

	if !suggested(got.Items, "extracted.token") {
		t.Fatalf("completions %+v", got.Items)
	}
}

func TestFlowService_ExpressionNames_Given_a_request_that_extracts_nothing_Then_no_extracted_names(t *testing.T) {
	app, v := hooksWithExtracts(t)

	post := app.Flows().ExpressionNames(v.Post)

	if slices.ContainsFunc(post, func(i SuggestionView) bool { return len(i.Insert) >= 9 && i.Insert[:9] == "extracted" }) {
		t.Fatalf("post-hook names %v", post)
	}
}

// Before: the editor offered extracted.<name> only; the bare {{token}} that works was never suggested, and a request's
// own variables were not offered inside hooks at all.
func TestFlowService_ExpressionNames_Given_extracts_and_request_variables_Then_bare_names_and_vars_forms_are_offered(t *testing.T) {
	app, v := hooksWithExtracts(t, "token", "example-id")
	req := firstRow(t, app, "request")
	if err := app.Requests().SetRows(req, "variables", []model.KeyValue{{Key: "page", Value: "1"}}); err != nil {
		t.Fatal(err)
	}

	post := app.Flows().ExpressionNames(v.Post)
	pre := app.Flows().ExpressionNames(v.Pre)

	if !suggested(post, "token") || suggested(post, "example-id") || !suggested(post, `extracted["example-id"]`) {
		t.Fatalf("post-hook names %v", post)
	}
	if !suggested(post, "page") || !suggested(post, "vars.page") || !suggested(pre, "page") || !suggested(pre, "vars.page") {
		t.Fatalf("request variables: post %v, pre %v", post, pre)
	}
	if suggested(pre, "token") {
		t.Fatalf("pre-hook names %v", pre)
	}
}
