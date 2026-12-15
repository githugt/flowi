// SPDX-License-Identifier: Apache-2.0

package vault

import (
	"errors"
	"testing"
)

func TestCheckEnvName_should_refuse_the_name_flowi_serve_uses(t *testing.T) {
	// Before: an environment "serve" read FLOWI_SECRET_SERVE_TRIGGER_TOKEN and _VALKEY_PASSWORD as its own secrets.
	for _, name := range []string{"serve", "Serve", " serve "} {
		if err := CheckEnvName(name); !errors.Is(err, ErrReservedEnv) {
			t.Errorf("%q: got %v", name, err)
		}
	}
	for _, name := range []string{"prod", "server", "serve-eu", ""} {
		if err := CheckEnvName(name); err != nil {
			t.Errorf("%q: refused: %v", name, err)
		}
	}
}

func TestOverrideCollisions_should_find_pairs_that_share_a_variable_and_keep_the_format(t *testing.T) {
	// Before: env prod_db / secret password and env prod / secret db_password silently read the same variable.
	refs := []SecretRef{
		{"prod", "db_password"}, {"prod_db", "password"}, {"prod", "db_password"}, {"staging", "api_key"},
	}

	got := OverrideCollisions(refs)

	if len(got) != 1 || got[0].Variable != "FLOWI_SECRET_PROD_DB_PASSWORD" ||
		got[0].A != (SecretRef{"prod", "db_password"}) || got[0].B != (SecretRef{"prod_db", "password"}) {
		t.Fatalf("collisions %+v", got)
	}
	if got := OverrideName("prod_db", "password"); got != "FLOWI_SECRET_PROD_DB_PASSWORD" {
		t.Errorf("the variable format changed: %s", got)
	}
	if len(OverrideCollisions(refs[3:])) != 0 {
		t.Error("a single secret collides with nothing")
	}
}

func TestCollectionOverridden_Given_an_environment_named_serve_Then_it_reads_no_override(t *testing.T) {
	// Before: a collection environment "serve" with a secret "trigger_token" read FLOWI_SECRET_SERVE_TRIGGER_TOKEN,
	// flowi serve's own trigger token.
	environ := []string{"FLOWI_SECRET_SERVE_TRIGGER_TOKEN=server-token", "FLOWI_SECRET_DEV_TOKEN=dev-token"}

	if v, ok := CollectionOverridden(environ, "serve", "trigger_token"); ok {
		t.Errorf("serve: got %q, want no override", v)
	}
	if v, ok := CollectionOverridden(environ, "dev", "token"); !ok || v != "dev-token" {
		t.Errorf("dev: got %q %v", v, ok)
	}
	if v, ok := Overridden(environ, "serve", "trigger_token"); !ok || v != "server-token" {
		t.Errorf("flowi serve's own lookup: got %q %v", v, ok)
	}
}
