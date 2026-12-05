// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// Before: a set value had no keep, so what a person chose in the card editor could not reach the file.
func TestValueRows_Given_a_value_that_is_kept_Then_the_choice_survives_the_round_trip(t *testing.T) {
	rows := []ValueRow{{Name: "example_id", From: "literal", Value: "7", Keep: model.KeepCollection}, {Name: "plain", From: "literal", Value: "x"}}

	values := valuesOf(rows)
	back := valueRowsOf(model.Node{Values: values})

	if values[0].Keep != model.KeepCollection || values[1].Keep != "" || back[0].Keep != model.KeepCollection || back[1].Keep != "" {
		t.Fatalf("values %+v, back %+v", values, back)
	}
}
