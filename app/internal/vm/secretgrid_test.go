// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"

	"github.com/stretchr/testify/assert"

	flowi "github.com/githugt/flowi/lib"
)

func TestSecretGrid_Given_secrets_of_two_environments_When_lined_up_Then_a_gap_is_nil(t *testing.T) {
	// Before: n/a. The screen listed one environment after another, so a secret missing in one was hard to see.
	envs, rows := SecretGrid([]flowi.SecretInfo{{Environment: "local", Name: "password", Set: true}, {Environment: "staging", Name: "password"}, {Environment: "staging", Name: "api_key", Set: true}})

	assert.Equal(t, []string{"local", "staging"}, envs)
	assert.Equal(t, []string{"password", "api_key"}, []string{rows[0].Name, rows[1].Name})
	assert.True(t, rows[0].Cells[0].Set)
	assert.False(t, rows[0].Cells[1].Set)
	assert.Nil(t, rows[1].Cells[0])
}

func TestEnvColourName_Given_names_with_and_without_a_chosen_colour_Then_production_is_red(t *testing.T) {
	// Before: n/a. An environment with no colour of its own was drawn like any other.
	for name, want := range map[string]string{"production": "red", "payments-staging": "blue", "local": "green", "qa": "purple", "blue-team": "gray"} {
		assert.Equal(t, want, EnvColourName(name, ""), name)
	}
	assert.Equal(t, "orange", EnvColourName("production", "orange"))
}
