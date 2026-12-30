// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestChainFlow_Given_cleanups_Then_each_follows_what_it_reads_and_the_run_removes_the_last_made_first(t *testing.T) {
	// Before: every cleanup was a request step after the last one.
	paths := []string{"shops/create", "rows/list", "orders/create", "orders/get", "orders/delete", "shops/delete"}
	var c model.Collection
	for _, p := range paths {
		c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: model.ID(p), Name: p}, Path: p})
	}
	reads := func(from string) []ChainInput {
		return []ChainInput{{Name: "id", Expr: "{{x}}", Chosen: ChainSource{Kind: chainFromStep, From: from}}}
	}
	chain := Chain{Each: "rows/list", eachList: "$.rows", Steps: []ChainStep{
		{ID: "shop", Request: "shops/create"},
		{ID: "list", Request: "rows/list"},
		{ID: "order", Request: "orders/create", Loop: true},
		{ID: "look", Request: "orders/get", Loop: true},
		{ID: "undo_order", Request: "orders/delete", Cleanup: true, Loop: true, Undoes: "order", Inputs: reads("orders/create")},
		{ID: "undo_shop", Request: "shops/delete", Cleanup: true, Undoes: "shop", Inputs: reads("shops/create")},
	}}

	written := chainFlow(c, chain, "x")
	tried := buildChain(c, chain, "x", false)

	ids := func(nodes []model.Node) []string {
		out := make([]string, len(nodes))
		for i, n := range nodes {
			out[i] = n.ID + ":" + string(n.Type)
		}
		return out
	}
	if got := ids(written.Nodes); !slices.Equal(got, []string{"shop:request", "undo_shop:cleanup", "list:request", "each_row:batch"}) {
		t.Fatalf("written %v", got)
	}
	if got := ids(written.Nodes[3].Body); !slices.Equal(got, []string{"order:request", "undo_order:cleanup", "look:request"}) {
		t.Fatalf("in the loop %v", got)
	}
	if got := ids(tried.Nodes); !slices.Equal(got, []string{"shop:request", "list:request", "undo_shop:request", "each_row:batch"}) {
		t.Errorf("tried %v", got)
	}

	// Two removals that can only be registered after the same step: registered the other way round, sent in chain order.
	both := Chain{Steps: []ChainStep{
		{ID: "a", Request: "shops/create"},
		{ID: "b", Request: "orders/create"},
		{ID: "undo_b", Request: "orders/delete", Cleanup: true, Undoes: "b"},
		{ID: "undo_a", Request: "shops/delete", Cleanup: true, Undoes: "a", Inputs: reads("orders/create")},
	}}
	if got := ids(chainFlow(c, both, "x").Nodes); !slices.Equal(got, []string{"a:request", "b:request", "undo_a:cleanup", "undo_b:cleanup"}) {
		t.Errorf("one anchor %v", got)
	}
}
