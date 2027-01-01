// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/bridge"
)

func cannedLoad(o flowi.LoadOptions) (flowi.LoadResult, error) {
	steps := []flowi.LoadStep{{ID: "make", Name: "make", Stats: flowi.LoadStats{Count: 40, P95: 120}}}
	return flowi.LoadResult{Env: o.Env, VUs: o.VUs, Turns: flowi.LoadStats{Count: 40, P95: 120}, Steps: steps, Series: []flowi.LoadPoint{{Second: 1, VUs: o.VUs}, {Second: 2, VUs: o.VUs}}, Passed: true}, nil
}

// Before: the Run window only ran a list once, or on a schedule, or as a command; there was no way to see how a flow
// behaves with many users at once.
func TestRunner_StartLoad_Given_a_kept_flow_Then_it_runs_under_load_and_the_second_test_is_set_beside_the_first(t *testing.T) {
	// Arrange
	app, b, pub := runShop(t)
	b.LoadFor = cannedLoad
	_, _ = app.Run().Open("f:C1:F1", "")
	_, _ = app.Run().SetEnv("staging")
	v, _ := app.Run().SetMethod("load")

	// Act
	started, err := app.Run().StartLoad(bridge.LoadRequest{VUs: 5, RampSeconds: 2, HoldSeconds: 10, ThinkMillis: 100, Thresholds: []string{"p95<500ms"}, DataCSV: "who\nada\ngrace"})
	app.Run().WaitRun()
	first := app.Run().LoadState()
	_, _ = app.Run().StartLoad(bridge.LoadRequest{VUs: 5, HoldSeconds: 10})
	app.Run().WaitRun()
	second := app.Run().LoadState()

	// Assert
	if v.Action.Kind != "load" || !v.Action.Enabled || v.Action.Label != "Start load test" {
		t.Fatalf("action %+v", v.Action)
	}
	if err != nil || started.Phase != "running" || started.Total != 12 {
		t.Fatalf("started %+v %v", started, err)
	}
	o := b.LastLoadOptions
	if o.Env != "staging" || o.VUs != 5 || o.Hold.Seconds() != 10 {
		t.Errorf("options %+v", o)
	}
	if first.Phase != "finished" || first.Result == nil || !first.Result.Passed || first.HasBase || first.Steps[0].HasBaseline {
		t.Fatalf("first %+v", first)
	}
	if !second.HasBase || !second.Steps[0].HasBaseline || second.Steps[0].ChangePct != 0 {
		t.Errorf("second %+v", second)
	}
	if _, ok := pub.last["load"].(bridge.LoadView); !ok {
		t.Error("the window is told as the test goes")
	}
}

func TestRunner_StartLoad_Given_a_protected_environment_Then_it_needs_the_name_typed(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = cannedLoad
	_, _ = app.Run().Open("f:C1:F1", "load")
	_, _ = app.Run().SetEnv("prod")

	// Act
	_, refused := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5})
	_, wrong := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5, ConfirmEnv: "Prod"})
	_, allowed := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5, ConfirmEnv: "prod"})
	app.Run().WaitRun()

	// Assert
	if refused == nil || wrong == nil || !strings.Contains(refused.Error(), `type "prod"`) {
		t.Fatalf("refused %v wrong %v", refused, wrong)
	}
	if allowed != nil || b.LastLoadOptions.Env != "prod" {
		t.Errorf("allowed %v options %+v", allowed, b.LastLoadOptions)
	}
}

// Before: a load test refused a list that was not kept as a flow, so a person trying the Runner had to save first.
func TestRunner_StartLoad_Given_a_list_that_is_not_a_kept_flow_Then_it_runs_as_it_stands(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = cannedLoad
	_, _ = app.Run().Open("c:C1", "load")
	_, _ = app.Run().SetEnv("staging")

	// Act
	started, err := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5})
	app.Run().WaitRun()

	// Assert
	if err != nil || started.Phase != "running" {
		t.Fatalf("started %+v %v", started, err)
	}
	if o := b.LastLoadOptions; o.Draft == nil || len(o.Draft.Nodes) == 0 {
		t.Errorf("it runs the list in the window: %+v", o.Draft)
	}
}

func TestRunner_StartLoad_Given_bad_limits_or_data_Then_nothing_runs(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = cannedLoad
	_, _ = app.Run().Open("f:C1:F1", "load")
	_, _ = app.Run().SetEnv("staging")

	// Act
	_, badLimit := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5, Thresholds: []string{"p95>1s"}})
	_, badData := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5, DataCSV: "only,a,header"})

	// Assert
	if badLimit == nil || badData == nil {
		t.Fatalf("badLimit %v badData %v", badLimit, badData)
	}
	if b.Called("LoadFlow") {
		t.Error("nothing was run")
	}
}

func TestRunner_CancelLoad_Given_a_test_is_going_Then_it_is_stopped_answers_cancelled_and_is_not_kept_as_the_baseline(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = func(o flowi.LoadOptions) (flowi.LoadResult, error) {
		<-b.LastLoadContext.Done() // a test that runs until the person stops it
		res, _ := cannedLoad(o)
		res.Cancelled, res.Passed = true, false
		return res, nil
	}
	_, _ = app.Run().Open("f:C1:F1", "load")
	_, _ = app.Run().SetEnv("staging")
	if _, err := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 60}); err != nil {
		t.Fatal(err)
	}
	_, againErr := app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 60})

	// Act
	app.Run().CancelLoad()
	app.Run().WaitRun()
	stopped := app.Run().LoadState()
	b.LoadFor = cannedLoad
	_, _ = app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5})
	app.Run().WaitRun()
	next := app.Run().LoadState()

	// Assert
	if againErr == nil || !strings.Contains(againErr.Error(), "already going") {
		t.Errorf("a second test while one is going: %v", againErr)
	}
	if stopped.Phase != "finished" || stopped.Result == nil || !stopped.Result.Cancelled {
		t.Fatalf("stopped %+v", stopped)
	}
	if next.HasBase {
		t.Errorf("a cancelled test became the baseline of the next: %+v", next)
	}
}

func TestRunner_ForgetLoad_Given_a_finished_test_Then_the_window_is_cleared_but_the_baseline_stays_for_the_next(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = cannedLoad
	_, _ = app.Run().Open("f:C1:F1", "load")
	_, _ = app.Run().SetEnv("staging")
	_, _ = app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5})
	app.Run().WaitRun()

	// Act
	cleared := app.Run().ForgetLoad()
	_, _ = app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 5})
	app.Run().WaitRun()
	next := app.Run().LoadState()

	// Assert
	if cleared.Phase != "idle" || cleared.Result != nil {
		t.Errorf("cleared %+v", cleared)
	}
	if !next.HasBase {
		t.Errorf("the next test has no baseline: %+v", next)
	}
}

func TestRunner_ForgetLoad_Given_a_test_is_still_going_Then_it_is_left_running(t *testing.T) {
	// Arrange
	app, b, _ := runShop(t)
	b.LoadFor = func(o flowi.LoadOptions) (flowi.LoadResult, error) {
		<-b.LastLoadContext.Done()
		return cannedLoad(o)
	}
	_, _ = app.Run().Open("f:C1:F1", "load")
	_, _ = app.Run().SetEnv("staging")
	_, _ = app.Run().StartLoad(bridge.LoadRequest{VUs: 2, HoldSeconds: 60})

	// Act
	got := app.Run().ForgetLoad()
	app.Run().CancelLoad()
	app.Run().WaitRun()

	// Assert
	if got.Phase != "running" {
		t.Fatalf("a running test was cleared: %+v", got)
	}
}
