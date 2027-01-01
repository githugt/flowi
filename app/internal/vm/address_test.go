// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/githugt/flowi/lib/model"
)

func TestDialAddress_Given_addresses_of_several_protocols_When_read_Then_each_has_its_host_and_port(t *testing.T) {
	// Before: n/a. Nothing could say whether a named service answers.
	for raw, want := range map[string]string{
		"https://shop.test/v1":                  "shop.test:443",
		"postgres://me@localhost:5432/shop":     "localhost:5432",
		"postgres://me:pw-1234567@db.test/shop": "db.test:5432",
		"nats://one.test:4222,two.test:4222":    "one.test:4222",
		"redis://[::1]":                         "[::1]:6379",
		"broker.test:9092":                      "broker.test:9092",
		"amqps://guest@mq.test":                 "mq.test:5671",
	} {
		got, err := DialAddress(raw)
		assert.NoError(t, err, raw)
		assert.Equal(t, want, got, raw)
	}
}

func TestDialAddress_Given_nothing_to_try_When_read_Then_it_says_so(t *testing.T) {
	// Before: n/a.
	for _, raw := range []string{"", "{{env.base_url}}", "shop.test", "sqlite://data.db", "https://"} {
		_, err := DialAddress(raw)
		assert.Error(t, err, raw)
	}
}

func TestExpandEnv_Given_a_variable_and_a_secret_When_expanded_Then_only_the_variable_is_written_in(t *testing.T) {
	// Before: n/a. A secret must never be put into an address that is shown.
	got := ExpandEnv("{{env.base_url}}/x?k={{env.key}}", []model.EnvVar{{Name: "base_url", Value: "https://shop.test"}, {Name: "key", Value: "do-not-show", Secret: true}})

	assert.Equal(t, "https://shop.test/x?k={{env.key}}", got)
}

func TestSuggestConnectionName_Given_an_address_When_named_Then_the_host_tells_it(t *testing.T) {
	// Before: n/a. A name had to be thought of before the address was typed.
	for raw, want := range map[string]string{"https://api.billing.test": "billing", "postgres://localhost:5432/shop": "local-postgres", "nats://127.0.0.1": "local-nats", "{{env.base_url}}": "", "http": "http"} {
		assert.Equal(t, want, SuggestConnectionName(raw), raw)
	}
}
