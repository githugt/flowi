// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

func dbgDifferences(t *testing.T, out map[string]any) map[string]map[string]any {
	t.Helper()
	got := map[string]map[string]any{}
	list, _ := out["differences"].([]any)
	for _, d := range list {
		it := d.(map[string]any)
		got[it["path"].(string)] = it
	}
	return got
}

func TestMCPDiff_Given_two_sends_that_differ_in_one_field_Then_only_that_field_is_returned_with_before_and_after(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"}}`)
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"2"}}`)

	out := fx.ok("flowi_diff", `{"request":"probe/echo"}`)

	diffs := dbgDifferences(t, out)
	q := diffs["$.query"]
	if q == nil || q["before"] != "n=1" || q["after"] != "n=2" || q["kind"] != "changed" {
		t.Fatalf("%v", out)
	}
	// The URL changed with the value, and the demo server echoes the per-call trace header: both are real differences.
	if diffs["url"] == nil || diffs["$.headers.X-Trace"] == nil || out["total"] != float64(3) || out["identical"] != nil {
		t.Errorf("the query, the url and the trace header differ, nothing else: %v", out)
	}
	cmp := out["compared"].(map[string]any)
	if cmp["a"].(map[string]any)["index"] != float64(1) || cmp["b"].(map[string]any)["index"] != float64(0) {
		t.Errorf("by default the last two are compared, the older first: %v", cmp)
	}
}

func TestMCPDiff_Given_two_equal_sends_Then_the_result_says_identical_and_lists_nothing(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/missing","env":"local"}`)
	fx.ok("flowi_send", `{"request":"probe/missing","env":"local"}`)

	out := fx.ok("flowi_diff", `{"request":"probe/missing"}`)

	if out["identical"] != true || out["differences"] != nil {
		t.Errorf("%v", out)
	}
}

func TestMCPDiff_Given_a_changed_credential_field_Then_it_is_redacted_on_both_sides(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	col := fx.w.Collections().List()[0].Manifest.ID
	target, _ := fx.w.Requests().New(col, "probe/keyed")
	r := requestOf(t, fx.w, target)
	r.Versions[0] = model.RequestVersion{Label: r.Versions[0].Label, Method: "GET", URL: "{{env.base_url}}/echo", Headers: []model.KeyValue{{Key: "X-Api-Key", Value: "{{with.k}}"}}}
	r.Default = ""
	if err := fx.w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	fx.ok("flowi_send", `{"request":"probe/keyed","env":"local","with":{"k":"first-key-value"}}`)
	fx.ok("flowi_send", `{"request":"probe/keyed","env":"local","with":{"k":"second-key-value"}}`)

	text, f := fx.call("flowi_diff", `{"request":"probe/keyed"}`)

	if f != nil || strings.Contains(text, "first-key-value") || strings.Contains(text, "second-key-value") || !strings.Contains(text, "(redacted)") || !strings.Contains(text, `"redacted_fields":1`) {
		t.Errorf("%v\n%s", f, text)
	}
}

func TestMCPDiff_Given_fewer_than_two_sends_Then_not_found_says_how_many_and_suggests_sending(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"}}`)

	text, f := fx.call("flowi_diff", `{"request":"probe/echo"}`)

	if f == nil || f.Code != mcp.CodeNotFound || !strings.Contains(f.Message, "1 send") || !strings.Contains(text, "next: flowi_send") {
		t.Errorf("%s", text)
	}
}

func TestMCPDiff_Given_an_index_out_of_range_Then_the_valid_indexes_are_suggested(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"}}`)
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"2"}}`)

	_, f := fx.call("flowi_diff", `{"request":"probe/echo","a":5}`)

	if f == nil || f.Code != mcp.CodeInvalidArguments || len(f.Suggest) != 2 || f.Suggest[0] != "0" {
		t.Errorf("%+v", f)
	}
}

func TestMCPDiff_Given_a_response_and_the_saved_example_Then_the_differences_against_the_example_are_listed(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	if err := fx.w.Secrets().Set("local", "password", "demo"); err != nil {
		t.Fatal(err)
	}
	fx.ok("flowi_send", `{"request":"auth/login","env":"local","with":{"email":"ada@example.com"}}`)

	out := fx.ok("flowi_diff", `{"request":"auth/login","against":"example"}`)

	cmp := out["compared"].(map[string]any)
	if cmp["example"] != "200" || cmp["against"] != "example" {
		t.Fatalf("%v", out)
	}
	if out["total"] == nil {
		t.Errorf("%v", out)
	}
}

func TestMCPDiff_Given_no_example_for_the_status_Then_not_found_suggests_the_schema(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"}}`)

	_, f := fx.call("flowi_diff", `{"request":"probe/echo","against":"example"}`)

	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) != 1 || f.Suggest[0] != "schema" {
		t.Errorf("%+v", f)
	}
}

func TestMCPDiff_Given_a_stored_schema_Then_the_new_and_missing_fields_are_listed(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"}}`)
	target, _ := fx.w.Requests().Find("probe/echo", "")
	_, r, _ := fx.w.requestFor(target)
	learned := engine.Record{Status: 200, Version: r.Versions[0].Label, Body: engine.Body{ContentType: "application/json", JSON: map[string]any{"method": "GET", "path": "/echo", "query": "n=1", "vanished": "x"}}}
	if _, err := fx.w.Schemas().Learn(target, learned.Version, learned); err != nil {
		t.Fatal(err)
	}

	out := fx.ok("flowi_diff", `{"request":"probe/echo","against":"schema"}`)

	diffs := dbgDifferences(t, out)
	if diffs["$.vanished"] == nil || diffs["$.vanished"]["kind"] != "removed" || diffs["$.headers"] == nil || diffs["$.headers"]["kind"] != "added" {
		t.Errorf("%v", out)
	}
}

func TestMCPDiff_Given_two_runs_of_a_flow_that_ended_differently_Then_the_step_that_changed_is_first(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	ft := fx.addFlow("changing", []model.Node{fx.requestNode("call", "probe/missing")})
	fx.ok("flowi_run_flow", `{"flow":"changing","env":"local"}`)
	fx.saveFlow(ft, "changing", []model.Node{fx.requestNode("call", "probe/echo", model.KeyValue{Key: "n", Value: "7"})})
	fx.ok("flowi_run_flow", `{"flow":"changing","env":"local"}`)

	out := fx.ok("flowi_diff", `{"flow":"changing"}`)

	diffs := dbgDifferences(t, out)
	if diffs["status"]["before"] != "failed" || diffs["status"]["after"] != "passed" || diffs["step call"]["before"] != "failed" || diffs["step call"]["after"] != "passed" {
		t.Errorf("%v", out)
	}
}

func TestMCPDiff_Given_a_flow_and_against_Then_invalid_arguments(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	_, f := fx.call("flowi_diff", `{"flow":"x","against":"example"}`)

	if f == nil || f.Code != mcp.CodeInvalidArguments {
		t.Errorf("%+v", f)
	}
}

func TestMCPDiff_Given_a_flow_with_one_run_Then_not_found_suggests_running_it(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("once", []model.Node{fx.requestNode("call", "probe/echo", model.KeyValue{Key: "n", Value: "1"})})
	fx.ok("flowi_run_flow", `{"flow":"once","env":"local"}`)

	text, f := fx.call("flowi_diff", `{"flow":"once"}`)

	if f == nil || f.Code != mcp.CodeNotFound || !strings.Contains(text, "next: flowi_run_flow") {
		t.Errorf("%s", text)
	}
}

func TestDbgDiffer_Given_hundreds_of_changes_and_long_values_Then_the_list_is_capped_and_long_values_keep_a_handle(t *testing.T) {
	m, err := newMCPTools(nil, MCPOptions{})
	if err != nil {
		t.Fatal(err)
	}
	before, after := map[string]any{}, map[string]any{}
	for i := range 300 {
		before[fmt.Sprintf("k%03d", i)] = i
		after[fmt.Sprintf("k%03d", i)] = i + 1000
	}
	before["long"], after["long"] = strings.Repeat("a", 500), strings.Repeat("b", 500)
	df := newDbgDiffer(m, "big")

	df.json("$", before, after)
	out := df.out("big", map[string]any{}, 20)

	if len(out.Differences) != 20 || out.Total != 301 || out.Omitted["differences"] != 281 {
		t.Fatalf("%d listed of %d: %v", len(out.Differences), out.Total, out.Omitted)
	}
	var long *dbgItem
	for i := range df.items {
		if df.items[i].Path == "$.long" {
			long = &df.items[i]
		}
	}
	if long == nil || long.Handle == "" || len([]rune(long.Before)) > dbgValueWidth+1 {
		t.Fatalf("a long value is cut and kept under a handle: %+v", long)
	}
	blob, f := m.blobs.Get(long.Handle)
	if f != nil {
		t.Fatal(f)
	}
	var pair map[string]string
	if err := json.Unmarshal(blob.Data, &pair); err != nil || len(pair["before"]) != 500 || len(pair["after"]) != 500 {
		t.Errorf("the handle holds both whole values: %v", err)
	}
	if df.handles > dbgHandles {
		t.Errorf("%d handles", df.handles)
	}
}

func TestDbgHTTPMeaning_Given_the_usual_statuses_Then_the_class_and_what_to_look_at_are_named(t *testing.T) {
	cases := map[int]string{200: "success", 301: "redirect", 401: "not authenticated", 404: "not found", 429: "rate limited", 418: "client", 502: "gateway", 599: "failed"}
	for code, want := range cases {
		class, means := dbgHTTPMeaning(code)
		if class == "" || !strings.Contains(strings.ToLower(class+" "+means), want) {
			t.Errorf("%d: %q %q, want %q", code, class, means, want)
		}
	}
}
