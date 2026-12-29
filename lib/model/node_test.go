// SPDX-License-Identifier: Apache-2.0

package model

import (
	"slices"
	"testing"
)

func TestNode_Children_should_return_only_non_empty_child_lists(t *testing.T) {
	a, b, c := Node{ID: "a"}, Node{ID: "b"}, Node{ID: "c"}
	n := Node{
		Body:     []Node{a},
		Branches: []Branch{{ID: "x", Nodes: []Node{b}}, {ID: "empty"}},
		Then:     []Node{c},
		Cases:    []Case{{When: "true"}},
	}

	got := n.Children()

	if len(got) != 3 {
		t.Fatalf("got %d child lists, want 3", len(got))
	}
	if got[0][0].ID != "a" || got[1][0].ID != "b" || got[2][0].ID != "c" {
		t.Fatalf("unexpected order: %+v", got)
	}
}

func TestNodeTypes_should_list_26_types_in_spec_order(t *testing.T) {
	want := []NodeType{
		"request", "fetch", "webhook", "paginate", "subflow", "set",
		"assert", "compare", "probe", "fuzz", "condition", "delay", "batch", "run_till", "parallel", "try", "approve", "stop", "loop_control", "close", "log", "note", "digest", "report", "cleanup", "save",
	}

	got := NodeTypes()

	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSkippedSteps_Given_marks_at_several_depths_Then_each_marked_step_counts_once(t *testing.T) {
	// Before: nothing counted the steps a flow leaves out, so a schedule row could not say its runs skip any.
	tests := map[string]struct {
		nodes []Node
		want  int
	}{
		"none":      {[]Node{{ID: "a"}, {ID: "b"}}, 0},
		"top level": {[]Node{{ID: "a", Skipped: true}, {ID: "b"}}, 1},
		"nested":    {[]Node{{ID: "a", Body: []Node{{ID: "b", Skipped: true}, {ID: "c", Skipped: true}}}}, 2},
		"container": {[]Node{{ID: "a", Skipped: true, Body: []Node{{ID: "b", Skipped: true}}}}, 1},
		"in a lane": {[]Node{{ID: "a", Then: []Node{{ID: "b", Skipped: true}}}}, 1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			got := SkippedSteps(tt.nodes)

			if got != tt.want {
				t.Fatalf("got %d, want %d", got, tt.want)
			}
		})
	}
}
