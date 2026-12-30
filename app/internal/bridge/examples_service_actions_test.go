// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestExamplesService_Given_a_request_that_is_not_open_Then_every_action_says_so_and_changes_nothing(t *testing.T) {
	svc, _, b := openExamples(t)
	const gone = "r:C1:nothing"
	doc := vm.ExampleDoc{}
	calls := len(b.CallLog())
	actions := map[string]error{}
	_, actions["Open"] = svc.Open(gone, "a")
	_, actions["Save"] = svc.Save(gone, doc)
	actions["Delete"] = svc.Delete(gone, "a")
	_, actions["Duplicate"] = svc.Duplicate(gone, "a")
	actions["SetDefault"] = svc.SetDefault(gone, "a", true)
	_, actions["New"] = svc.New(gone, vm.NewByHand, "", "")
	_, actions["Schema"] = svc.Schema(gone, doc, false)
	actions["Specify"] = svc.Specify(gone, doc)
	actions["SetSchemaRow"] = svc.SetSchemaRow(gone, doc, "id", "string", true)
	actions["AddNewFields"] = svc.AddNewFields(gone, doc)
	actions["DropSpecified"] = svc.DropSpecified(gone, doc)
	_, actions["Try"] = svc.Try(gone, "", "", "", 0, false)

	for name, err := range actions {
		if err == nil || !strings.Contains(err.Error(), "not open any more") {
			t.Errorf("%s on a request that is not open: %v", name, err)
		}
	}
	// Before: the watch of the collection's files starts in the background, so it sometimes landed in this count.
	made := slices.DeleteFunc(slices.Clone(b.CallLog()[calls:]), func(c string) bool { return c == "Watch" })
	if len(made) != 0 {
		t.Errorf("the backend was called for a request that is not open: %v", made)
	}
}

func TestExamplesService_Given_an_example_When_it_is_duplicated_and_made_the_default_Then_the_copy_is_listed_and_one_example_is_the_default(t *testing.T) {
	svc, node, _ := openExamples(t)
	first, _ := svc.New(node, vm.NewByHand, "", "")

	copied, err := svc.Duplicate(node, first)
	list, _ := svc.List(node, false)
	setErr := svc.SetDefault(node, copied, true)
	after, _ := svc.List(node, false)

	if err != nil || copied == "" || copied == first || len(list.Examples) != 2 {
		t.Fatalf("copy %q err %v list %+v", copied, err, list.Examples)
	}
	defaults := 0
	for _, e := range after.Examples {
		if e.Default {
			defaults++
			if e.Name != copied {
				t.Errorf("the default is %q, want %q", e.Name, copied)
			}
		}
	}
	if setErr != nil || defaults != 1 {
		t.Errorf("setting the default: %v, %d defaults: %+v", setErr, defaults, after.Examples)
	}
}

func TestExamplesService_Beautify_Given_json_and_text_that_is_not_json_Then_the_first_is_indented_and_the_second_comes_back_unchanged_with_the_reason(t *testing.T) {
	svc, _, _ := openExamples(t)

	pretty, err := svc.Beautify(`{"a":1,"b":[1,2]}`)
	same, badErr := svc.Beautify(`{"a":`)

	if err != nil || !strings.Contains(pretty, "\n") || !strings.Contains(pretty, `"a": 1`) {
		t.Errorf("pretty %q err %v", pretty, err)
	}
	if badErr == nil || same != `{"a":` {
		t.Errorf("text that is not JSON must come back as it was with a reason: %q %v", same, badErr)
	}
}
