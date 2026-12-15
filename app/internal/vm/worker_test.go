// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestWorker_should_run_off_the_posting_goroutine_and_post_the_result(t *testing.T) {
	var posted atomic.Int32
	w := vm.NewWorker(func(f func()) { posted.Add(1); f() })
	results := make(chan int, 1)

	vm.Run(w, func() int { return 42 }, func(n int) { results <- n })
	w.Wait()

	if got := <-results; got != 42 || posted.Load() != 1 {
		t.Fatalf("got %d, posted %d times", got, posted.Load())
	}
}

// Before: a panic in the background work ended the process; now it is logged and the result is not posted.
func TestRun_should_survive_a_panic_in_the_work(t *testing.T) {
	w := vm.NewWorker(func(f func()) { f() })
	posted := false

	vm.Run(w, func() int { panic("boom") }, func(int) { posted = true })
	w.Wait()

	if posted {
		t.Fatal("the result of a panicking call was posted")
	}
}

func TestRunFail_Given_the_work_panics_When_it_runs_Then_fail_hears_an_error_and_done_does_not_run(t *testing.T) {
	// Before: the panic was logged and nothing else happened, so a caller waiting for the result waited for good.
	q, w := newUIQueue()
	failed := w.Failed()
	var gotErr error
	doneRan := false

	vm.RunFail(w, func() int { panic("boom") }, func(int) { doneRan = true }, func(err error) { gotErr = err })
	w.Wait()
	q.run(1)

	if gotErr == nil || doneRan {
		t.Fatalf("fail got %v, done ran %v", gotErr, doneRan)
	}
	select {
	case <-failed:
	default:
		t.Fatal("Failed was not closed by the panic")
	}
}
