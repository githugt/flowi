// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"

	"github.com/githugt/flowi/lib/graphqlx"
)

// GraphQLSchemaView is a server's schema as the query box completes from it.
type GraphQLSchemaView struct {
	Query        string                 `json:"query"`
	Mutation     string                 `json:"mutation"`
	Subscription string                 `json:"subscription"`
	Types        map[string]GQLTypeView `json:"types"`
	Directives   []GQLDirective         `json:"directives"`
}

// GQLDirective is a directive the server knows.
type GQLDirective struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Args        []GQLArg `json:"args"`
}

// GQLTypeView is a type of the schema.
type GQLTypeView struct {
	Kind        string        `json:"kind"`
	Description string        `json:"description,omitempty"`
	Fields      []GQLField    `json:"fields"`
	Values      []GQLEnumItem `json:"values"`
}

// GQLField is a field of an object, or an input field of an input object.
type GQLField struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"` // as written: [Order!]!
	Of          string   `json:"of"`   // the named type at its core: Order
	Args        []GQLArg `json:"args"`
}

// GQLArg is an argument of a field.
type GQLArg struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Type        string `json:"type"`
}

// GQLEnumItem is a value of an enum.
type GQLEnumItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// IntrospectGraphQL asks the server of the GraphQL request for its schema, with the request's address,
// authentication and environment, so the query box can complete type, field and argument names. Nothing is saved
// or recorded. It waits for the server, so it must not run inside the actor.
func (s *RequestService) IntrospectGraphQL(node string) (GraphQLSchemaView, error) {
	type result struct {
		schema graphqlx.Schema
		err    error
	}
	w := s.app.watch()
	done := make(chan result, 1)
	asked := false
	s.with(node, func(o *openRequest) {
		if !o.req.IsGraphQL() {
			return
		}
		asked = true
		s.app.send.Introspect(o.req, func(sc graphqlx.Schema, err error) { done <- result{sc, err} })
	})
	if !asked {
		return GraphQLSchemaView{}, errors.New("only a GraphQL request has a schema to ask for")
	}
	r, werr := await(w, done)
	if werr != nil {
		return GraphQLSchemaView{}, werr
	}
	if r.err != nil {
		return GraphQLSchemaView{}, r.err
	}
	return schemaViewOf(r.schema), nil
}

func schemaViewOf(s graphqlx.Schema) GraphQLSchemaView {
	v := GraphQLSchemaView{Query: s.Query, Mutation: s.Mutation, Subscription: s.Subscription, Types: map[string]GQLTypeView{}, Directives: []GQLDirective{}}
	for _, d := range s.Directives {
		dv := GQLDirective{Name: d.Name, Description: d.Description, Args: []GQLArg{}}
		for _, a := range d.Args {
			dv.Args = append(dv.Args, GQLArg{Name: a.Name, Description: a.Description, Type: a.Type})
		}
		v.Directives = append(v.Directives, dv)
	}
	for name, t := range s.Types {
		tv := GQLTypeView{Kind: t.Kind, Description: t.Description, Fields: []GQLField{}, Values: []GQLEnumItem{}}
		for _, f := range t.Fields {
			fv := GQLField{Name: f.Name, Description: f.Description, Type: f.Type, Of: f.Of, Args: []GQLArg{}}
			for _, a := range f.Args {
				fv.Args = append(fv.Args, GQLArg{Name: a.Name, Description: a.Description, Type: a.Type})
			}
			tv.Fields = append(tv.Fields, fv)
		}
		for _, e := range t.Values {
			tv.Values = append(tv.Values, GQLEnumItem{Name: e.Name, Description: e.Description})
		}
		v.Types[name] = tv
	}
	return v
}
