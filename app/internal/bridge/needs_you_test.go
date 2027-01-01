// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func nightlyFailing() *vmtest.Backend {
	return &vmtest.Backend{
		Cols:         []model.Collection{vmtest.SampleCollection()},
		ScheduleList: []model.Schedule{{Name: "nightly", Flow: "signup", Collection: "Shop", Cron: "0 3 * * *", Env: "staging", Inputs: []model.KeyValue{{Key: "email", Value: "a@b.c"}}}},
		RunList: []flowi.RunSummary{
			{ID: "r2", Status: "failed", Trigger: "schedule:nightly", Env: "staging", Started: time.Now().Add(-3 * time.Hour), Duration: 6*time.Minute + 12*time.Second},
			{ID: "r1", Status: "passed", Trigger: "schedule:nightly", Env: "staging", Started: time.Now().Add(-27 * time.Hour), Duration: time.Second},
		},
	}
}

func TestWelcomeService_NeedsYou_Given_nothing_wrong_When_asked_Then_the_list_is_empty_not_null(t *testing.T) {
	// Before: Home had counters and tips and no way to say that something had failed; a quiet workspace must stay quiet.
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Welcome().NeedsYou()

	if v.Items == nil || len(v.Items) != 0 {
		t.Fatalf("items %#v", v.Items)
	}
}

func TestWelcomeService_NeedsYou_Given_a_schedule_whose_last_run_failed_Then_it_leads_with_the_run_and_the_flow(t *testing.T) {
	app := bridge.NewApp(nightlyFailing(), bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Welcome().NeedsYou()

	if len(v.Items) != 1 {
		t.Fatalf("items %+v", v.Items)
	}
	i := v.Items[0]
	if i.Title != "nightly failed" || i.Kind != "failed" || i.Level != "fail" || i.Run != "r2" || i.Schedule != "nightly" || i.Node != "f:C1:F1" || i.Env != "staging" || i.At == "" {
		t.Fatalf("item %+v", i)
	}
	if i.Missing == nil || !strings.Contains(i.Detail, "6 m 12 s") {
		t.Fatalf("item %+v", i)
	}
}

func TestWelcomeService_NeedsYou_Given_a_disabled_schedule_or_a_passing_run_Then_it_says_nothing(t *testing.T) {
	b := nightlyFailing()
	b.ScheduleList[0].Disabled = true
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	disabled := app.Welcome().NeedsYou()
	b.ScheduleList[0].Disabled = false
	b.RunList = b.RunList[1:]
	passing := app.Welcome().NeedsYou()

	if len(disabled.Items) != 0 || len(passing.Items) != 0 {
		t.Fatalf("disabled %+v, passing %+v", disabled.Items, passing.Items)
	}
}

func TestSchedulesService_State_Given_a_failed_run_When_read_Then_the_row_carries_its_latest_result(t *testing.T) {
	// Before: ScheduleView said when a schedule fires and had no last result at all.
	app := bridge.NewApp(nightlyFailing(), bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Schedules().State()

	s := v.Schedules[0]
	if s.Node != "f:C1:F1" || s.Last == nil || !s.Last.Bad || s.Last.Status != "failed" || s.Last.Run != "r2" || s.Last.Trigger != "schedule nightly" || s.Last.Took != "6 m 12 s" {
		t.Fatalf("schedule %+v last %+v", s, s.Last)
	}
	if s.Needs == nil {
		t.Fatal("needs reach the page as null")
	}
}

func TestSchedulesService_State_Given_a_schedule_that_never_ran_Then_it_has_no_last_result(t *testing.T) {
	b := nightlyFailing()
	b.RunList = nil
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	s := app.Schedules().State().Schedules[0]

	if s.Last != nil || s.Node != "f:C1:F1" {
		t.Fatalf("schedule %+v", s)
	}
}

func TestSchedulesService_RunNow_Given_a_schedule_When_run_Then_the_flow_runs_in_its_environment_with_its_inputs(t *testing.T) {
	b := nightlyFailing()
	b.NextRun = &vmtest.Running{Result: engine.RunResult{Status: engine.StatusPassed, RunID: "r3"}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	app.Schedules().State()

	node, err := app.Schedules().RunNow("nightly")

	if err != nil || node != "f:C1:F1" {
		t.Fatalf("node %q, err %v", node, err)
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if o := b.LastRunOptions; o.Env != "staging" || o.Inputs["email"] != "a@b.c" || o.Trigger != "app" {
		t.Fatalf("run options %+v", o)
	}
}

func TestSchedulesService_RunNow_Given_an_unknown_schedule_or_a_missing_flow_Then_it_says_so(t *testing.T) {
	b := nightlyFailing()
	b.ScheduleList = append(b.ScheduleList, model.Schedule{Name: "ghost", Flow: "nowhere", Cron: "@daily"})
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	app.Schedules().State()

	_, unknown := app.Schedules().RunNow("nope")
	_, ghost := app.Schedules().RunNow("ghost")

	if unknown == nil || !strings.Contains(unknown.Error(), "no schedule called") {
		t.Errorf("unknown: %v", unknown)
	}
	if ghost == nil || !strings.Contains(ghost.Error(), "cannot be found") {
		t.Errorf("ghost: %v", ghost)
	}
	if len(b.RunOptionsLog) != 0 {
		t.Errorf("a run was started: %+v", b.RunOptionsLog)
	}
}

func TestSchedulesService_RunNow_Given_a_run_in_progress_When_run_again_Then_it_is_not_started_twice(t *testing.T) {
	b := nightlyFailing()
	hold := make(chan struct{})
	b.NextRun = &vmtest.Running{EventList: []engine.Event{engine.NodeStarted{Path: "wait", Node: "wait"}}, Hold: hold}
	// A real actor: the inline one would run the held run inside RunNow and never return.
	app := bridge.NewApp(b, bridge.NewActor(t.Context()), (&lockedLog{}).emit)
	app.Start(t.Context())
	app.Workspace().Tree() // the real actor loads the workspace in the background: wait for it
	app.Schedules().State()
	if _, err := app.Schedules().RunNow("nightly"); err != nil {
		t.Fatal(err)
	}
	runContext(t, b)

	_, again := app.Schedules().RunNow("nightly")
	close(hold)

	if again == nil || !strings.Contains(again.Error(), "already running") {
		t.Fatalf("second run said %v", again)
	}
	b.Mu.Lock()
	defer b.Mu.Unlock()
	if len(b.RunOptionsLog) != 1 {
		t.Fatalf("%d runs were started", len(b.RunOptionsLog))
	}
}

func TestSchedulesService_State_Given_a_weekly_schedule_with_no_firing_today_Then_its_firings_are_an_empty_list_not_null(t *testing.T) {
	// Before: the list was null, and the Schedules page, which sorts by the number of firings, failed to display.
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()
	weekday := time.Now().AddDate(0, 0, 3).Weekday() // not today and not tomorrow: no firing in the next 24 hours
	svc.Save("", bridge.ScheduleView{Name: "weekly", Flow: "signup", Cron: "0 6 * * " + strconv.Itoa(int(weekday))})

	s := svc.State().Schedules[0]

	if s.NextAt == "" || s.Fires == nil || len(s.Fires) != 0 {
		t.Fatalf("schedule %+v", s)
	}
}

// Before: the screen had no notebooks to offer, and a notebook's schedule would have read as a missing flow.
func TestSchedulesService_Given_a_notebook_schedule_When_read_and_run_Then_the_row_names_it_and_says_how_it_went(t *testing.T) {
	b := nightlyFailing()
	coll := b.Cols[0].Manifest.ID
	b.NotebookNames = map[model.ID][]string{coll: {"guides/morning"}}
	b.ScheduleList = []model.Schedule{{Name: "morning", Notebook: "guides/morning", Cron: "0 8 * * *", Env: "staging"}}
	b.NotebookStatus = "failed"
	b.RunList = nil // the sample's flow is no longer scheduled: its old failure would be listed on its own
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	before := app.Schedules().State()

	node, err := app.Schedules().RunNow("morning")

	after := app.Schedules().State()
	want := "notebook:" + string(coll) + "/guides/morning"
	if err != nil || node != "" {
		t.Fatalf("node %q, err %v", node, err)
	}
	if len(before.Notebooks) != 1 || before.Notebooks[0].Notebook != "guides/morning" || before.Schedules[0].Node != want || before.Schedules[0].Last != nil {
		t.Fatalf("before %+v %+v", before.Notebooks, before.Schedules)
	}
	row := after.Schedules[0]
	if row.FlowLabel != "Shop › guides/morning" || row.Last == nil || !row.Last.Bad || row.Running || len(after.Recent) != 1 || !after.Recent[0].Notebook {
		t.Fatalf("row %+v, recent %+v", row, after.Recent)
	}
	if items := app.Welcome().NeedsYou().Items; len(items) != 1 || items[0].Node != want || items[0].Notebook != "guides/morning" || items[0].Run != "" {
		t.Fatalf("needs %+v", items)
	}
}
