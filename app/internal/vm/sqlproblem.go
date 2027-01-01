// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
	"unicode/utf16"
)

// SQLPlace is where in a statement something is wrong, as the page shows it: the line at fault split around the part,
// and the part's place in the text box.
type SQLPlace struct {
	Line, Column      int // from 1; 0 when the statement as a whole is at fault
	Before, At, After string
	// Start and End select the part in a text box, which counts UTF-16 units.
	Start, End int
}

// PlaceInSQL finds the line and column of the bytes from start to end of a statement.
func PlaceInSQL(statement string, start, end int) SQLPlace {
	if start < 0 || end < start || start > len(statement) {
		return SQLPlace{}
	}
	end = min(end, len(statement))
	from := strings.LastIndexByte(statement[:start], '\n') + 1
	to := len(statement)
	if n := strings.IndexByte(statement[start:], '\n'); n >= 0 {
		to = start + n
	}
	at := min(end, to) // a part that runs over lines is marked on its first
	units := func(s string) int { return len(utf16.Encode([]rune(s))) }
	return SQLPlace{
		Line:   strings.Count(statement[:start], "\n") + 1,
		Column: len([]rune(statement[from:start])) + 1,
		Before: statement[from:start], At: statement[start:at], After: statement[at:to],
		Start: units(statement[:start]), End: units(statement[:end]),
	}
}
