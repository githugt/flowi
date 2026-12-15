// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// panickingSource is the fake backend whose FlowSource panics, as a bug in the library would.
type panickingSource struct{ *vmtest.Backend }

func (panickingSource) FlowSource(flowi.FlowTarget, model.Flow) (flowi.FlowText, error) {
	panic("boom")
}

func TestFlowService_Source_Given_the_background_call_panics_When_asked_Then_returns_an_error_instead_of_hanging(t *testing.T) {
	// Before: the worker recovered the panic and never answered, so the bridge call waited on its channel for good.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml"}}
	app := bridge.NewApp(panickingSource{&vmtest.Backend{Cols: []model.Collection{c}}}, bridge.NewActor(ctx), (&published{}).emit)
	app.Start(ctx)
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	type result struct{ err error }
	got := make(chan result, 1)

	go func() {
		_, err := app.Flows().Source(v.Node)
		got <- result{err}
	}()

	select {
	case r := <-got:
		if r.err == nil {
			t.Fatal("no error for a panicking call")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the bridge call hangs after the background call panicked")
	}
}

func TestActor_Do_Given_called_from_the_actor_Then_runs_at_once_instead_of_deadlocking(t *testing.T) {
	// Before: the nested Do queued behind the running function and waited for it.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := bridge.NewActor(ctx)
	ran := false

	a.Do(func() { a.Do(func() { ran = true }) })

	if !ran {
		t.Fatal("the nested function did not run")
	}
}

func TestActor_MarkGuard_Given_a_debug_guard_When_a_library_call_is_checked_on_the_actor_Then_it_panics(t *testing.T) {
	// Before: the guard was never marked outside tests, so it never saw the UI goroutine.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := bridge.NewActor(ctx)
	g := uithread.NewGuard(true)
	a.MarkGuard(g)
	panicked := make(chan any, 1)
	a.OnPanic = func(r any) { panicked <- r }

	a.Do(func() { g.Check("Validate") })
	elsewhere := func() (r any) {
		defer func() { r = recover() }()
		g.Check("Validate")
		return nil
	}()

	select {
	case <-panicked:
	case <-time.After(10 * time.Second):
		t.Fatal("no panic for a library call on the actor")
	}
	if elsewhere != nil {
		t.Fatalf("panic off the actor: %v", elsewhere)
	}
}

// guardedBackend is the fake backend that checks the UI-goroutine guard on the calls these tests care about.
type guardedBackend struct {
	*vmtest.Backend
	g *uithread.Guard
}

func (b guardedBackend) Collections() []model.Collection {
	b.g.Check("Collections")
	return b.Backend.Collections()
}
func (b guardedBackend) Schedules() []model.Schedule {
	b.g.Check("Schedules")
	return b.Backend.Schedules()
}
func (b guardedBackend) Settings(id model.ID) settings.Resolved {
	b.g.Check("Settings")
	return b.Backend.Settings(id)
}
func (b guardedBackend) KeptNames(t flowi.RequestTarget) []flowi.KeptName {
	b.g.Check("KeptNames")
	return b.Backend.KeptNames(t)
}
func (b guardedBackend) ResponseFields(t flowi.RequestTarget, version string) ([]flowi.Completion, error) {
	b.g.Check("ResponseFields")
	return b.Backend.ResponseFields(t, version)
}
func (b guardedBackend) Completions(c model.ID, f model.Flow, path string) ([]flowi.Completion, error) {
	b.g.Check("Completions")
	return b.Backend.Completions(c, f, path)
}
func (b guardedBackend) FlowRuns(t flowi.FlowTarget, n int) []flowi.RunSummary {
	b.g.Check("FlowRuns")
	return b.Backend.FlowRuns(t, n)
}
func (b guardedBackend) FlowActivity(t flowi.FlowTarget) (flowi.Activity, error) {
	b.g.Check("FlowActivity")
	return b.Backend.FlowActivity(t)
}
func (b guardedBackend) KeepFlowEdits(t flowi.FlowTarget, f model.Flow) error {
	b.g.Check("KeepFlowEdits")
	return b.Backend.KeepFlowEdits(t, f)
}

func TestApp_Given_a_marked_guard_When_screens_read_the_library_Then_no_call_runs_on_the_actor(t *testing.T) {
	// Before: Home, SearchIndex, Details, the part-run questions, Tracing and KeepFlowEdits called the library inside
	// actor.Do, with the window frozen for as long as the disk took.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := uithread.NewGuard(true)
	actor := bridge.NewActor(ctx)
	actor.MarkGuard(g)
	violations := make(chan any, 16)
	actor.OnPanic = func(r any) { violations <- r }
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
		{ID: "b", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}},
	}}}
	app := bridge.NewApp(guardedBackend{&vmtest.Backend{Cols: []model.Collection{c}}, g}, actor, (&published{}).emit)
	app.Start(ctx)
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	flows := app.Flows()
	v, err := flows.Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}

	app.Welcome().Home()
	app.Workspace().SearchIndex()
	app.Panels().Details(v.Node)
	_, problemsErr := flows.PartProblems(v.Node, "only")
	_, noteErr := flows.PartSeedNote(v.Node, "only")
	app.Tracing().State()
	keepErr := app.KeepFlowEdits()

	if problemsErr != nil || noteErr != nil || keepErr != nil {
		t.Fatalf("part problems %v, seed note %v, keep %v", problemsErr, noteErr, keepErr)
	}
	select {
	case r := <-violations:
		t.Fatalf("a library call ran on the actor: %v", r)
	default:
	}
}

func TestApp_Given_a_marked_guard_When_an_open_request_is_asked_what_it_lacks_suggests_and_is_noted_Then_no_library_call_runs_on_the_actor(t *testing.T) {
	// Before: Missing and Suggest read the kept names (and Suggest the setting for how many to offer) inside the actor, and
	// NoteOpened read the "keep history" setting there, and the flow editor's Complete and ExpressionNames read the kept names
	// and the backend's completions there: each logged a UIThreadViolation in the desktop app.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := uithread.NewGuard(true)
	actor := bridge.NewActor(ctx)
	actor.MarkGuard(g)
	violations := make(chan any, 16)
	actor.OnPanic = func(r any) { violations <- r }
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{
		{ID: "a", Type: "set", Params: []model.Field{{Key: "target", Value: "vars.x"}, {Key: "value", Value: "1"}}},
	}}}
	app := bridge.NewApp(guardedBackend{&vmtest.Backend{Cols: []model.Collection{c}}, g}, actor, (&published{}).emit)
	app.Start(ctx)
	req, _ := findNode(app.Workspace().Tree().Roots, "request")
	v, err := app.Requests().Open(req.ID)
	if err != nil {
		t.Fatal(err)
	}

	app.Requests().Missing(v.Node)
	app.Requests().Suggest(v.Node, "{{", 2)
	app.Requests().ExpressionNames(v.Node)
	app.Workspace().NoteOpened(req.ID)
	app.Workspace().ToggleFavourite(req.ID)
	app.Workspace().ClearRecent()
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	fv, err := app.Flows().Open(flow.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Flows().Complete(fv.Node, "{{", 2)
	app.Flows().ExpressionNames(fv.Node)

	select {
	case r := <-violations:
		t.Fatalf("a library call ran on the actor: %v", r)
	default:
	}
}

func TestApp_Given_a_marked_guard_When_an_environment_is_opened_and_changed_Then_no_library_call_runs_on_the_actor(t *testing.T) {
	// Before: building the environment's view read the secret provider names from the personal settings inside the actor,
	// and logged a UIThreadViolation in the desktop app each time an environment opened or changed.
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	g := uithread.NewGuard(true)
	actor := bridge.NewActor(ctx)
	actor.MarkGuard(g)
	violations := make(chan any, 16)
	actor.OnPanic = func(r any) { violations <- r }
	b := guardedBackend{&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, g}
	app := bridge.NewApp(b, actor, (&published{}).emit)
	app.Start(ctx)
	env, ok := findNode(app.Workspace().Tree().Roots, "environment")
	if !ok {
		t.Fatal("no environment in the sample")
	}

	v, err := app.Environments().Open(env.ID)
	if err != nil {
		t.Fatal(err)
	}
	app.Environments().SetProtected(v.Node, true)
	again, err := app.Environments().Open(env.ID)

	if err != nil || !again.Protected || again.Providers == nil {
		t.Fatalf("reopened view %+v err %v", again, err)
	}
	select {
	case r := <-violations:
		t.Fatalf("a library call ran on the actor: %v", r)
	default:
	}
}
