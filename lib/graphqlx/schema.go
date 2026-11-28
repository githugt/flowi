// SPDX-License-Identifier: Apache-2.0

package graphqlx

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// IntrospectionQuery asks a server for its schema: every type with its fields, their arguments and enum values. It
// leaves out deprecation detail, which a query box does not complete.
const IntrospectionQuery = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    directives { name description args { name description type { ...TypeRef } } }
    types {
      kind name description
      fields(includeDeprecated: true) { name description args { name description type { ...TypeRef } } type { ...TypeRef } }
      inputFields { name description type { ...TypeRef } }
      enumValues(includeDeprecated: true) { name description }
    }
  }
}
fragment TypeRef on __Type { kind name ofType { kind name ofType { kind name ofType { kind name ofType { kind name } } } } }`

// maxDescription cuts a description to what a completion list can show.
const maxDescription = 160

// Schema is what a server's introspection said about its types, kept to what completing a query needs.
type Schema struct {
	// Query, Mutation and Subscription name the root type of each kind of operation; "" when the server has none.
	Query, Mutation, Subscription string
	// Types is every named type, by name; the ones whose name starts with "__" are the introspection types.
	Types map[string]Type
	// Directives are the directives the server knows, built in ones included, in the server's order.
	Directives []Directive
}

// Directive is a directive of a schema: @include, @skip and the server's own.
type Directive struct {
	Name        string
	Description string
	Args        []Arg
}

// Type is a named type of a schema.
type Type struct {
	Kind        string // OBJECT, INTERFACE, UNION, ENUM, INPUT_OBJECT, SCALAR
	Description string
	// Fields are the fields of an object or an interface, in the server's order; for an input object, its input fields.
	Fields []Field
	// Values are the values of an enum.
	Values []Value
}

// Field is a field of an object or an input object.
type Field struct {
	Name        string
	Description string
	// Type is the named type the field gives, with its lists and non-nulls wrapped round it: "[Order!]!".
	Type string
	// Of is that named type alone ("Order"), which the fields chosen inside it belong to.
	Of   string
	Args []Arg
}

// Arg is an argument of a field.
type Arg struct {
	Name        string
	Description string
	Type        string
}

// Value is a value of an enum.
type Value struct {
	Name        string
	Description string
}

// Root is the name of the root type of an operation of kind k, "" when the server has none.
func (s Schema) Root(k Kind) string {
	switch k {
	case Mutation:
		return s.Mutation
	case Subscription:
		return s.Subscription
	default:
		return s.Query
	}
}

// TypeNames lists the names of the types a query can mention (the introspection types left out), sorted.
func (s Schema) TypeNames() []string {
	var out []string
	for n := range s.Types {
		if !strings.HasPrefix(n, "__") {
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// ParseIntrospection reads the answer of a server to IntrospectionQuery: the decoded JSON body of the response. A
// body that carries errors instead of data says what the server said; one that is not an introspection answer says so.
func ParseIntrospection(body any) (Schema, error) {
	root, ok := body.(map[string]any)
	if !ok {
		return Schema{}, errors.New("the server did not answer with a JSON object")
	}
	data, _ := root["data"].(map[string]any)
	sch, _ := data["__schema"].(map[string]any)
	if sch == nil {
		if msgs, has := errorMessages(root); has {
			return Schema{}, fmt.Errorf("the server refused the introspection query: %s", strings.Join(msgs, "; "))
		}
		return Schema{}, errors.New("the answer has no __schema: the server may have introspection turned off")
	}
	out := Schema{Query: nameOf(sch["queryType"]), Mutation: nameOf(sch["mutationType"]), Subscription: nameOf(sch["subscriptionType"]), Types: map[string]Type{}}
	for _, d := range array(sch["directives"]) {
		dir := Directive{Name: text(d["name"]), Description: cut(text(d["description"]))}
		for _, a := range array(d["args"]) {
			t, _ := typeText(a["type"])
			dir.Args = append(dir.Args, Arg{Name: text(a["name"]), Description: cut(text(a["description"])), Type: t})
		}
		out.Directives = append(out.Directives, dir)
	}
	list, _ := sch["types"].([]any)
	for _, raw := range list {
		m, _ := raw.(map[string]any)
		name, _ := m["name"].(string)
		if name == "" {
			continue
		}
		t := Type{Kind: text(m["kind"]), Description: cut(text(m["description"]))}
		for _, f := range array(m["fields"]) {
			t.Fields = append(t.Fields, fieldOf(f))
		}
		for _, f := range array(m["inputFields"]) {
			t.Fields = append(t.Fields, fieldOf(f))
		}
		for _, v := range array(m["enumValues"]) {
			t.Values = append(t.Values, Value{Name: text(v["name"]), Description: cut(text(v["description"]))})
		}
		out.Types[name] = t
	}
	if len(out.Types) == 0 {
		return Schema{}, errors.New("the answer lists no types")
	}
	return out, nil
}

func fieldOf(m map[string]any) Field {
	f := Field{Name: text(m["name"]), Description: cut(text(m["description"]))}
	f.Type, f.Of = typeText(m["type"])
	for _, a := range array(m["args"]) {
		t, _ := typeText(a["type"])
		f.Args = append(f.Args, Arg{Name: text(a["name"]), Description: cut(text(a["description"])), Type: t})
	}
	return f
}

// typeText writes a type reference as GraphQL does, "[Order!]!", and gives the named type at its core.
func typeText(v any) (written, named string) {
	m, _ := v.(map[string]any)
	if m == nil {
		return "", ""
	}
	switch text(m["kind"]) {
	case "NON_NULL":
		w, n := typeText(m["ofType"])
		return w + "!", n
	case "LIST":
		w, n := typeText(m["ofType"])
		return "[" + w + "]", n
	}
	n := text(m["name"])
	return n, n
}

func nameOf(v any) string {
	m, _ := v.(map[string]any)
	return text(m["name"])
}

func text(v any) string {
	s, _ := v.(string)
	return s
}

func array(v any) []map[string]any {
	list, _ := v.([]any)
	out := make([]map[string]any, 0, len(list))
	for _, e := range list {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func cut(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxDescription {
		return string(r[:maxDescription-1]) + "…"
	}
	return s
}

func errorMessages(root map[string]any) ([]string, bool) {
	list, _ := root["errors"].([]any)
	var out []string
	for _, e := range list {
		if m, ok := e.(map[string]any); ok && text(m["message"]) != "" {
			out = append(out, text(m["message"]))
		}
	}
	return out, len(out) > 0
}
