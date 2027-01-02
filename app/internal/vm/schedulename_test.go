// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestScheduleName_Given_a_title_When_named_Then_only_characters_a_schedule_takes_remain(t *testing.T) {
	// Before: "Flow from requests" was filled in as it was and refused on save.
	for title, want := range map[string]string{
		"Flow from requests":      "Flow-from-requests",
		"User creation (example)": "User-creation-example",
		".hidden / flow.":         "hidden-flow",
		"Café daily":              "Café-daily",
		"login_v1.2":              "login_v1.2",
		"( )":                     "schedule",
		strings.Repeat("a", 80):   strings.Repeat("a", 64),
	} {
		if got := vm.ScheduleName(title); got != want {
			t.Errorf("%q named %q, want %q", title, got, want)
		}
	}
}
