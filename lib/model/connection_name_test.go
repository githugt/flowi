// SPDX-License-Identifier: Apache-2.0

package model_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: a connection could not be called after its host ("webhook.site") or by two words.
func TestConnectionProblem_Given_a_name_with_dots_or_spaces_Then_it_is_accepted_and_given_one_that_starts_or_ends_badly_refused(t *testing.T) {
	for name, ok := range map[string]bool{
		"webhook.site": true, "Shop API": true, "a": true, "db_1-eu.": true,
		"": false, " shop": false, "shop ": false, ".shop": false, "shop/eu": false, "shop: eu": false,
	} {
		problem := model.Connection{Name: name, URL: "https://a.example"}.Problem()

		if (problem == "") != ok {
			t.Errorf("%q: %q", name, problem)
		}
	}
}
