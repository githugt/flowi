// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func param(key string, value any) model.Field { return model.Field{Key: key, Value: value} }

func TestDataLinks_should_link_the_reader_of_an_output_or_a_variable_to_its_maker(t *testing.T) {
	f := model.Flow{Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{}},
		{ID: "grab", Type: "set", Values: []model.SetValue{{Name: "token", Value: "{{nodes.login.body.token}}"}}},
		{ID: "shout", Type: "set", Values: []model.SetValue{{Name: "loud", Value: "{{upper(vars.token)}}"}}},
		{ID: "show", Type: "log", Params: []model.Field{param("value", "{{vars.loud}} and {{nodes.shout.loud}}")}},
	}}

	got := DataLinks(f)

	want := []DataLink{
		{From: "login", To: "grab", Via: "login.body.token"},
		{From: "grab", To: "shout", Via: "token"},
		{From: "shout", To: "show", Via: "loud"},
		{From: "shout", To: "show", Via: "shout.loud"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Behaviour: values a generated set value makes are fresh, not taken from another
// step, so they are not drawn as a link; what a generator reads still is.
func TestDataLinks_should_not_link_generated_values_but_link_what_a_generator_reads(t *testing.T) {
	f := model.Flow{Nodes: []model.Node{
		{ID: "login", Type: "request", Request: &model.RequestCall{}},
		{ID: "make", Type: "set", Values: []model.SetValue{{Name: "email", From: "generate", Value: "{{$email}}"}, {Name: "tag", From: "generate", Value: "{{nodes.login.status}}"}}},
		{ID: "use", Type: "log", Params: []model.Field{param("value", "{{vars.email}}")}},
	}}

	got := DataLinks(f)

	want := []DataLink{{From: "login", To: "make", Via: "login.status"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestDataLinks_should_find_readers_inside_containers_and_ignore_unknown_nodes(t *testing.T) {
	f := model.Flow{Nodes: []model.Node{
		{ID: "list", Type: "request", Request: &model.RequestCall{}},
		{ID: "each", Type: "batch", Params: []model.Field{param("over", "{{nodes.list.body.items}}")}, Body: []model.Node{
			{ID: "say", Type: "log", Params: []model.Field{param("value", "{{nodes.nobody.x}} {{item}}")}},
		}},
	}}

	got := DataLinks(f)

	want := []DataLink{{From: "list", To: "each", Via: "list.body.items"}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// Before: the label cut the path after two steps, so a value read from {{nodes.create.body.id}} was named "create.body".
func TestDataLinks_should_name_the_whole_path_that_is_read(t *testing.T) {
	f := model.Flow{Nodes: []model.Node{
		{ID: "create", Type: "request", Request: &model.RequestCall{}},
		{ID: "show", Type: "log", Params: []model.Field{param("value", "{{nodes.create.body.id}} {{nodes.create.headers.location}} {{nodes.create.body.items[0].sku}}")}},
	}}

	got := DataLinks(f)

	want := []DataLink{
		{From: "create", To: "show", Via: "create.body.id"},
		{From: "create", To: "show", Via: "create.headers.location"},
		{From: "create", To: "show", Via: "create.body.items[0].sku"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
