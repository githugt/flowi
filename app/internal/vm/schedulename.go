// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
	"unicode"
)

// scheduleNameMax is the longest name a schedule takes.
const scheduleNameMax = 64

// ScheduleName is title as a name a schedule accepts: letters, digits, '.', '_' and '-', with a dash where anything
// else stood.
//
// Before: the Run window filled in the flow's own name, spaces and all, and saving the schedule refused it.
func ScheduleName(title string) string {
	var b strings.Builder
	n, gap := 0, false
	for _, r := range title {
		if n >= scheduleNameMax {
			break
		}
		if !strings.ContainsRune("._-", r) && !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsDigit(r) {
			gap = n > 0
			continue
		}
		if gap && n+1 < scheduleNameMax {
			b.WriteByte('-')
			n++
		}
		gap = false
		b.WriteRune(r)
		n++
	}
	if name := strings.Trim(b.String(), ".-"); name != "" {
		return name
	}
	return "schedule"
}
