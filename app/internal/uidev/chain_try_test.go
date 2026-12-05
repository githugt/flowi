// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uidev"
)

func TestFixture_Given_the_chain_to_pay_for_an_order_When_tried_Then_it_stops_at_the_declined_payment_with_the_values_it_got(t *testing.T) {
	// Arrange
	app, _ := start(t)
	col := string(uidev.Collection().Manifest.ID)

	plan, err := app.Collection().PlanChain(col, "R-pay", bridge.ChainChoices{})
	if err != nil {
		t.Fatal(err)
	}
	choices := bridge.ChainChoices{} // the order id has two sources that fit: the person takes the order that was just made
	for _, st := range plan.Chain.Steps {
		for _, in := range st.Inputs {
			if !in.Choose {
				continue
			}
			for _, o := range in.Options {
				if o.Kind == "step" && o.From == "orders/create" {
					choices.Picks = append(choices.Picks, bridge.ChainPick{Request: st.Request, Input: in.Name, Source: "step", From: o.From, Field: o.Field})
				}
			}
		}
	}

	// Act
	got, err := app.Collection().TryChain(col, "R-pay", choices, "staging", false)

	// Assert
	if err != nil || got.Status != "failed" || len(got.Steps) < 2 {
		t.Fatalf("got %+v err %v", got, err)
	}
	last := got.Steps[len(got.Steps)-1]
	if last.Status != "failed" || last.HTTP != 402 || !strings.HasPrefix(got.Stopped, "Stopped at step ") || !strings.Contains(got.Stopped, last.Name) {
		t.Fatalf("last %+v stopped %q", last, got.Stopped)
	}
	seen := 0
	for _, s := range got.Steps {
		for _, v := range s.Values {
			if v.Seen {
				seen++
			}
		}
	}
	if seen == 0 {
		t.Fatalf("no mapping gave a value: %+v", got.Steps)
	}
}
