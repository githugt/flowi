// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
)

// loopFlow sets vars.prefix, then for each of a, b and c reads it, and notes what the loop read.
func loopFlow(f *fixture) model.Flow {
	batch := model.Node{ID: "each", Type: "batch", Params: []model.Field{{Key: "over", Value: []any{"a", "b", "c"}}}, Body: []model.Node{
		flowNode("say", "note", "text", "{{vars.prefix}}{{item}}"),
		flowNode("echo", "note", "text", "{{nodes.say.text}}"),
	}}
	return f.addFlow("loop", setNode("start", "vars.prefix", "x-"), batch, flowNode("end", "note", "text", "{{vars.prefix}}"))
}

func outputOf(events []Event, path string) any {
	n, _ := finishedNode(events, path)
	return n.Outputs["text"]
}

// Before: a debugger could only stop between a flow's own steps.
func TestBefore_Given_a_loop_Then_each_step_inside_can_be_held_and_its_values_changed(t *testing.T) {
	// Arrange
	f := newFixture(t)
	fl := loopFlow(f)
	var mu sync.Mutex
	var asked []string
	var seen []string
	d := f.deps()
	d.Before = func(_ context.Context, at StepPoint) StepChange {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, at.Path+" "+strconv.Itoa(at.Nest))
		if at.Node == "say" {
			if second, err := at.Check(`item == "b"`); err == nil && second {
				vars, _ := at.Values()
				seen = append(seen, vars["prefix"].(string))
				at.Hold()
				return StepChange{Vars: map[string]any{"prefix": "y-"}}
			}
		}
		if at.Path == "each[2]/echo" {
			_, outs := at.Values()
			seen = append(seen, outs["say"]["text"].(string))
			return StepChange{Outputs: map[string]map[string]any{"say": {"text": "changed"}}}
		}
		return StepChange{}
	}

	// Act
	events, res := runFlow(testCtx(t), t, d, f.runInput(fl))

	// Assert
	if res.Status != StatusPassed {
		t.Fatalf("result %+v", res)
	}
	want := []string{"start 0", "each 0", "each[0]/say 1", "each[0]/echo 1", "each[1]/say 1", "each[1]/echo 1", "each[2]/say 1", "each[2]/echo 1", "end 0"}
	if !slices.Equal(asked, want) || !slices.Equal(seen, []string{"x-", "y-c"}) {
		t.Fatalf("asked %v, seen %v", asked, seen)
	}
	got := []any{outputOf(events, "each[0]/say"), outputOf(events, "each[1]/say"), outputOf(events, "each[2]/echo"), outputOf(events, "end")}
	if !slices.Equal(got, []any{"x-a", "y-b", "changed", "y-"}) {
		t.Errorf("outputs %v", got)
	}
	names := eventNames(events)
	if i := slices.Index(names, "StepHeld"); i < 1 || names[i-1] != "NodeFinished" {
		t.Errorf("events %v", strings.Join(names, " "))
	}
}

func TestBefore_Given_a_subflow_Then_its_steps_are_not_asked_about(t *testing.T) {
	f := newFixture(t)
	sub := f.addFlow("shared/greet", flowNode("say", "note", "text", "hi"))
	fl := f.addFlow("outer", model.Node{ID: "greet", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{ID: sub.ID}}})
	var asked []string
	d := f.deps()
	d.Before = func(_ context.Context, at StepPoint) StepChange { asked = append(asked, at.Path); return StepChange{} }

	_, res := runFlow(testCtx(t), t, d, f.runInput(fl))

	if res.Status != StatusPassed || !slices.Equal(asked, []string{"greet"}) {
		t.Fatalf("status %s asked %v", res.Status, asked)
	}
}

// Before: n/a. A person reading a held step must not make the loop around it run out of time.
func TestBefore_Given_a_loop_with_a_time_limit_When_a_step_is_held_past_it_Then_the_loop_still_passes(t *testing.T) {
	f := newFixture(t)
	batch := model.Node{ID: "each", Type: "batch", Timeout: 20 * time.Millisecond, Params: []model.Field{{Key: "over", Value: []any{"a", "b"}}},
		Body: []model.Node{flowNode("say", "note", "text", "{{item}}")}}
	fl := f.addFlow("limited", batch)
	d := f.deps()
	d.Before = func(_ context.Context, at StepPoint) StepChange {
		if at.Nest > 0 {
			time.Sleep(40 * time.Millisecond)
		}
		return StepChange{}
	}

	_, res := runFlow(testCtx(t), t, d, f.runInput(fl))

	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestBefore_Given_a_held_step_When_the_run_is_stopped_Then_the_run_ends_cancelled(t *testing.T) {
	f := newFixture(t)
	fl := loopFlow(f)
	ctx, stop := context.WithCancel(testCtx(t))
	d := f.deps()
	d.Before = func(ctx context.Context, at StepPoint) StepChange {
		if at.Node == "say" {
			stop()
			<-ctx.Done()
		}
		return StepChange{}
	}

	events, res := runFlow(ctx, t, d, f.runInput(fl))

	if _, ran := finishedNode(events, "end"); res.Status != StatusCancelled || ran && outputOf(events, "end") != nil {
		t.Fatalf("status %s", res.Status)
	}
}

// Before: a step that was held when the run was stopped was still run. One that needs no network passed, and a request
// with hooks read "passed" though nothing was sent for it.
func TestBefore_Given_a_held_step_When_the_run_is_stopped_Then_that_step_is_not_run_and_reads_cancelled(t *testing.T) {
	f := newFixture(t)
	v := get("/echo/x")
	v.Hooks = model.Hooks{Pre: []model.HookStep{{Inline: []model.Node{flowNode("say", "log", "value", "going")}}}}
	r := f.addRequest("hooked", v)
	for name, step := range map[string]model.Node{"request": requestNode("held", r), "note": flowNode("held", "note", "text", "hi")} {
		fl := f.addFlow("held-"+name, step)
		ctx, stop := context.WithCancel(testCtx(t))
		d := f.deps()
		d.Before = func(ctx context.Context, _ StepPoint) StepChange {
			stop()
			<-ctx.Done()
			return StepChange{}
		}

		events, res := runFlow(ctx, t, d, f.runInput(fl))

		got, ran := finishedNode(events, "held")
		if !ran || got.Status != StatusCancelled || len(got.Outputs) != 0 || res.Status != StatusCancelled {
			t.Errorf("%s: step %v %q %v, run %q", name, ran, got.Status, got.Outputs, res.Status)
		}
	}
}

// Before: stopping a run while a request's pre-hook was running left the request reading "passed".
func TestRequestNode_Given_the_run_is_stopped_in_a_pre_hook_Then_the_unsent_request_reads_cancelled(t *testing.T) {
	f := newFixture(t)
	v := get("/echo/x")
	v.Hooks = model.Hooks{Pre: []model.HookStep{{Inline: []model.Node{flowNode("slow", "delay", "duration", "1h")}}, {Inline: []model.Node{flowNode("next", "log", "value", "going")}}}}
	r := f.addRequest("slow-hook", v)
	fl := f.addFlow("stopped", requestNode("call", r))
	ctx, stop := context.WithCancel(testCtx(t))
	d := f.deps()
	time.AfterFunc(50*time.Millisecond, stop)

	events, res := runFlow(ctx, t, d, f.runInput(fl))

	got, ran := finishedNode(events, "call")
	if !ran || got.Status != StatusCancelled || res.Status != StatusCancelled {
		t.Fatalf("step %v %q, run %q", ran, got.Status, res.Status)
	}
}
