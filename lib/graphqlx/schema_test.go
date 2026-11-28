// SPDX-License-Identifier: Apache-2.0

package graphqlx_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/graphqlx"
)

func decode(t *testing.T, s string) any {
	t.Helper()
	var v any
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

// Before: the query box knew nothing of the server's types, so a field name had to be typed from memory.
func TestParseIntrospection_Given_a_servers_answer_Then_the_types_fields_and_arguments_are_kept(t *testing.T) {
	// Arrange
	body := decode(t, `{"data":{"__schema":{
	  "queryType":{"name":"Query"},"mutationType":null,"subscriptionType":{"name":"Sub"},
	  "directives":[{"name":"include","description":"Include it.","args":[{"name":"if","type":{"kind":"NON_NULL","ofType":{"kind":"SCALAR","name":"Boolean"}}}]}],
	  "types":[
	    {"kind":"OBJECT","name":"Query","description":"The root.","fields":[
	      {"name":"orders","description":"All\n  orders","args":[{"name":"first","type":{"kind":"SCALAR","name":"Int","ofType":null}}],
	       "type":{"kind":"NON_NULL","name":null,"ofType":{"kind":"LIST","name":null,"ofType":{"kind":"NON_NULL","name":null,"ofType":{"kind":"OBJECT","name":"Order"}}}}}]},
	    {"kind":"ENUM","name":"Color","enumValues":[{"name":"RED"},{"name":"BLUE"}]},
	    {"kind":"OBJECT","name":"__Type","fields":[]}
	  ]}}}`)

	// Act
	s, err := graphqlx.ParseIntrospection(body)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	f := s.Types["Query"].Fields[0]
	if f.Type != "[Order!]!" || f.Of != "Order" || f.Description != "All orders" || len(f.Args) != 1 || f.Args[0].Name != "first" || f.Args[0].Type != "Int" {
		t.Errorf("field %+v", f)
	}
	if s.Root(graphqlx.Query) != "Query" || s.Root(graphqlx.Mutation) != "" || s.Root(graphqlx.Subscription) != "Sub" {
		t.Errorf("roots %q %q %q", s.Query, s.Mutation, s.Subscription)
	}
	if got := strings.Join(s.TypeNames(), ","); got != "Color,Query" {
		t.Errorf("type names %q: the introspection types are left out", got)
	}
	if len(s.Directives) != 1 || s.Directives[0].Name != "include" || s.Directives[0].Args[0].Name != "if" || s.Directives[0].Args[0].Type != "Boolean!" {
		t.Errorf("directives %+v", s.Directives)
	}
	if v := s.Types["Color"].Values; len(v) != 2 || v[0].Name != "RED" {
		t.Errorf("enum values %+v", v)
	}
}

func TestParseIntrospection_Given_an_answer_with_no_schema_Then_it_says_what_the_server_said(t *testing.T) {
	refused := decode(t, `{"errors":[{"message":"GraphQL introspection is not allowed"}]}`)
	empty := decode(t, `{"data":null}`)

	_, errRefused := graphqlx.ParseIntrospection(refused)
	_, errEmpty := graphqlx.ParseIntrospection(empty)
	_, errNotJSON := graphqlx.ParseIntrospection("<html>")

	if errRefused == nil || !strings.Contains(errRefused.Error(), "introspection is not allowed") {
		t.Errorf("refused: %v", errRefused)
	}
	if errEmpty == nil || !strings.Contains(errEmpty.Error(), "introspection turned off") {
		t.Errorf("empty: %v", errEmpty)
	}
	if errNotJSON == nil {
		t.Error("a body that is not JSON gave no error")
	}
}
