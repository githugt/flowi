// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestEnvironmentService_Open_then_SetRows_should_show_variables_and_mark_dirty(t *testing.T) {
	app, pub := fixture(t)
	app.Start(t.Context())
	var env bridge.TreeNode
	for _, n := range app.Workspace().Tree().Roots {
		for _, c := range n.Children {
			if c.Kind == "environment" && c.Label == "staging" {
				env = c
			}
		}
	}
	svc := app.Environments()

	v, err := svc.Open(env.ID)
	svc.SetRows(env.ID, append(v.Rows, bridge.EnvRow{Name: "region", Value: "eu"}))
	got := pub.last["environment"].(bridge.EnvView)

	if err != nil || v.Name != "staging" || len(v.Rows) != 2 || !v.Rows[1].Secret {
		t.Fatalf("view %+v, err %v", v, err)
	}
	if !got.Dirty || len(got.Rows) != 3 {
		t.Fatalf("after edit %+v", got)
	}
}

func TestPanelsService_should_publish_the_run_log_and_history_after_a_send(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, Values: map[string]any{"defaults.environment": "staging"}}
	b.NextSend = &vmtest.Sending{
		EventList: []engine.Event{
			engine.RequestSent{Method: "POST", URL: "https://s/login", RequestPath: "auth/login", Version: "1"},
			engine.ResponseReceived{Status: 200, Duration: 12 * time.Millisecond},
		},
		Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Version: "1", RequestPath: "auth/login"}},
	}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	panels := app.Panels()
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	reqs := app.Requests()
	if _, err := reqs.Open(req.ID); err != nil {
		t.Fatal(err)
	}

	reqs.Send(req.ID, "")
	got := panels.State()

	if len(got.History) != 1 || got.History[0].Node != req.ID {
		t.Fatalf("history %+v, request node %q", got.History, req.ID)
	}
	var lines []string
	for _, sec := range got.Log {
		for _, l := range sec.Lines {
			lines = append(lines, l.Message)
		}
	}
	if !strings.Contains(strings.Join(lines, "\n"), "→ POST https://s/login") {
		t.Fatalf("log %v", lines)
	}
	if _, ok := pub.last["panels"]; !ok {
		t.Fatal("no panels event")
	}

	panels.ClearLog()
	panels.ClearHistory()
	panels.ClearProblems()
	cleared := panels.State()

	if len(cleared.History) != 0 || len(cleared.Log) != 0 {
		t.Fatalf("after clearing: history %+v, log %+v", cleared.History, cleared.Log)
	}
}

func TestSettingsService_State_should_list_groups_and_the_appearance(t *testing.T) {
	app, pub := fixture(t)
	svc := app.Settings()

	v := svc.State()
	svc.Set("appearance.theme", "dark")

	if len(v.Groups) == 0 || v.Appearance.FontSize == 0 {
		t.Fatalf("settings %+v", v.Appearance)
	}
	if _, ok := pub.last["settings"]; !ok {
		t.Fatal("no settings event")
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_send_button_is_orange_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.SendButton
	svc.Set("appearance.send_button", "emerald")
	after := svc.State().Appearance.SendButton

	// Before: the Send button had one fixed colour; the window could not be told another.
	if before != "orange" || after != "emerald" {
		t.Fatalf("send button before %q, after %q; want orange then emerald", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_density_is_comfortable_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.Density
	svc.Set("appearance.density", "compact")
	after := svc.State().Appearance.Density

	// Before: rows, controls and gaps had one size; a crowded workspace could not be shown tighter.
	if before != "comfortable" || after != "compact" {
		t.Fatalf("density before %q, after %q; want comfortable then compact", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_the_view_is_advanced_and_a_choice_is_kept(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.View
	svc.Set("appearance.view", "simple")
	after := svc.State().Appearance.View

	// Before: the window had one view, with every control; there was no way to ask for fewer.
	if before != "advanced" || after != "simple" {
		t.Fatalf("view before %q, after %q; want advanced then simple", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_the_view_switch_is_shown_and_can_be_hidden(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.ViewSwitch
	svc.Set("appearance.view_switch", "false")
	after := svc.State().Appearance.ViewSwitch

	// Before: the Simple | Advanced switch was always in the tab bar, for people who never use it too.
	if !before || after {
		t.Fatalf("view switch before %v, after %v; want shown then hidden", before, after)
	}
}

func TestSettingsService_State_Given_no_choice_When_read_Then_animations_are_on_and_can_be_turned_off(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Settings()

	before := svc.State().Appearance.Animations
	svc.Set("appearance.animations", "false")
	after := svc.State().Appearance.Animations

	if !before || after {
		t.Fatalf("animations before %v, after %v; want on then off", before, after)
	}
}

func TestSecretsService_State_should_list_secrets_without_values(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, SecretList: []flowi.SecretInfo{{Environment: "staging", Name: "password"}}}
	svc := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Secrets()

	v := svc.State()

	if len(v.Secrets) == 0 || v.Secrets[0].Name != "password" || v.Secrets[0].State != "missing" {
		t.Fatalf("secrets %+v", v.Secrets)
	}
}

func TestManagerService_State_should_list_the_mounted_collections(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Manager()

	v := svc.State()

	if len(v.Collections) != 1 || v.Collections[0].Name != "Shop" {
		t.Fatalf("collections %+v", v.Collections)
	}
}

func TestImportService_Preview_should_show_the_planned_files(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.Plan = flowi.ImportPlan{Collection: c.Manifest.ID, Files: []flowi.PlannedFile{{Rel: "requests/health.req.yaml", Kind: flowi.PlannedRequest, Name: "health"}}}
	pub := &published{}
	svc := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit).Import()
	v := svc.State()

	svc.SetKind("curl")
	svc.SetPaste("curl https://example.test/health")
	svc.Preview()
	got := pub.last["import"].(bridge.ImportView)

	if len(v.Kinds) < 8 || v.Collection != string(c.Manifest.ID) {
		t.Fatalf("wizard %+v", v)
	}
	if !got.CanImport || len(got.Files) != 1 || got.Files[0].Rel != "requests/health.req.yaml" || !strings.Contains(got.Summary, "1 request") {
		t.Fatalf("preview %+v", got)
	}
}

func TestSchedulesService_Save_should_add_a_schedule_and_report_bad_input(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()

	problem := svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "@daily", Inputs: "email=a@b.c"})
	badInput := svc.Save("", bridge.ScheduleView{Name: "x", Flow: "signup", Cron: "@daily", Inputs: "no-equals"})
	v := svc.State()

	if problem != "" || len(v.Schedules) != 1 || v.Schedules[0].Name != "nightly" || v.Schedules[0].FlowLabel != "Shop › signup" {
		t.Fatalf("problem %q, schedules %+v", problem, v.Schedules)
	}
	if !strings.Contains(badInput, "name=value") {
		t.Fatalf("bad input said %q", badInput)
	}
}

func TestSchedulesService_State_should_say_a_schedule_in_words_and_when_it_fires(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()
	svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "0 3 * * *"})
	svc.Save("", bridge.ScheduleView{Name: "paused", Flow: "signup", Cron: "@hourly", Disabled: true})

	v := svc.State()

	nightly, paused := v.Schedules[0], v.Schedules[1]
	if nightly.When != "Every day at 03:00" || nightly.NextAt == "" || len(nightly.Fires) != 1 {
		t.Fatalf("nightly %+v", nightly)
	}
	if paused.NextAt != "" || len(paused.Fires) != 0 || paused.Fires == nil {
		t.Fatalf("a disabled schedule is never due, and its firings are an empty list, not null: %+v", paused)
	}
}

func TestReplayerService_Start_should_report_a_bad_latency_without_starting(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Replayer()
	svc.State()

	svc.Start(bridge.ReplayerForm{Latency: "soon"})
	v := svc.State()

	if v.State != "stopped" || !strings.Contains(v.Error, "Latency must be a duration") {
		t.Fatalf("replayer %+v", v)
	}
}

func TestReplayerService_Preview_should_list_the_apis_the_saved_requests_call(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c},
		ForwardTargetList: []flowi.ForwardTarget{{Base: "https://a.test", Requests: 2}, {Base: "{{host}}", Problem: "no value", Requests: 1}}},
		bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Replayer().Preview()

	if len(v.Targets) != 2 || v.Targets[0].Base != "https://a.test" || v.Targets[0].Requests != 2 || v.Targets[1].Problem != "no value" {
		t.Fatalf("preview %+v", v)
	}
}

func TestReplayerService_State_should_offer_drafts_and_collections_to_save_requests_in(t *testing.T) {
	a, d := vmtest.SampleCollection(), vmtest.SampleCollection()
	a.Manifest.ID, a.Manifest.Name = "A1", "Shop"
	d.Manifest.ID, d.Manifest.Name = "D1", "untitled-1"
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{a, d}, DraftIDs: map[model.ID]bool{"D1": true}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	var labels []string
	for _, c := range app.Replayer().State().Targets {
		labels = append(labels, c.Label)
	}

	if len(labels) != 3 || labels[1] != "Shop" || labels[2] != "untitled-1 (draft)" {
		t.Fatalf("targets %v", labels)
	}
}

func TestBlueprintsService_State_should_list_blueprints_of_the_collections(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Blueprints = []model.Blueprint{{Meta: model.Meta{ID: "B1", Name: "Login journey"}, Path: "login-journey", Params: []model.Param{{Name: "user", Default: "ann"}}}}
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	svc := app.Blueprints()
	app.Start(t.Context())

	v := svc.State()
	own := slices.DeleteFunc(slices.Clone(v.Blueprints), func(b bridge.BlueprintView) bool { return b.BuiltIn })

	if len(own) != 1 || own[0].Kind != "flow" || own[0].Params[0].Default != "ann" {
		t.Fatalf("blueprints %+v", v.Blueprints)
	}
}

// The screen was empty for a workspace without blueprints of its own, though
// new requests start with Flowi's built-in hooks: those are listed too.
// Before: the dataset hook was missing from the list, and no blueprint said what its steps were.
func TestBlueprintsService_State_Given_no_blueprints_Then_it_lists_the_built_in_hooks(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	v := app.Blueprints().State()

	starting := map[string]int{}
	tabs := map[string]int{}
	for _, b := range v.Blueprints {
		if !b.BuiltIn || b.Name == "" || b.Section == "" || len(b.Steps) != b.Nodes || b.Steps[0].Type == "" || (b.Tab != "flows" && b.Steps[0].Detail == "") {
			t.Fatalf("blueprint %+v, want a named built-in that says where it is listed and lists its steps", b)
		}
		tabs[b.Tab]++
		if b.Tab == "new" {
			starting[b.DefaultOf]++
		}
	}
	for _, x := range v.Variants {
		if starting[x.ID] == 0 {
			t.Errorf("variant %s has no starting hooks", x.ID)
		}
	}
	if len(v.Variants) != 14 || tabs["add-ons"] != len(blueprint.AddOns()) || tabs["flows"] != len(blueprint.Templates()) {
		t.Fatalf("variants %d, tabs %v", len(v.Variants), tabs)
	}
}

func TestHooksService_should_edit_the_hooks_as_two_documents_and_save_them(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	if _, err := app.Requests().Open(req.ID); err != nil {
		t.Fatal(err)
	}
	hooks := app.Hooks()

	v, err := hooks.Open(req.ID)
	app.Flows().Insert(v.Post, "log", "$.nodes", 0)
	dirty := pub.last["hooks"].(bridge.HooksView).Dirty
	problem := hooks.Save(req.ID)

	if err != nil || v.Pre == "" || v.Post == "" || !dirty {
		t.Fatalf("view %+v, err %v, dirty %v", v, err, dirty)
	}
	if problem != "" || !b.Called("SaveRequest") {
		t.Fatalf("save problem %q, backend calls", problem)
	}
}

func TestSessionService_should_keep_and_restore_the_open_tabs(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, Session: t.TempDir(), Values: map[string]any{"ui.restore_tabs": true}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	session := app.Session()

	session.SaveTabs([]string{"r:C1:R1", "f:C1:F1"})
	app.Shutdown() // waits for the queued write
	got := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithLogger(slog.New(slog.DiscardHandler))).Session().Restore()

	if strings.Join(got, ",") != "r:C1:R1,f:C1:F1" {
		t.Fatalf("restored %v", got)
	}
}

func TestSessionService_should_keep_and_restore_the_tab_groups_only_when_tabs_are_restored(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}, Session: t.TempDir(), Values: map[string]any{"ui.restore_tabs": true}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)

	app.Session().SaveTabGroups([]vm.TabGroup{{ID: "g1", Name: "Orders", Colour: "blue", Rows: []string{"r:C1:R1"}}})
	app.Shutdown() // waits for the queued write
	quiet := bridge.WithLogger(slog.New(slog.DiscardHandler))
	got := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, quiet).Session().RestoreTabGroups()
	b.Values["ui.restore_tabs"] = false
	off := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, quiet).Session().RestoreTabGroups()

	if len(got) != 1 || got[0].Name != "Orders" || len(got[0].Rows) != 1 {
		t.Fatalf("restored %+v", got)
	}
	if off == nil || len(off) != 0 {
		t.Fatalf("with the tabs not restored: %+v", off)
	}
}

func TestApp_Dirty_should_report_unsaved_edits_in_open_documents(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	clean := app.Dirty()

	app.Requests().SetURL(v.Node, "{{env.base_url}}/signin")

	if clean || !app.Dirty() {
		t.Fatalf("clean %v, dirty after an edit %v", clean, app.Dirty())
	}
}

func TestApp_KeepEdits_Given_an_edited_request_When_quitting_Then_the_edit_is_stored_not_lost(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Requests().SetURL(v.Node, "{{env.base_url}}/signin")

	lost := app.KeepEdits()

	if lost {
		t.Fatal("an edit of a request is kept in its slot on quit; the user should not be asked about it")
	}
}

func TestApp_KeepEdits_Given_an_edited_flow_When_quitting_Then_the_edit_counts_as_lost(t *testing.T) {
	app, _ := fixture(t)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().AddStep(v.Node, "log", 0, 0, 0, false)

	lost := app.KeepEdits()

	if !lost {
		t.Fatal("flows have no edit slot: unsaved edits must be confirmed")
	}
}

func TestWelcomeService_should_show_the_latest_changes_and_the_telemetry_choice(t *testing.T) {
	app, _ := fixture(t)
	svc := app.Welcome()

	v := svc.State()
	tele := svc.Telemetry()

	if v.Version == "" || tele.Level != "off" || tele.Previews["full"] == "" || tele.Explanation == "" {
		t.Fatalf("welcome %+v, telemetry %+v", v, tele)
	}
}

func TestSchedulesService_StartRunner_should_run_the_schedules_and_StopRunner_end_them(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewActor(t.Context()), (&published{}).emit)
	svc := app.Schedules()
	svc.State()

	svc.StartRunner()
	await(t, "the schedules to run", func() bool { return svc.State().Runner.State == "running" })
	started := svc.State().Runner
	svc.StopRunner()
	await(t, "the schedules to stop", func() bool { return svc.State().Runner.State == "stopped" })
	app.Shutdown()

	if len(started.Upcoming) != 1 || started.Upcoming[0].Name != "nightly" || started.TriggerAddr == "" {
		t.Fatalf("runner %+v", started)
	}
}

func TestBlueprintsService_Where_should_name_the_collection_and_folder_of_a_row(t *testing.T) {
	c := vmtest.SampleCollection()
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	req, _ := findNode(app.Workspace().Tree().Roots, "request")

	got := app.Blueprints().Where(req.ID)
	none := app.Blueprints().Where("screen:welcome")

	if got.Collection == "" || none.Collection != "" {
		t.Fatalf("where %+v, none %+v", got, none)
	}
}

func TestSystemService_ExpressionHelp_should_say_what_a_field_can_read(t *testing.T) {
	app, _ := fixture(t)

	got := app.System().ExpressionHelp("message.check")

	if got.Title == "" || len(got.Names) == 0 || len(got.Tools) == 0 || len(got.Generators) == 0 || len(got.Examples) == 0 {
		t.Fatalf("help %+v", got)
	}
}

func TestTrashService_Sweep_should_move_stale_drafts_except_those_open_in_a_tab(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}, Values: map[string]any{"ui.drafts_trash_after": 7 * 24 * time.Hour}, StaleDrafts: []flowi.TrashedItem{
		{ID: "T1", Kind: flowi.TrashRequest, Name: "RQ1", Path: "untitled"},
		{ID: "T2", Kind: flowi.TrashRequest, Name: "RQ2", Path: "untitled-2"},
	}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Trash()

	moved := svc.Sweep([]string{"r:SCRATCH:RQ2"}) // a tab of the second one is open
	view := svc.State()

	if moved != 1 || len(view.Items) != 1 || view.Items[0].Path != "untitled" || view.After != "7 days" {
		t.Fatalf("moved %d, trash %+v", moved, view)
	}
	path, err := svc.Restore("T1")
	problem := svc.Empty()
	if err != nil || path != "untitled" || problem != "" || len(svc.State().Items) != 0 {
		t.Fatalf("restored %q, %v, emptied %q", path, err, problem)
	}
}

func TestEnvironmentService_Unset_should_list_env_and_secret_names_the_requests_use(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Requests[2].Versions[0].Headers = []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.token}} {{email}}"}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	envs, _ := findNode(app.Workspace().Tree().Roots, "environments")
	var local bridge.TreeNode
	for _, n := range envs.Children {
		if n.Label == "local" {
			local = n
		}
	}
	if _, err := app.Environments().Open(local.ID); err != nil {
		t.Fatal(err)
	}

	got := app.Environments().Unset(local.ID)

	want := []bridge.MissingVar{{Expr: "env.base_url", Name: "base_url"}, {Expr: "secret.token", Name: "token", Secret: true}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestApp_KeepFlowEdits_Given_an_edited_flow_When_it_is_opened_again_Then_the_edit_is_back_as_unsaved(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "log"}, {ID: "b", Type: "log"},
	}}}
	back := &vmtest.Backend{Cols: []model.Collection{c}}
	first := bridge.NewApp(back, bridge.NewInlineActor(), (&published{}).emit)
	first.Start(t.Context())
	flow, _ := findNode(first.Workspace().Tree().Roots, "flow")
	v, _ := first.Flows().Open(flow.ID)
	first.Flows().AddStep(v.Node, "log", 0, 0, 0, false)
	edited := c.Flows[0]
	edited.Nodes = append(slices.Clone(edited.Nodes), model.Node{ID: "c", Type: "log"})
	back.ParsedFlow = &edited

	err := first.KeepFlowEdits()
	pub := &published{}
	second := bridge.NewApp(back, bridge.NewInlineActor(), pub.emit)
	second.Start(t.Context())
	if _, err := second.Flows().Open(flow.ID); err != nil {
		t.Fatal(err)
	}

	if err != nil || !back.Called("KeepFlowEdits F1") || !back.Called("KeptFlowEdits F1") {
		t.Fatalf("err %v calls %v", err, back.CallLog())
	}
	if got := lastView(pub); !got.Dirty {
		t.Fatal("the kept edit did not come back as an unsaved change")
	}
}

func TestWelcomeService_Given_a_changelog_Then_whats_new_is_its_newest_release(t *testing.T) {
	c := vmtest.SampleCollection()
	log := "# Changelog\n\n## [1.2.0] - 2026-10-01\n\n### Features\n\n- **flows:** a canvas\n"
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{c}}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithChangelog(log))

	v := app.Welcome().State()

	if !strings.Contains(v.WhatsNew, "a canvas") {
		t.Fatalf("what's new %q", v.WhatsNew)
	}
}

func TestSystemService_ExpressionVocabulary_should_offer_names_for_the_context(t *testing.T) {
	// Arrange
	app, _ := fixture(t)

	// Act
	got := app.System().ExpressionVocabulary("message.check")

	// Assert
	found := false
	for _, it := range got {
		found = found || it.Insert == "all_messages"
	}
	if !found {
		t.Errorf("all_messages is not offered for a message check: %v", got)
	}
}

func TestSessionService_ShowWelcome_should_be_true_only_the_first_time(t *testing.T) {
	b := &vmtest.Backend{Session: t.TempDir()}
	first := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Session().ShowWelcome()
	second := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit).Session().ShowWelcome() // the next launch

	if !first || second {
		t.Fatalf("first %v, second %v", first, second)
	}
}

// Before: saving a schedule from the window rebuilt it from the form and dropped any alert address set elsewhere.
func TestSchedulesService_Save_should_keep_the_alert_addresses_and_show_them_again(t *testing.T) {
	c := vmtest.SampleCollection()
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	svc := app.Schedules()
	svc.State()

	problem := svc.Save("", bridge.ScheduleView{Name: "nightly", Flow: "signup", Cron: "@daily", OnFailure: " env:SLACK_HOOK ", OnSuccess: "https://hooks.example/ok"})
	v := svc.State()

	if problem != "" || v.Schedules[0].OnFailure != "env:SLACK_HOOK" || v.Schedules[0].OnSuccess != "https://hooks.example/ok" {
		t.Fatalf("problem %q, schedules %+v", problem, v.Schedules)
	}
}

// Before: an environment that builds on another was told the values it has from there are not set.
func TestEnvironmentService_Unset_Given_an_environment_that_builds_on_another_Then_inherited_names_are_not_listed(t *testing.T) {
	c := vmtest.SampleCollection()
	c.Environments = []model.Environment{
		{Meta: model.Meta{ID: "E1", Name: "demo"}, File: "/c/environments/demo.env.yaml", Vars: []model.EnvVar{{Name: "base_url", Value: "http://x"}}},
		{Meta: model.Meta{ID: "E2", Name: "mine"}, File: "/c/environments/mine.env.yaml", Extends: "demo"},
	}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	envs, _ := findNode(app.Workspace().Tree().Roots, "environments")
	var mine bridge.TreeNode
	for _, n := range envs.Children {
		if n.Label == "mine" {
			mine = n
		}
	}
	if _, err := app.Environments().Open(mine.ID); err != nil {
		t.Fatal(err)
	}

	got := app.Environments().Unset(mine.ID)

	if slices.ContainsFunc(got, func(m bridge.MissingVar) bool { return m.Name == "base_url" }) {
		t.Fatalf("got %+v", got)
	}
}
