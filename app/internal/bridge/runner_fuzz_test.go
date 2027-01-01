// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func fuzzEvents(nodes map[string]map[string]any) []engine.Event {
	var ev []engine.Event
	for _, id := range []string{"make", "pay"} {
		out, ok := nodes[id]
		if !ok {
			continue
		}
		ev = append(ev, engine.NodeStarted{Node: id, Type: "fuzz"}, engine.NodeFinished{Node: id, Type: "fuzz", Status: engine.StatusPassed, Outputs: out})
	}
	return ev
}

// Before: bad bodies could be sent to one request at a time, from its own tab; trying a whole list of requests meant
// opening each one.
func TestRunner_StartFuzzRun_Given_a_flow_Then_every_request_is_fuzzed_in_turn_and_each_has_its_own_result(t *testing.T) {
	// Arrange
	app, b, pub := runShop(t)
	b.NextRun = &vmtest.Running{EventList: fuzzEvents(map[string]map[string]any{
		"make": {"cases": 20, "planned": 30, "failed": 0, "statuses": map[string]int{"400": 20}},
		"pay":  {"cases": 20, "planned": 25, "failed": 2, "statuses": map[string]int{"400": 18, "500": 2}, "failures": []any{map[string]any{"case": "amount: null", "status": 500, "why": "the server failed (500)"}}},
	})}
	_, _ = app.Run().Open("f:C1:F1", "fuzz")
	_, _ = app.Run().SetEnv("staging")
	v, _ := app.Run().SetMethod("fuzz")

	// Act
	started, err := app.Run().StartFuzzRun(bridge.FuzzRunRequest{Count: 20, Expect: "rejected"})
	app.Run().WaitRun()
	done := app.Run().FuzzRunState()

	// Assert
	if v.Action.Kind != "fuzz" || !v.Action.Enabled || v.Action.Label != "Send bad bodies" {
		t.Fatalf("action %+v", v.Action)
	}
	if err != nil || started.Phase != "running" || len(started.Rows) != 2 || started.Rows[0].State != "waiting" {
		t.Fatalf("started %+v %v", started, err)
	}
	if done.Phase != "finished" || len(done.Rows) != 2 || done.Rows[0].Result == nil || done.Rows[1].Result == nil || done.Rows[1].Result.Failed != 2 || done.Rows[1].Result.Planned != 25 {
		t.Fatalf("done %+v", done)
	}
	steps := b.LastTryDraft.Nodes
	if len(steps) != 2 || steps[0].Type != "fuzz" || steps[0].OnError != "continue" || steps[1].Request.Request.ID != "R3" {
		t.Fatalf("draft %+v", steps)
	}
	if steps[0].Params[0].Value != "rejected" || steps[0].Params[1].Value != int64(20) {
		t.Errorf("params %+v", steps[0].Params)
	}
	// Before: a list without anything left out sent "left": null, and the window failed reading its length.
	if started.Left == nil || done.Left == nil {
		t.Errorf("left is null: %+v %+v", started.Left, done.Left)
	}
	if _, ok := pub.last["fuzzrun"].(bridge.FuzzRunView); !ok {
		t.Error("the window is told as the requests finish")
	}
}

func TestRunner_StartFuzzRun_Given_a_protected_environment_Then_it_needs_the_name_typed(t *testing.T) {
	app, b, _ := runShop(t)
	b.NextRun = &vmtest.Running{EventList: fuzzEvents(map[string]map[string]any{"make": {"cases": 1}, "pay": {"cases": 1}})}
	_, _ = app.Run().Open("f:C1:F1", "fuzz")
	_, _ = app.Run().SetEnv("prod")

	_, refused := app.Run().StartFuzzRun(bridge.FuzzRunRequest{})
	_, wrong := app.Run().StartFuzzRun(bridge.FuzzRunRequest{ConfirmEnv: "Prod"})
	_, allowed := app.Run().StartFuzzRun(bridge.FuzzRunRequest{ConfirmEnv: "prod"})
	app.Run().WaitRun()

	if refused == nil || wrong == nil || !strings.Contains(refused.Error(), `type "prod"`) || b.Called("TryFlow") == false || allowed != nil {
		t.Fatalf("refused %v wrong %v allowed %v", refused, wrong, allowed)
	}
}

func TestRunner_StartFuzzRun_Given_nothing_ticked_Then_nothing_is_sent(t *testing.T) {
	app, b, _ := runShop(t)
	w, _ := app.Run().Open("f:C1:F1", "fuzz")
	_, _ = app.Run().SetEnv("staging")
	for _, g := range w.Groups {
		for _, s := range g.Steps {
			w, _ = app.Run().Toggle(s.ID)
		}
	}

	_, err := app.Run().StartFuzzRun(bridge.FuzzRunRequest{})

	if err == nil || b.Called("TryFlow") {
		t.Fatalf("err %v, sent %v", err, b.Called("TryFlow"))
	}
}
