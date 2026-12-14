// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
)

func linkRequest(id, path, method, url string) model.Request {
	return model.Request{Meta: model.Meta{ID: model.ID(id)}, Path: path, File: path + ".req.yaml", Versions: []model.RequestVersion{{Label: "1", Method: method, URL: url}}}
}

// Before: the view of the links carried the chain builder's own fields next to the facts, so the analysis could not
// leave the bridge. The analysis keeps them; the page gets the same JSON shape as ever.
func TestPageLinksOf_Given_links_with_the_builders_fields_When_mapped_Then_the_page_gets_the_facts_and_never_nil_lists(t *testing.T) {
	// Arrange
	src := analysis.LinkSource{From: "orders/create", Node: "n1", Field: "$.id", Type: "string", Status: analysis.LinkWired, Band: "strong", Reasons: []string{"a flow feeds it from here"}, Flows: []string{"checkout"}, How: analysis.HowMake}
	in := analysis.Links{
		Inputs: []analysis.LinkInput{{Request: "orders/get", Node: "n2", Name: "orderId", Where: []string{"url"}, State: analysis.InputWired,
			Candidates: []analysis.LinkSource{src}, Typed: &analysis.TypedInput{Literal: "ord_1"}, Unseen: []string{"orders/list"}}},
		Stale: []analysis.LinkStale{{Request: "a", Input: "b", From: "c", Field: "$.d", Rejected: true, Why: "gone"}},
	}

	// Act
	got := pageLinksOf(in)

	// Assert
	want := PageLinkSource{From: "orders/create", Node: "n1", Field: "$.id", Type: "string", Status: "wired", Band: "strong", Reasons: []string{"a flow feeds it from here"}, Flows: []string{"checkout"}}
	if len(got.Inputs) != 1 || got.Inputs[0].Name != "orderId" || got.Inputs[0].State != "wired" || len(got.Inputs[0].Candidates) != 1 || !samePageSource(got.Inputs[0].Candidates[0], want) {
		t.Fatalf("inputs = %+v", got.Inputs)
	}
	if got.Inputs[0].Rejected == nil || len(got.Inputs[0].Rejected) != 0 {
		t.Errorf("rejected = %#v, want an empty list", got.Inputs[0].Rejected)
	}
	if len(got.Stale) != 1 || got.Stale[0] != (PageLinkStale{Request: "a", Input: "b", From: "c", Field: "$.d", Rejected: true, Why: "gone"}) {
		t.Errorf("stale = %+v", got.Stale)
	}
	if empty := pageLinksOf(analysis.Links{}); empty.Inputs == nil || empty.Stale == nil {
		t.Errorf("an empty answer must hold empty lists, got %#v", empty)
	}
}

func samePageSource(a, b PageLinkSource) bool {
	return a.From == b.From && a.Node == b.Node && a.Field == b.Field && a.Type == b.Type && a.Status == b.Status && a.Band == b.Band &&
		slices.Equal(a.Reasons, b.Reasons) && slices.Equal(a.Flows, b.Flows)
}

func TestLinkDecisionsOf_Given_decisions_When_mapped_Then_each_keeps_its_fields_in_order(t *testing.T) {
	// Arrange
	in := []flowi.LinkDecision{{Request: "a", Input: "i", From: "b", Field: "$.x"}, {Request: "c", Input: "j", From: "d", Field: "$.y", Rejected: true}}

	// Act
	got := linkDecisionsOf(in)

	// Assert
	if len(got) != 2 || got[0] != (analysis.LinkDecision{Request: "a", Input: "i", From: "b", Field: "$.x"}) || !got[1].Rejected || got[1].From != "d" {
		t.Fatalf("decisions = %+v", got)
	}
}
