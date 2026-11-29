// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import "testing"

func TestRunSummary_should_count_the_steps_by_how_they_ended(t *testing.T) {
	cases := []struct {
		name   string
		status string
		steps  map[string]string
		warns  int
		want   string
	}{
		{"all passed", "passed", map[string]string{"a": "passed", "b": "passed"}, 0, "passed · 2 passed · seed 7"},
		{"a passing run with warnings", "passed", map[string]string{"a": "passed"}, 2, "passed · 1 passed, 2 warnings · seed 7"},
		{"one warning and nothing counted", "passed", map[string]string{}, 1, "passed · 1 warning · seed 7"},
		{"a failure", "failed", map[string]string{"a": "passed", "b": "failed", "c": "error", "d": "skipped"}, 0, "failed · 1 passed, 2 failed, 1 not run · seed 7"},
		{"nothing ran", "cancelled", map[string]string{}, 0, "cancelled · seed 7"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := runSummary(c.status, 7, c.steps, c.warns); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
