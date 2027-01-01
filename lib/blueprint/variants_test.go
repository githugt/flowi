// SPDX-License-Identifier: Apache-2.0

package blueprint_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

func TestVariantOf_should_read_the_variant_off_the_request(t *testing.T) {
	graphql := func(query string) model.RequestVersion {
		return model.RequestVersion{Method: "POST", Body: model.Body{GraphQL: &model.GraphQL{Query: query}}}
	}
	grpc := func(body string, receive *model.AsyncReceive) model.RequestVersion {
		return model.RequestVersion{GRPC: &model.GRPC{Body: model.Body{JSON: body}, Receive: receive}}
	}
	send, receive := &model.AsyncSend{}, &model.AsyncReceive{}
	cases := map[string]model.RequestVersion{
		"http-read":            {Method: "get"},
		"http-write":           {Method: "DELETE"},
		"graphql-query":        graphql("{ me }"),
		"graphql-mutation":     graphql("mutation { add }"),
		"graphql-subscription": graphql("subscription { tick }"),
		"grpc-unary":           grpc(`{}`, nil),
		"grpc-server-stream":   grpc(`{}`, receive),
		"grpc-client-stream":   grpc(` [{}]`, nil),
		"grpc-bidi":            grpc(`[{}]`, receive),
		"message-send":         {Async: &model.Async{Send: send}},
		"message-receive":      {Async: &model.Async{Receive: receive}},
		"message-reply":        {Async: &model.Async{Send: send, Receive: receive}},
		"database":             {Dataset: &model.Dataset{}},
		"datafile":             {File: &model.DataFile{}},
	}
	if len(cases) != len(blueprint.Variants()) {
		t.Fatalf("%d cases for %d variants", len(cases), len(blueprint.Variants()))
	}

	for want, v := range cases {
		if got := blueprint.VariantOf(v); got != want {
			t.Errorf("VariantOf = %s, want %s", got, want)
		}
	}
}

// Every check a built-in carries has to evaluate against what its kind of request offers.
func TestBuiltInChecks_should_evaluate(t *testing.T) {
	response := map[string]any{"status": 200, "time": time.Second, "headers": map[string]any{}, "body": map[string]any{"data": 1}}
	scope := template.Scope{Values: map[string]any{
		"response": response, "code": "OK", "outcome": "ok", "received": 1, "row_count": 1, "truncated": false,
	}}
	var nodes []model.Node
	for _, v := range blueprint.Variants() {
		for _, bp := range blueprint.VariantDefaults(v.ID) {
			nodes = append(nodes, bp.Body.Nodes...)
		}
	}
	for _, a := range blueprint.AddOns() {
		nodes = append(nodes, a.Body.Nodes...)
	}

	for _, n := range nodes {
		if n.Type != "assert" {
			continue
		}
		check, _ := n.Params[0].Value.(string)
		if _, _, err := template.Check(check, scope); err != nil {
			t.Errorf("%s: %v", check, err)
		}
	}
}
