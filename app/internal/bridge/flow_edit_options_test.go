// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"
)

func TestSetConcurrentAndClose_Given_a_request_step_When_toggled_Then_the_form_reflects_both(t *testing.T) {
	flows, v, pub := openTwoUnits(t)
	flows.Select(v.Node, "login")

	flows.SetConcurrent(v.Node, true)
	flows.SetClose(v.Node, true)
	step := lastView(pub).Form.Step

	if !step.Concurrent || step.Call == nil || !step.Call.Close {
		t.Fatalf("concurrent %v, call %+v", step.Concurrent, step.Call)
	}
}
