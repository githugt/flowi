// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// namedRequest is a request with a name and a folder in its path; its URL is deliberately the same for all of them, so
// nothing in the tests can match by address.
func namedRequest(id, path, name, method string) model.Request {
	r := linkRequest(id, path, method, "{{env.base}}/api/v1/things")
	r.Name = name
	return r
}

func paths(rs []ChainRelated) []string {
	out := []string{}
	for _, r := range rs {
		out = append(out, r.Request)
	}
	return out
}

func TestNameWords_Given_names_in_every_style_When_split_Then_words_are_lower_case(t *testing.T) {
	// Before: there was no way to read a request name as words, so nothing could say two names were about one thing.
	cases := map[string][]string{
		"Create order":     {"create", "order"},
		"createOrder":      {"create", "order"},
		"create_order":     {"create", "order"},
		"create-order":     {"create", "order"},
		"CreateOrder":      {"create", "order"},
		"HTTPServerStatus": {"http", "server", "status"},
		"list orders v2":   {"list", "orders", "v", "2"},
		"orders/get":       {"orders", "get"},
		"  spaced   out  ": {"spaced", "out"},
		"getOrder2ById":    {"get", "order", "2", "by", "id"},
	}
	for in, want := range cases {
		got := nameWords(in)

		if !slices.Equal(got, want) {
			t.Errorf("nameWords(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestStemWord_Given_plural_and_singular_When_stemmed_Then_they_are_one_word(t *testing.T) {
	cases := map[string]string{
		"orders": "order", "order": "order", "categories": "category", "category": "category", "boxes": "box", "addresses": "address",
		"address": "address", "status": "status", "cases": "case", "prices": "price", "queries": "query", "analysis": "analysis", "bus": "bus",
	}
	for in, want := range cases {
		got := stemWord(in)

		if got != want {
			t.Errorf("stemWord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResourceWords_Given_a_name_with_a_verb_and_fillers_When_read_Then_only_the_thing_is_left(t *testing.T) {
	got := resourceWords("Get the orders by id v2")

	if !slices.Equal(got, []string{"order"}) {
		t.Fatalf("got %v, want [order]", got)
	}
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

func TestRelatedRequests_Given_a_list_goal_When_ranked_Then_create_leads_and_unrelated_names_are_left_out(t *testing.T) {
	// Before: a request that needed something created first had no way to say so; only a missing variable started the builder.
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[1] // List orders

	got := relatedRequests(c, goal, map[string]bool{}, nil)

	if want := []string{"shop/create-order", "shop/get-order", "shop/update-order"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
	if got[0].Role != roleCreate || got[0].Reason != "same resource: order" {
		t.Errorf("first = %+v, want a create with the reason 'same resource: order'", got[0])
	}
}

func TestRelatedRequests_Given_any_goal_When_ranked_Then_a_delete_is_never_offered_before_it(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[3] // Get order

	got := relatedRequests(c, goal, map[string]bool{}, nil)

	if slices.Contains(paths(got), "shop/delete-order") {
		t.Fatalf("delete-order was offered: %v", paths(got))
	}
}

func TestRelatedRequests_Given_the_same_resource_in_another_style_When_matched_Then_plural_and_camel_case_still_match(t *testing.T) {
	c := model.Collection{Requests: []model.Request{
		namedRequest("a", "x/a", "ListOrders", "GET"),
		namedRequest("b", "y/b", "order_create", "POST"),
		namedRequest("c", "z/c", "Place the ORDER", "POST"),
	}}

	got := relatedRequests(c, c.Requests[0], map[string]bool{}, nil)

	if want := []string{"y/b", "z/c"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
}

func TestRelatedRequests_Given_two_requests_sharing_only_a_verb_or_an_address_When_matched_Then_they_are_not_related(t *testing.T) {
	// Every request in the fixture has the same URL; "Create user" shares only the verb with "Create order".
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[0] // Create order

	got := relatedRequests(c, goal, map[string]bool{}, nil)

	for _, p := range []string{"people/create-user", "auth/login", "billing/list_invoices"} {
		if slices.Contains(paths(got), p) {
			t.Errorf("%s matched Create order: %v", p, paths(got))
		}
	}
}

func TestRelatedRequests_Given_a_bare_verb_name_in_a_resource_folder_When_matched_Then_the_folder_gives_the_resource(t *testing.T) {
	c := model.Collection{Requests: []model.Request{
		namedRequest("a", "Orders/list", "List", "GET"),
		namedRequest("b", "Orders/create", "Create", "POST"),
		namedRequest("c", "Users/create", "Create", "POST"),
	}}

	got := relatedRequests(c, c.Requests[0], map[string]bool{}, nil)

	if want := []string{"Orders/create"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
	if got[0].Reason != "same resource: order" {
		t.Errorf("reason = %q", got[0].Reason)
	}
}

func TestRelatedRequests_Given_a_name_matching_a_folder_When_ranked_Then_a_name_match_beats_a_folder_match(t *testing.T) {
	c := model.Collection{Requests: []model.Request{
		namedRequest("goal", "x/goal", "Show invoice", "GET"),
		namedRequest("name", "y/name", "Create invoice", "POST"),
		namedRequest("folder", "invoices/make", "Make it", "POST"),
	}}

	got := relatedRequests(c, c.Requests[0], map[string]bool{}, nil)

	if want := []string{"y/name", "invoices/make"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
	if got[1].Reason != "its folder is named for the same resource: invoice" {
		t.Errorf("reason = %q", got[1].Reason)
	}
}

func TestRelatedRequests_Given_a_request_the_links_already_chain_When_offered_Then_it_is_not_suggested_unless_chosen(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[1]
	inChain := map[string]bool{"shop/create-order": true}

	plain := relatedRequests(c, goal, inChain, nil)
	chosen := relatedRequests(c, goal, inChain, []string{"shop/create-order"})

	if slices.Contains(paths(plain), "shop/create-order") {
		t.Errorf("an already chained request was suggested: %v", paths(plain))
	}
	if !slices.Contains(paths(chosen), "shop/create-order") || !chosen[0].Chosen {
		t.Errorf("a chosen request is shown as chosen: %+v", chosen)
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
	links := PageLinks{Inputs: []PageLinkInput{
		linkIn("shop/get-order", "order_id", inputConfirmed, PageLinkSource{From: "shop/list-orders", Node: "n", Field: "$[].id", Status: linkConfirmed, Reasons: []string{}, Flows: []string{}}),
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
