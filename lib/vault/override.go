// SPDX-License-Identifier: Apache-2.0

package vault

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const (
	envVaultKey     = "FLOWI_VAULT_KEY"
	envSecretPrefix = "FLOWI_SECRET_"
)

// OverrideName is the environment variable that overrides a secret:
// FLOWI_SECRET_<ENV>_<NAME>, upper-cased, with every character that is
// not a letter or digit replaced by "_".
func OverrideName(envName, name string) string {
	return envSecretPrefix + envSafe(envName) + "_" + envSafe(name)
}

func envSafe(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			return r
		}
		return '_'
	}, s)
}

// lookup finds key in environ ("K=V" entries); the last entry wins, as in
// a process environment.
func lookup(environ []string, key string) string {
	value := ""
	for _, kv := range environ {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			value = v
		}
	}
	return value
}

// Overridden returns the FLOWI_SECRET_<ENV>_<NAME> value for a secret.
// An empty value counts as unset, as for every FLOWI_ variable.
func Overridden(environ []string, envName, name string) (string, bool) {
	prefix := OverrideName(envName, name) + "="
	for i := len(environ) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(environ[i], prefix); ok {
			return v, v != ""
		}
	}
	return "", false
}

// ReservedEnv is the environment name Flowi itself uses for the secrets of `flowi serve` (the trigger token and the
// Valkey password): FLOWI_SECRET_SERVE_TRIGGER_TOKEN and FLOWI_SECRET_SERVE_VALKEY_PASSWORD. Before: a collection
// environment named "serve" with a secret "trigger_token" read the same variables, so a cloned collection could
// use the server's own credentials as its secrets and send them out.
const ReservedEnv = "serve"

// ErrReservedEnv is returned for a collection environment whose override variables belong to Flowi.
var ErrReservedEnv = errors.New("the environment name \"serve\" is reserved for flowi serve: rename the environment")

// CheckEnvName refuses an environment name of a collection whose override variables (FLOWI_SECRET_SERVE_…) belong
// to Flowi. The comparison is on the variable's spelling, so "Serve" and "serve " are refused as well. Flowi's own
// lookups of the serve secrets use Overridden directly and do not go through it.
func CheckEnvName(envName string) error {
	if envSafe(strings.TrimSpace(envName)) == envSafe(ReservedEnv) {
		return ErrReservedEnv
	}
	return nil
}

// CollectionOverridden is Overridden for a secret of a collection environment: an environment named like
// ReservedEnv has no overrides, so it can never read the variables of flowi serve's own secrets.
func CollectionOverridden(environ []string, envName, name string) (string, bool) {
	if CheckEnvName(envName) != nil {
		return "", false
	}
	return Overridden(environ, envName, name)
}

// SecretRef names one secret of one environment, as the override variable is built from it.
type SecretRef struct{ Env, Name string }

// OverrideCollision is two secrets that share one override variable, so setting it would set both.
type OverrideCollision struct {
	Variable string
	A, B     SecretRef
}

func (c OverrideCollision) Error() string {
	return fmt.Sprintf("the secrets %s/%s and %s/%s both read %s: rename one of the environments or secrets so the variable tells them apart",
		c.A.Env, c.A.Name, c.B.Env, c.B.Name, c.Variable)
}

// OverrideCollisions finds the secrets of different (environment, name) pairs whose override variable is the same:
// environment "prod_db" with secret "password" and environment "prod" with secret "db_password" are both
// FLOWI_SECRET_PROD_DB_PASSWORD. The variable format is unchanged (it is how containers already set secrets), so
// the collision is reported instead; the result is ordered by variable.
func OverrideCollisions(refs []SecretRef) []OverrideCollision {
	first := map[string]SecretRef{}
	var out []OverrideCollision
	for _, r := range refs {
		variable := OverrideName(r.Env, r.Name)
		prior, seen := first[variable]
		switch {
		case !seen:
			first[variable] = r
		case prior != r:
			out = append(out, OverrideCollision{Variable: variable, A: prior, B: r})
		}
	}
	slices.SortFunc(out, func(a, b OverrideCollision) int { return strings.Compare(a.Variable, b.Variable) })
	return out
}
