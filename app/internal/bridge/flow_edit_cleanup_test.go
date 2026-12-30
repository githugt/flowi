// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestSetCallPairs_Given_clean_up_values_that_are_not_text_When_a_row_is_added_Then_they_stay_as_they_were(t *testing.T) {
	// Before: n/a. The rows show a number or a mapping as text; writing that back would change what is sent.
	filter := []model.Field{{Key: "state", Value: "open"}}
	n := model.Node{ID: "undo", Type: "cleanup", Params: []model.Field{{Key: "with", Value: []model.Field{{Key: "count", Value: int64(7)}, {Key: "filter", Value: filter}, {Key: "kind", Value: int64(1)}}}}}

	setCallPairs(&n, "with", []model.KeyValue{{Key: "count", Value: "7"}, {Key: "filter", Value: fmt.Sprint(filter)}, {Key: "kind", Value: "2"}, {Key: "id", Value: "a"}})

	want := []model.Field{{Key: "count", Value: int64(7)}, {Key: "filter", Value: filter}, {Key: "kind", Value: "2"}, {Key: "id", Value: "a"}}
	if got := n.Params[0].Value; !reflect.DeepEqual(got, want) {
		t.Errorf("with %#v", got)
	}
}
