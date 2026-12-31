// SPDX-License-Identifier: Apache-2.0

package scheduler_test

import (
	"context"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/serve/scheduler"
)

type toldDestination struct {
	name     string
	recovery bool
}

func telling(status string) (*alerts, chan toldDestination, func(*scheduler.Options)) {
	a := newAlerts(status, "boom")
	got := make(chan toldDestination, 4)
	return a, got, func(o *scheduler.Options) {
		a.adjust(o)
		o.Tell = func(_ context.Context, _ scheduler.Alert, name string, recovery bool) error {
			got <- toldDestination{name, recovery}
			return nil
		}
	}
}

func nextTold(t *testing.T, got chan toldDestination) toldDestination {
	t.Helper()
	select {
	case v := <-got:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("no destination was told")
		return toldDestination{}
	}
}

// Before: a schedule could only name a webhook address, so the destinations set up once were of no use to it.
func TestScheduler_Given_a_destination_name_When_a_run_fails_Then_that_destination_is_told(t *testing.T) {
	a, got, adjust := telling("failed")
	r := startWith(t, "2026-10-09 12:00", adjust, hooked("nightly", "team-chat", ""))

	r.tick(5*time.Minute, 1)

	if v := nextTold(t, got); v != (toldDestination{"team-chat", false}) {
		t.Fatalf("told %+v", v)
	}
	if len(a.got) != 0 {
		t.Fatalf("a destination name was also posted to as an address")
	}
}

// An incident a failure opened is closed by the next pass, though on_success is empty.
func TestScheduler_Given_a_failure_destination_When_a_run_passes_Then_it_is_told_to_recover(t *testing.T) {
	_, got, adjust := telling("passed")
	r := startWith(t, "2026-10-09 12:00", adjust, hooked("nightly", "pagers", ""))

	r.tick(5*time.Minute, 1)

	if v := nextTold(t, got); v != (toldDestination{"pagers", true}) {
		t.Fatalf("told %+v", v)
	}
}

func TestCheck_Given_a_destination_name_Then_it_is_accepted(t *testing.T) {
	s := every("n", "@daily")
	s.OnFailure, s.OnSuccess = "team-chat", "Ops_2"

	if problems := scheduler.Check(s); len(problems) != 0 {
		t.Fatalf("%+v", problems)
	}
}
