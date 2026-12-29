// SPDX-License-Identifier: Apache-2.0

package specimpact

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/internal/specdiff"
)

func TestFind_Given_the_shop_collection_Then_it_loads(t *testing.T) {
	cs := loadShop(t)

	if len(cs) != 1 || len(cs[0].Requests) != 5 || len(cs[0].Flows) != 3 {
		t.Fatalf("want 5 requests and 3 flows, got %d collections, %d requests, %d flows", len(cs), len(cs[0].Requests), len(cs[0].Flows))
	}
}

// each case is one change to the description, and exactly the requests and flows it must reach.
type impactCase struct {
	name     string
	from, to string
	kind     string   // the one change it must make
	requests []string // paths, sorted: reached
	flows    []string // flow paths, sorted: reached through one of their steps
}

func impactCases() []impactCase {
	return []impactCase{
		// What the API gives: only what reads the field is reached.
		{"response field removed that a flow and an extract read", "                        price: {type: number}\n", "", specdiff.ResponseFieldRemoved,
			[]string{"orders/list"}, []string{"pricing"}},
		{"response field removed that nothing reads", "                  next: {type: string}\n", "", specdiff.ResponseFieldRemoved,
			nil, nil},
		// Customer is the shape of the response and of the request body, so one change is two: the field that create sends
		// goes away, and the one get reads.
		{"nested field of a shared shape removed", "        email: {type: string}\n        name", "        name", specdiff.ResponseFieldRemoved,
			[]string{"orders/create", "orders/get"}, []string{"checkout"}},
		{"response field type changed that an extract reads", "        total: {type: number}", "        total: {type: string}", specdiff.ResponseFieldTypeChanged,
			[]string{"orders/get"}, nil},
		{"response field that nothing reads changes type", "                  next: {type: string}", "                  next: {type: integer}", specdiff.ResponseFieldTypeChanged,
			nil, nil},
		// What the API takes: what the request sends decides.
		{"query parameter removed that a request sends", "        - {name: limit, in: query, schema: {type: integer}}\n", "", specdiff.ParamRemoved,
			[]string{"orders/list"}, []string{"pricing"}},
		{"required query parameter added that no request sends", "        - {name: status, in: query, schema: {type: string, enum: [open, closed]}}\n", "        - {name: status, in: query, schema: {type: string, enum: [open, closed]}}\n        - {name: tenant, in: query, required: true, schema: {type: string}}\n", specdiff.ParamAddedRequired,
			[]string{"orders/list"}, []string{"pricing"}},
		{"required query parameter added that one request does not send", "        - {name: q, in: query, required: true, schema: {type: string}}", "        - {name: q, in: query, required: true, schema: {type: string}}\n        - {name: lang, in: query, required: true, schema: {type: string}}", specdiff.ParamAddedRequired,
			[]string{"search"}, []string{"housekeeping"}},
		{"query parameter that a request sends becomes required", "        - {name: limit, in: query, schema: {type: integer}}", "        - {name: limit, in: query, required: true, schema: {type: integer}}", specdiff.ParamNowRequired,
			nil, nil},
		{"enum value removed that a request sends", "enum: [open, closed]}}", "enum: [closed]}}", specdiff.ParamEnumRemoved,
			[]string{"orders/list"}, []string{"pricing"}},
		{"enum value removed that no request sends", "enum: [open, closed]}}", "enum: [open]}}", specdiff.ParamEnumRemoved,
			nil, nil},
		{"query parameter type changed to one the sent value is not", "        - {name: limit, in: query, schema: {type: integer}}", "        - {name: limit, in: query, schema: {type: boolean}}", specdiff.ParamTypeChanged,
			[]string{"orders/list"}, []string{"pricing"}},
		{"body field removed that the request sends", "                priority: {type: string, enum: [normal, rush]}\n", "", specdiff.BodyFieldRemoved,
			[]string{"orders/create"}, []string{"checkout"}},
		{"body field becomes required that the request already sends", "              required: [customer, items]", "              required: [customer, items, priority]", specdiff.BodyFieldNowRequired,
			nil, nil},
		{"body enum value removed that the request sends", "enum: [normal, rush]", "enum: [normal]", specdiff.BodyEnumRemoved,
			[]string{"orders/create"}, []string{"checkout"}},
		{"body enum value removed that the request does not send", "enum: [normal, rush]", "enum: [rush]", specdiff.BodyEnumRemoved,
			nil, nil},
		{"body field type changed to one the sent value is not", "                      qty: {type: integer}", "                      qty: {type: string}", specdiff.BodyFieldTypeChanged,
			[]string{"orders/create"}, []string{"checkout"}},
		{"required body field added that the request does not send", "              required: [customer, items]\n              properties:\n", "              required: [customer, items, coupon]\n              properties:\n                coupon: {type: string}\n", specdiff.BodyFieldAddedRequired,
			[]string{"orders/create"}, []string{"checkout"}},
		// The operation itself.
		{"operation removed", "    delete:\n      operationId: cancelOrder\n      parameters:\n        - {name: orderId, in: path, required: true, schema: {type: string}}\n      responses:\n        '204': {description: gone}\n", "", specdiff.OperationRemoved,
			[]string{"orders/cancel"}, []string{"housekeeping"}},
		{"operation moved", "  /search:", "  /find:", specdiff.OperationMoved,
			[]string{"search"}, []string{"housekeeping"}},
		{"operation deprecated", "      operationId: search\n", "      operationId: search\n      deprecated: true\n", specdiff.OperationDeprecated,
			nil, nil},
	}
}

func TestFind_Given_one_change_of_the_description_Then_exactly_the_requests_and_flows_that_depend_on_it_are_reached(t *testing.T) {
	// Before: n/a. Nothing said which requests and flows a change of the API reaches.
	for _, c := range impactCases() {
		t.Run(c.name, func(t *testing.T) {
			changes, hits := changeSpec(t, c.from, c.to)

			if !slices.ContainsFunc(changes, func(ch specdiff.Change) bool { return ch.Kind == c.kind }) {
				t.Fatalf("the change should be a %s, got %v", c.kind, kindsOf(changes))
			}
			if got := Requests(hits); !slices.Equal(got, c.requests) {
				t.Errorf("requests reached = %v, want %v\n%s", got, c.requests, describe(hits))
			}
			if got := Flows(hits); !slices.Equal(got, c.flows) {
				t.Errorf("flows reached = %v, want %v\n%s", got, c.flows, describe(hits))
			}
		})
	}
}

func kindsOf(changes []specdiff.Change) []string {
	out := make([]string, len(changes))
	for i, c := range changes {
		out[i] = c.Kind
	}
	return out
}

func describe(hits []Hit) string {
	var out string
	for _, h := range hits {
		out += "  " + h.Request + " flow=" + h.Flow + " node=" + h.Node + " certain=" + map[bool]string{true: "yes", false: "no"}[h.Certain] + " via " + h.Via + "\n"
	}
	return out
}

func TestFind_Given_no_change_Then_nothing_is_reached(t *testing.T) {
	changes, hits := changeSpec(t, "      operationId: search\n", "      operationId: search\n")

	if len(changes) != 0 || len(hits) != 0 {
		t.Errorf("changes %v hits %v", kindsOf(changes), hits)
	}
}

func TestFind_Given_a_collection_that_is_not_loaded_Then_nothing_is_reached(t *testing.T) {
	changes, _ := changeSpec(t, "      operationId: search\n", "      operationId: search\n      deprecated: true\n")

	if hits := Find(loadShop(t), "01JZ0000000000000000000000", changes); hits != nil {
		t.Errorf("hits = %v", hits)
	}
}
