// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import "testing"

func TestHumanSize_Given_a_byte_count_When_formatted_Then_the_largest_unit_under_1000_is_used(t *testing.T) {
	// Before: no test; the unit was picked by an index that the linter read as running past the list.
	for n, want := range map[int64]string{
		0:                     "0 B",
		999:                   "999 B",
		1000:                  "1.0 kB",
		1500:                  "1.5 kB",
		2_000_000:             "2.0 MB",
		3_000_000_000:         "3.0 GB",
		4_000_000_000_000:     "4.0 TB",
		5_000_000_000_000_000: "5000.0 TB",
	} {
		if got := humanSize(n); got != want {
			t.Errorf("humanSize(%d) = %q, want %q", n, got, want)
		}
	}
}
