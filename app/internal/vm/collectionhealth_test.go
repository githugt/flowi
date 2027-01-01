// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestRunPattern_Given_runs_of_several_flows_When_drawn_Then_the_newest_are_last_and_uncounted_ones_left_out(t *testing.T) {
	// Before: a collection's card said nothing of how its flows had been running.
	at := func(minute int, status string, partial bool) flowi.RunSummary {
		return flowi.RunSummary{Status: status, Partial: partial, Started: time.Date(2026, 1, 1, 0, minute, 0, 0, time.UTC)}
	}
	runs := []flowi.RunSummary{at(3, "failed", false), at(1, "passed", false), at(2, "passed", true), at(4, "passed", false)}

	got, short, none := vm.RunPattern(runs, 5), vm.RunPattern(runs, 2), vm.RunPattern(nil, 3)

	if got != "nnpfp" || short != "fp" || none != "nnn" {
		t.Fatalf("got %q, short %q, none %q", got, short, none)
	}
}

func TestStandingOf_Given_what_a_collection_keeps_When_read_Then_the_worst_is_said(t *testing.T) {
	// Before: whether a collection still matched its spec was only known after pressing Check.
	tests := []struct {
		name                  string
		kept, changes, broken int
		unread                error
		state, text           string
	}{
		{name: "nothing kept", state: "none", text: "no spec"},
		{name: "up to date", kept: 1, state: "ok", text: "spec up to date"},
		{name: "one change", kept: 1, changes: 1, state: "changes", text: "1 change in spec"},
		{name: "several changes", kept: 2, changes: 3, state: "changes", text: "3 changes in spec"},
		{name: "unreadable spec", kept: 1, unread: errors.New("bad"), state: "broken", text: "spec cannot be read"},
		{name: "broken files first", kept: 1, changes: 3, broken: 2, state: "broken", text: "2 broken files"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := vm.StandingOf(tt.kept, tt.changes, tt.broken, tt.unread)

			if got.State != tt.state || got.Text != tt.text || got.Hint == "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestPlannedChanges_Given_a_plan_When_counted_Then_only_requests_and_schemas_that_differ(t *testing.T) {
	// Before: the number did not exist.
	plan := flowi.ImportPlan{Files: []flowi.PlannedFile{
		{Kind: flowi.PlannedRequest}, {Kind: flowi.PlannedRequest, Same: true}, {Kind: flowi.PlannedSchema, Remove: true},
		{Kind: flowi.PlannedFlow}, {Kind: flowi.PlannedEnvironment}, {Kind: flowi.PlannedDocument},
	}}

	got := vm.PlannedChanges(plan)

	if got != 2 {
		t.Fatalf("got %d", got)
	}
}
