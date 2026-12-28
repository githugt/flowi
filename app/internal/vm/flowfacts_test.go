// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "testing"

func TestFlowFacts(t *testing.T) {
	cases := []struct {
		steps  int
		median string
		want   string
	}{
		// Before: the header had no line about the flow's size or its usual time.
		{5, "1.9 s", "Five steps, usually 1.9 s"},
		{5, "", "Five steps"},
		{1, "300 ms", "One step, usually 300 ms"},
		{0, "", "No steps"},
		{13, "2 s", "13 steps, usually 2 s"},
	}
	for _, tc := range cases {
		if got := FlowFacts(tc.steps, tc.median); got != tc.want {
			t.Errorf("FlowFacts(%d, %q) = %q, want %q", tc.steps, tc.median, got, tc.want)
		}
	}
}
