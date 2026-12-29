// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
	"github.com/githugt/flowi/lib/graphqlx"
)

// Before: a request could not change type, and its name could not be written on its screen.
func TestRequestService_SwitchType_Given_an_http_request_Then_the_view_has_the_new_type_and_a_notice_says_what_was_left(t *testing.T) {
	reqs, v, pub, _, _ := openLoginOptions(t)
	if v.Type != "http" || len(v.Types) != 6 {
		t.Fatalf("type %q, %d types", v.Type, len(v.Types))
	}

	reqs.SwitchType(v.Node, "message")

	got, ok := pub.last["request"].(bridge.RequestView)
	if !ok || got.Type != "message" || got.Kind != "async" || !got.Dirty {
		t.Fatalf("view %+v", pub.last["request"])
	}
	n, ok := pub.last["notice"].(bridge.Notice)
	if !ok || !strings.Contains(n.Text, "messaging") || !strings.Contains(n.Text, "Discard") {
		t.Fatalf("notice %+v", pub.last["notice"])
	}
}

func TestRequestService_SwitchType_Given_an_unknown_type_Then_a_notice_refuses_it(t *testing.T) {
	reqs, v, pub, _, _ := openLoginOptions(t)

	reqs.SwitchType(v.Node, "carrier-pigeon")

	n, ok := pub.last["notice"].(bridge.Notice)
	if !ok || n.Level != "error" {
		t.Fatalf("notice %+v", pub.last["notice"])
	}
}

func TestRequestService_SetName_Then_the_view_carries_it_unsaved_and_the_types_are_named(t *testing.T) {
	reqs, v, pub, _, _ := openLoginOptions(t)

	reqs.SetName(v.Node, "Sign in")

	got := pub.last["request"].(bridge.RequestView)
	if got.Name != "Sign in" || !got.Dirty {
		t.Fatalf("name %q dirty %v", got.Name, got.Dirty)
	}
	var labels []string
	for _, c := range got.Types {
		labels = append(labels, c.Label)
		if c.Icon == "" {
			t.Errorf("%s has no icon", c.ID)
		}
	}
	if strings.Join(labels, ",") != "HTTP,GraphQL,gRPC,Messaging,Database,Data file" {
		t.Fatalf("labels %v", labels)
	}
}

func TestRequestService_SetDescription_Then_the_view_carries_it_unsaved_and_clearing_it_makes_the_request_clean_again(t *testing.T) {
	// Before: the request's description had no field on the screen, so it could only be written in the file.
	reqs, v, pub, _, _ := openLoginOptions(t)

	reqs.SetDescription(v.Node, "Exchange a login for a token.")
	set := pub.last["request"].(bridge.RequestView)
	reqs.SetDescription(v.Node, v.Description)
	cleared := pub.last["request"].(bridge.RequestView)

	if set.Description != "Exchange a login for a token." || !set.Dirty {
		t.Errorf("description %q dirty %v", set.Description, set.Dirty)
	}
	if cleared.Dirty {
		t.Error("going back to what the file says should leave it clean")
	}
}

func TestRequestService_SetName_Then_the_tree_shows_the_typed_name_and_clearing_it_shows_the_file_name_again(t *testing.T) {
	reqs, v, _, app, _ := openLoginOptions(t)
	label := func() string {
		for _, n := range app.Workspace().Tree().Roots[0].Children[0].Children {
			for _, c := range n.Children {
				if c.ID == v.Node {
					return c.Label
				}
			}
		}
		return ""
	}

	reqs.SetName(v.Node, "Sign in")
	typed := label()
	reqs.SetName(v.Node, "")
	cleared := label()

	if typed != "Sign in" || cleared != "login" {
		t.Fatalf("typed %q, cleared %q", typed, cleared)
	}
}

// Before: the editor could not make a request a GraphQL operation, so there was no query to edit and no kind to show.
func TestRequestService_SetBodyKind_Given_graphql_Then_the_view_has_the_operation_and_what_is_wrong_with_it(t *testing.T) {
	reqs, v, pub, _, _ := openLoginOptions(t)

	reqs.SetBodyKind(v.Node, "graphql")
	empty := pub.last["request"].(bridge.RequestView)
	reqs.SetGraphQL(v.Node, "query", "query GetUser($id: ID!) { user(id: $id) { name } }")
	reqs.SetGraphQL(v.Node, "variables", `{"id": 1}`)
	got := pub.last["request"].(bridge.RequestView)

	if empty.BodyKind != "graphql" || empty.GraphQL == nil || empty.GraphQL.Problem == "" || empty.Type != "graphql" || empty.Verb != "GQL" || empty.Kind != "http" {
		t.Fatalf("empty view: kind %q type %q verb %q kind %q info %+v", empty.BodyKind, empty.Type, empty.Verb, empty.Kind, empty.GraphQL)
	}
	if got.GraphQL == nil || got.GraphQL.Kind != "query" || got.GraphQL.Problem != "" || got.Current.Body.GraphQL == nil || got.Current.Body.GraphQL.Variables != `{"id": 1}` || !got.Dirty {
		t.Fatalf("view after typing: %+v current %+v", got.GraphQL, got.Current.Body)
	}
}

// Before: the query box knew nothing of the server's types, so a field name had to be typed from memory.
func TestRequestService_IntrospectGraphQL_Given_a_graphql_request_Then_the_servers_types_come_back_and_a_plain_request_is_refused(t *testing.T) {
	// Arrange
	reqs, v, _, _, b := openLoginOptions(t)
	b.SchemaOf = graphqlx.Schema{Query: "Query", Types: map[string]graphqlx.Type{
		"Query": {Kind: "OBJECT", Fields: []graphqlx.Field{{Name: "orders", Type: "[Order!]!", Of: "Order", Args: []graphqlx.Arg{{Name: "first", Type: "Int"}}}}},
	}}
	_, plain := reqs.IntrospectGraphQL(v.Node)
	reqs.SetBodyKind(v.Node, "graphql")

	// Act
	got, err := reqs.IntrospectGraphQL(v.Node)
	b.SchemaErr = errors.New("introspection is turned off")
	_, failed := reqs.IntrospectGraphQL(v.Node)

	// Assert
	if plain == nil {
		t.Error("a request with no GraphQL body was asked for its schema")
	}
	f := got.Types["Query"].Fields
	if err != nil || got.Query != "Query" || len(f) != 1 || f[0].Of != "Order" || f[0].Args[0].Name != "first" || !b.Called("GraphQLSchema") {
		t.Errorf("schema %+v err %v calls %v", got, err, b.CallLog())
	}
	if failed == nil || !strings.Contains(failed.Error(), "turned off") {
		t.Errorf("failed %v", failed)
	}
}

// Before: a WebSocket request sent one message, waited for a count and closed: nothing could be typed to a live socket.
func TestRequestService_Live_Given_a_request_Then_it_connects_sends_over_the_connection_and_disconnects(t *testing.T) {
	// Arrange
	reqs, v, pub, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)

	// Act
	idle := reqs.LiveState(v.Node)
	reqs.LiveConnect(v.Node)
	open := reqs.LiveState(v.Node)
	sendErr := reqs.LiveSend(v.Node, "hello")
	afterSend := pub.last["live"].(bridge.LiveView)
	reqs.LiveDisconnect(v.Node)
	closed := reqs.LiveState(v.Node)
	missing := reqs.LiveSend("r:none", "x")

	// Assert
	if idle.State != "idle" || idle.Messages == nil {
		t.Errorf("before connecting: %+v", idle)
	}
	if open.State != "open" || open.Target != "wss://chat.example/live" || !open.CanSend {
		t.Errorf("open: %+v", open)
	}
	if sendErr != nil || len(afterSend.Messages) != 1 || afterSend.Messages[0].Direction != "sent" || afterSend.Messages[0].Body != "hello" {
		t.Errorf("after send: %+v err %v", afterSend, sendErr)
	}
	if closed.State != "idle" || !sess.Closed() || len(closed.Messages) != 1 {
		t.Errorf("closed: %+v closed %v", closed, sess.Closed())
	}
	if missing == nil {
		t.Error("a send for a request that is not open was accepted")
	}
}

// Before: the messages of a connection kept open were gone when it closed.
func TestRequestService_Live_Given_messages_were_exchanged_Then_the_closed_connection_is_in_the_response_history(t *testing.T) {
	// Arrange
	reqs, v, _, app, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)
	_ = reqs.LiveSend(v.Node, "hello")

	// Act
	reqs.LiveDisconnect(v.Node)

	// Assert
	history := app.Panels().State().History
	if len(history) != 1 || history[0].Node != v.Node {
		t.Fatalf("history %+v", history)
	}
}

func TestRequestService_Close_Given_a_connection_is_open_Then_closing_the_request_closes_it(t *testing.T) {
	reqs, v, _, _, b := openLoginOptions(t)
	sess := vmtest.NewSession()
	b.KeptConn = sess.Kept("ws", "wss://chat.example/live", true)
	reqs.LiveConnect(v.Node)

	reqs.Close(v.Node)

	if !sess.Closed() {
		t.Error("the connection stayed open after its tab closed")
	}
}
