// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: n/a (new). The sidebar must tell the selected environment from the rest and count what is unresolved in each.
func TestEnvironmentStates_Given_an_unset_secret_and_a_missing_base_When_listed_Then_each_is_an_issue_and_one_is_active(t *testing.T) {
	envs := []model.Environment{
		{Meta: model.Meta{Name: "local"}, File: "/e/local.yaml"},
		{Meta: model.Meta{Name: "staging"}, File: "/e/staging.yaml", Extends: "gone", Vars: []model.EnvVar{{Name: "token", Secret: true}, {Name: "key", Secret: true}}},
	}
	infos := []flowi.SecretInfo{{Environment: "staging", Name: "key", Set: true}}

	got := vm.EnvironmentStates(envs, infos, "local", true, nil)

	if !got[0].Active || got[1].Active || len(got[0].Issues) != 0 {
		t.Fatalf("local: %+v", got[0])
	}
	if len(got[1].Issues) != 2 || got[1].Issues[0].Hint == "" {
		t.Fatalf("staging: %+v", got[1])
	}
}

func TestEnvironmentStates_Given_secrets_that_could_not_be_read_When_listed_Then_they_are_not_judged(t *testing.T) {
	envs := []model.Environment{{Meta: model.Meta{Name: "a"}, File: "/e/a.yaml", Vars: []model.EnvVar{{Name: "t", Secret: true}}}}

	got := vm.EnvironmentStates(envs, nil, "", false, nil)

	if len(got[0].Issues) != 0 {
		t.Fatalf("%+v", got[0])
	}
}

// Before: "N unresolved" counted secrets without a value and a broken base, not a variable that requests use and no
// environment defines.
func TestEnvironmentStates_Given_names_requests_use_When_an_environment_lacks_some_Then_it_says_which_and_a_base_counts(t *testing.T) {
	envs := []model.Environment{
		{Meta: model.Meta{Name: "base"}, File: "/e/base.yaml", Vars: []model.EnvVar{{Name: "host"}}},
		{Meta: model.Meta{Name: "dev"}, File: "/e/dev.yaml", Extends: "base", Vars: []model.EnvVar{{Name: "port"}, {Name: "key", Secret: true}}},
		{Meta: model.Meta{Name: "bare"}, File: "/e/bare.yaml"},
	}
	used := []vm.CollectionNames{{Collection: "api", Names: []string{"env.host", "env.port", "secret.key"}}}

	got := vm.EnvironmentStates(envs, nil, "", false, used)

	if len(got[1].Issues) != 0 {
		t.Fatalf("dev defines its own and its base's names: %+v", got[1])
	}
	if len(got[0].Issues) != 1 || got[0].Issues[0].Brief != "Requests and flows use env.port, secret.key, which it does not define." {
		t.Fatalf("base: %+v", got[0])
	}
	if len(got[2].Issues) != 1 || got[2].Issues[0].Hint == "" {
		t.Fatalf("bare: %+v", got[2])
	}
}

func TestEnvironmentStates_Given_many_missing_names_Then_the_issue_names_four_and_counts_the_rest(t *testing.T) {
	envs := []model.Environment{{Meta: model.Meta{Name: "bare"}, File: "/e/bare.yaml"}}

	got := vm.EnvironmentStates(envs, nil, "", false, []vm.CollectionNames{{Collection: "api", Names: []string{"env.a", "env.b", "env.c", "env.d", "env.e", "env.f"}}})

	want := "Requests and flows use 6 names it does not define: env.a, env.b, env.c, env.d and 2 more."
	if len(got[0].Issues) != 1 || got[0].Issues[0].Brief != want {
		t.Fatalf("%+v", got[0].Issues)
	}
}

// Before: the billing environment lacked the library API's names, and the count said 1 where the tab listed more.
func TestEnvironmentStates_Given_two_APIs_When_an_environment_is_for_one_Then_only_its_names_are_asked_for(t *testing.T) {
	envs := []model.Environment{{Meta: model.Meta{Name: "billing"}, File: "/e/billing.yaml", Vars: []model.EnvVar{{Name: "base_url"}, {Name: "bill", Secret: true}}}}
	used := []vm.CollectionNames{
		{Collection: "Billing", Names: []string{"env.base_url", "secret.bill", "env.account", "env.region"}},
		{Collection: "Library", Names: []string{"env.base_url", "secret.library_key"}},
	}

	got := vm.EnvironmentStates(envs, nil, "", false, used)[0]

	if !slices.Equal(got.For, []string{"Billing"}) || got.Count != 2 || len(got.Issues) != 1 || got.Issues[0].Brief != "Requests and flows use env.account, env.region, which it does not define." {
		t.Fatalf("%+v", got)
	}
}
