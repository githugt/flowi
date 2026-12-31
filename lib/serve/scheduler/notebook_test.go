// SPDX-License-Identifier: Apache-2.0

package scheduler_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

// Before: the scheduler could only ask for a flow.
func TestScheduler_Given_a_notebook_schedule_When_it_is_due_Then_the_notebook_is_asked_for(t *testing.T) {
	r := start(t, "2026-10-09 12:00", model.Schedule{Name: "notes", Notebook: "guides/nightly", Collection: "shop", Cron: "*/5 * * * *", Env: "staging", TZ: "UTC"})

	got := r.tick(5*time.Minute, 1)[0]

	if got.Notebook != "guides/nightly" || got.Flow != "" || got.Source != "schedule:notes" || got.Env != "staging" {
		t.Fatalf("request %+v", got)
	}
}

func TestAlert_Given_a_notebook_Then_it_is_named_as_one(t *testing.T) {
	if got := (scheduler.Alert{Notebook: "guides/nightly"}).Ran(); got != "notebook guides/nightly" {
		t.Fatalf("got %q", got)
	}
	if got := (scheduler.Alert{Flow: "signup"}).Ran(); got != "flow signup" {
		t.Fatalf("got %q", got)
	}
}

func TestCheck_Given_neither_a_flow_nor_a_notebook_Then_it_is_refused(t *testing.T) {
	s := every("n", "@daily")
	s.Flow = ""

	problems := scheduler.Check(s)

	if len(problems) != 1 || problems[0].Field != "flow" {
		t.Fatalf("problems %+v", problems)
	}
}
