// SPDX-License-Identifier: Apache-2.0

package model

import (
	"slices"
	"testing"
)

func TestWalk_should_yield_parents_before_children_in_children_order(t *testing.T) {
	list := []Node{
		{ID: "a", Body: []Node{{ID: "a1"}, {ID: "a2", Then: []Node{{ID: "a2t"}}, Else: []Node{{ID: "a2e"}}}}},
		{ID: "b", Branches: []Branch{{Nodes: []Node{{ID: "b1"}}}}},
	}

	var got []string
	for n := range Walk(list) {
		got = append(got, n.ID)
	}

	if want := []string{"a", "a1", "a2", "a2t", "a2e", "b", "b1"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestWalk_should_stop_when_the_loop_breaks(t *testing.T) {
	list := []Node{{ID: "a", Body: []Node{{ID: "a1"}, {ID: "a2"}}}, {ID: "b"}}

	var got []string
	for n := range Walk(list) {
		got = append(got, n.ID)
		if n.ID == "a1" {
			break
		}
	}

	if want := []string{"a", "a1"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
