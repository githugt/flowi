// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func openExamples(t *testing.T) (*bridge.ExamplesService, string, *vmtest.Backend) {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app.Examples(), v.Node, b
}

func TestExamplesService_Given_an_open_request_When_an_example_is_made_edited_and_listed_Then_the_tab_shows_the_edit(t *testing.T) {
	svc, node, _ := openExamples(t)
	name, err := svc.New(node, vm.NewByHand, "", "")
	if err != nil {
		t.Fatal(err)
	}
	edit, err := svc.Open(node, name)
	if err != nil {
		t.Fatal(err)
	}
	edit.Doc.Title, edit.Doc.Outcome, edit.Doc.Body = "Already exists", "409", `{"code": 409}`

	_, errSave := svc.Save(node, edit.Doc)
	list, errList := svc.List(node, true)

	if errSave != nil || errList != nil || len(list.Examples) != 1 {
		t.Fatalf("list %+v, %v %v", list, errSave, errList)
	}
	if row := list.Examples[0]; row.Title != "Already exists" || row.Outcome != "409" || row.Tone != "warn" || !row.Default || row.Schema != "inferred" {
		t.Errorf("row %+v", row)
	}
}

func TestExamplesService_Given_a_request_that_is_not_open_When_asked_Then_it_says_so_instead_of_reading_anything(t *testing.T) {
	svc, _, _ := openExamples(t)

	_, err := svc.List("r:C1:nothing", false)

	if err == nil {
		t.Fatal("a request that is not open was listed")
	}
}

func TestExamplesService_Given_a_second_example_When_the_first_is_deleted_Then_only_the_second_is_left(t *testing.T) {
	svc, node, b := openExamples(t)
	first, _ := svc.New(node, vm.NewByHand, "", "")
	second, _ := svc.New(node, vm.NewByHand, "", "")

	err := svc.Delete(node, first)
	list, _ := svc.List(node, false)

	if err != nil || len(list.Examples) != 1 || list.Examples[0].Name != second {
		t.Fatalf("list %+v, %v, calls %v", list, err, b.Calls)
	}
}

func TestExamplesService_Given_a_collection_with_a_description_When_the_documented_examples_are_made_Then_the_screen_is_told_how_many_for_which_responses(t *testing.T) {
	// Before: the replayer feed could only make one example per request.
	svc, _, b := openExamples(t)
	b.Check.Specs = []string{"imported"}
	b.Examples.Overview = []flowi.RequestExamples{{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Collection: "Pets", Path: "pets/get"}}
	b.Examples.Plans = map[string]flowi.SpecMock{"C1/imported": {Examples: []flowi.MockExample{{Request: "pets/get", Name: "404", Status: 404, File: "requests/pets/get.examples/404.json"}}}}

	planned := svc.PlanDocumented()
	made, err := svc.GenerateDocumented()

	if err != nil || planned.Examples != 1 || made.Examples != 1 || len(made.Responses) != 1 || made.Responses[0].Status != 404 {
		t.Fatalf("planned %+v, made %+v, %v", planned, made, err)
	}
}

func TestExamplesService_SetDefault_Given_two_examples_When_the_second_is_made_the_default_and_then_cleared_Then_the_list_follows(t *testing.T) {
	// Arrange
	svc, node, _ := openExamples(t)
	first, _ := svc.New(node, vm.NewByHand, "", "")
	second, _ := svc.New(node, vm.NewByHand, "", "")

	// Act
	errOn := svc.SetDefault(node, second, true)
	on, _ := svc.List(node, false)
	errOff := svc.SetDefault(node, second, false)
	off, _ := svc.List(node, false)

	// Assert
	defaults := func(l vm.ExamplesList) []string {
		var out []string
		for _, r := range l.Examples {
			if r.Default {
				out = append(out, r.Name)
			}
		}
		return out
	}
	if errOn != nil || errOff != nil {
		t.Fatalf("errors %v %v", errOn, errOff)
	}
	if got := defaults(on); len(got) != 1 || got[0] != second || first == second {
		t.Fatalf("with the second as default: %v", got)
	}
	if got := defaults(off); len(got) != 0 {
		t.Fatalf("after clearing: %v", got)
	}
}

func TestExamplesService_Beautify_Given_compact_JSON_Then_it_is_indented_and_Given_text_Then_the_error_says_why_and_the_text_is_kept(t *testing.T) {
	svc, _, _ := openExamples(t)

	got, err := svc.Beautify(`{"a":1}`)
	same, bad := svc.Beautify("not json")

	if err != nil || got != "{\n  \"a\": 1\n}" {
		t.Fatalf("got %q, %v", got, err)
	}
	if bad == nil || same != "not json" {
		t.Fatalf("a body that is not JSON: %q, %v", same, bad)
	}
}

func TestExamplesService_Given_an_example_When_its_schema_is_kept_edited_extended_and_dropped_Then_the_panel_follows_each_step(t *testing.T) {
	// Arrange
	svc, node, _ := openExamples(t)
	doc := vm.ExampleDoc{Name: "created", Title: "Created", Outcome: "201", Body: `{"id": "a", "name": "kong"}`}
	if _, err := svc.Save(node, doc); err != nil {
		t.Fatal(err)
	}
	rowOf := func(v vm.SchemaView, path string) vm.SchemaRow {
		for _, r := range v.Specified {
			if r.Path == path {
				return r
			}
		}
		return vm.SchemaRow{}
	}

	// Act
	if err := svc.Specify(node, doc); err != nil {
		t.Fatal(err)
	}
	kept, _ := svc.Schema(node, doc, true)
	grown := doc
	grown.Body = `{"id": "a", "name": "kong", "tags": ["x"]}`
	errAdd := svc.AddNewFields(node, grown)
	added, _ := svc.Schema(node, grown, true)
	errRow := svc.SetSchemaRow(node, grown, "name", "string", false)
	optional, _ := svc.Schema(node, grown, true)
	errDrop := svc.DropSpecified(node, grown)
	dropped, _ := svc.Schema(node, grown, true)

	// Assert
	if !kept.HasSpec || !rowOf(kept, "name").Required {
		t.Fatalf("after Specify: %+v", kept)
	}
	if errAdd != nil || rowOf(added, "tags").Path == "" || rowOf(added, "tags").Required {
		t.Fatalf("after AddNewFields: %v %+v", errAdd, added.Specified)
	}
	if errRow != nil || rowOf(optional, "name").Required {
		t.Fatalf("after SetSchemaRow: %v %+v", errRow, rowOf(optional, "name"))
	}
	if errDrop != nil || dropped.HasSpec {
		t.Fatalf("after DropSpecified: %v %+v", errDrop, dropped)
	}
}

func TestExamplesService_Given_a_request_that_is_not_open_Then_every_call_about_it_says_so(t *testing.T) {
	svc, _, _ := openExamples(t)
	const gone = "r:C1:nothing"
	doc := vm.ExampleDoc{Outcome: "200", Body: "{}"}
	calls := map[string]func() error{
		"Open":          func() error { _, err := svc.Open(gone, "x"); return err },
		"Save":          func() error { _, err := svc.Save(gone, doc); return err },
		"Delete":        func() error { return svc.Delete(gone, "x") },
		"Duplicate":     func() error { _, err := svc.Duplicate(gone, "x"); return err },
		"SetDefault":    func() error { return svc.SetDefault(gone, "x", true) },
		"New":           func() error { _, err := svc.New(gone, vm.NewByHand, "", ""); return err },
		"Schema":        func() error { _, err := svc.Schema(gone, doc, false); return err },
		"Specify":       func() error { return svc.Specify(gone, doc) },
		"SetSchemaRow":  func() error { return svc.SetSchemaRow(gone, doc, "id", "string", true) },
		"AddNewFields":  func() error { return svc.AddNewFields(gone, doc) },
		"DropSpecified": func() error { return svc.DropSpecified(gone, doc) },
		"Try":           func() error { _, err := svc.Try(gone, "", "", "", 0, false); return err },
	}

	for name, call := range calls {
		if err := call(); err == nil || !strings.Contains(err.Error(), "not open") {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestExamplesService_Try_Given_a_sample_call_Then_the_answer_names_the_example_and_why(t *testing.T) {
	svc, node, b := openExamples(t)
	name, _ := svc.New(node, vm.NewByHand, "", "")
	b.Examples.Explained = replay.Explanation{Found: true, Name: name, Status: 200, Why: "it is the default", Steps: []replay.Step{{Mark: "ok", Text: "no condition fails"}}}

	got, err := svc.Try(node, `{"a":1}`, "page=2", "", 0, false)

	if err != nil || !got.Found || got.Name != name || got.Why != "it is the default" || len(got.Steps) != 1 || got.Steps[0].Text != "no condition fails" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestExamplesService_GenerateMissing_and_Feed_Given_a_request_without_an_example_Then_the_feed_offers_it_and_generating_makes_one(t *testing.T) {
	svc, _, b := openExamples(t)
	b.Examples.Generated = []string{"from-the-schema"}
	b.Examples.Overview = []flowi.RequestExamples{{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Path: "auth/login", Version: model.RequestVersion{Method: "POST"}, SchemaStatuses: []int{200}}}

	before := svc.Feed()
	made, err := svc.GenerateMissing()

	if before.Missing != 1 || before.Generable != 1 || len(before.Rows) != 1 || before.Rows[0].State != "can_generate" {
		t.Fatalf("feed %+v", before)
	}
	if err != nil || made != 1 {
		t.Fatalf("made %d, %v", made, err)
	}
}
