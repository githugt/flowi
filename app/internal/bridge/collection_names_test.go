// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

func namesFixture() (model.Collection, []flowi.VariableRead, []model.Environment) {
	c := model.Collection{Manifest: model.Manifest{Variables: []model.KeyValue{
		{Key: "region", Value: "eu", Description: "where it runs"},
		{Key: "spare", Value: "x"},
	}}}
	reads := []flowi.VariableRead{
		{Namespace: "collection_var", Name: "region", Kind: "request", Owner: "orders/list"},
		{Namespace: "collection_var", Name: "typo", Kind: "request", Owner: "orders/list"},
		{Namespace: "env", Name: "base_url", Kind: "request", Owner: "orders/list"},
		{Namespace: "env", Name: "base_url", Kind: "flow", Owner: "nightly"},
		{Namespace: "env", Name: "retries", Kind: "flow", Owner: "nightly", Guarded: true},
		{Namespace: "env", Name: "token_url", Kind: "auth", Owner: "partner"},
		{Namespace: "secret", Name: "api_key", Kind: "request", Owner: "orders/list"},
		{Namespace: "secret", Name: "inherited", Kind: "request", Owner: "orders/list"},
	}
	envs := []model.Environment{
		{Meta: model.Meta{Name: "base"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://base"}, {Name: "region", Value: "us"}, {Name: "inherited", Secret: true}}},
		{Meta: model.Meta{Name: "staging"}, Extends: "base", Vars: []model.EnvVar{{Name: "base_url", Value: "https://staging"}, {Name: "api_key", Secret: true}}},
		{Meta: model.Meta{Name: "prod"}, Vars: []model.EnvVar{{Name: "region", Value: "ap"}}},
	}
	return c, reads, envs
}

func nameNamed(t *testing.T, got PageVariables, ns, name string) PageName {
	t.Helper()
	for _, n := range got.Names {
		if n.Namespace == ns && n.Name == name {
			return n
		}
	}
	t.Fatalf("no %s.%s in %+v", ns, name, got.Names)
	return PageName{}
}

// Before: Setup listed the variables and the environments apart, and never said which value a send would read.
func TestVariableTableOf_Given_an_environment_Then_each_name_shows_the_value_it_comes_to_and_where_from(t *testing.T) {
	c, reads, envs := namesFixture()

	got := variableTableOf(c, reads, envs, "staging")

	if n := nameNamed(t, got, "env", "base_url"); n.Value != "https://staging" || n.Source != "staging" || n.State != nameOK || len(n.Uses) != 2 {
		t.Errorf("base_url %+v", n)
	}
	if n := nameNamed(t, got, "collection_var", "region"); n.Value != "us" || n.Source != "base" || len(n.Overrides) != 2 {
		t.Errorf("region comes from the environment it extends: %+v", n)
	}
	if n := nameNamed(t, got, "secret", "api_key"); !n.Secret || n.Value != "" || n.Source != "staging" || n.State != nameOK {
		t.Errorf("api_key %+v", n)
	}
}

func TestVariableTableOf_should_flag_what_is_read_and_not_defined_and_what_is_defined_and_not_read(t *testing.T) {
	c, reads, envs := namesFixture()

	got := variableTableOf(c, reads, envs, "staging")

	if n := nameNamed(t, got, "env", "token_url"); n.State != nameUndefined || n.Note == "" {
		t.Errorf("token_url %+v", n)
	}
	if n := nameNamed(t, got, "env", "retries"); n.State != nameOK || n.Note == "" {
		t.Errorf("a name only read with a default is not an error: %+v", n)
	}
	if n := nameNamed(t, got, "collection_var", "typo"); n.State != nameUndefined {
		t.Errorf("a collection variable the collection does not declare: %+v", n)
	}
	if n := nameNamed(t, got, "collection_var", "spare"); n.State != nameUnused {
		t.Errorf("spare %+v", n)
	}
	if n := nameNamed(t, got, "secret", "inherited"); n.State != nameUndefined {
		t.Errorf("a secret is not inherited from the environment it extends: %+v", n)
	}
}

func TestVariableTableOf_Given_no_environment_Then_a_missing_value_is_not_called_an_error(t *testing.T) {
	c, reads, envs := namesFixture()

	got := variableTableOf(c, reads, envs, "")

	if n := nameNamed(t, got, "env", "base_url"); n.State != nameNoEnv || n.Value != "" {
		t.Errorf("base_url %+v", n)
	}
	if n := nameNamed(t, got, "collection_var", "region"); n.Value != "eu" || n.Source != "the collection" {
		t.Errorf("a collection variable has its own value with no environment: %+v", n)
	}
}

func TestVariableTableOf_Given_an_unknown_environment_Then_it_says_so(t *testing.T) {
	c, reads, envs := namesFixture()

	got := variableTableOf(c, reads, envs, "gone")

	if n := nameNamed(t, got, "env", "base_url"); n.State != nameUndefined || n.Note == "" {
		t.Errorf("base_url %+v", n)
	}
}

// Before: nothing said what a secret does to a variable of the same name. The engine keeps secrets apart from the
// values, so such a secret leaves the collection's own value in place.
func TestVariableTableOf_Given_an_environment_secret_with_a_variables_name_Then_the_variable_keeps_its_value(t *testing.T) {
	c := model.Collection{Manifest: model.Manifest{Variables: []model.KeyValue{{Key: "region", Value: "eu"}}}}
	envs := []model.Environment{{Meta: model.Meta{Name: "prod"}, Vars: []model.EnvVar{{Name: "region", Secret: true}}}}

	got := variableTableOf(c, nil, envs, "prod")

	if n := nameNamed(t, got, "collection_var", "region"); n.Value != "eu" || n.Source != "the collection" || n.Secret {
		t.Errorf("region %+v", n)
	}
}
