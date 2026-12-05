// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// keptApp opens a request of the sample collection against a backend that reports the given kept names and values.
func keptApp(t *testing.T, kept []flowi.KeptName, saved []flowi.SavedValue) (*App, string, *vmtest.Backend) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, KeptList: kept, SavedList: saved}
	app := NewApp(b, NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req := firstRow(t, app, "request")
	if _, err := app.Requests().Open(req); err != nil {
		t.Fatal(err)
	}
	return app, req, b
}

func createExample() []flowi.KeptName {
	return []flowi.KeptName{{Name: "example_id", Scope: model.KeepCollection, Source: "examples/create.yaml"}}
}

// Before: a value another request extracts was reported as "not set in env1", red in the address bar, because only
// the environment and the request's own variables counted.
func TestRequestService_URLSpans_Given_a_name_another_send_keeps_Then_it_is_known_and_says_where_it_comes_from(t *testing.T) {
	app, req, _ := keptApp(t, createExample(), nil)

	spans := app.Requests().URLSpans(req, "http://x/{{example_id}}")

	var chip *SpanView
	for i := range spans {
		if spans[i].Text == "{{example_id}}" {
			chip = &spans[i]
		}
	}
	if chip == nil || chip.Part != "variable" || chip.Note == "" {
		t.Fatalf("spans %+v", spans)
	}
}

func TestRequestService_URLSpans_Given_a_name_nothing_defines_Then_it_stays_unknown(t *testing.T) {
	app, req, _ := keptApp(t, createExample(), nil)

	spans := app.Requests().URLSpans(req, "http://x/{{other_id}}")

	if !slices.ContainsFunc(spans, func(s SpanView) bool { return s.Part == "unknown-variable" && s.Note == "" }) {
		t.Fatalf("spans %+v", spans)
	}
}

func TestRequestService_Suggest_Given_kept_names_Then_the_bare_name_and_saved_form_are_offered(t *testing.T) {
	app, req, _ := keptApp(t, createExample(), nil)

	bare := app.Requests().Suggest(req, "{{exa", len("{{exa"))
	explicit := app.Requests().Suggest(req, "{{saved.", len("{{saved."))

	if len(bare.Items) == 0 || bare.Items[0].Insert != "example_id" || bare.Items[0].Detail != "kept by examples/create.yaml (collection)" {
		t.Fatalf("bare %+v", bare.Items)
	}
	if len(explicit.Items) != 1 || explicit.Items[0].Insert != "saved.example_id" {
		t.Fatalf("explicit %+v", explicit.Items)
	}
}

func TestRequestService_ExpressionNames_Given_kept_names_Then_they_are_offered_for_checks_and_extracts(t *testing.T) {
	app, req, _ := keptApp(t, createExample(), nil)

	names := app.Requests().ExpressionNames(req)

	if !suggested(names, "example_id") || !suggested(names, "saved.example_id") {
		t.Fatalf("names %v", names)
	}
}

func TestFlowService_ExpressionNames_Given_kept_names_Then_hook_steps_are_offered_them_in_every_phase(t *testing.T) {
	app, req, b := keptApp(t, createExample(), nil)
	_ = b
	v, err := app.Hooks().Open(req)
	if err != nil {
		t.Fatal(err)
	}

	pre := app.Flows().ExpressionNames(v.Pre)
	post := app.Flows().ExpressionNames(v.Post)

	for _, names := range [][]SuggestionView{pre, post} {
		if !suggested(names, "example_id") || !suggested(names, "saved.example_id") {
			t.Fatalf("names %v", names)
		}
	}
}

func TestRequestService_SavedValues_Given_kept_values_Then_they_are_listed_forgotten_and_cleared(t *testing.T) {
	app, req, _ := keptApp(t, nil, []flowi.SavedValue{
		{Name: "example_id", Scope: model.KeepCollection, Value: "ex-7"},
		{Name: "page", Scope: model.KeepGlobal, Value: 3},
	})

	listed := app.Requests().SavedValues(req)
	app.Requests().ForgetSaved(req, model.KeepGlobal, "page")
	afterForget := app.Requests().SavedValues(req)
	cleared := app.Requests().ClearSaved(req)

	if len(listed) != 2 || listed[0].Value != "ex-7" || listed[1].Value != "3" {
		t.Fatalf("listed %+v", listed)
	}
	if len(afterForget) != 1 || afterForget[0].Name != "example_id" || cleared != 1 {
		t.Fatalf("after forget %+v, cleared %d", afterForget, cleared)
	}
}

func TestSavedText_Given_a_long_value_Then_it_is_cut(t *testing.T) {
	long := make([]rune, 300)
	for i := range long {
		long[i] = 'x'
	}

	got := savedText(string(long))

	if len([]rune(got)) != savedValueMax+1 {
		t.Fatalf("%d runes", len([]rune(got)))
	}
}
