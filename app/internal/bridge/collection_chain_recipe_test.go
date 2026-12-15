// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

// shopRequest is a request of a collection with its values typed in, as an import leaves it.
func shopRequest(path string, v model.RequestVersion) model.Request {
	v.Label = "1"
	return model.Request{Meta: model.Meta{ID: model.ID("id-" + path)}, Path: path, Default: "1", Versions: []model.RequestVersion{v}}
}

func shopHTTP(method, url, body string) model.RequestVersion {
	return model.RequestVersion{Method: method, URL: "http://shop.test" + url, Body: model.Body{JSON: body},
		Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer tok_demo_123"}}}
}

func shopCollection() model.Collection {
	login := shopHTTP("POST", "/login", `{"user":"demo"}`)
	login.Headers = nil
	return model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "SHOP", Name: "Shop"}}, Requests: []model.Request{
		shopRequest("auth/login", login),
		shopRequest("orders/create-order", shopHTTP("POST", "/orders", `{"productId":"sku-1001"}`)),
		shopRequest("orders/list-orders", shopHTTP("GET", "/orders", "")),
		shopRequest("orders/get-order", shopHTTP("GET", "/orders/ord_5001", "")),
		shopRequest("orders/cancel-order", shopHTTP("POST", "/orders/ord_5001/cancel", "")),
		shopRequest("orders/order-rows", model.RequestVersion{File: &model.DataFile{Format: "csv", Path: "orders.csv", Query: "SELECT * FROM orders"}}),
		shopRequest("orders/order-paid", model.RequestVersion{Async: &model.Async{Protocol: "nats", Server: "nats://shop.test:4222",
			Channel: "orders.paid", Receive: &model.AsyncReceive{Count: 1, Timeout: time.Second}}}),
	}}
}

func shopWorld(learned map[string]any) chainWorld {
	c := shopCollection()
	facts := analysis.FactsOf(c, nil, nil, learned)
	links := analysis.ComputeLinks(analysis.LinksInput{Collection: c})
	return chainWorld{Collection: c, Links: analysis.WithTypedInputs(c, links, facts, nil, map[string]bool{}, writesRule), Facts: facts, Configured: map[string]bool{}}
}

func shopChain(t *testing.T, w chainWorld, goal string, choices ChainChoices) Chain {
	t.Helper()
	r, ok := requestsByPath(w.Collection)[goal]
	require.True(t, ok, goal)
	return chainOf(w, r, choices)
}

func seenOrders() map[string]any {
	return map[string]any{"orders/list-orders": map[string]any{"items": []any{map[string]any{"id": "ord_7001", "status": "open"}}}}
}

func rolesOf(c Chain) []string {
	var out []string
	for _, s := range c.Steps {
		out = append(out, s.Role+": "+s.Request)
	}
	return out
}

func TestChainGoals_Given_a_shop_Then_each_request_is_to_look_up_change_or_wait_and_the_sign_in_is_not_offered(t *testing.T) {
	// Act
	got := chainGoals(shopCollection())

	// Assert
	kinds := map[string]string{}
	for _, g := range got {
		kinds[g.Path] = g.Kind
		assert.Equal(t, "Orders", g.Group)
	}
	assert.Equal(t, map[string]string{
		"orders/create-order": goalChange, "orders/list-orders": goalLook, "orders/get-order": goalLook,
		"orders/cancel-order": goalChange, "orders/order-rows": goalLook, "orders/order-paid": goalWait,
	}, kinds)
}

func TestChainOf_Given_a_read_of_a_typed_id_and_a_list_never_sent_Then_it_asks_to_send_the_list_once(t *testing.T) {
	// Before: one step, "Nothing to fill in", for a request that only works against the order typed into it.
	// Arrange
	w := shopWorld(nil)

	// Act
	got := shopChain(t, w, "orders/get-order", ChainChoices{})

	// Assert
	assert.Equal(t, []string{"Sign in: auth/login", "Find an order: orders/list-orders", "Read it: orders/get-order"}, rolesOf(got))
	assert.Equal(t, 1, got.Choices)
	assert.Contains(t, choicesLeft(got), "Send orders/list-orders once")
}

func TestChainOf_Given_the_list_was_seen_Then_the_id_and_the_token_come_from_earlier_steps(t *testing.T) {
	// Arrange
	w := shopWorld(seenOrders())

	// Act
	got := shopChain(t, w, "orders/get-order", ChainChoices{})
	flow := chainFlow(w.Collection, got, "reach-get-order")
	edits := chainEdits(w, got)

	// Assert
	require.Zero(t, got.Choices)
	require.Len(t, flow.Nodes, 3)
	last := flow.Nodes[2].Request
	assert.Equal(t, []model.KeyValue{{Key: "orderId", Value: "{{nodes.list_orders.body.items[0].id}}"}}, last.With)
	assert.Equal(t, []model.KeyValue{{Key: "Authorization", Value: "Bearer {{nodes.login.body.token}}"}}, last.Headers)
	require.Len(t, edits, 1, "only the request whose id the flow gives is changed: the token is set on the step")
	assert.Equal(t, "orders/get-order", edits[0].Request)
	assert.Equal(t, []ChainEditLine{{Before: "url: http://shop.test/orders/ord_5001", After: "url: http://shop.test/orders/{{orderId ?? 'ord_5001'}}"}}, edits[0].Lines)
}

func TestChainOf_Given_a_cancel_Then_it_makes_an_order_first_and_checks_that_one(t *testing.T) {
	// Arrange
	w := shopWorld(nil)

	// Act
	got := shopChain(t, w, "orders/cancel-order", ChainChoices{})
	flow := chainFlow(w.Collection, got, "x")

	// Assert
	assert.Equal(t, []string{
		"Sign in: auth/login", "Make one to cancel: orders/create-order", "Write it: orders/cancel-order", "Check it: orders/get-order",
	}, rolesOf(got))
	require.Zero(t, got.Choices)
	for _, i := range []int{2, 3} {
		assert.Equal(t, []model.KeyValue{{Key: "orderId", Value: "{{nodes.create_order.body.id}}"}}, flow.Nodes[i].Request.With)
	}
	assert.Empty(t, flow.Nodes[1].Request.With, "the product of the new order stays as typed")
}

func TestChainOf_Given_the_typed_values_are_kept_Then_no_request_is_changed(t *testing.T) {
	// Arrange
	w := shopWorld(seenOrders())
	choices := ChainChoices{Picks: []ChainPick{{Request: "orders/get-order", Input: "orderId", Source: chainFromLiteral}}}

	// Act
	got := shopChain(t, w, "orders/get-order", choices)

	// Assert
	assert.Empty(t, chainEdits(w, got))
	assert.Equal(t, []string{"Sign in: auth/login", "Read it: orders/get-order"}, rolesOf(got))
}

func TestChainOf_Given_a_typed_token_Then_the_plan_the_window_gets_never_holds_it(t *testing.T) {
	// Arrange
	w := shopWorld(seenOrders())

	// Act
	got := shopChain(t, w, "orders/get-order", ChainChoices{})
	keep := shopChain(t, w, "orders/get-order", ChainChoices{Picks: []ChainPick{{Request: "orders/get-order", Input: "token", Source: chainFromFlow}}})
	text, err := json.Marshal([]any{got, keep, chainEdits(w, got), chainFlow(w.Collection, keep, "x").Inputs})

	// Assert
	require.NoError(t, err)
	assert.NotContains(t, string(text), "tok_demo_123")
}

func TestChainOf_Given_rows_of_a_data_file_Then_the_steps_after_the_sign_in_run_once_for_each_row(t *testing.T) {
	// Arrange
	w := shopWorld(map[string]any{"orders/order-rows": map[string]any{"rows": []any{map[string]any{"order_id": "ord_1"}}}})

	// Act
	got := shopChain(t, w, "orders/get-order", ChainChoices{Each: "orders/order-rows"})
	flow := chainFlow(w.Collection, got, "x")
	tried := chainFlow(w.Collection, firstRowOnly(got), "x")

	// Assert
	require.Zero(t, got.Choices)
	require.Len(t, flow.Nodes, 3)
	assert.Equal(t, []string{"login", "order_rows"}, []string{flow.Nodes[0].ID, flow.Nodes[1].ID})
	batch := flow.Nodes[2]
	assert.Equal(t, model.NodeType("batch"), batch.Type)
	assert.Equal(t, []model.Field{{Key: "over", Value: "{{nodes.order_rows.body.rows}}"}}, batch.Params)
	require.Len(t, batch.Body, 1)
	assert.Equal(t, []model.KeyValue{{Key: "orderId", Value: "{{item.order_id}}"}}, batch.Body[0].Request.With)
	require.Len(t, tried.Nodes, 3, "a try sends the first row only")
	assert.Equal(t, []model.KeyValue{{Key: "orderId", Value: "{{nodes.order_rows.body.rows[0].order_id}}"}}, tried.Nodes[2].Request.With)
}

func TestChainOf_Given_rows_never_seen_Then_no_flow_can_be_written_yet(t *testing.T) {
	// Arrange
	w := shopWorld(nil)

	// Act
	got := shopChain(t, w, "orders/get-order", ChainChoices{Each: "orders/order-rows"})

	// Assert
	assert.NotZero(t, got.Choices)
	assert.Contains(t, choicesLeft(got), "what its rows hold")
}

func TestChainOf_Given_a_message_to_wait_for_Then_it_listens_before_causing_it(t *testing.T) {
	// Arrange
	w := shopWorld(nil)

	// Act
	got := shopChain(t, w, "orders/order-paid", ChainChoices{})
	flow := chainFlow(w.Collection, got, "x")

	// Assert
	assert.Equal(t, []string{
		"Sign in: auth/login", "Listen first: orders/order-paid", "Make it happen: orders/create-order", "Receive it: orders/order-paid",
	}, rolesOf(got))
	require.Len(t, flow.Nodes, 4)
	assert.Equal(t, chainConnection, flow.Nodes[1].Request.Open)
	assert.True(t, flow.Nodes[1].Request.Listen)
	assert.Equal(t, chainConnection, flow.Nodes[3].Request.Over)
	assert.True(t, flow.Nodes[3].Request.Close)
	assert.NotEqual(t, flow.Nodes[1].ID, flow.Nodes[3].ID)
	assert.False(t, strings.Contains(strings.Join(got.Notes, " "), "missed"))
}

func TestDraftRequests_Given_a_value_the_flow_gives_Then_a_try_sends_the_request_that_reads_it(t *testing.T) {
	// Before: a try sent the saved request, with the id typed into it, and reported the id from the list as passed on.
	// Arrange
	w := shopWorld(seenOrders())

	// Act
	got := draftRequests(chainEdits(w, shopChain(t, w, "orders/get-order", ChainChoices{})))

	// Assert
	require.Len(t, got, 1)
	assert.Equal(t, "http://shop.test/orders/{{orderId ?? 'ord_5001'}}", got[0].Versions[0].URL)
	assert.Equal(t, "http://shop.test/orders/ord_5001", requestsByPath(w.Collection)["orders/get-order"].Versions[0].URL, "the loaded request is not changed")
}
