// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: the front end decided which status words count as failed (stepstatus.ts), in about ten places; Go now
// decides once and sends the answer as `failed`.
func TestIsFailedStatus_Given_a_status_word_When_asked_Then_failed_error_and_aborted_count(t *testing.T) {
	for _, s := range []string{"failed", "error", "aborted"} {
		if !vm.IsFailedStatus(s) {
			t.Errorf("%q should count as failed", s)
		}
	}
	for _, s := range []string{"passed", "running", "skipped", "cancelled", "", "fail"} {
		if vm.IsFailedStatus(s) {
			t.Errorf("%q should not count as failed", s)
		}
	}
}

// Before: a run that never recorded an ending was drawn as a pass in the past runs strip.
func TestIsUnsettledStatus_Given_a_run_with_no_verdict_When_asked_Then_it_is_neither_passed_nor_failed(t *testing.T) {
	for _, s := range []string{"", "unfinished", "cancelled", "skipped", "running"} {
		if !vm.IsUnsettledStatus(s) {
			t.Errorf("%q should be unsettled", s)
		}
	}
	for _, s := range []string{"passed", "failed", "error", "aborted"} {
		if vm.IsUnsettledStatus(s) {
			t.Errorf("%q has a verdict", s)
		}
	}
}

func TestIsRetryableStatus_Given_an_aborted_step_When_asked_Then_it_is_not_retryable(t *testing.T) {
	if !vm.IsRetryableStatus("failed") || !vm.IsRetryableStatus("error") {
		t.Error("failed and error steps are worth retrying")
	}
	if vm.IsRetryableStatus("aborted") || vm.IsRetryableStatus("passed") {
		t.Error("aborted and passed steps are not")
	}
}

func TestFailedSteps_Given_mixed_statuses_When_listed_Then_failed_ids_come_sorted(t *testing.T) {
	statuses := map[string]string{"c": "aborted", "a": "failed", "b": "passed", "d": "error"}

	got := vm.FailedSteps(statuses)

	if !slices.Equal(got, []string{"a", "c", "d"}) {
		t.Fatalf("got %v", got)
	}
	if got := vm.FailedSteps(nil); got == nil || len(got) != 0 {
		t.Fatalf("no statuses should give an empty list, got %v", got)
	}
}
