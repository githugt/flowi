// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// chainRequests is a small shop: login makes a token, orders can be listed, created, read and cancelled.
func chainRequests() []model.Request {
	return []model.Request{
		linkRequest("r-login", "auth/login", "POST", "{{env.base}}/login"),
		linkRequest("r-list", "orders/list", "GET", "{{env.base}}/orders"),
		linkRequest("r-create", "orders/create", "POST", "{{env.base}}/orders"),
		linkRequest("r-get", "orders/get", "GET", "{{env.base}}/orders/{{order_id}}"),
		linkRequest("r-cancel", "orders/cancel", "DELETE", "{{env.base}}/orders/{{order_id}}"),
	}
}

func fromLogin(status string) analysis.LinkSource {
	return analysis.LinkSource{From: "auth/login", Node: "n-login", Field: "$.token", Type: "string", Status: status, Band: "strong", Reasons: []string{"the name matches: token"}, Flows: []string{}}
}

func fromCreate(status, band string) analysis.LinkSource {
	return analysis.LinkSource{From: "orders/create", Node: "n-create", Field: "$.id", Type: "string", Status: status, Band: band, Reasons: []string{"its resource, order, returns id"}, Flows: []string{}}
}

func fromList(status, band string) analysis.LinkSource {
	return analysis.LinkSource{From: "orders/list", Node: "n-list", Field: "$[].id", Type: "string", Status: status, Band: band, Reasons: []string{"a list of the same resource"}, Flows: []string{}}
}

func linkIn(request, name, state string, cands ...analysis.LinkSource) analysis.LinkInput {
	where := "url"
	if name == "token" {
		where = "header Authorization" // a token is read in a header, not in the path
	}
	return analysis.LinkInput{Request: request, Name: name, Where: []string{where}, State: state, Candidates: append([]analysis.LinkSource{}, cands...), Rejected: []analysis.LinkSource{}}
}

// chainFixture is the shop with every input as the Schemas tab would report it when a person has confirmed the links
// through create-order and said nothing about the list.
func chainFixture() chainInput {
	return chainInput{
		Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: chainRequests()},
		Links: analysis.Links{Inputs: []analysis.LinkInput{
			linkIn("orders/list", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
			linkIn("orders/create", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
			linkIn("orders/create", "customer_id", analysis.InputNothing),
			linkIn("orders/get", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
			linkIn("orders/get", "order_id", analysis.InputConfirmed, fromCreate(analysis.LinkConfirmed, ""), fromList(analysis.LinkSuggested, "likely")),
			linkIn("orders/cancel", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
			linkIn("orders/cancel", "order_id", analysis.InputConfirmed, fromCreate(analysis.LinkConfirmed, "")),
		}, Stale: []analysis.LinkStale{}},
		Goal: "orders/get",
	}
}

func stepPaths(c Chain) []string {
	out := []string{}
	for _, s := range c.Steps {
		out = append(out, s.Request)
	}
	return out
}

func inputOfStep(t *testing.T, c Chain, request, name string) ChainInput {
	t.Helper()
	for _, s := range c.Steps {
		if s.Request != request {
			continue
		}
		for _, in := range s.Inputs {
			if in.Name == name {
				return in
			}
		}
	}
	t.Fatalf("no input %s of %s in %+v", name, request, c.Steps)
	return ChainInput{}
}

func TestWalkChain_Given_confirmed_links_When_walked_Then_the_chain_runs_sources_first_and_feeds_the_goal_from_the_confirmed_one(t *testing.T) {
	// Arrange
	in := chainFixture()

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"auth/login", "orders/create", "orders/get"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	id := inputOfStep(t, c, "orders/get", "order_id")
	if id.Chosen.From != "orders/create" || id.Expr != "{{nodes.create.body.id}}" || id.Guess || id.Choose {
		t.Fatalf("order_id = %+v", id)
	}
	if tok := inputOfStep(t, c, "orders/get", "token"); tok.Expr != "{{nodes.login.body.token}}" {
		t.Fatalf("token = %+v", tok)
	}
	if !c.Steps[len(c.Steps)-1].Goal || c.Guesses != 0 || c.Choices != 0 {
		t.Fatalf("chain = %+v", c)
	}
}

// Before: a confirmed link was a note; with a guess beside it the choice was never made for anyone, and with no
// preference the first listed one was used. The confirmed one must win over a suggestion that is only likely.
func TestWalkChain_Given_a_confirmed_source_and_a_guess_When_walked_Then_the_guess_is_offered_but_not_used(t *testing.T) {
	// Arrange
	in := chainFixture()

	// Act
	c := walkChain(in)

	// Assert
	id := inputOfStep(t, c, "orders/get", "order_id")
	keys := []string{}
	for _, o := range id.Options {
		keys = append(keys, o.Key)
	}
	want := []string{"step|orders/create|$.id", "step|orders/list|$[].id", "flow", "literal"}
	if !slices.Equal(keys, want) {
		t.Fatalf("options = %v, want %v", keys, want)
	}
	if slices.Contains(stepPaths(c), "orders/list") {
		t.Fatalf("the guess pulled orders/list into the chain: %v", stepPaths(c))
	}
}

func TestWalkChain_Given_a_pick_of_another_source_When_walked_Then_the_chain_drops_the_step_it_no_longer_needs(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Picks = []ChainPick{{Request: "orders/get", Input: "order_id", Source: chainFromStep, From: "orders/list", Field: "$[].id"}}

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"auth/login", "orders/list", "orders/get"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	id := inputOfStep(t, c, "orders/get", "order_id")
	if id.Expr != "{{nodes.list.body[0].id}}" || !id.Guess || c.Guesses != 1 {
		t.Fatalf("order_id = %+v, guesses %d", id, c.Guesses)
	}
	// Before: the sign-in was still listed as a write once create-order was gone, so a chain that only signed in and
	// read said it changed data.
	if len(c.Writes) != 0 {
		t.Fatalf("writes = %v", c.Writes)
	}
}

func TestWalkChain_Given_several_suggestions_that_fit_equally_When_walked_Then_nothing_is_picked_and_the_input_waits_for_a_choice(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Links.Inputs[4] = linkIn("orders/get", "order_id", analysis.InputAmbiguous, fromCreate(analysis.LinkSuggested, "likely"), fromList(analysis.LinkSuggested, "likely"))

	// Act
	c := walkChain(in)

	// Assert
	id := inputOfStep(t, c, "orders/get", "order_id")
	if !id.Choose || id.Chosen.Kind != "" || id.Expr != "" || c.Choices != 1 {
		t.Fatalf("order_id = %+v, choices %d", id, c.Choices)
	}
	if got, want := stepPaths(c), []string{"auth/login", "orders/get"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
}

func TestWalkChain_Given_flows_that_feed_an_input_from_different_places_When_walked_Then_it_is_a_choice_too(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Links.Inputs[4] = linkIn("orders/get", "order_id", analysis.InputDisagree, fromCreate(analysis.LinkWired, ""), fromList(analysis.LinkWired, ""))

	// Act
	c := walkChain(in)

	// Assert
	if id := inputOfStep(t, c, "orders/get", "order_id"); !id.Choose || c.Choices != 1 {
		t.Fatalf("order_id = %+v, choices %d", id, c.Choices)
	}
}

func TestWalkChain_Given_a_weak_guess_only_When_walked_Then_the_flow_asks_for_the_value_instead(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Links.Inputs[4] = linkIn("orders/get", "order_id", analysis.InputSuggested, fromList(analysis.LinkSuggested, "weak"))
	in.Defaults = map[string]string{"order_id": "o_1"}

	// Act
	c := walkChain(in)

	// Assert
	id := inputOfStep(t, c, "orders/get", "order_id")
	if id.Chosen.Kind != chainFromFlow || id.Expr != "{{inputs.order_id}}" || id.Guess {
		t.Fatalf("order_id = %+v", id)
	}
	if len(c.FlowInputs) != 1 || c.FlowInputs[0].Name != "order_id" || c.FlowInputs[0].Default != "o_1" || !slices.Equal(c.FlowInputs[0].Steps, []string{"orders/get"}) {
		t.Fatalf("flow inputs = %+v", c.FlowInputs)
	}
}

func TestWalkChain_Given_an_input_nothing_supplies_When_walked_Then_it_becomes_a_flow_input_shared_by_name(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Goal = "orders/create"
	in.Links.Inputs = append(in.Links.Inputs, linkIn("orders/get", "customer_id", analysis.InputNothing))

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"auth/login", "orders/create"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	if len(c.FlowInputs) != 1 || c.FlowInputs[0].Name != "customer_id" {
		t.Fatalf("flow inputs = %+v", c.FlowInputs)
	}
	if !slices.Equal(c.Writes, []string{"create"}) { // the sign-in is a POST that writes nothing
		t.Fatalf("writes = %v", c.Writes)
	}
}

// Before: nothing stopped a walk from following two requests that feed each other round and round.
func TestWalkChain_Given_two_requests_that_each_feed_the_other_When_walked_Then_the_chain_ends_instead_of_looping(t *testing.T) {
	// Arrange
	a := analysis.LinkSource{From: "b/step", Node: "n-b", Field: "$.x", Status: analysis.LinkConfirmed, Reasons: []string{}, Flows: []string{}}
	b := analysis.LinkSource{From: "a/step", Node: "n-a", Field: "$.y", Status: analysis.LinkConfirmed, Reasons: []string{}, Flows: []string{}}
	in := chainInput{
		Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{
			linkRequest("ra", "a/step", "GET", "{{env.base}}/a/{{x}}"), linkRequest("rb", "b/step", "GET", "{{env.base}}/b/{{y}}"),
		}},
		Links: analysis.Links{Inputs: []analysis.LinkInput{linkIn("a/step", "x", analysis.InputConfirmed, a), linkIn("b/step", "y", analysis.InputConfirmed, b)}},
		Goal:  "a/step",
	}

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"b/step", "a/step"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	if y := inputOfStep(t, c, "b/step", "y"); y.Chosen.Kind != chainFromFlow {
		t.Fatalf("the loop was followed: %+v", y)
	}
}

func TestWalkChain_Given_a_goal_that_writes_When_walked_Then_the_writing_steps_are_named(t *testing.T) {
	// Arrange
	in := chainFixture()

	// Act
	c := walkChain(in)

	// Assert
	create := c.Steps[1]
	if create.Request != "orders/create" || create.Writes != "POST" || create.Method != "POST" {
		t.Fatalf("create = %+v", create)
	}
	// Before: the sign-in was named first among the writes, with the order that was really made.
	if !slices.Equal(c.Writes, []string{"create"}) {
		t.Fatalf("writes = %v", c.Writes)
	}
}

func TestWalkChain_Given_a_step_that_writes_When_walked_Then_the_request_that_deletes_what_it_makes_is_offered_as_cleanup(t *testing.T) {
	// Arrange
	in := chainFixture()

	// Act
	c := walkChain(in)

	// Assert
	if len(c.Cleanups) != 1 || c.Cleanups[0].Request != "orders/cancel" || c.Cleanups[0].Undoes != "orders/create" || c.Cleanups[0].Chosen {
		t.Fatalf("cleanups = %+v", c.Cleanups)
	}
	if !strings.Contains(c.Cleanups[0].Reasons, "order_id") || slices.Contains(stepPaths(c), "orders/cancel") {
		t.Fatalf("cleanup = %+v, steps %v", c.Cleanups[0], stepPaths(c))
	}
}

func TestWalkChain_Given_a_chosen_cleanup_When_walked_Then_it_runs_last_wired_to_the_same_id_without_adding_other_requests(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Cleanups = []string{"orders/cancel"}

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"auth/login", "orders/create", "orders/get", "orders/cancel"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	last := c.Steps[3]
	if !last.Cleanup || last.Undoes != "create" || last.Goal || last.Writes != "DELETE" {
		t.Fatalf("cleanup step = %+v", last)
	}
	if id := inputOfStep(t, c, "orders/cancel", "order_id"); id.Expr != "{{nodes.create.body.id}}" {
		t.Fatalf("order_id = %+v", id)
	}
	if tok := inputOfStep(t, c, "orders/cancel", "token"); tok.Expr != "{{nodes.login.body.token}}" {
		t.Fatalf("token = %+v", tok)
	}
	if !slices.Equal(c.Writes, []string{"create", "cancel"}) || !c.Cleanups[0].Chosen {
		t.Fatalf("writes = %v, cleanups = %+v", c.Writes, c.Cleanups)
	}
}

// Before: the cleanup's own order_id was ambiguous (the list fits as well as the create) and asked the person again, though
// the cleanup was offered because it reads that id from the step it undoes.
func TestWalkChain_Given_an_ambiguous_cleanup_input_When_walked_Then_it_takes_the_step_it_undoes_without_asking(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Links.Inputs = append(in.Links.Inputs[:5:5],
		linkIn("orders/get", "order_id", analysis.InputAmbiguous, fromCreate(analysis.LinkSuggested, "likely"), fromList(analysis.LinkSuggested, "likely")),
		linkIn("orders/cancel", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
		linkIn("orders/cancel", "order_id", analysis.InputAmbiguous, fromCreate(analysis.LinkSuggested, "likely"), fromList(analysis.LinkSuggested, "likely")),
	)
	in.Picks = []ChainPick{{Request: "orders/get", Input: "order_id", Source: chainFromStep, From: "orders/create", Field: "$.id"}}
	in.Cleanups = []string{"orders/cancel"}

	// Act
	c := walkChain(in)

	// Assert
	id := inputOfStep(t, c, "orders/cancel", "order_id")
	if id.Choose || id.Chosen.From != "orders/create" || id.Expr != "{{nodes.create.body.id}}" || c.Choices != 0 {
		t.Fatalf("order_id = %+v, choices = %d", id, c.Choices)
	}
}

func TestWalkChain_Given_a_goal_that_is_the_cleanup_request_When_walked_Then_it_is_not_offered_again(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Goal = "orders/cancel"

	// Act
	c := walkChain(in)

	// Assert
	if len(c.Cleanups) != 0 {
		t.Fatalf("cleanups = %+v", c.Cleanups)
	}
	if got, want := stepPaths(c), []string{"auth/login", "orders/create", "orders/cancel"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
}

func TestWalkChain_Given_a_typed_value_and_a_flow_pick_When_walked_Then_each_is_written_as_chosen(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Picks = []ChainPick{
		{Request: "orders/get", Input: "order_id", Source: chainFromLiteral, Value: "o_42"},
		{Request: "orders/get", Input: "token", Source: chainFromFlow},
	}

	// Act
	c := walkChain(in)

	// Assert
	if got, want := stepPaths(c), []string{"orders/get"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	if id := inputOfStep(t, c, "orders/get", "order_id"); id.Expr != "o_42" || id.Chosen.Kind != chainFromLiteral {
		t.Fatalf("order_id = %+v", id)
	}
	if len(c.FlowInputs) != 1 || c.FlowInputs[0].Name != "token" {
		t.Fatalf("flow inputs = %+v", c.FlowInputs)
	}
}

func TestWalkChain_Given_a_pick_that_names_a_source_that_is_not_there_When_walked_Then_the_default_is_used(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Picks = []ChainPick{{Request: "orders/get", Input: "order_id", Source: chainFromStep, From: "orders/gone", Field: "$.id"}}

	// Act
	c := walkChain(in)

	// Assert
	if id := inputOfStep(t, c, "orders/get", "order_id"); id.Chosen.From != "orders/create" {
		t.Fatalf("order_id = %+v", id)
	}
}

func TestWalkChain_Given_an_unknown_goal_When_walked_Then_there_are_no_steps_and_a_note(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Goal = "nope"

	// Act
	c := walkChain(in)

	// Assert
	if len(c.Steps) != 0 || len(c.Notes) != 1 {
		t.Fatalf("chain = %+v", c)
	}
}

func TestWalkChain_Given_two_requests_with_the_same_last_name_When_walked_Then_the_step_ids_differ_and_can_be_read_in_a_template(t *testing.T) {
	// Arrange
	src := analysis.LinkSource{From: "a/create-order", Node: "n", Field: "$.id", Status: analysis.LinkConfirmed, Reasons: []string{}, Flows: []string{}}
	in := chainInput{
		Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{
			linkRequest("r1", "a/create-order", "POST", "{{env.base}}/a"), linkRequest("r2", "b/create-order", "GET", "{{env.base}}/b/{{id}}"),
		}},
		Links: analysis.Links{Inputs: []analysis.LinkInput{linkIn("b/create-order", "id", analysis.InputConfirmed, src)}},
		Goal:  "b/create-order",
	}

	// Act
	c := walkChain(in)

	// Assert
	if c.Steps[0].ID != "create_order" || c.Steps[1].ID != "create_order_2" {
		t.Fatalf("ids = %q, %q", c.Steps[0].ID, c.Steps[1].ID)
	}
	if id := inputOfStep(t, c, "b/create-order", "id"); id.Expr != "{{nodes.create_order.body.id}}" {
		t.Fatalf("id = %+v", id)
	}
}

func TestBodyExpr_Given_a_response_field_When_written_Then_a_list_is_read_at_its_first_item(t *testing.T) {
	cases := map[string]string{
		"$.id":             "body.id",
		"$.data.token":     "body.data.token",
		"$[].id":           "body[0].id",
		"$.items[].sku":    "body.items[0].sku",
		"$.a[].b[].c":      "body.a[0].b[0].c",
		"$.user.profile.x": "body.user.profile.x",
	}
	for field, want := range cases {
		// Act
		got := bodyExpr(field)

		// Assert
		if got != want {
			t.Errorf("bodyExpr(%q) = %q, want %q", field, got, want)
		}
	}
}

func TestChainID_Given_awkward_paths_When_named_Then_the_id_is_a_name_a_template_can_read(t *testing.T) {
	cases := map[string]string{"auth/login": "login", "orders/create-order": "create_order", "2fa/verify": "verify", "v1/2fa": "step_2fa", "a/---": "step_", "x/Café.get": "Café_get"}
	for path, want := range cases {
		// Act
		got := chainID(path, map[string]bool{})

		// Assert
		if got != want {
			t.Errorf("chainID(%q) = %q, want %q", path, got, want)
		}
	}
}

// Before: a chain of unbounded length could be asked of a collection whose links form a long line.
func TestWalkChain_Given_a_very_long_line_of_links_When_walked_Then_the_chain_is_cut_with_a_note(t *testing.T) {
	// Arrange
	const n = maxChainSteps + 5
	var reqs []model.Request
	var links []analysis.LinkInput
	for i := 0; i < n; i++ {
		path := "r/s" + string(rune('a'+i%26)) + string(rune('a'+i/26))
		reqs = append(reqs, linkRequest(path, path, "GET", "{{env.base}}/{{v}}"))
		if i+1 < n {
			next := "r/s" + string(rune('a'+(i+1)%26)) + string(rune('a'+(i+1)/26))
			links = append(links, linkIn(path, "v", analysis.InputConfirmed, analysis.LinkSource{From: next, Node: "n", Field: "$.v", Status: analysis.LinkConfirmed, Reasons: []string{}, Flows: []string{}}))
		}
	}
	in := chainInput{Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: reqs}, Links: analysis.Links{Inputs: links}, Goal: reqs[0].Path}

	// Act
	c := walkChain(in)

	// Assert
	if len(c.Steps) != maxChainSteps || len(c.Notes) != 1 {
		t.Fatalf("steps %d, notes %v", len(c.Steps), c.Notes)
	}
}

// The walk over the links the Schemas tab really builds, not hand-made ones: guesses from names and the resource, and
// the flow that already feeds an input.
func TestWalkChain_Given_links_built_from_schemas_When_walked_Then_a_strong_suggestion_pulls_in_the_request_that_creates_the_order(t *testing.T) {
	// Arrange
	fx := linksFixture()
	links := analysis.ComputeLinks(fx)

	// Act
	c := walkChain(chainInput{Collection: fx.Collection, Links: links, Goal: "orders/pay"})

	// Assert
	if got, want := stepPaths(c), []string{"orders/create", "orders/pay"}; !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	id := inputOfStep(t, c, "orders/pay", "orderId")
	if id.Expr != "{{nodes.create.body.id}}" || !id.Guess || c.Guesses != 1 {
		t.Fatalf("orderId = %+v, guesses %d", id, c.Guesses)
	}
	if !slices.Equal(c.Writes, []string{"create", "pay"}) {
		t.Fatalf("writes = %v", c.Writes)
	}
}

func created(request string, fields map[string]any) analysis.StoredSchema {
	return analysis.StoredSchema{Request: request, Node: "n:" + request, Kind: "response", Status: 201, Schema: obj(fields)}
}

// linksFixture is a small shop: a flow that feeds orderId to "get", and the schemas of two requests that create things.
func linksFixture() analysis.LinksInput {
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}},
		Requests: []model.Request{
			linkRequest("r1", "orders/create", "POST", "{{env.base}}/orders"),
			linkRequest("r2", "orders/get", "GET", "{{env.base}}/orders/{{orderId}}"),
			linkRequest("r3", "orders/pay", "POST", "{{env.base}}/orders/{{orderId}}/pay"),
			linkRequest("r4", "users/create", "POST", "{{env.base}}/users"),
			linkRequest("r5", "users/get", "GET", "{{env.base}}/users/{{userId}}"),
			linkRequest("r6", "search", "GET", "{{env.base}}/search?q={{term}}"),
		},
		Flows: []model.Flow{{Meta: model.Meta{ID: "f1", Name: "checkout"}, Nodes: []model.Node{
			{ID: "create", Request: &model.RequestCall{Request: model.Ref{ID: "r1"}}},
			{ID: "get", Request: &model.RequestCall{Request: model.Ref{ID: "r2"}, With: []model.KeyValue{{Key: "orderId", Value: "{{nodes.create.body.id}}"}}}},
		}}},
	}
	return analysis.LinksInput{
		Collection: c,
		Schemas: []analysis.StoredSchema{
			created("orders/create", map[string]any{"id": typed("string"), "total": typed("number")}),
			created("users/create", map[string]any{"id": typed("string"), "email": typed("string")}),
		},
		Configured: map[string]bool{"base": true},
	}
}

// Before: with only a weak link from the create to the cancel, the cancel took the id from the flow's own input, whose
// default is the sample id typed in the request: cleaning up removed that order, not the one the run had made.
func TestWalkChain_Given_a_cleanup_whose_link_is_weak_When_walked_Then_it_removes_what_the_run_made_not_a_typed_sample(t *testing.T) {
	// Arrange
	in := chainFixture()
	in.Links.Inputs = append(in.Links.Inputs[:5:5],
		linkIn("orders/get", "order_id", analysis.InputConfirmed, fromCreate(analysis.LinkConfirmed, "")),
		linkIn("orders/cancel", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
		linkIn("orders/cancel", "order_id", analysis.InputSuggested, fromCreate(analysis.LinkSuggested, "weak")),
	)
	in.Cleanups = []string{"orders/cancel"}

	// Act
	c := walkChain(in)

	// Assert
	id := inputOfStep(t, c, "orders/cancel", "order_id")
	if id.Chosen.From != "orders/create" || id.Expr != "{{nodes.create.body.id}}" || !id.Guess || slices.ContainsFunc(c.FlowInputs, func(f ChainFlowInput) bool { return f.Name == "order_id" }) {
		t.Fatalf("order_id = %+v, flow inputs %+v", id, c.FlowInputs)
	}
}

// Before: the value was left out, so the removal was sent with the id typed in the request.
func TestWalkChain_Given_a_cleanup_whose_field_is_not_known_When_walked_Then_nothing_can_be_created_yet(t *testing.T) {
	// Arrange
	in := chainFixture()
	unknown := fromCreate(analysis.LinkConfirmed, "")
	unknown.Field = ""
	in.Links.Inputs = append(in.Links.Inputs[:5:5],
		linkIn("orders/get", "order_id", analysis.InputConfirmed, fromCreate(analysis.LinkConfirmed, "")),
		linkIn("orders/cancel", "token", analysis.InputConfirmed, fromLogin(analysis.LinkConfirmed)),
		linkIn("orders/cancel", "order_id", analysis.InputConfirmed, unknown),
	)
	in.Cleanups = []string{"orders/cancel"}

	// Act
	c := walkChain(in)

	// Assert
	if c.Choices == 0 || !strings.Contains(choicesLeft(c), "removed") {
		t.Fatalf("choices = %d, %q", c.Choices, choicesLeft(c))
	}
}
