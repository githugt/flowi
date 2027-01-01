// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/importers"
)

func shapeJSON(t *testing.T, body string) shape {
	t.Helper()
	return shapeOfCall(&Call{ReqBody: []byte(body)})
}

// Before: every look at an endpoint was folded into one request that kept the first body, so a call that sent something
// else was lost, and nothing said which of two requests for one endpoint was the original.
func TestProposal_Given_what_a_member_sends_Then_it_is_an_example_a_scenario_or_a_version(t *testing.T) {
	base := shapeJSON(t, `{"item":"mug","priority":"normal","id":1,"at":"2026-01-02T03:04:05Z"}`)
	cases := []struct {
		name, body, want string
	}{
		{"nothing but data differs", `{"item":"mug","priority":"normal","id":2,"at":"2026-02-02T03:04:05Z"}`, ActionExample},
		{"a value differs", `{"item":"mug","priority":"vip","id":1,"at":"2026-01-02T03:04:05Z"}`, ActionScenario},
		{"a field is added", `{"item":"mug","priority":"normal","gift":true,"id":1}`, ActionVersion},
		{"a field changes type", `{"item":["mug"],"priority":"normal","id":1}`, ActionVersion},
	}
	for _, c := range cases {
		if got, _ := Proposal(base, shapeJSON(t, c.body)); got != c.want {
			t.Errorf("%s: proposal %q, want %q", c.name, got, c.want)
		}
	}
	if _, why := Proposal(base, shapeJSON(t, cases[1].body)); why != "priority: normal → vip" {
		t.Errorf("why = %q", why)
	}
	many := shapeJSON(t, `{"item":"a","priority":"b","c":"1","d":"2","e":"3","f":"4","g":"5","h":"6"}`)
	if got, _ := Proposal(shapeJSON(t, `{"item":"x","priority":"y","c":"0","d":"0","e":"0","f":"0","g":"0","h":"0"}`), many); got != ActionVersion {
		t.Errorf("many values differ: %q, want a version", got)
	}
}

func orders(t *testing.T, s *Session, body string) {
	t.Helper()
	send(t, s, "POST", "/orders", body, "Content-Type", "application/json")
}

func TestSession_Given_calls_that_send_different_things_to_one_endpoint_Then_they_are_other_looks_at_it_and_left_out_unless_chosen(t *testing.T) {
	s := newSession(t, newShop(t))
	orders(t, s, `{"item":"mug","priority":"normal"}`)
	orders(t, s, `{"item":"mug","priority":"vip"}`)
	orders(t, s, `{"item":"mug","priority":"normal"}`) // the first look again
	reqs := s.Requests()
	if len(reqs) != 2 || reqs[0].Variation != 0 || reqs[1].Variation != 1 || reqs[1].Of != reqs[0].Key {
		t.Fatalf("requests = %+v, want the endpoint's own and one other look at it", reqs)
	}
	if len(reqs[0].Calls) != 2 || len(reqs[1].Calls) != 1 {
		t.Errorf("calls = %v and %v", reqs[0].Calls, reqs[1].Calls)
	}
	if !reqs[0].Base || reqs[1].Base || reqs[1].Set == "" || reqs[1].Action != ActionLeave || reqs[1].Why != "priority: normal → vip" {
		t.Errorf("the first is the base and the other is left out by default: %+v", reqs)
	}
	if c := s.Counts(); c.Requests != 1 {
		t.Errorf("requests counted = %d, want 1: another look is not another request", c.Requests)
	}
	plan, _ := s.Plan(KeepOptions{Folder: "recorded"})
	if len(plan.Requests) != 1 || len(plan.Changes) != 0 {
		t.Errorf("plan = %d requests, %d changes; want the base and nothing else", len(plan.Requests), len(plan.Changes))
	}

	mine := ActionScenario
	s.Update([]string{reqs[1].Key}, Patch{Action: &mine})
	plan, _ = s.Plan(KeepOptions{Folder: "recorded"})
	if len(plan.Changes) != 1 {
		t.Fatalf("changes = %+v", plan.Changes)
	}
	ch := plan.Changes[0]
	if ch.Action != importers.ChangeScenario || ch.Base != plan.Requests[0].Path || ch.Title != "priority vip" || !strings.Contains(ch.Version.Body.JSON, "vip") {
		t.Errorf("change = %+v", ch)
	}
}

func TestSession_Given_a_variation_made_the_base_Then_the_other_is_measured_against_it(t *testing.T) {
	s := newSession(t, newShop(t))
	orders(t, s, `{"item":"mug","priority":"normal"}`)
	orders(t, s, `{"item":"mug","priority":"vip"}`)
	reqs := s.Requests()
	s.SetBase(reqs[1].Key)
	after := s.Requests()
	if after[0].Base || !after[1].Base || after[0].Why != "priority: vip → normal" {
		t.Errorf("after choosing the second as base: %+v", after)
	}
}

func TestSession_Given_a_request_the_collection_has_Then_it_is_the_base_and_the_recorded_one_is_an_example_by_default(t *testing.T) {
	saved := SavedRef{Path: "orders/get-orders-id", Name: "Get an order", Label: "1"}
	s := newSession(t, newShop(t), func(o *Options) {
		o.Known = func(string, string, string) bool { return true }
		o.Saved = func(method, _, tpl string) (SavedRef, bool) {
			return saved, method == "GET" && strings.HasPrefix(tpl, "/orders/")
		}
	})
	send(t, s, "GET", "/orders/1", "")
	send(t, s, "GET", "/orders/99", "")
	r := s.Requests()[0]
	if r.Base || r.Saved == nil || r.Saved.Path != saved.Path || r.Action != ActionExample {
		t.Fatalf("request = %+v, want a member of the saved one, kept as an example", r)
	}
	plan, _ := s.Plan(KeepOptions{Folder: "recorded", Taken: []string{saved.Path}})
	if len(plan.Requests) != 0 || len(plan.Changes) != 0 {
		t.Fatalf("plan = %+v, want nothing written but examples", plan)
	}
	if len(plan.Examples) == 0 || plan.Examples[0].RequestPath != saved.Path {
		t.Errorf("examples = %+v, want them on the saved request", plan.Examples)
	}

	for action, want := range map[string]int{ActionSeparate: 1, ActionLeave: 0} {
		a := action
		s.Update([]string{r.Key}, Patch{Action: &a})
		plan, _ = s.Plan(KeepOptions{Folder: "recorded", Taken: []string{"recorded/orders/get-orders-id"}})
		if len(plan.Requests) != want {
			t.Errorf("%s: %d requests, want %d", action, len(plan.Requests), want)
		}
		if want == 1 && plan.Requests[0].Path == "recorded/orders/get-orders-id" {
			t.Errorf("a request kept apart took the path that was taken: %s", plan.Requests[0].Path)
		}
	}
	over := ActionOverwrite
	s.Update([]string{r.Key}, Patch{Action: &over})
	plan, _ = s.Plan(KeepOptions{Folder: "recorded"})
	if len(plan.Changes) != 1 || plan.Changes[0].Action != importers.ChangeOverwrite || plan.Changes[0].Base != saved.Path {
		t.Errorf("changes = %+v, want an overwrite of the saved request", plan.Changes)
	}
}

func TestSession_Given_requests_on_two_hosts_for_one_endpoint_Then_they_are_one_set_with_the_first_as_base(t *testing.T) {
	s := newSession(t, newShop(t))
	send(t, s, "GET", "/orders/1", "")
	// A second look at the endpoint with another query is another shape of the same set.
	send(t, s, "GET", "/orders/2?expand=items", "")
	reqs := s.Requests()
	if len(reqs) != 2 || reqs[0].Set != reqs[1].Set || reqs[0].Set != "GET /orders/*" {
		t.Fatalf("requests = %+v", reqs)
	}
	if reqs[1].Proposed != ActionLeave || !slices.Contains(Actions(), reqs[1].Action) {
		t.Errorf("proposal = %q", reqs[1].Proposed)
	}
}
