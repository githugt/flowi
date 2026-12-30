// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func flowTargetOf(t *testing.T, w *Workspace, path string) FlowTarget {
	t.Helper()
	for _, c := range w.Collections().List() {
		for _, f := range c.Flows {
			if f.Path == path {
				return FlowTarget{Collection: c.Manifest.ID, Flow: f.ID}
			}
		}
	}
	t.Fatalf("no flow %q", path)
	return FlowTarget{}
}

// Before: a flow run in a protected environment asked whether or not it wrote anything, and never said what.
func TestFlowWrites_should_list_the_steps_that_change_data_with_how(t *testing.T) {
	w := demoWorkspace(t)

	got, err := w.Flows().Writes(flowTargetOf(t, w, "user-creation"), nil)

	if err != nil || len(got) == 0 {
		t.Fatalf("got %+v %v", got, err)
	}
	first := got[0]
	if first.Step != "login" || first.Request != "auth/login" || first.What != "POST" || first.Via != "" {
		t.Errorf("first %+v", first)
	}
	for _, g := range got {
		if g.What == "GET" || g.What == "" {
			t.Errorf("a read was listed: %+v", g)
		}
	}
}

func TestFlowWrites_should_follow_subflows_and_nested_steps(t *testing.T) {
	w := demoWorkspace(t)

	got, err := w.Flows().Writes(flowTargetOf(t, w, "onboarding-check"), nil)

	i := slices.IndexFunc(got, func(g FlowWrite) bool { return g.Via == "shared/login" })
	if err != nil || i < 0 || got[i].What != "POST" {
		t.Fatalf("no write through the shared/login subflow: %+v %v", got, err)
	}
}

func TestFlowWrites_Given_a_clean_up_step_Then_what_it_will_send_is_listed_unless_it_is_kept(t *testing.T) {
	// Before: a protected environment did not ask about the removals a flow sends when it ends.
	w := demoWorkspace(t)
	target := flowTargetOf(t, w, "user-creation")
	_, saved, _ := w.flowFor(target)
	step := func(id, when string) model.Node {
		return model.Node{ID: id, Type: "cleanup", Params: []model.Field{{Key: "request", Value: "auth/login"}, {Key: "remove_when", Value: when}}}
	}
	draft := saved
	draft.Nodes = []model.Node{step("gone", "failed"), step("kept", "never")}

	got, err := w.Flows().Writes(target, &draft)

	if err != nil || len(got) != 1 || got[0].Step != "gone" || got[0].Request != "auth/login" || got[0].What != "POST" {
		t.Errorf("writes %+v %v", got, err)
	}
}

func TestFlowWrites_Given_steps_that_send_without_being_request_steps_Then_the_ones_that_change_data_are_listed(t *testing.T) {
	// Before: a probe that raced a POST, a paged POST and a webhook ran in a protected environment without asking.
	w := demoWorkspace(t)
	target := flowTargetOf(t, w, "user-creation")
	_, saved, _ := w.flowFor(target)
	step := func(id string, typ model.NodeType, key, value string, more ...model.Field) model.Node {
		return model.Node{ID: id, Type: typ, Params: append([]model.Field{{Key: key, Value: value}}, more...)}
	}
	draft := saved
	draft.Nodes = []model.Node{
		step("race", "probe", "request", "auth/login"),
		step("pages", "paginate", "request", "auth/login"),
		step("reads", "paginate", "request", "config"),
		step("tell", "webhook", "url", "https://hooks.example.test/x"),
		step("look", "fetch", "url", "https://api.example.test/x"),
		step("drop", "fetch", "url", "https://api.example.test/x/1", model.Field{Key: "method", Value: "delete"}),
		step("later", "fetch", "url", "https://api.example.test/x", model.Field{Key: "method", Value: "{{vars.m}}"}),
	}

	got, err := w.Flows().Writes(target, &draft)

	var steps []string
	for _, g := range got {
		steps = append(steps, g.Step+" "+g.What)
	}
	want := []string{"race POST", "pages POST", "tell POST", "drop DELETE", "later an HTTP call"}
	if err != nil || !slices.Equal(steps, want) {
		t.Errorf("writes %q %v", steps, err)
	}
}

func TestFlowWrites_Given_a_draft_Then_it_is_the_draft_that_is_read(t *testing.T) {
	w := demoWorkspace(t)
	target := flowTargetOf(t, w, "user-creation")
	_, saved, _ := w.flowFor(target)
	readOnly := saved
	readOnly.Nodes = []model.Node{{ID: "cfg", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "01JA0000000000000000000014", Path: "config"}}}}

	none, errNone := w.Flows().Writes(target, &readOnly)
	some, errSome := w.Flows().Writes(target, nil)

	if errNone != nil || errSome != nil || len(none) != 0 || len(some) == 0 {
		t.Fatalf("draft %+v %v, saved %+v %v", none, errNone, some, errSome)
	}
}

func TestFlowWrites_should_count_messages_sent_calls_and_writing_queries_but_not_subscriptions_or_unknown_requests(t *testing.T) {
	cases := []struct {
		name string
		v    model.RequestVersion
		want string
	}{
		{"head", model.RequestVersion{Method: "HEAD"}, ""},
		{"options", model.RequestVersion{Method: "options"}, ""},
		{"delete", model.RequestVersion{Method: "delete"}, "DELETE"},
		{"grpc", model.RequestVersion{GRPC: &model.GRPC{}}, "gRPC call"},
		{"publish", model.RequestVersion{Async: &model.Async{Protocol: "mqtt", Send: &model.AsyncSend{}}}, "MQTT message sent"},
		{"subscribe", model.RequestVersion{Async: &model.Async{Protocol: "mqtt", Receive: &model.AsyncReceive{}}}, ""},
		{"read query", model.RequestVersion{Dataset: &model.Dataset{Driver: "sqlite"}}, ""},
		{"write query", model.RequestVersion{Dataset: &model.Dataset{Driver: "sqlite", Writes: true}}, "SQL query that may change data"},
		{"write file", model.RequestVersion{File: &model.DataFile{Format: "csv", Writes: true}}, "data file query that may change the file"},
	}
	for _, c := range cases {
		c.v.Label = "1"
		coll := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1"}},
			Requests: []model.Request{{Meta: model.Meta{ID: "R1"}, Path: "r", Default: "1", Versions: []model.RequestVersion{c.v}}}}
		call := &model.RequestCall{Request: model.Ref{ID: "R1"}}

		got, ok := requestWrites([]model.Collection{coll}, coll, model.Flow{}, call)

		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s: got %q %v want %q", c.name, got, ok, c.want)
		}
	}
	if _, ok := requestWrites(nil, model.Collection{}, model.Flow{}, &model.RequestCall{Request: model.Ref{ID: "nope"}}); ok {
		t.Errorf("an unknown request was counted")
	}
}

// Before: every GraphQL request is sent with POST, so a flow of plain queries was listed as writing data.
func TestRequestWrites_should_tell_a_graphql_mutation_from_a_query(t *testing.T) {
	cases := []struct {
		name, query string
		want        string
	}{
		{"query", `query Q { me { id } }`, ""},
		{"shorthand query", `{ me { id } }`, ""},
		{"mutation", `mutation M { like(id: 1) }`, "GraphQL mutation"},
		{"a document that cannot be read", `fragment F on T { a }`, "GraphQL mutation"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := model.Request{Path: "g", Default: "1", Versions: []model.RequestVersion{{
				Label: "1", Method: "POST", URL: "http://x/graphql", Body: model.Body{GraphQL: &model.GraphQL{Query: tc.query}},
			}}}
			c := model.Collection{Requests: []model.Request{r}}

			got, writes := requestWrites([]model.Collection{c}, c, model.Flow{}, &model.RequestCall{Request: model.Ref{Path: "g"}})

			if got != tc.want || writes != (tc.want != "") {
				t.Errorf("requestWrites = %q, %v; want %q", got, writes, tc.want)
			}
		})
	}
}

// Before: only a flow's steps could be asked whether they write, so a request on its own had no answer.
func TestWritesOf_should_say_how_a_version_writes_and_nothing_for_a_read(t *testing.T) {
	cases := []struct {
		v    model.RequestVersion
		want string
	}{
		{model.RequestVersion{Method: "GET"}, ""},
		{model.RequestVersion{}, ""}, // no method is a GET
		{model.RequestVersion{Method: "put"}, "PUT"},
		{model.RequestVersion{Method: "patch"}, "PATCH"},
		{model.RequestVersion{GRPC: &model.GRPC{}}, "gRPC call"},
	}
	for _, c := range cases {
		got, ok := WritesOf(c.v)

		if got != c.want || ok != (c.want != "") {
			t.Errorf("%+v: got %q %v want %q", c.v, got, ok, c.want)
		}
	}
}
