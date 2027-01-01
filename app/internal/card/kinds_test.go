// SPDX-License-Identifier: AGPL-3.0-or-later

package card_test

import (
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/card"
)

// Before: no test drew the cards of these kinds.
func TestSummarize_Given_try_compare_approve_and_older_call_steps_Then_each_card_says_what_it_does(t *testing.T) {
	param := func(key, value string) model.Field { return model.Field{Key: key, Value: value} }
	catch, finally := model.Branch{ID: "catch"}, model.Branch{ID: "finally"}
	tests := []struct {
		name    string
		node    model.Node
		subline string
		badge   string
		row     string
	}{
		{name: "try alone", node: model.Node{Type: "try"}, subline: "if a step fails, catch it"},
		{name: "try catch", node: model.Node{Type: "try", Branches: []model.Branch{catch}}, subline: "catch a failure"},
		{name: "try finally", node: model.Node{Type: "try", Branches: []model.Branch{finally}}, subline: "always finish"},
		{name: "try both", node: model.Node{Type: "try", Branches: []model.Branch{catch, finally}}, subline: "catch a failure, then always finish"},
		{name: "compare", node: model.Node{Type: "compare", Params: []model.Field{param("a", "{{nodes.old.body}}"), param("b", "{{nodes.new.body}}")}}, subline: "two values", row: "{{nodes.old.body}} ↔ {{nodes.new.body}}"},
		{name: "approve", node: model.Node{Type: "approve", Params: []model.Field{param("message", "Ship it?")}}, subline: "waits for a person", row: "Ship it?"},
		{name: "webhook", node: model.Node{Type: "webhook", Params: []model.Field{param("url", "https://example.test/hook")}}, subline: "https://example.test/hook", badge: "POST"},
		{name: "digest to a file", node: model.Node{Type: "digest", Params: []model.Field{param("sink", "file")}}, subline: "File"},
		{name: "digest to a webhook", node: model.Node{Type: "digest", Params: []model.Field{param("sink", "webhook")}}, subline: "Webhook"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := card.Summarize(tt.node, card.Facts{})

			if got.Subline != tt.subline || got.Badge != tt.badge {
				t.Errorf("subline %q badge %q, want %q %q", got.Subline, got.Badge, tt.subline, tt.badge)
			}
			found := tt.row == ""
			for _, r := range got.Rows {
				found = found || r.Summary == tt.row
			}
			if !found {
				t.Errorf("rows %+v, want one saying %q", got.Rows, tt.row)
			}
		})
	}
}
