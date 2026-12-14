// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

func TestSecretProviders_should_come_from_the_personal_layer_only(t *testing.T) {
	w := demoWorkspace(t)
	if err := w.updateLayer(settings.LayerUser, func(s model.Settings) {
		s[secretProvidersKey] = []any{"op=op read", "vault@30s=vault kv get"}
	}); err != nil {
		t.Fatal(err)
	}
	// Before: nothing stopped a collection or the workspace file from carrying the key, and a key like it would have
	// let a cloned collection name the command to run.
	workspaceErr := w.Settings().Set(settings.LayerWorkspace, secretProvidersKey, "evil=sh -c id")
	_, blockDiags := settings.FromBlock(settings.Schema(), settings.LayerCollection, "collection.yaml", map[string]any{secretProvidersKey: []any{"evil=sh -c id"}})

	got := w.secretProviders()
	names, err := w.secretProviderNames()

	if workspaceErr == nil || len(blockDiags) != 1 {
		t.Errorf("a workspace or collection file was allowed to define a provider: %v %v", workspaceErr, blockDiags)
	}
	if !slices.Equal(got, []string{"op=op read", "vault@30s=vault kv get"}) {
		t.Errorf("got %v", got)
	}
	if err != nil || !slices.Equal(names, []string{"op", "vault"}) {
		t.Errorf("names %v %v", names, err)
	}
}

func TestSecrets_Given_a_secret_with_a_provider_Then_it_counts_as_set(t *testing.T) {
	w := demoWorkspace(t)
	envs := w.Environments().List()
	e := envs[0]
	e.Vars = append(slices.Clone(e.Vars), model.EnvVar{Name: "token", Secret: true, Provider: "op", Ref: "op://v/i/f"})
	if err := w.Environments().Save(e, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	got, err := w.Secrets().List()

	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got, func(s SecretInfo) bool { return s.Name == "token" })
	if i < 0 || !got[i].Set {
		t.Fatalf("got %+v", got)
	}
	again := w.Environments().List()[0]
	if j := slices.IndexFunc(again.Vars, func(v model.EnvVar) bool { return v.Name == "token" }); j < 0 || again.Vars[j].Provider != "op" || again.Vars[j].Ref != "op://v/i/f" {
		t.Errorf("the provider and reference were not saved: %+v", again.Vars)
	}
}
