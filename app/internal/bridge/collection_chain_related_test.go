// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// namedRequest is a request with a name and a folder in its path; its URL is deliberately the same for all of them, so
// nothing in the tests can match by address.
func namedRequest(id, path, name, method string) model.Request {
	r := linkRequest(id, path, method, "{{env.base}}/api/v1/things")
	r.Name = name
	return r
}

func shopRequests() []model.Request {
	return []model.Request{
		namedRequest("r1", "shop/create-order", "Create order", "POST"),
		namedRequest("r2", "shop/list-orders", "List orders", "GET"),
		namedRequest("r3", "shop/delete-order", "Delete order", "DELETE"),
		namedRequest("r4", "shop/get-order", "Get order", "GET"),
		namedRequest("r5", "shop/update-order", "updateOrder", "PUT"),
		namedRequest("r6", "people/create-user", "Create user", "POST"),
		namedRequest("r7", "auth/login", "Login", "POST"),
		namedRequest("r8", "billing/list_invoices", "list_invoices", "GET"),
	}
}

func TestWalkChain_Given_a_related_request_is_added_When_walked_Then_it_runs_before_the_goal_and_the_list_has_no_variable(t *testing.T) {
	// Before: "List orders" reads no variable, so the builder produced a one-step flow that listed nothing.
	c := model.Collection{Requests: shopRequests()}

	got := walkChain(chainInput{Collection: c, Goal: "shop/list-orders", Extras: []string{"shop/create-order"}})

	if len(got.Steps) != 2 || got.Steps[0].Request != "shop/create-order" || got.Steps[1].Request != "shop/list-orders" {
		t.Fatalf("steps = %+v", got.Steps)
	}
	if !got.Steps[0].Extra || got.Steps[1].Extra || !got.Steps[1].Goal {
		t.Errorf("flags: %+v", got.Steps)
	}
	if !slices.Contains(got.Writes, got.Steps[0].ID) {
		t.Errorf("the create is a write: %v", got.Writes)
	}
}

func TestWalkChain_Given_several_related_requests_When_walked_Then_creates_go_before_reads_whatever_the_order_added(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}

	got := walkChain(chainInput{Collection: c, Goal: "shop/update-order", Extras: []string{"shop/get-order", "shop/create-order"}})

	ids := []string{}
	for _, s := range got.Steps {
		ids = append(ids, s.Request)
	}
	if want := []string{"shop/create-order", "shop/get-order", "shop/update-order"}; !slices.Equal(ids, want) {
		t.Fatalf("steps = %v, want %v", ids, want)
	}
}

func TestWalkChain_Given_a_related_request_that_reads_the_goal_When_walked_Then_the_goal_stays_last(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}
	links := analysis.Links{Inputs: []analysis.LinkInput{
		linkIn("shop/get-order", "order_id", analysis.InputConfirmed, analysis.LinkSource{From: "shop/list-orders", Node: "n", Field: "$[].id", Status: analysis.LinkConfirmed, Reasons: []string{}, Flows: []string{}}),
	}}

	got := walkChain(chainInput{Collection: c, Links: links, Goal: "shop/list-orders", Extras: []string{"shop/get-order"}})

	last := got.Steps[len(got.Steps)-1]
	if last.Request != "shop/list-orders" || !last.Goal {
		t.Fatalf("goal is not last: %+v", got.Steps)
	}
}

func TestWalkChain_Given_a_goal_When_walked_Then_the_chain_lists_what_is_related(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}

	got := walkChain(chainInput{Collection: c, Goal: "shop/list-orders"})

	if len(got.Related) == 0 || got.Related[0].Request != "shop/create-order" {
		t.Fatalf("related = %+v", got.Related)
	}
}
