// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// shapesWorld is an orders API: a list that comes in pages, a create that makes an order, reads and updates of one, a
// cancel, and items that live under an order. The links are as the Schemas tab would report them once the requests were
// sent and the person confirmed them.
func shapesWorld() chainWorld {
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{
		linkRequest("r-login", "auth/login", "POST", "{{env.base}}/login"),
		linkRequest("r-list", "orders/list", "GET", "{{env.base}}/orders?page={{page}}"),
		linkRequest("r-create", "orders/create", "POST", "{{env.base}}/orders"),
		linkRequest("r-get", "orders/get", "GET", "{{env.base}}/orders/{{order_id}}"),
		linkRequest("r-update", "orders/update", "PUT", "{{env.base}}/orders/{{order_id}}"),
		linkRequest("r-cancel", "orders/cancel", "DELETE", "{{env.base}}/orders/{{order_id}}"),
		linkRequest("r-add", "orders/items/add-item", "POST", "{{env.base}}/orders/{{order_id}}/items"),
	}}
	withID := func(request string) analysis.LinkInput {
		return linkIn(request, "order_id", analysis.InputConfirmed, fromCreate(analysis.LinkConfirmed, ""))
	}
	paging := linkIn("orders/list", "page", analysis.InputNothing)
	paging.Where = []string{"url"} // a page in the query is in the URL, as a value in the path is
	links := analysis.Links{Inputs: []analysis.LinkInput{
		paging,
		withID("orders/get"), withID("orders/update"), withID("orders/cancel"), withID("orders/items/add-item"),
	}, Stale: []analysis.LinkStale{}}
	field := func(request, path, name string, enum ...string) analysis.SourceField {
		return analysis.SourceField{Request: request, Field: path, Name: name, Type: "string", Enum: enum}
	}
	facts := analysis.Facts{
		Fields: []analysis.SourceField{
			field("orders/list", "$.items[].id", "id"), field("orders/list", "$.items[].sku", "sku"), field("orders/list", "$.next", "next"),
			field("orders/get", "$.id", "id"), field("orders/get", "$.status", "status", "pending", "paid"),
		},
		Values: analysis.RecordedValues{{"orders/get", "$.status"}: {"pending": true, "paid": true}},
		Seen:   map[string]bool{"orders/list": true, "orders/get": true},
	}
	for i, name := range []string{"Login", "List", "Create", "Get", "Update", "Cancel", "Add item"} {
		c.Requests[i].Name = name
	}
	return chainWorld{Collection: c, Links: links, Facts: facts, Configured: map[string]bool{"base": true}}
}

func shapeIDs(c Chain) []string {
	var out []string
	for _, s := range c.Shapes {
		out = append(out, s.ID+":"+s.Fit)
	}
	return out
}

func chainFor(t *testing.T, w chainWorld, goal string, choices ChainChoices) Chain {
	t.Helper()
	r, ok := requestsByPath(w.Collection)[goal]
	require.True(t, ok, goal)
	return chainOf(w, r, choices)
}

func nodeIDs(f model.Flow) []string {
	var out []string
	for _, n := range f.Nodes {
		out = append(out, n.ID+":"+string(n.Type))
	}
	return out
}

func TestShapes_Given_a_list_with_a_page_input_and_a_next_field_When_planned_Then_walking_every_page_is_the_best_way_to_run_it(t *testing.T) {
	// Before: the list was one step with a flow input called page, and the second page was out of reach.
	// Arrange
	w := shapesWorld()

	// Act
	got := chainFor(t, w, "orders/list", ChainChoices{})

	// Assert
	assert.Equal(t, []string{"pages:best"}, shapeIDs(got))
	assert.Nil(t, got.Pages, "a shape is offered, never applied for the person")
}

func TestShapes_Given_pages_chosen_When_written_Then_the_page_input_is_the_loop_variable_and_the_loop_ends_on_the_next_field(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	got := chainFor(t, w, "orders/list", ChainChoices{Shape: shapePages})
	flow := chainFlow(w.Collection, got, "all-pages")

	// Assert
	require.NotNil(t, got.Pages)
	assert.Equal(t, "page", got.Pages.Input)
	assert.Equal(t, pageNumber, got.Pages.Style)
	assert.Equal(t, "$.next", got.Pages.Stop.Field)
	assert.Empty(t, got.FlowInputs, "the loop gives the page, so the flow asks for nothing")
	assert.Equal(t, 0, got.Choices)
	assert.Equal(t, []string{"first_page:set", "each_page:run_till"}, nodeIDs(flow))
	loop := flow.Nodes[1]
	assert.Equal(t, "nodes.list.body.next == empty", loop.Params[0].Value)
	require.Len(t, loop.Body, 2)
	assert.Equal(t, []model.KeyValue{{Key: "page", Value: "{{vars.page}}"}}, loop.Body[0].Request.With)
	assert.Equal(t, "{{vars.page + 1}}", loop.Body[1].Values[0].Value)
	assert.Equal(t, "Read every page", got.Steps[len(got.Steps)-1].Role)
}

func TestShapes_Given_a_try_of_the_pages_When_flattened_Then_it_asks_for_the_first_page_once(t *testing.T) {
	// Before: trying a list that comes in pages would have sent every page.
	// Arrange
	w := shapesWorld()
	got := chainFor(t, w, "orders/list", ChainChoices{Shape: shapePages})

	// Act
	flow := chainFlow(w.Collection, firstRowOnly(got), "try")

	// Assert
	require.Len(t, flow.Nodes, 1)
	assert.Equal(t, "request", string(flow.Nodes[0].Type))
	assert.Equal(t, []model.KeyValue{{Key: "page", Value: "1"}}, flow.Nodes[0].Request.With)
}

func TestShapes_Given_a_create_whose_read_has_a_state_When_planned_Then_waiting_until_it_is_ready_is_offered_with_what_ready_means(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	plain := chainFor(t, w, "orders/create", ChainChoices{})
	polled := chainFor(t, w, "orders/create", ChainChoices{Shape: shapePoll})
	flow := chainFlow(w.Collection, polled, "wait")

	// Assert
	assert.Contains(t, shapeIDs(plain), "poll:best")
	require.NotNil(t, polled.Poll)
	assert.Equal(t, "$.status", polled.Poll.Field)
	assert.Equal(t, "paid", polled.Poll.Value, "the value that means done, from the ones that were seen")
	assert.Equal(t, []string{"create:request", "wait_until_ready:run_till"}, nodeIDs(flow))
	wait := flow.Nodes[1]
	assert.Equal(t, `nodes.get.body.status == "paid"`, wait.Params[0].Value)
	assert.Equal(t, "get", wait.Body[0].ID)
	assert.Equal(t, "Wait until it is ready", polled.Steps[len(polled.Steps)-1].Role)
}

func TestShapes_Given_a_state_that_never_showed_a_ready_value_When_waiting_Then_it_asks_which_value_means_ready(t *testing.T) {
	// Arrange
	w := shapesWorld()
	w.Facts.Fields[4].Enum = nil
	w.Facts.Values = analysis.RecordedValues{}

	// Act
	got := chainFor(t, w, "orders/create", ChainChoices{Shape: shapePoll})

	// Assert
	require.NotNil(t, got.Poll)
	assert.Empty(t, got.Poll.Value)
	assert.Equal(t, 1, got.Choices)
	assert.Equal(t, "Say which value of $.status means it is ready.", choicesLeft(got))
	typed := chainFor(t, w, "orders/create", ChainChoices{Shape: shapePoll, PollIs: "settled"})
	assert.Equal(t, "settled", typed.Poll.Value)
	assert.Equal(t, 0, typed.Choices)
}

func TestShapes_Given_a_request_under_an_order_When_planned_Then_making_the_order_first_and_removing_it_after_is_the_best_cover(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	plain := chainFor(t, w, "orders/items/add-item", ChainChoices{})
	covered := chainFor(t, w, "orders/items/add-item", ChainChoices{Cover: coverChild})

	// Assert
	assert.Contains(t, shapeIDs(plain), "child:best")
	assert.Equal(t, []string{"orders/create", "orders/items/add-item"}, stepPaths(plain), "the order is made already: the id links to it")
	assert.Empty(t, plain.Writes[len(plain.Writes):])
	cleanups := 0
	for _, s := range covered.Steps {
		if s.Cleanup {
			cleanups++
			assert.Equal(t, "orders/cancel", s.Request)
		}
	}
	assert.Equal(t, 1, cleanups, "the order is removed at the end")
	assert.True(t, slices.ContainsFunc(plain.Cleanups, func(c ChainCleanup) bool { return !c.Chosen }), "without the cover the removal is only offered")
}

func TestShapes_Given_a_goal_that_creates_When_the_whole_life_is_chosen_Then_it_reads_it_back_changes_it_and_removes_it(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	got := chainFor(t, w, "orders/create", ChainChoices{Cover: coverLifecycle})

	// Assert
	assert.Equal(t, []string{"Write it: orders/create", "Check it: orders/get", "Change it: orders/update", "Clean up: orders/cancel"}, rolesOf(got))
	assert.Contains(t, shapeIDs(got), "lifecycle:likely")
	var about string
	for _, s := range got.Shapes {
		if s.ID == coverLifecycle {
			about = s.About
		}
	}
	assert.Equal(t, "Your request, read it back with Get, change it with Update, remove it with Cancel.", about)
}

func TestShapes_Given_a_goal_that_is_the_update_When_the_whole_life_is_chosen_Then_the_order_is_made_first_and_nothing_follows_the_update_but_a_read_and_the_removal(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	got := chainFor(t, w, "orders/update", ChainChoices{Cover: coverLifecycle})

	// Assert
	assert.Equal(t, []string{"Make one to update: orders/create", "Write it: orders/update", "Check it: orders/get", "Clean up: orders/cancel"}, rolesOf(got))
}

func TestShapes_Given_a_request_nothing_suggests_a_shape_for_When_planned_Then_no_shape_is_offered(t *testing.T) {
	// Before (the risk): every request would carry a panel of options that do not apply to it.
	// Arrange
	w := chainWorld{Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}}, Requests: []model.Request{linkRequest("r-health", "health", "GET", "{{env.base}}/health")}},
		Links: analysis.Links{Inputs: []analysis.LinkInput{}, Stale: []analysis.LinkStale{}}, Configured: map[string]bool{"base": true}}

	// Act
	got := chainFor(t, w, "health", ChainChoices{})

	// Assert
	assert.Empty(t, got.Shapes)
	assert.NotNil(t, got.Shapes, "an empty list, not null: the window reads its length")
}

func TestShapes_Given_a_shape_that_does_not_fit_the_request_When_chosen_Then_nothing_changes(t *testing.T) {
	// Arrange
	w := shapesWorld()

	// Act
	plain := chainFor(t, w, "orders/get", ChainChoices{})
	asked := chainFor(t, w, "orders/get", ChainChoices{Shape: shapePages})

	// Assert
	assert.Equal(t, stepPaths(plain), stepPaths(asked))
	assert.Nil(t, asked.Pages)
}

func TestFieldExpr_Given_a_body_field_and_a_header_When_written_Then_the_header_is_read_by_the_name_the_server_sent_and_a_Location_by_its_end(t *testing.T) {
	assert.Equal(t, "nodes.create.body.id", fieldExpr("create", "$.id"))
	assert.Equal(t, `last(split(nodes.create.headers.Location, "/"))`, fieldExpr("create", analysis.LocationField))
	assert.Equal(t, "nodes.create.headers.Etag", fieldExpr("create", "header:etag"))
	assert.Equal(t, `nodes.create.headers["X-Request-Id"]`, fieldExpr("create", "header:x-request-id"))
}

func TestWalkChain_Given_an_id_only_a_Location_header_holds_When_walked_Then_the_flow_reads_the_end_of_the_header(t *testing.T) {
	// Before: with no body id the order id had no source, and the flow asked for it.
	// Arrange
	in := chainFixture()
	location := analysis.LinkSource{From: "orders/create", Node: "n-create", Field: analysis.LocationField, Type: "string", Status: analysis.LinkSuggested, Band: "likely",
		Reasons: []string{"its Location header points at the new order"}, Flows: []string{}}
	in.Links.Inputs[4] = linkIn("orders/get", "order_id", analysis.InputSuggested, location)

	// Act
	got := walkChain(in)

	// Assert
	assert.Equal(t, `{{last(split(nodes.create.headers.Location, "/"))}}`, inputOfStep(t, got, "orders/get", "order_id").Expr)
}

func TestShapes_Given_a_list_that_pages_When_planned_Then_the_whole_life_is_not_offered_for_a_value_in_its_query(t *testing.T) {
	// Before: the page in the list's URL made it look like a request about one order, and its whole life was offered.
	// Arrange
	w := shapesWorld()

	// Act
	got := chainFor(t, w, "orders/list", ChainChoices{})

	// Assert
	assert.NotContains(t, shapeIDs(got), "lifecycle:possible")
	assert.Equal(t, []string{"pages:best"}, shapeIDs(got))
}
