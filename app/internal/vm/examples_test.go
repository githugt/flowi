// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func examplesFor(t *testing.T, v model.RequestVersion) (*vm.Examples, *vmtest.Backend, vm.ExamplesTarget) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	return vm.NewExamples(b), b, vm.ExamplesTarget{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Version: v}
}

func postService() model.RequestVersion {
	return model.RequestVersion{Label: "1", Method: "POST", URL: "{{env.base_url}}/services"}
}

func jsonFile(title string, status int, body string) examplefile.File {
	return examplefile.File{Title: title, Scenario: "Success", Status: status, Body: examplefile.BodyRaw(body)}
}

func TestExampleShapeOf_Given_each_kind_of_request_When_asked_Then_its_shape_follows_what_it_sends_and_receives(t *testing.T) {
	send := &model.AsyncSend{}
	receive := &model.AsyncReceive{}
	cases := map[string]model.RequestVersion{
		vm.ShapeHTTP:      postService(),
		vm.ShapeGraphQL:   {Body: model.Body{GraphQL: &model.GraphQL{}}},
		vm.ShapeGRPC:      {GRPC: &model.GRPC{}},
		vm.ShapeDataset:   {Dataset: &model.Dataset{}},
		vm.ShapePublish:   {Async: &model.Async{Protocol: "kafka", Send: send}},
		vm.ShapeSubscribe: {Async: &model.Async{Protocol: "mqtt", Receive: receive}},
		vm.ShapeReply:     {Async: &model.Async{Protocol: "nats", Send: send, Receive: receive}},
	}

	for want, v := range cases {
		if got := vm.ExampleShapeOf(v); got != want {
			t.Errorf("shape of %s request is %q", want, got)
		}
	}
}

func TestExampleKindOf_Given_a_message_shape_When_read_Then_status_is_replaced_by_the_outcomes_of_that_shape(t *testing.T) {
	publish := vm.ExampleKindOf(vm.ShapePublish)
	http := vm.ExampleKindOf(vm.ShapeHTTP)

	if publish.Served || !http.Served || publish.OK != "ack" || http.OK != "201" || publish.CallCard {
		t.Fatalf("publish %+v", publish)
	}
	if got := publish.OutcomeOf("unknown_topic").Label; !strings.Contains(got, "UNKNOWN_TOPIC_OR_PARTITION") {
		t.Errorf("label %q", got)
	}
	if got := http.ScenarioFor("404"); got != "Validation error" {
		t.Errorf("a 404 starts as %q", got)
	}
}

func TestExamples_Save_Given_a_body_that_looks_like_JSON_but_is_not_When_saved_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	e, b, tg := examplesFor(t, postService())

	_, err := e.Save(tg, vm.ExampleDoc{Title: "Broken", Outcome: "201", Body: `{"name": `})

	if err == nil || !strings.Contains(err.Error(), "not valid JSON") || len(b.Examples.Files) != 0 {
		t.Fatalf("err %v, files %v", err, b.Examples.Files)
	}
}

func TestExamples_Save_Given_an_HTTP_example_When_saved_and_opened_Then_status_headers_and_conditions_round_trip(t *testing.T) {
	e, _, tg := examplesFor(t, postService())
	doc := vm.ExampleDoc{Title: "Name missing", Scenario: "Validation error", Outcome: "400", Body: `{"code": 400}`, DelayMs: 150,
		When:    []examplefile.When{{Path: "body.name", Test: examplefile.TestMissing, Value: "ignored"}, {Path: " ", Test: examplefile.TestPresent}},
		Headers: []vm.ExampleHeader{{Name: "Content-Type", Value: "application/json"}, {Name: "", Value: "dropped"}}}

	name, err := e.Save(tg, doc)
	got, err2 := e.Open(tg, name)

	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	d := got.Doc
	if d.Outcome != "400" || d.DelayMs != 150 || len(d.When) != 1 || d.When[0].Value != "" || len(d.Headers) != 1 || d.Title != "Name missing" {
		t.Fatalf("doc %+v", d)
	}
}

func TestExamples_Save_Given_a_message_example_When_saved_Then_the_outcome_is_kept_instead_of_a_status(t *testing.T) {
	v := model.RequestVersion{Async: &model.Async{Protocol: "kafka", Send: &model.AsyncSend{}}}
	e, b, tg := examplesFor(t, v)

	name, err := e.Save(tg, vm.ExampleDoc{Title: "Broker rejects", Outcome: "unknown_topic", Body: `{"event": "x"}`})

	got := b.Examples.Files[name]
	if err != nil || got.Outcome != "unknown_topic" || got.Status != 0 {
		t.Fatalf("file %+v, %v", got, err)
	}
}

func TestExamples_List_Given_examples_and_a_saved_response_When_listed_Then_each_row_says_its_outcome_and_when_it_is_used(t *testing.T) {
	e, b, tg := examplesFor(t, postService())
	created := jsonFile("Created", 201, `{"id": 1}`)
	created.Default = true
	nameless := jsonFile("Name missing", 400, `{"code": 400}`)
	nameless.When = []examplefile.When{{Path: "body.name", Test: examplefile.TestMissing}}
	_, _ = b.SaveExample(tg.Target, "", created)
	_, _ = b.SaveExample(tg.Target, "", nameless)
	b.Stored = []flowi.StoredResponse{{Kind: flowi.StoredSaved, Version: "1", Name: "201", Status: 201}}

	got, err := e.List(tg, false)

	if err != nil || len(got.Examples) != 2 || len(got.Saved) != 1 {
		t.Fatalf("list %+v, %v", got, err)
	}
	if first := got.Examples[0]; !first.Default || first.OutcomeLabel != "201 Created" || first.Used != "always (the default)" {
		t.Errorf("first row %+v", first)
	}
	if second := got.Examples[1]; second.Tone != "warn" || second.Used != "body.name is missing" {
		t.Errorf("second row %+v", second)
	}
	if got.DefaultLabel != "201 Created" || got.Saved[0].OutcomeLabel != "201 Created" {
		t.Errorf("default %q saved %+v", got.DefaultLabel, got.Saved)
	}
}

func TestExamples_List_Given_no_example_When_a_learned_schema_still_answers_Then_the_list_says_so_instead_of_reading_as_served_by_examples(t *testing.T) {
	// Before: the strip was green and said the replayer could serve the request even after the last example was
	// deleted, because a schema learned from a send went on answering with a made-up body.
	e, b, tg := examplesFor(t, postService())
	b.Examples.Explained = replay.Explanation{Found: true, Name: "synthesized-200", Status: 200, Source: replay.SourceSynthesized}

	withSchema, err1 := e.List(tg, false)
	b.Examples.Explained = replay.Explanation{Found: true, Name: "last", Status: 200, Source: replay.SourceSaved}
	withSaved, _ := e.List(tg, false)
	b.Examples.Explained = replay.Explanation{}
	nothing, err2 := e.List(tg, false)
	_, _ = b.SaveExample(tg.Target, "", jsonFile("Created", 201, `{"id": 1}`))
	withExample, err3 := e.List(tg, false)

	if err1 != nil || err2 != nil || err3 != nil {
		t.Fatalf("errors %v %v %v", err1, err2, err3)
	}
	if withSaved.Answer != vm.AnswerSaved {
		t.Errorf("a saved response answers, but the list says %q", withSaved.Answer)
	}
	if withSchema.Answer != vm.AnswerSchema || nothing.Answer != vm.AnswerNothing || withExample.Answer != "" {
		t.Errorf("answers %q %q %q", withSchema.Answer, nothing.Answer, withExample.Answer)
	}
}

func TestExamples_New_Given_no_example_yet_When_made_by_hand_Then_it_is_the_default_and_the_second_is_not(t *testing.T) {
	e, b, tg := examplesFor(t, postService())

	first, err1 := e.New(tg, vm.NewByHand, "", "")
	second, err2 := e.New(tg, vm.NewByHand, "", "")

	if err1 != nil || err2 != nil || !b.Examples.Files[first].Default || b.Examples.Files[second].Default {
		t.Fatalf("first %+v second %+v %v %v", b.Examples.Files[first], b.Examples.Files[second], err1, err2)
	}
	if got := b.Examples.Files[first]; got.Status != 201 || got.Scenario != "Success" {
		t.Errorf("a new example starts as %+v", got)
	}
}

func TestExamples_New_Given_examples_with_fields_When_generated_Then_the_body_has_their_top_level_fields(t *testing.T) {
	e, b, tg := examplesFor(t, postService())
	_, _ = b.SaveExample(tg.Target, "", jsonFile("Created", 201, `{"id": "9c1e2a40-7b3d-4c11-b2a6-0f5d9e8c1a77", "name": "kong", "port": 80, "enabled": true}`))

	name, err := e.New(tg, vm.NewGenerated, "", "")

	var body map[string]any
	_ = json.Unmarshal(b.Examples.Files[name].Body, &body)
	if err != nil || body["id"] != "{{uuid}}" || body["name"] != "string" || body["port"] != float64(0) || body["enabled"] != true {
		t.Fatalf("body %v, %v", body, err)
	}
}

func TestExamples_SetDefault_Given_a_default_When_cleared_Then_no_example_is_the_default(t *testing.T) {
	e, b, tg := examplesFor(t, postService())
	name, _ := e.New(tg, vm.NewByHand, "", "")

	err := e.SetDefault(tg, name, false)

	if err != nil || b.Examples.Files[name].Default {
		t.Fatalf("file %+v, %v", b.Examples.Files[name], err)
	}
}

func schemaSetup(t *testing.T) (*vm.Examples, *vmtest.Backend, vm.ExamplesTarget) {
	e, b, tg := examplesFor(t, postService())
	_, _ = b.SaveExample(tg.Target, "", jsonFile("Created", 201, `{"id": "a", "name": "kong", "port": 80}`))
	b.Examples.Saved = []vmtest.SavedBody{{Status: 201, ExampleSample: flowi.ExampleSample{From: "v7", Name: "201", Saved: true, Version: "7",
		Body: map[string]any{"id": "b", "name": "orders", "port": json.Number("8080"), "region": "eu"}}}}
	return e, b, tg
}

func TestExamples_Schema_Given_an_example_and_a_saved_response_When_inferred_Then_fields_seen_in_only_some_are_optional(t *testing.T) {
	e, _, tg := schemaSetup(t)

	got := e.Schema(tg, vm.ExampleDoc{Outcome: "201"}, false)

	rows := map[string]vm.SchemaRow{}
	for _, r := range got.Inferred {
		rows[r.Path] = r
	}
	if !got.Available || got.Examples != 1 || got.Saved != 1 || !rows["name"].Required || rows["region"].Required || rows["region"].Seen != 1 || rows["region"].Total != 2 {
		t.Fatalf("view %+v", got)
	}
	if got.Drift["7/201"] != "region" {
		t.Errorf("drift %v", got.Drift)
	}
}

func TestExamples_Schema_Given_an_edit_that_deletes_a_field_When_asked_Then_the_impact_says_it_would_change_the_schema(t *testing.T) {
	e, _, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "port": 80, "host": "x"}`}

	// Before: the schema learned from responses was not shown, and no edit said what it would change.
	got := e.Schema(tg, doc, true)

	kinds := map[string]string{}
	for _, c := range got.Impact {
		kinds[c.Path] = c.Kind
	}
	if kinds["host"] != vm.ChangeAdd || kinds["name"] != vm.ChangeLoose || len(got.Impact) != 2 {
		t.Fatalf("impact %+v", got.Impact)
	}
}

func TestExamples_Schema_Given_a_body_half_typed_When_asked_Then_it_is_called_invalid_and_the_schema_is_left_alone(t *testing.T) {
	e, _, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", , "port": 80}`}

	// Before: a body that was not valid yet read as the removal of every field.
	got := e.Schema(tg, doc, true)

	if got.Body.Kind != "invalid" || len(got.Impact) != 0 || len(got.Inferred) == 0 {
		t.Fatalf("body %+v impact %+v inferred %+v", got.Body, got.Impact, got.Inferred)
	}
}

func TestBeautifyBody_Given_compact_JSON_When_beautified_Then_it_is_indented_and_text_is_refused(t *testing.T) {
	got, err := vm.BeautifyBody(`{"a":1}`)
	_, bad := vm.BeautifyBody("not json")

	if err != nil || got != "{\n  \"a\": 1\n}" || bad == nil {
		t.Fatalf("got %q, %v, %v", got, err, bad)
	}
}

func TestExamples_Schema_Given_an_edit_that_changes_nothing_When_asked_Then_the_impact_is_empty(t *testing.T) {
	e, _, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong", "port": 80}`}

	got := e.Schema(tg, doc, true)

	if len(got.Impact) != 0 {
		t.Fatalf("impact %+v", got.Impact)
	}
}

func TestExamples_Specify_Given_a_specified_schema_When_an_example_breaks_a_rule_Then_the_problems_name_it(t *testing.T) {
	e, b, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong", "port": 80}`}
	if err := e.Specify(tg, doc); err != nil {
		t.Fatal(err)
	}

	clean := e.Schema(tg, doc, true)
	broken := e.Schema(tg, vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": 5, "port": 80, "extra": true}`}, true)

	if !clean.HasSpec || len(b.Examples.User) != 1 {
		t.Fatalf("spec not kept: %+v", clean)
	}
	messages := []string{}
	for _, p := range broken.Problems {
		if p.From == "Created" {
			messages = append(messages, p.Message)
		}
	}
	joined := strings.Join(messages, "|")
	for _, want := range []string{"“id” should be string, is integer", "“name” is required but missing", "“extra” is not in the schema"} {
		if !strings.Contains(joined, want) {
			t.Errorf("problems %q lack %q", joined, want)
		}
	}
	if !broken.NewFields {
		t.Error("the new field was not offered")
	}
}

func TestExamples_AddNewFields_Given_an_unknown_field_When_added_Then_the_schema_lists_it_as_optional(t *testing.T) {
	e, _, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong", "port": 80}`}
	_ = e.Specify(tg, doc)
	grown := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong", "port": 80, "tags": ["x"]}`}

	err := e.AddNewFields(tg, grown)
	got := e.Schema(tg, grown, true)

	var tags vm.SchemaRow
	for _, r := range got.Specified {
		if r.Path == "tags" {
			tags = r
		}
	}
	if err != nil || tags.Path == "" || tags.Required || tags.Type != "array" {
		t.Fatalf("tags %+v, %v", tags, err)
	}
	for _, p := range got.Problems {
		if p.Name == "created" && p.Unknown == "tags" {
			t.Errorf("tags is still a problem: %+v", p)
		}
	}
}

func TestExamples_SetSchemaRow_Given_a_specified_schema_When_a_field_becomes_optional_Then_a_body_without_it_fits(t *testing.T) {
	e, _, tg := schemaSetup(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong", "port": 80}`}
	_ = e.Specify(tg, doc)
	without := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "port": 80}`}

	err := e.SetSchemaRow(tg, without, "name", "string", false)
	got := e.Schema(tg, without, true)

	for _, p := range got.Problems {
		if p.Name == "created" {
			t.Errorf("problem %+v", p)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
}

func TestExamples_Schema_Given_a_publish_example_that_is_rejected_When_asked_Then_no_schema_is_kept_for_that_outcome(t *testing.T) {
	v := model.RequestVersion{Async: &model.Async{Protocol: "kafka", Send: &model.AsyncSend{}}}
	e, _, tg := examplesFor(t, v)

	got := e.Schema(tg, vm.ExampleDoc{Outcome: "rejected"}, false)

	if got.Available || !strings.Contains(got.Why, "Accepted") {
		t.Fatalf("view %+v", got)
	}
}

func TestExamples_Schema_Given_a_gRPC_request_When_asked_Then_it_says_no_schema_is_kept_yet(t *testing.T) {
	e, _, tg := examplesFor(t, model.RequestVersion{GRPC: &model.GRPC{}})

	got := e.Schema(tg, vm.ExampleDoc{Outcome: "OK"}, false)

	if got.Available || got.Why == "" {
		t.Fatalf("view %+v", got)
	}
}

func TestExamples_Try_Given_an_explanation_When_asked_Then_the_steps_and_the_outcome_label_are_passed_on(t *testing.T) {
	e, b, tg := examplesFor(t, postService())
	name, _ := e.Save(tg, vm.ExampleDoc{Title: "Name missing", Outcome: "400", Body: `{}`})
	b.Examples.Explained = replay.Explanation{Found: true, Name: name, Status: 400, Why: replay.WhyWhen, DelayMs: 20,
		Steps: []replay.Step{{Mark: replay.StepYes, Text: "it matched"}}}

	got, err := e.Try(tg, `{}`, "", "", 0, false)

	if err != nil || !got.Found || got.Title != "Name missing" || got.Label != "400 Bad Request" || got.Tone != "warn" || len(got.Steps) != 1 || got.Delay != 20 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestExamples_Feed_Given_requests_of_every_kind_When_listed_Then_only_HTTP_ones_count_as_served_and_missing(t *testing.T) {
	e, b, _ := examplesFor(t, postService())
	with := []flowi.ExampleInfo{{Name: "created", Status: 201, Default: true}}
	b.Examples.Overview = []flowi.RequestExamples{
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Name: "Create a service", Path: "services/create", Version: postService(), Examples: with},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R2"}, Path: "services/get", Version: model.RequestVersion{Method: "GET"}, SchemaStatuses: []int{200}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R3"}, Path: "services/patch", Version: model.RequestVersion{Method: "PATCH"}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R4"}, Path: "events/publish", Version: model.RequestVersion{Async: &model.Async{Protocol: "kafka", Send: &model.AsyncSend{}}}},
	}

	got := e.Feed()

	if got.HTTP != 3 || got.Ready != 1 || got.Missing != 2 || got.Generable != 1 || len(got.Rows) != 4 {
		t.Fatalf("feed %+v", got)
	}
	states := []string{}
	for _, r := range got.Rows {
		states = append(states, r.State)
	}
	// Before: Request was the request's id, which the screen showed where the request's name belongs.
	if strings.Join(states, ",") != "ready,can_generate,needs,kept" || got.Rows[0].Node != "r:C1:R1" || got.Rows[3].Badge != "PUB" ||
		got.Rows[0].Request != "Create a service" || got.Rows[1].Request != "services/get" {
		t.Errorf("states %v, rows %+v", states, got.Rows)
	}
}

func TestExamples_GenerateMissing_Given_requests_with_and_without_a_schema_When_generated_Then_only_the_generable_ones_get_an_example(t *testing.T) {
	e, b, _ := examplesFor(t, postService())
	b.Examples.Generated = []string{"generated-from-the-schema"}
	b.Examples.Overview = []flowi.RequestExamples{
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Version: postService(), Examples: []flowi.ExampleInfo{{Name: "created"}}, SchemaStatuses: []int{201}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R2"}, Version: model.RequestVersion{Method: "GET"}, SchemaStatuses: []int{200}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R3"}, Version: model.RequestVersion{Method: "PATCH"}},
	}

	made, err := e.GenerateMissing()

	if err != nil || made != 1 {
		t.Fatalf("made %d, %v", made, err)
	}
}

// Before: saving an example wiped the value of every condition but "equals", so contains, regex and JSONPath conditions
// came back from the file with no value, and a malformed regex or JSONPath was saved to be skipped by the replayer.
func TestExamples_Save_Given_contains_regex_and_jsonpath_conditions_When_saved_and_opened_Then_their_values_stay(t *testing.T) {
	e, _, tg := examplesFor(t, postService())
	doc := vm.ExampleDoc{Title: "Fluffy", Outcome: "200", Body: `{}`,
		When: []examplefile.When{
			{Path: "body", Test: examplefile.TestContains, Value: "fluffy"},
			{Path: "header.x-trace", Test: examplefile.TestRegex, Value: "^t-[0-9]+$"},
			{Path: "body", Test: examplefile.TestJSONPath, Expr: "$.filters[0].tag", Value: "fluffy"},
			{Path: "query.page", Test: examplefile.TestEquals, Value: "2", Expr: "$.left.over"},
		}}

	name, err := e.Save(tg, doc)
	got, err2 := e.Open(tg, name)

	if err != nil || err2 != nil {
		t.Fatal(err, err2)
	}
	w := got.Doc.When
	if len(w) != 4 || w[0].Value != "fluffy" || w[1].Value != "^t-[0-9]+$" || w[2].Expr != "$.filters[0].tag" || w[2].Value != "fluffy" || w[3].Expr != "" {
		t.Fatalf("when %+v", w)
	}
}

func TestExamples_Save_Given_a_bad_regex_or_jsonpath_When_saved_Then_it_is_refused(t *testing.T) {
	e, _, tg := examplesFor(t, postService())
	for _, w := range []examplefile.When{
		{Path: "body", Test: examplefile.TestRegex, Value: "("},
		{Path: "body", Test: examplefile.TestJSONPath, Expr: "$[", Value: "x"},
	} {
		_, err := e.Save(tg, vm.ExampleDoc{Title: "Bad", Outcome: "200", Body: `{}`, When: []examplefile.When{w}})

		if !errors.Is(err, vm.ErrExampleWhen) {
			t.Fatalf("%s: err = %v", w.Test, err)
		}
	}
}

func TestExampleKindOf_Given_every_shape_Then_it_has_the_outcomes_the_screen_needs_and_never_a_blank_to_render(t *testing.T) {
	shapes := []string{vm.ShapeHTTP, vm.ShapeGraphQL, vm.ShapeGRPC, vm.ShapePublish, vm.ShapeSubscribe, vm.ShapeReply, vm.ShapeDataset}
	for _, shape := range shapes {
		t.Run(shape, func(t *testing.T) {
			k := vm.ExampleKindOf(shape)

			if k.Shape != shape || len(k.Outcomes) == 0 || len(k.Scenarios) < 3 || len(k.SavedNouns) != 2 {
				t.Fatalf("kind %+v", k)
			}
			if got := k.OutcomeOf(k.OK).Key; got != k.OK || !slices.ContainsFunc(k.Outcomes, func(o vm.ExampleOutcome) bool { return o.Key == k.OK }) {
				t.Fatalf("the outcome of a new example %q is not one of the picker's", k.OK)
			}
			for _, o := range k.Outcomes {
				if o.Label == "" || (o.Tone != "ok" && o.Tone != "warn" && o.Tone != "bad") || (o.NoBody && o.Note == "") {
					t.Errorf("outcome %+v", o)
				}
				if sc := k.ScenarioFor(o.Key); !slices.Contains(k.Scenarios, sc) {
					t.Errorf("scenario %q for %q is not one of %v", sc, o.Key, k.Scenarios)
				}
			}
		})
	}
}

func TestExampleKind_OutcomeOf_Given_a_key_the_picker_does_not_list_Then_it_is_shown_as_it_is_with_the_tone_its_status_says(t *testing.T) {
	http := vm.ExampleKindOf(vm.ShapeHTTP)
	grpc := vm.ExampleKindOf(vm.ShapeGRPC)

	teapot, redirect, gateway := http.OutcomeOf("418"), http.OutcomeOf("302"), http.OutcomeOf("502")
	odd := grpc.OutcomeOf("DATA_LOSS")

	if teapot.Tone != "warn" || teapot.Status != 418 || teapot.Label != "418" {
		t.Errorf("418: %+v", teapot)
	}
	if redirect.Tone != "ok" || gateway.Tone != "bad" {
		t.Errorf("302 %+v, 502 %+v", redirect, gateway)
	}
	if odd.Key != "DATA_LOSS" || odd.Label != "DATA_LOSS" || odd.Status != 0 {
		t.Errorf("a gRPC code the picker lacks: %+v", odd)
	}
}

func TestExampleKind_KeyOf_Given_a_file_Then_an_HTTP_one_is_keyed_by_status_and_the_others_by_outcome_with_a_default(t *testing.T) {
	http := vm.ExampleKindOf(vm.ShapeHTTP)
	publish := vm.ExampleKindOf(vm.ShapePublish)

	if got := http.KeyOf(404, "ignored"); got != "404" {
		t.Errorf("http 404: %q", got)
	}
	if got := http.KeyOf(0, ""); got != "201" {
		t.Errorf("http without a status: %q, want the new example's outcome", got)
	}
	if got := publish.KeyOf(0, "rejected"); got != "rejected" {
		t.Errorf("publish rejected: %q", got)
	}
	if got := publish.KeyOf(200, ""); got != "ack" {
		t.Errorf("publish without an outcome: %q", got)
	}
}

func TestHTTPTone_Given_statuses_Then_the_class_decides_the_tone_at_each_boundary(t *testing.T) {
	cases := map[int]string{100: "ok", 200: "ok", 399: "ok", 400: "warn", 499: "warn", 500: "bad", 599: "bad"}
	for status, want := range cases {
		if got := vm.HTTPTone(status); got != want {
			t.Errorf("%d: got %q, want %q", status, got, want)
		}
	}
}
