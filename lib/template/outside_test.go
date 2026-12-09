// SPDX-License-Identifier: Apache-2.0

package template

import "testing"

func TestCutOutside_Given_a_fallback_in_a_template_When_cut_at_the_query_mark_Then_the_template_stays_whole(t *testing.T) {
	// Before: URLs were cut at the first "?", which is the one of "??".
	cases := []struct{ in, before, after string }{
		{"/orders/{{id ?? 'a?b'}}", "/orders/{{id ?? 'a?b'}}", ""},
		{"/orders/{{id ?? '}}'}}?x=1", "/orders/{{id ?? '}}'}}", "x=1"},
		{"/orders?x={{y ?? 'z'}}", "/orders", "x={{y ?? 'z'}}"},
		{"/orders", "/orders", ""},
	}
	for _, c := range cases {
		// Act
		before, after, _ := CutOutside(c.in, '?')

		// Assert
		if before != c.before || after != c.after {
			t.Errorf("CutOutside(%q) = %q, %q; want %q, %q", c.in, before, after, c.before, c.after)
		}
	}
}
