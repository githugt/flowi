// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// RunPattern is the newest n counted runs of a collection's flows, one letter each, oldest first: p for a run that
// passed, f for one that did not. Places with no run are n, in front, so the newest run is always the last one.
func RunPattern(runs []flowi.RunSummary, n int) string {
	counted := slices.DeleteFunc(slices.Clone(runs), func(r flowi.RunSummary) bool { return !r.Counted() })
	slices.SortStableFunc(counted, func(a, b flowi.RunSummary) int { return a.Started.Compare(b.Started) })
	counted = counted[max(0, len(counted)-n):]
	var out strings.Builder
	out.WriteString(strings.Repeat("n", n-len(counted)))
	for _, r := range counted {
		if r.Status == "passed" {
			out.WriteByte('p')
		} else {
			out.WriteByte('f')
		}
	}
	return out.String()
}

// SpecStanding is how a collection stands with its kept API descriptions, for its card.
type SpecStanding struct {
	State string // ok | changes | none | broken
	Text  string
	Hint  string
}

// StandingOf reads the standing from the number of kept descriptions, the number of request and schema files an
// update from them would change, the number of files with errors, and why a description could not be read (nil when all
// could). What is broken is said first: nothing else can be trusted until it is fixed.
func StandingOf(kept, changes, broken int, unread error) SpecStanding {
	switch {
	case broken > 0:
		return SpecStanding{State: "broken", Text: counted(broken, "broken file"), Hint: "The Problems panel says what is wrong with them."}
	case unread != nil:
		return SpecStanding{State: "broken", Text: "spec cannot be read", Hint: "Its update from spec says why."}
	case kept == 0:
		return SpecStanding{State: "none", Text: "no spec", Hint: "No API description was kept when this collection was imported."}
	case changes > 0:
		return SpecStanding{State: "changes", Text: counted(changes, "change") + " in spec", Hint: "Files that Update from spec would add, rewrite or remove."}
	}
	return SpecStanding{State: "ok", Text: "spec up to date", Hint: "The requests match the kept API description."}
}

// PlannedChanges is how many request and schema files a plan would add, rewrite or remove. The flows an import only
// suggests are left out: every plan offers them again, so they would never read as up to date.
func PlannedChanges(plan flowi.ImportPlan) int {
	n := 0
	for _, f := range plan.Files {
		if !f.Same && (f.Kind == flowi.PlannedRequest || f.Kind == flowi.PlannedSchema) {
			n++
		}
	}
	return n
}

// counted is "1 thing" or "3 things".
func counted(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}
