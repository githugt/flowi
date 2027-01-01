// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"context"
	"testing"

	"github.com/githugt/flowi/lib/engine"
)

func TestRunFlags_Given_approve_Then_the_run_goes_on_at_approve_steps_and_without_it_nobody_answers(t *testing.T) {
	// Before: there was no approve step; a flow that holds for a person needs the command line to say what to do.
	with, _, err := runFlags{approve: true}.options()
	if err != nil || with.Approve == nil {
		t.Fatalf("with --approve: %v", err)
	}
	if ok, _ := with.Approve(context.Background(), engine.Approval{Step: "ask"}); !ok {
		t.Fatal("--approve must go on")
	}
	without, _, err := runFlags{}.options()
	if err != nil || without.Approve != nil {
		t.Fatalf("without --approve nobody is asked, so the run fails at the step: %v", err)
	}
}
