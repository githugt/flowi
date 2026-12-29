// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type examplesFixture struct {
	e *vm.Examples
	b *vmtest.Backend
}

// describedBackend is a collection C1 with two requests that kept one description, "imported", and a plan for it: 200 and
// 404 for the first request, 200 for the second, and a 200 the first request already has.
func describedBackend(t *testing.T) (*examplesFixture, string) {
	t.Helper()
	e, b, _ := examplesFor(t, postService())
	b.Check.Specs = []string{"imported"}
	b.Examples.Overview = []flowi.RequestExamples{
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R1"}, Collection: "Pets", Path: "pets/get", Version: model.RequestVersion{Method: "GET"}},
		{Target: flowi.RequestTarget{Collection: "C1", Request: "R2"}, Collection: "Pets", Path: "pets/list", Version: model.RequestVersion{Method: "GET"}},
	}
	b.Examples.Plans = map[string]flowi.SpecMock{"C1/imported": {
		Name: "imported", Collection: "C1",
		Examples: []flowi.MockExample{
			{Request: "pets/get", Name: "404", Status: 404, File: "requests/pets/get.examples/404.json"},
			{Request: "pets/list", Name: "200", Status: 200, File: "requests/pets/list.examples/200.json"},
			{Request: "pets/list", Name: "400", Status: 400, File: "requests/pets/list.examples/400.json"},
		},
		Kept:      []flowi.MockExample{{Request: "pets/get", Name: "mine", Status: 200, File: "requests/pets/get.examples/mine.json"}},
		NoRequest: []string{"owners/get"},
	}}
	return &examplesFixture{e: e, b: b}, "C1/imported"
}

func TestExamples_PlanDocumented_Given_a_kept_description_When_planned_Then_it_counts_the_examples_and_names_the_responses_and_writes_nothing(t *testing.T) {
	// Before: the replayer's button made one example per request and had no plan to show.
	f, _ := describedBackend(t)

	got := f.e.PlanDocumented()

	statuses := []int{}
	for _, r := range got.Responses {
		statuses = append(statuses, r.Status)
	}
	if got.Examples != 3 || got.Requests != 2 || got.Kept != 1 || got.NoRequest != 1 || !slices.Equal(statuses, []int{200, 400, 404}) {
		t.Fatalf("plan %+v", got)
	}
	if got.Summary != "3 examples for 2 requests" || got.Which != "200 \u00d71, 400 \u00d71, 404 \u00d71" || got.Done != "Made 3 examples for 2 requests (200 \u00d71, 400 \u00d71, 404 \u00d71)." {
		t.Errorf("words %q %q %q", got.Summary, got.Which, got.Done)
	}
	if got.Responses[0].Count != 1 || got.Responses[0].Label == "" || got.Responses[2].Tone == "" {
		t.Errorf("responses %+v", got.Responses)
	}
	for _, c := range f.b.Calls {
		if strings.HasPrefix(c, "ApplyMockExamples") {
			t.Errorf("a plan wrote: %v", f.b.Calls)
		}
	}
}

func TestExamples_GenerateDocumented_Given_a_plan_When_generated_Then_it_is_written_and_says_how_many_were_made(t *testing.T) {
	f, _ := describedBackend(t)

	got, err := f.e.GenerateDocumented()

	if err != nil || got.Examples != 3 || got.Requests != 2 {
		t.Fatalf("made %+v, %v", got, err)
	}
	if !slices.Contains(f.b.Calls, "ApplyMockExamples imported 3") {
		t.Errorf("calls %v", f.b.Calls)
	}
}

func TestExamples_PlanDocumented_Given_two_descriptions_that_document_the_same_response_When_planned_Then_it_is_counted_once(t *testing.T) {
	// Before: n/a. Two kept descriptions of one API both plan the same file.
	f, key := describedBackend(t)
	f.b.Check.Specs = []string{"imported", "second"}
	f.b.Examples.Plans["C1/second"] = f.b.Examples.Plans[key]

	got := f.e.PlanDocumented()

	if got.Examples != 3 {
		t.Fatalf("plan %+v", got)
	}
}

func TestExamples_PlanDocumented_Given_a_description_that_cannot_be_read_When_planned_Then_the_other_is_planned_and_the_problem_is_named(t *testing.T) {
	f, _ := describedBackend(t)
	f.b.Check.Specs = []string{"imported", "broken"}
	f.b.Examples.PlanErr = map[string]error{"C1/broken": errors.New("the description is not valid")}

	got := f.e.PlanDocumented()

	if got.Examples != 3 || len(got.Problems) != 1 || !strings.Contains(got.Problems[0], "Pets") || !strings.Contains(got.Problems[0], "not valid") {
		t.Fatalf("plan %+v", got)
	}
}

func TestExamples_GenerateDocumented_Given_the_write_fails_When_generated_Then_the_error_comes_back(t *testing.T) {
	f, _ := describedBackend(t)
	f.b.Examples.ApplyErr = errors.New("disk full")

	got, err := f.e.GenerateDocumented()

	if err == nil || !strings.Contains(err.Error(), "disk full") || got.Examples != 0 {
		t.Fatalf("made %+v, %v", got, err)
	}
}

func TestExamples_Feed_Given_a_collection_that_kept_a_description_When_listed_Then_the_feed_says_so(t *testing.T) {
	// Before: the feed had no word of descriptions, so the screen could not tell a collection made from one from a request
	// made by hand, which has nothing to document.
	f, _ := describedBackend(t)
	with := f.e.Feed()
	f.b.Check.Specs = nil
	without := f.e.Feed()

	if !with.Described || without.Described {
		t.Fatalf("with %v, without %v", with.Described, without.Described)
	}
}

func TestExamples_PlanDocumented_Given_every_response_already_has_an_example_When_planned_Then_it_says_so_and_offers_nothing(t *testing.T) {
	// Before: n/a. The plan of a description whose responses all have an example is empty, and the menu has to say why.
	f, key := describedBackend(t)
	plan := f.b.Examples.Plans[key]
	plan.Examples = nil
	f.b.Examples.Plans[key] = plan

	got := f.e.PlanDocumented()

	if got.Examples != 0 || got.Which != "" || got.Summary != "Every documented response already has an example" || got.Kept != 1 {
		t.Fatalf("plan %+v", got)
	}
}
