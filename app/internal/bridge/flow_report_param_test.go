// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// reportParam opens a flow with one Report step in a collection that has the given destinations and returns the
// destination parameter of the step as the inspector shows it.
func reportParam(t *testing.T, named string, dests ...model.Destination) bridge.Param {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Manifest.Destinations = dests
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Nightly"}, Path: "nightly", File: "/c/flows/nightly.arazzo.yaml", Nodes: []model.Node{
		{ID: "tell", Type: "report", Params: []model.Field{{Key: "destination", Value: named}}},
	}}}
	pub := &published{}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Select(v.Node, "tell")
	for _, p := range lastView(pub).Form.Step.Params {
		if p.Name == "destination" {
			return p
		}
	}
	t.Fatal("the Report step shows no destination field")
	return bridge.Param{}
}

func TestParams_Given_a_report_step_When_the_collection_has_destinations_Then_destination_is_a_choice_of_them(t *testing.T) {
	// Before: the destination was a free text box, so a typo in the name was found only when the flow ran.
	p := reportParam(t, "on-call",
		model.Destination{Name: "team-chat", Kind: model.DestSlack, URL: "{{secret.hook}}"},
		model.Destination{Name: "on-call", Kind: model.DestPagerDuty, Key: "{{secret.key}}"})

	if p.Kind != "enum" || !slices.Equal(p.Enum, []string{"team-chat", "on-call"}) || p.Value != "on-call" {
		t.Fatalf("destination param %+v", p)
	}
}

func TestParams_Given_a_report_step_naming_a_destination_the_collection_lost_Then_the_choice_still_shows_it(t *testing.T) {
	// Before: a name no longer in the list left the select blank, so the step looked as if it had no destination.
	p := reportParam(t, "gone", model.Destination{Name: "team-chat", Kind: model.DestSlack, URL: "{{secret.hook}}"})

	if !slices.Equal(p.Enum, []string{"team-chat", "gone"}) || p.Value != "gone" {
		t.Fatalf("destination param %+v", p)
	}
}

func TestParams_Given_a_report_step_When_the_collection_has_no_destinations_Then_destination_stays_text(t *testing.T) {
	// An empty select would leave nothing to pick and nothing to type; the validator names what is missing.
	p := reportParam(t, "")

	if p.Kind == "enum" || len(p.Enum) != 0 {
		t.Fatalf("destination param %+v", p)
	}
}
