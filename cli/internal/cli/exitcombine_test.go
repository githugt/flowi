// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import "testing"

func TestCombineExits_should_not_let_one_kind_of_failure_hide_another(t *testing.T) {
	// Before: the result was the highest code, so a network error (4) hid a failed assertion (1).
	cases := []struct {
		name  string
		codes []int
		want  int
	}{
		{"nothing ran", nil, ExitOK},
		{"all passed", []int{0, 0}, ExitOK},
		{"failures only", []int{0, 1, 1}, ExitFailed},
		{"system only", []int{4, 0}, ExitSystem},
		{"failure and system error", []int{4, 1}, ExitMixed},
		{"cancelled wins", []int{1, 4, 3}, ExitCancelled},
	}
	for _, c := range cases {
		if got := combineExits(c.codes); got != c.want {
			t.Errorf("%s: got %d, want %d", c.name, got, c.want)
		}
	}
}
