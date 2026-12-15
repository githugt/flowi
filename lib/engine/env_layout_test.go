// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestEnvironmentLayout_Given_a_chain_Then_each_variable_comes_from_the_environment_that_last_set_it(t *testing.T) {
	// Before: the Variables tab laid the environments over each other with its own loop, a copy of the engine's rule.
	envs := []model.Environment{
		{Meta: model.Meta{Name: "base"}, Vars: []model.EnvVar{{Name: "url", Value: "b"}, {Name: "key", Secret: true}, {Name: "n", Value: "1"}}},
		{Meta: model.Meta{Name: "stage"}, Extends: "base", Vars: []model.EnvVar{{Name: "url", Value: "s"}, {Name: "tok", Secret: true}}},
	}

	got, err := EnvironmentLayout(envs, "stage")

	if err != nil {
		t.Fatal(err)
	}
	if g := got["url"]; g.From != "stage" || g.Var.Value != "s" {
		t.Errorf("url: %+v", g)
	}
	if g := got["n"]; g.From != "base" {
		t.Errorf("n: %+v", g)
	}
	if g, ok := got["tok"]; !ok || !g.Var.Secret || g.From != "stage" {
		t.Errorf("tok: %+v", g)
	}
	if _, ok := got["key"]; ok {
		t.Error("a secret of an environment that is only extended must not count")
	}
	if _, err := EnvironmentLayout(envs, "gone"); err == nil {
		t.Error("an unknown environment gave no error")
	}
}
