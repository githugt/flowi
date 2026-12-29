// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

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
