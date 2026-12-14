// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestActor_should_run_posted_functions_in_order_on_one_goroutine(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := bridge.NewActor(ctx)
	var seen []int

	for i := range 50 {
		a.Post(func() { seen = append(seen, i) }) // no lock: only the actor touches seen
	}
	a.Do(func() {}) // runs after everything posted before it

	want := make([]int, 50)
	for i := range want {
		want[i] = i
	}
	if !slices.Equal(seen, want) {
		t.Fatalf("order %v", seen)
	}
}

func TestActor_Do_should_return_when_the_context_ends_before_it_ran(_ *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	a := bridge.NewActor(ctx)
	cancel()

	a.Do(func() {}) // must not block forever
}

func TestInlineActor_should_run_at_once_on_the_caller(t *testing.T) {
	a := bridge.NewInlineActor()
	ran := false

	a.Post(func() { ran = true })

	if !ran {
		t.Fatal("inline actor did not run the function")
	}
}

// Before: an inline actor ran functions from two goroutines at once, so a run followed in the background and a reload
// from the file watcher wrote the same state together (the race detector failed the runner's integration test in CI).
func TestInlineActor_Given_two_goroutines_When_both_call_Do_Then_one_runs_at_a_time_and_a_nested_call_runs_at_once(t *testing.T) {
	// Arrange
	a := bridge.NewInlineActor()
	count, nested := 0, 0 // no lock: the actor is what keeps the goroutines apart
	done := make(chan struct{})

	// Act
	go func() {
		defer close(done)
		for range 200 {
			a.Do(func() { count++ })
		}
	}()
	for range 200 {
		a.Do(func() {
			count++
			a.Post(func() { nested++ }) // would deadlock if it waited for the function it is in
		})
	}
	<-done

	// Assert
	if count != 400 || nested != 200 {
		t.Fatalf("count %d nested %d", count, nested)
	}
}

// Before: a panic in a posted function ended the whole process; now the actor logs it, tells OnPanic and runs the
// functions that come after.
func TestActor_should_survive_a_panic_and_run_the_next_function(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := bridge.NewActor(ctx)
	recovered := make(chan any, 1)
	a.OnPanic = func(r any) { recovered <- r }

	a.Post(func() { panic("boom") })
	ran := false
	a.Do(func() { ran = true })

	if !ran || <-recovered != "boom" {
		t.Fatalf("ran %v", ran)
	}
}
