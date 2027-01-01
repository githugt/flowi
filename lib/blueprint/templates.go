// SPDX-License-Identifier: Apache-2.0

package blueprint

import (
	"maps"
	"slices"
	"time"

	"github.com/githugt/flowi/lib/model"
)

// Templates are the flow templates Flowi ships. Using one makes an ordinary flow with no link back.
func Templates() []BuiltIn {
	return []BuiltIn{
		template(GroupAuth, "sign-in-then-call", "Sign in, then call",
			"Signs in, keeps the access_token of the answer and passes it to the next request as token.",
			[]model.Param{requestParam("sign_in", "The request that signs in"), requestParam("call", "The request that needs the token")},
			model.Flow{Nodes: []model.Node{
				request("sign_in", "sign_in"),
				keep("keep_token", "sign_in", map[string]string{"token": "access_token"}),
				request("call", "call", model.KeyValue{Key: "token", Value: "{{vars.token}}"}),
			}}),
		template(GroupAuth, "token-sign-in", "Token sign-in",
			"The sign-in flow of a token authentication: it hands back token, refresh_token and expires_in. To use it, give a request an auth of type flow with flow set to the flow made here, value \"Bearer {{outputs.token}}\" and expires \"{{outputs.expires_in}}\".",
			[]model.Param{requestParam("sign_in", "The request that answers with access_token, refresh_token and expires_in")},
			tokenFlow("sign_in", "sign_in")),
		template(GroupAuth, "token-refresh", "Token refresh",
			"The refresh flow of a token authentication: it sends the kept refresh_token for a new one. To use it, set it as refresh on the auth of type flow that uses the sign-in flow; Flowi runs it when the token expires or the server answers 401.",
			[]model.Param{requestParam("refresh", "The request that trades a refresh_token for new tokens")},
			refreshFlow()),
		template(GroupTesting, "create-read-delete", "Create, read, delete",
			"Creates something, reads it back by the id of the answer, and deletes it even when the read fails.",
			[]model.Param{requestParam("create", "Makes it and answers with id"), requestParam("read", "Reads it, by id"), requestParam("delete", "Deletes it, by id")},
			model.Flow{Nodes: []model.Node{
				request("create", "create"),
				keep("keep_id", "create", map[string]string{"id": "id"}),
				request("read", "read", model.KeyValue{Key: "id", Value: "{{vars.id}}"}),
				after(request("delete", "delete", model.KeyValue{Key: "id", Value: "{{vars.id}}"}), "read"),
			}}),
		template(GroupTesting, "positive-negative", "Positive and negative",
			"Sends a good request, then a bad one that must be refused with a 4xx.",
			[]model.Param{requestParam("good", "The request that must succeed"), requestParam("bad", "The same call with input the server must refuse")},
			model.Flow{Nodes: []model.Node{
				request("good", "good"),
				unchecked(request("bad", "bad")),
				assertNode("refused", "nodes.bad.status >= 400 && nodes.bad.status < 500", "Expected the bad request to be refused, got {{nodes.bad.status}}"),
			}}),
		template(GroupTesting, "data-driven", "Data driven",
			"Runs a request once for each row of a data file or database query. The request gets the row as row, so it can read {{row.column}}.",
			[]model.Param{requestParam("rows", "A data file or database query that lists the rows"), requestParam("call", "The request to run for each row")},
			model.Flow{Nodes: []model.Node{
				request("rows", "rows"),
				{ID: "each-row", Type: "batch", Params: []model.Field{{Key: "over", Value: "{{nodes.rows.body.rows}}"}},
					Body: []model.Node{request("call", "call", model.KeyValue{Key: "row", Value: "{{item}}"})}},
			}}),
		template(GroupControl, "poll-until-ready", "Poll until ready",
			"Asks every two seconds, at most ten times, until the status field of the answer is the value of ready.",
			[]model.Param{requestParam("check", "The request that says how far it is"), {Name: "ready", Type: model.ParamString, Default: "ready", Description: "The status that means done"}},
			model.Flow{Nodes: []model.Node{
				{ID: "poll", Type: "run_till", Params: []model.Field{
					{Key: "until", Value: `nodes.check.body.status == inputs.ready`}, {Key: "max", Value: int64(10)}, {Key: "interval", Value: "2s"},
				}, Body: []model.Node{request("check", "check")}},
			}}),
		template(GroupControl, "retry-with-wait", "Retry with wait",
			"Sends a request again, up to three times two seconds apart, before it counts as failed.",
			[]model.Param{requestParam("call", "The request to send")},
			model.Flow{Nodes: []model.Node{retried(request("call", "call"), 3, 2*time.Second)}}),
		template(GroupControl, "publish-and-await", "Publish and await",
			"Subscribes, publishes, then waits for the event. The subscription must be one that stays open: WebSocket, SSE, MQTT 5 or NATS.",
			[]model.Param{requestParam("subscribe", "The message request that receives the event"), requestParam("publish", "The request that causes it")},
			model.Flow{Nodes: []model.Node{
				listen(request("subscribe", "subscribe")),
				request("publish", "publish"),
				collect(request("await", "subscribe")),
			}}),
	}
}

func template(group, slug, name, description string, params []model.Param, body model.Flow) BuiltIn {
	path := "templates/" + slug
	return BuiltIn{Group: group, Blueprint: model.Blueprint{
		Meta: model.Meta{ID: model.ID(BuiltInPrefix + path), Name: name, Description: description},
		Path: path, Params: params, Body: body,
	}}
}

func requestParam(name, description string) model.Param {
	return model.Param{Name: name, Type: model.ParamRequestRef, Description: description}
}

func request(id, param string, with ...model.KeyValue) model.Node {
	return model.Node{ID: id, Type: "request", Request: &model.RequestCall{Request: model.Ref{Param: param}, With: with}}
}

// after makes n follow the step id however it ended.
func after(n model.Node, id string) model.Node {
	n.Needs, n.AfterFailureOf = []string{id}, []string{id}
	return n
}

// unchecked runs the request without its post hooks, which fail a refusal.
func unchecked(n model.Node) model.Node {
	n.Request.Hooks = model.HookControl{Skip: []string{"post"}}
	return n
}

func retried(n model.Node, times int, wait time.Duration) model.Node {
	n.Retries, n.RetryWait = times, wait
	return n
}

func listen(n model.Node) model.Node {
	n.Request.Open, n.Request.Listen = "events", true
	return n
}

func collect(n model.Node) model.Node {
	n.Request.Over, n.Request.Close = "events", true
	return n
}

// keep sets variables from fields of the body the step from answered with: variable name to field.
func keep(id, from string, fields map[string]string) model.Node {
	var values []any
	for _, name := range slices.Sorted(maps.Keys(fields)) {
		values = append(values, map[string]any{"name": name, "value": "{{nodes." + from + ".body." + fields[name] + "}}"})
	}
	return model.Node{ID: id, Type: "set", Params: []model.Field{{Key: "values", Value: values}}}
}

// tokenFlow sends the request and hands back the tokens of the answer.
func tokenFlow(id, param string) model.Flow {
	return model.Flow{
		Nodes: []model.Node{
			request(id, param),
			keep("tokens", id, map[string]string{"token": "access_token", "refresh_token": "refresh_token", "expires_in": "expires_in"}),
		},
		Outputs: []model.Output{
			{Name: "token", Value: "{{vars.token}}"},
			{Name: "refresh_token", Value: "{{vars.refresh_token}}"},
			{Name: "expires_in", Value: "{{vars.expires_in}}"},
		},
	}
}

func refreshFlow() model.Flow {
	f := tokenFlow("refresh", "refresh")
	f.Inputs = []model.Input{{Name: "refresh_token"}}
	f.Nodes[0].Request.With = []model.KeyValue{{Key: "refresh_token", Value: "{{inputs.refresh_token}}"}}
	return f
}
