// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: a step type the inspector did not know showed no fields, so it could only be written in the file.
func TestParams_Given_a_paginate_step_Then_the_inspector_offers_the_style_as_a_choice_and_the_limits_as_numbers(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Sync"}, Path: "sync", File: "/c/flows/sync.arazzo.yaml", Nodes: []model.Node{
		{ID: "walk", Type: "paginate", Params: []model.Field{{Key: "request", Value: "orders/list"}, {Key: "style", Value: "offset"}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Select(v.Node, "walk")

	byName := map[string]bridge.Param{}
	for _, p := range lastView(pub).Form.Step.Params {
		byName[p.Name] = p
	}

	if p := byName["style"]; p.Kind != "enum" || !slices.Equal(p.Enum, []string{"cursor", "offset", "page"}) || p.Value != "offset" {
		t.Errorf("style %+v", p)
	}
	for _, name := range []string{"request", "items", "next", "size", "max_pages", "max_items", "unique", "into"} {
		if _, ok := byName[name]; !ok {
			t.Errorf("no %s field in %v", name, slices.Sorted(func(yield func(string) bool) {
				for k := range byName {
					if !yield(k) {
						return
					}
				}
			}))
		}
	}
	if byName["size"].Kind != "int" && byName["size"].Kind != "number" {
		t.Errorf("size is a %q field", byName["size"].Kind)
	}
}
