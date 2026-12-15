// SPDX-License-Identifier: Apache-2.0

package examplefile_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/examplefile"
)

func callWith(t *testing.T, body string) examplefile.CallData {
	t.Helper()
	var v any
	d := json.NewDecoder(strings.NewReader(body))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return examplefile.CallData{Body: v, Query: url.Values{"page": {"2"}}, Header: http.Header{"X-Token": {"abc"}}}
}

func TestParse_Given_a_file_pinned_before_the_new_fields_When_read_Then_it_keeps_its_status_and_body(t *testing.T) {
	data := []byte(`{"version": "1", "status": 201, "headers": [{"name": "Location", "value": "/x"}], "body": {"id": 7}}`)

	got, err := examplefile.Parse(data)

	if err != nil || got.Status != 201 || got.Version != "1" || len(got.Headers) != 1 || got.Default || len(got.When) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if text := examplefile.BodyText(got.Body); !strings.Contains(text, `"id": 7`) {
		t.Fatalf("body %q", text)
	}
}

func TestFile_Marshal_Given_every_field_When_written_and_read_Then_nothing_is_lost(t *testing.T) {
	in := examplefile.File{Title: "Name missing", Scenario: "Validation error", Status: 400, Default: true,
		When: []examplefile.When{{Path: "body.name", Test: examplefile.TestMissing}}, Call: &examplefile.Call{Body: `{"host":"a"}`},
		Headers: []examplefile.Header{{Name: "X", Value: "y"}}, Body: examplefile.BodyRaw(`{"code": 400}`), DelayMs: 20, Count: 3, EveryMs: 5}

	data, err := in.Marshal()
	out, err2 := examplefile.Parse(data)

	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	if out.Title != in.Title || out.Scenario != in.Scenario || out.Status != 400 || !out.Default || len(out.When) != 1 || out.Call.Body != `{"host":"a"}` || out.DelayMs != 20 || out.Count != 3 || out.EveryMs != 5 {
		t.Fatalf("got %+v", out)
	}
}

func TestBodyRaw_Given_text_that_is_not_JSON_When_kept_Then_it_comes_back_as_the_same_text(t *testing.T) {
	raw := examplefile.BodyRaw("plain words")

	got := examplefile.BodyText(raw)

	if got != "plain words" {
		t.Fatalf("got %q from %s", got, raw)
	}
	if empty := examplefile.BodyText(examplefile.BodyRaw("  ")); empty != "" {
		t.Fatalf("empty body came back as %q", empty)
	}
}

func TestMatches_Given_conditions_on_the_body_When_the_call_changes_Then_each_test_is_answered(t *testing.T) {
	missing := []examplefile.When{{Path: "body.name", Test: examplefile.TestMissing}}
	equals := []examplefile.When{{Path: "body.name", Test: examplefile.TestEquals, Value: "kong"}, {Path: "query.page", Test: examplefile.TestPresent}}

	withName := examplefile.Matches(missing, callWith(t, `{"name": "kong"}`))
	withoutName := examplefile.Matches(missing, callWith(t, `{"host": "a"}`))
	emptyName := examplefile.Matches(missing, callWith(t, `{"name": ""}`))
	both := examplefile.Matches(equals, callWith(t, `{"name": "kong"}`))
	wrong := examplefile.Matches(equals, callWith(t, `{"name": "other"}`))
	none := examplefile.Matches(nil, callWith(t, `{}`))

	if withName || !withoutName || !emptyName || !both || wrong || none {
		t.Fatalf("withName %v withoutName %v emptyName %v both %v wrong %v none %v", withName, withoutName, emptyName, both, wrong, none)
	}
}

func TestRender_Given_values_in_a_JSON_body_When_filled_in_Then_the_call_and_the_time_show_and_quotes_are_escaped(t *testing.T) {
	body := []byte(`{"id": "{{uuid}}", "name": "{{request.body.name}}", "page": "{{request.query.page}}", "at": "{{now}}", "keep": "{{other}}"}`)
	at := time.Date(2026, 12, 10, 14, 2, 11, 0, time.UTC)

	got := examplefile.Render(body, callWith(t, `{"name": "say \"hi\""}`), at, true)

	var out map[string]string
	if err := json.Unmarshal(got, &out); err != nil {
		t.Fatalf("not JSON: %s: %v", got, err)
	}
	if out["name"] != `say "hi"` || out["page"] != "2" || out["at"] != "2026-12-10T14:02:11Z" || out["keep"] != "{{other}}" || len(out["id"]) != 36 {
		t.Fatalf("got %v", out)
	}
}

func TestRender_Given_a_body_without_values_When_rendered_Then_it_is_returned_untouched(t *testing.T) {
	body := []byte(`{"ok": true}`)

	got := examplefile.Render(body, examplefile.CallData{}, time.Now(), true)

	if string(got) != string(body) {
		t.Fatalf("got %s", got)
	}
}

func TestMatches_should_test_contains_regex_and_jsonpath(t *testing.T) {
	// Before: only missing, present and equals existed, and "body" alone could not be searched.
	body := map[string]any{"q": "black cat", "items": []any{map[string]any{"id": json.Number("7")}}}
	call := examplefile.CallData{Body: body, Raw: []byte(`{"q":"black cat"}`), Query: url.Values{"page": {"2"}}, Header: http.Header{"X-Id": {"ab-12"}},
		Path: map[string]string{"id": "9"}, Method: "POST"}
	cases := []struct {
		name string
		when examplefile.When
		want bool
	}{
		{"contains yes", examplefile.When{Path: "body.q", Test: examplefile.TestContains, Value: "cat"}, true},
		{"contains no", examplefile.When{Path: "body.q", Test: examplefile.TestContains, Value: "dog"}, false},
		{"contains absent value", examplefile.When{Path: "body.nope", Test: examplefile.TestContains, Value: ""}, false},
		{"regex yes", examplefile.When{Path: "header.x-id", Test: examplefile.TestRegex, Value: `^[a-z]+-\d+$`}, true},
		{"regex no", examplefile.When{Path: "query.page", Test: examplefile.TestRegex, Value: `^\D+$`}, false},
		{"regex broken never holds", examplefile.When{Path: "query.page", Test: examplefile.TestRegex, Value: `(`}, false},
		{"jsonpath equals number", examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.items[0].id", Value: "7"}, true},
		{"jsonpath other value", examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.items[0].id", Value: "8"}, false},
		{"jsonpath filter", examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.items[?@.id==7].id", Value: "7"}, true},
		{"jsonpath no match", examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.zzz", Value: "7"}, false},
		{"whole body as text", examplefile.When{Path: "body", Test: examplefile.TestContains, Value: "black"}, true},
		{"path parameter", examplefile.When{Path: "path.id", Test: examplefile.TestEquals, Value: "9"}, true},
		{"method", examplefile.When{Path: "method", Test: examplefile.TestEquals, Value: "POST"}, true},
	}

	for _, c := range cases {
		if got := examplefile.Matches([]examplefile.When{c.when}, call); got != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
}

func TestCheck_should_refuse_a_broken_regex_or_jsonpath(t *testing.T) {
	if examplefile.Check(examplefile.When{Path: "a", Test: examplefile.TestRegex, Value: "("}) == nil {
		t.Error("a regex that does not compile passed")
	}
	if examplefile.Check(examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$["}) == nil {
		t.Error("a JSONPath that does not parse passed")
	}
	if err := examplefile.Check(examplefile.When{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.a", Value: "1"}); err != nil {
		t.Errorf("a good one failed: %v", err)
	}
}

func TestSpecificity_should_rank_more_conditions_then_stronger_tests(t *testing.T) {
	one := []examplefile.When{{Test: examplefile.TestEquals}}
	two := []examplefile.When{{Test: examplefile.TestPresent}, {Test: examplefile.TestPresent}}
	pattern := []examplefile.When{{Test: examplefile.TestRegex}}
	part := []examplefile.When{{Test: examplefile.TestContains}}

	n1, w1 := examplefile.Specificity(one)
	n2, _ := examplefile.Specificity(two)
	_, wp := examplefile.Specificity(pattern)
	_, wc := examplefile.Specificity(part)

	if n2 <= n1 || w1 <= wp || wp <= wc {
		t.Fatalf("counts %d %d, weights equals %d regex %d contains %d", n1, n2, w1, wp, wc)
	}
}
