// SPDX-License-Identifier: Apache-2.0

package analysis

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

// writesRule is the library's rule for what writes data, as far as these tests need it: any HTTP method but GET.
func writesRule(v model.RequestVersion) (string, bool) {
	return v.Method, v.Method != "GET" && v.Method != ""
}

func paths(rs []Related) []string {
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
		got := NameWords(in)

		if !slices.Equal(got, want) {
			t.Errorf("NameWords(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestStemWord_Given_plural_and_singular_When_stemmed_Then_they_are_one_word(t *testing.T) {
	cases := map[string]string{
		"orders": "order", "order": "order", "categories": "category", "category": "category", "boxes": "box", "addresses": "address",
		"address": "address", "status": "status", "cases": "case", "prices": "price", "queries": "query", "analysis": "analysis", "bus": "bus",
	}
	for in, want := range cases {
		got := StemWord(in)

		if got != want {
			t.Errorf("StemWord(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResourceWords_Given_a_name_with_a_verb_and_fillers_When_read_Then_only_the_thing_is_left(t *testing.T) {
	got := ResourceWords("Get the orders by id v2")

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

	got := RelatedRequests(c, goal, map[string]bool{}, nil, writesRule)

	if want := []string{"shop/create-order", "shop/get-order", "shop/update-order"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
	if got[0].Role != RoleCreate || got[0].Reason != "same resource: order" {
		t.Errorf("first = %+v, want a create with the reason 'same resource: order'", got[0])
	}
}

func TestRelatedRequests_Given_any_goal_When_ranked_Then_a_delete_is_never_offered_before_it(t *testing.T) {
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[3] // Get order

	got := RelatedRequests(c, goal, map[string]bool{}, nil, writesRule)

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

	got := RelatedRequests(c, c.Requests[0], map[string]bool{}, nil, writesRule)

	if want := []string{"y/b", "z/c"}; !slices.Equal(paths(got), want) {
		t.Fatalf("got %v, want %v", paths(got), want)
	}
}

func TestRelatedRequests_Given_two_requests_sharing_only_a_verb_or_an_address_When_matched_Then_they_are_not_related(t *testing.T) {
	// Every request in the fixture has the same URL; "Create user" shares only the verb with "Create order".
	c := model.Collection{Requests: shopRequests()}
	goal := c.Requests[0] // Create order

	got := RelatedRequests(c, goal, map[string]bool{}, nil, writesRule)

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

	got := RelatedRequests(c, c.Requests[0], map[string]bool{}, nil, writesRule)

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

	got := RelatedRequests(c, c.Requests[0], map[string]bool{}, nil, writesRule)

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

	plain := RelatedRequests(c, goal, inChain, nil, writesRule)
	chosen := RelatedRequests(c, goal, inChain, []string{"shop/create-order"}, writesRule)

	if slices.Contains(paths(plain), "shop/create-order") {
		t.Errorf("an already chained request was suggested: %v", paths(plain))
	}
	if !slices.Contains(paths(chosen), "shop/create-order") || !chosen[0].Chosen {
		t.Errorf("a chosen request is shown as chosen: %+v", chosen)
	}
}
