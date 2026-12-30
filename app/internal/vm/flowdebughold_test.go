// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// heldRun is a debugger over a real workspace whose results arrive as they do in the app: posted, one at a time, to the
// goroutine of the test.
type heldRun struct {
	t     *testing.T
	posts chan func()
	r     *vm.FlowRun
}

// loopDebugger opens a flow that sets vars.prefix, then for each of a, b and c reads it and repeats what it read, and
// notes the prefix at the end.
func loopDebugger(t *testing.T) *heldRun {
	t.Helper()
	b := openExample(t)
	cid := b.Collections()[0].Manifest.ID
	target, err := b.NewFlow(cid, "loop")
	if err != nil {
		t.Fatal(err)
	}
	find := func() (model.Collection, model.Flow) {
		for _, c := range b.Collections() {
			for _, f := range c.Flows {
				if c.Manifest.ID == cid && f.ID == target.Flow {
					return c, f
				}
			}
		}
		t.Fatal("the new flow is not listed")
		return model.Collection{}, model.Flow{}
	}
	note := func(id, text string) model.Node {
		return model.Node{ID: id, Type: "note", Params: []model.Field{{Key: "text", Value: text}}}
	}
	_, f := find()
	f.Nodes = []model.Node{
		{ID: "start", Type: "set", Values: []model.SetValue{{Name: "prefix", Value: "x-"}, {Name: "letters", Value: []any{"a", "b", "c"}}}},
		{ID: "each", Type: "batch", Params: []model.Field{{Key: "over", Value: "{{vars.letters}}"}},
			Body: []model.Node{note("say", "{{vars.prefix}}{{item}}"), note("echo", "{{nodes.say.text}}")}},
		note("end", "{{vars.prefix}}"),
	}
	if err := b.SaveFlow(target, f, false, ""); err != nil {
		t.Fatal(err)
	}
	h := &heldRun{t: t, posts: make(chan func(), 1024)}
	w := vm.NewWorker(func(f func()) { h.posts <- f })
	c, f := find()
	h.r = vm.NewFlowRun(b, w, vm.NewFlowDoc(b, w, c, f))
	return h
}

// until runs what is posted until done is true.
func (h *heldRun) until(what string, done func() bool) {
	h.t.Helper()
	deadline := time.After(10 * time.Second)
	for !done() {
		select {
		case f := <-h.posts:
			f()
		case <-deadline:
			h.t.Fatalf("waited for %s: paused %q at %q, running %v, error %q", what, h.r.Paused(), h.r.PausedAt(), h.r.Running(), h.r.Err())
		}
	}
}

func (h *heldRun) heldAt(path string) {
	h.t.Helper()
	h.until(path, func() bool { return h.r.PausedAt() == path })
}

func (h *heldRun) finished() {
	h.t.Helper()
	h.until("the end of the run", func() bool { return !h.r.Running() })
}

func (h *heldRun) text(step string) any {
	d, _ := h.r.Detail(step)
	return d.Outputs["text"]
}

// Before: a breakpoint inside a loop was refused, and the loop could only be run whole.
func TestDebug_Given_a_breakpoint_inside_a_loop_Then_it_pauses_every_turn_and_values_can_be_changed(t *testing.T) {
	// Arrange
	h := loopDebugger(t)
	_ = h.r.ToggleBreak("say")

	// Act
	h.r.Debug("local", nil)
	h.heldAt("each[0]/say")
	first := h.r.DebugVars()["prefix"]
	h.r.SetVar("prefix", "y-")
	h.r.Continue()
	h.heldAt("each[1]/say")
	second := h.r.DebugVars()["prefix"]
	h.r.Continue()
	h.heldAt("each[2]/say")
	h.r.Continue()
	h.finished()

	// Assert
	if first != "x-" || second != "y-" || h.r.Paused() != "" {
		t.Fatalf("prefix %v then %v, paused %q", first, second, h.r.Paused())
	}
	if h.r.Result().Status != engine.StatusPassed || h.text("end") != "y-" {
		t.Errorf("status %s end %v err %q", h.r.Result().Status, h.text("end"), h.r.Err())
	}
}

func TestDebug_Given_a_condition_on_a_step_inside_a_loop_Then_it_reads_the_turns_item(t *testing.T) {
	h := loopDebugger(t)
	if err := h.r.SetBreakCondition("echo", `item == "b"`); err != nil {
		t.Fatal(err)
	}

	h.r.Debug("local", nil)
	h.heldAt("each[1]/echo")
	var outputs []string
	for _, o := range h.r.DebugOutputs() {
		outputs = append(outputs, o.Step)
	}
	h.r.SetOutput("say", "text", "changed")
	h.r.Continue()
	h.finished()

	if !slices.Equal(outputs, []string{"start", "say"}) || h.r.Result().Status != engine.StatusPassed {
		t.Fatalf("outputs %v status %s", outputs, h.r.Result().Status)
	}
}

func TestStep_Given_a_pause_inside_a_loop_Then_it_goes_one_step_at_a_time_and_out_of_the_loop(t *testing.T) {
	h := loopDebugger(t)
	_ = h.r.ToggleBreak("say")

	h.r.Debug("local", nil)
	h.heldAt("each[0]/say")
	h.r.Step()
	h.heldAt("each[0]/echo")
	_ = h.r.ToggleBreak("say") // taken away while paused: only stepping stops now
	for _, path := range []string{"each[1]/say", "each[1]/echo", "each[2]/say", "each[2]/echo", "end"} {
		h.r.Step()
		h.heldAt(path)
	}
	h.r.Step()
	h.finished()

	if h.r.Result().Status != engine.StatusPassed || h.r.Paused() != "" {
		t.Fatalf("status %s paused %q", h.r.Result().Status, h.r.Paused())
	}
}

func TestContinue_Given_a_step_over_a_loop_with_a_breakpoint_inside_Then_it_runs_on_past_the_loop(t *testing.T) {
	h := loopDebugger(t)
	_ = h.r.ToggleBreak("each")
	h.r.Debug("local", nil)
	h.until("the pause before the loop", func() bool { return h.r.Paused() == "each" && !h.r.Running() })
	_ = h.r.SetBreakCondition("say", "index == 0")

	h.r.Step()
	h.heldAt("each[0]/say")
	h.r.Continue()
	h.until("the end of the run", func() bool { return !h.r.Running() && h.text("end") != nil })

	if h.r.Paused() != "" || h.r.Result().Status != engine.StatusPassed {
		t.Fatalf("paused %q status %s", h.r.Paused(), h.r.Result().Status)
	}
}

func TestStopDebugging_Given_a_pause_inside_a_loop_Then_the_run_is_stopped(t *testing.T) {
	h := loopDebugger(t)
	_ = h.r.ToggleBreak("say")
	h.r.Debug("local", nil)
	h.heldAt("each[0]/say")
	h.r.Run("local", nil) // the run is in progress: Run does nothing to it

	h.r.StopDebugging()
	h.finished()

	if h.r.Paused() != "" || h.r.PausedAt() != "" || h.r.Result().Status != engine.StatusCancelled || h.text("end") != nil {
		t.Fatalf("paused %q status %s end %v", h.r.Paused(), h.r.Result().Status, h.text("end"))
	}
}
