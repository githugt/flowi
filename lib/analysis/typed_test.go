// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

func typedRequest(v model.RequestVersion) model.Request {
	v.Label = "1"
	return model.Request{Path: "orders/get", Default: "1", Versions: []model.RequestVersion{v}}
}

func renderedWith(t *testing.T, src string, vars map[string]any) string {
	t.Helper()
	tpl, err := template.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	if vars == nil {
		vars = map[string]any{}
	}
	res, err := tpl.Render(template.Scope{Values: map[string]any{"vars": vars}, Bare: []string{"vars"}})
	if err != nil {
		t.Fatal(err)
	}
	return template.String(res.Value)
}

func TestTypedValuesOf_Given_ids_and_a_token_typed_into_a_request_Then_each_is_found_with_a_name(t *testing.T) {
	// Before: only {{variables}} were followed, so a request with its values typed in had nothing to fill.
	// Arrange
	r := typedRequest(model.RequestVersion{
		Method:  "GET",
		URL:     "http://127.0.0.1:5197/v1/orders/ord_5001/line-items/7?customer_id=cus_9&page=2",
		Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer tok_demo_123"}},
		Body:    model.Body{JSON: `{"productId": "sku-1001", "note": "abc-1"}`},
	})

	// Act
	got := TypedValuesOf(r, nil)

	// Assert
	var names, literals []string
	for _, g := range got {
		names, literals = append(names, g.Name), append(literals, g.Literal)
	}
	equal(t, []string{"orderId", "lineItemId", "customerId", "token", "productId"}, names)
	equal(t, []string{"ord_5001", "7", "cus_9", "tok_demo_123", "sku-1001"}, literals)
}

func TestTypedValuesOf_Given_variables_words_and_versions_Then_nothing_is_taken_for_an_id(t *testing.T) {
	// Arrange
	r := typedRequest(model.RequestVersion{
		Method:  "GET",
		URL:     "{{env.base}}/v2/orders/{{orderId}}/items?status=open",
		Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{token}}"}},
	})

	// Act
	got := TypedValuesOf(r, nil)

	// Assert
	if len(got) != 0 {
		t.Errorf("got %v, want none", got)
	}
}

func TestTypedValuesOf_Given_a_name_an_environment_already_gives_Then_the_new_name_is_different(t *testing.T) {
	// Arrange: reading it as orderId would make a send by hand take the environment's value instead of the typed one
	r := typedRequest(model.RequestVersion{Method: "GET", URL: "https://api.example.test/orders/ord_5001"})

	// Act
	got := TypedValuesOf(r, func(name string) bool { return name == "orderId" })

	// Assert
	if len(got) != 1 {
		t.Fatalf("len(got) = %d, want %d: %v", len(got), 1, got)
	}
	equal(t, "orderId2", got[0].Name)
}

func TestReadByName_Given_typed_ids_Then_the_request_sends_the_same_thing_by_hand_and_takes_a_value_when_given(t *testing.T) {
	// Arrange
	v := model.RequestVersion{Method: "POST", URL: "http://127.0.0.1/orders/ord_5001?customer_id=cus_9",
		Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer tok_demo_123"}},
		Body:    model.Body{JSON: `{"productId": "sku-1001"}`}}
	values := TypedValuesOf(typedRequest(v), nil)

	// Act
	got, lines := ReadByName(v, values)

	// Assert
	if len(lines) != 2 {
		t.Errorf("len(lines) = %d, want 2 (the url and the body field; the token's header is not edited): %v", len(lines), lines)
	}
	equal(t, v.Headers, got.Headers)
	equal(t, v.URL, renderedWith(t, got.URL, nil))
	equal(t, v.Body.JSON, renderedWith(t, got.Body.JSON, nil))
	equal(t, "http://127.0.0.1/orders/ord_7?customer_id=cus_9", renderedWith(t, got.URL, map[string]any{"orderId": "ord_7"}))
	again := TypedValuesOf(typedRequest(got), nil)
	if len(again) != len(values) {
		t.Fatalf("len(again) = %d, want %d: %v", len(again), len(values), again)
	}
	for i := range again {
		equal(t, values[i].Name, again[i].Name)
		equal(t, values[i].Literal, again[i].Literal)
		equal(t, !again[i].Token, again[i].Converted)
	}
}

func TestReadByName_Given_a_database_query_and_a_message_Then_their_ids_are_read_by_name_too(t *testing.T) {
	// Arrange
	query := model.RequestVersion{Dataset: &model.Dataset{Driver: "sqlite", Query: "SELECT * FROM orders WHERE id = ?", Params: []string{"ord_5001"}}}
	message := model.RequestVersion{Async: &model.Async{Protocol: "nats", Channel: "orders.ord_5001.paid",
		Send: &model.AsyncSend{Body: model.Body{JSON: `{"order_id":"ord_5001"}`}}}}

	// Act
	q, qLines := ReadByName(query, TypedValuesOf(typedRequest(query), nil))
	m, mLines := ReadByName(message, TypedValuesOf(typedRequest(message), nil))

	// Assert
	equal(t, []string{"{{orderId ?? 'ord_5001'}}"}, q.Dataset.Params)
	if len(qLines) != 1 {
		t.Errorf("len(qLines) = %d, want 1: %v", len(qLines), qLines)
	}
	equal(t, "orders.{{orderId ?? 'ord_5001'}}.paid", m.Async.Channel)
	equal(t, `{"order_id":"{{orderId ?? 'ord_5001'}}"}`, m.Async.Send.Body.JSON)
	if len(mLines) != 2 {
		t.Errorf("len(mLines) = %d, want 2: %v", len(mLines), mLines)
	}
	equal(t, "ord_5001", query.Dataset.Params[0], "the version given is not changed")
	equal(t, "orders.ord_5001.paid", message.Async.Channel)
}

// equal reports a difference between want and got, with an optional note on what is compared.
func equal(t *testing.T, want, got any, note ...string) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("%v: got %#v, want %#v", note, got, want)
	}
}
