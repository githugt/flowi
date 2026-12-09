// SPDX-License-Identifier: Apache-2.0

package template

import "strings"

// IndexOutside is the index of the first c in s that is not inside {{ }} (or a
// quoted string within it), or -1. A URL is cut with it: the "?" of
// {{id ?? 'x'}} does not start the query.
func IndexOutside(s string, c byte) int {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		switch {
		case depth > 0 && quote != 0:
			switch s[i] {
			case '\\':
				i++ // skip the escaped character
			case quote:
				quote = 0
			}
		case depth > 0 && (s[i] == '"' || s[i] == '\''):
			quote = s[i]
		case strings.HasPrefix(s[i:], "{{"):
			depth++
			i++
		case depth > 0 && strings.HasPrefix(s[i:], "}}"):
			depth--
			i++
		case depth == 0 && s[i] == c:
			return i
		}
	}
	return -1
}

// CutOutside is strings.Cut at the first c outside {{ }}.
func CutOutside(s string, c byte) (before, after string, found bool) {
	if i := IndexOutside(s, c); i >= 0 {
		return s[:i], s[i+1:], true
	}
	return s, "", false
}
