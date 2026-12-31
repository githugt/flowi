// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uidev"
)

func TestNeedsYou_Given_the_fixture_Then_Home_leads_with_the_failed_night_and_the_missing_secret(t *testing.T) {
	app := bridge.NewApp(uidev.New(), bridge.NewInlineActor(), (&feed{}).emit)
	app.Start(t.Context())

	items := app.Welcome().NeedsYou().Items

	if len(items) != 4 {
		t.Fatalf("items %+v", items)
	}
	if items[0].Title != "nightly-soak failed" || items[0].Run != "SOAK3" || items[0].Node != "f:C-demo:"+string(uidev.FlowSoak) {
		t.Errorf("first %+v", items[0])
	}
	// The checkout schedule's newest report has no ending: it is cut off, and Home says so and not "failed".
	if items[1].Kind != "unfinished" || items[1].Title != "checkout-smoke did not finish" || items[1].Run != "CK4" {
		t.Errorf("second %+v", items[1])
	}
	// A notebook's run is not opened in the run inspector: the item opens the notebook.
	if items[2].Title != "sign-in-check failed" || items[2].Run != "" || items[2].Node != "notebook:C-demo/sign-in" {
		t.Errorf("third %+v", items[2])
	}
	if items[3].Kind != "missing" || items[3].Env != "payments-staging" || len(items[3].Missing) != 1 || items[3].Missing[0].Name != "api_key" {
		t.Errorf("fourth %+v", items[3])
	}
}

func TestSchedulesService_State_Given_the_fixture_Then_each_row_is_in_its_own_state(t *testing.T) {
	app := bridge.NewApp(uidev.New(), bridge.NewInlineActor(), (&feed{}).emit)
	app.Start(t.Context())

	rows := map[string]bridge.ScheduleView{}
	for _, s := range app.Schedules().State().Schedules {
		rows[s.Name] = s
	}

	if l := rows[uidev.ScheduleNightlySoak].Last; l == nil || !l.Bad || l.Run != "SOAK3" {
		t.Errorf("nightly-soak %+v", l)
	}
	if l := rows[uidev.ScheduleMorningSoak].Last; l == nil || l.Bad || l.Run != "SOAK-L" {
		t.Errorf("morning-soak %+v", l)
	}
	if l := rows[uidev.ScheduleCheckout].Last; l == nil || l.Status != "unfinished" || !l.Bad {
		t.Errorf("checkout-smoke: its newest report has no ending: %+v", l)
	}
	if h := rows[uidev.ScheduleNightlySoak].History; len(h) != 14 || h[len(h)-1].Run != "SOAK3" {
		t.Errorf("nightly-soak strip: %d marks, want 14 with the newest last: %+v", len(h), h)
	}
	if n := rows[uidev.ScheduleNightlySoak].NeedsNote; n != "" {
		t.Errorf("nightly-soak names an environment, so it is checked: %q", n)
	}
	if r := rows[uidev.ScheduleSignInCheck]; r.Notebook != "sign-in" || r.FlowLabel != "Demo shop › sign-in" || r.Last == nil || r.Last.Note == "" {
		t.Errorf("sign-in-check, a notebook's schedule: %+v", r)
	}
	if n := rows[uidev.SchedulePayments].Needs; len(n) != 1 {
		t.Errorf("payments-sweep needs %v", n)
	}
}

func TestWelcomeService_Since_Given_the_fixture_When_asked_about_two_days_ago_Then_the_failed_night_is_counted(t *testing.T) {
	app := bridge.NewApp(uidev.New(), bridge.NewInlineActor(), (&feed{}).emit)
	app.Start(t.Context())

	got := app.Welcome().Since(time.Now().Add(-48 * time.Hour).UnixMilli())
	none := app.Welcome().Since(0)

	if got.Quiet || len(got.Chips) == 0 || got.Chips[0].Level != "fail" {
		t.Errorf("since two days ago: %+v", got)
	}
	if !none.Quiet || len(none.Chips) != 0 || none.At != "" {
		t.Errorf("an unknown moment reports nothing: %+v", none)
	}
}
