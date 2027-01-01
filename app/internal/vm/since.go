// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// Since is what the workspace's flows did after a moment: the runs saved since, how they ended, and how many of them a
// schedule started.
//
// Before: the Home page said what was wrong now, and nothing about what happened while the person was away, so a night of
// scheduled runs that all passed and a night in which the runner never started looked the same.
type Since struct {
	Runs            int // runs of the flows themselves (not parts of them, not checks) that started after the moment
	Passed          int
	Failed          int // went wrong: failed, ended with an error, aborted, or never recorded an ending
	Scheduled       int // of Runs, the ones a schedule started
	ScheduledFailed int
	FlowsFailed     int  // flows with at least one failed run
	NotebooksFailed int  // scheduled notebooks with at least one failed run
	Capped          bool // some flow had more new runs than were read, so the counts are a floor
	Schedules       int  // the schedules that are on, so "none fired" can be told from "none are set up"
}

// SinceChip is one phrase of the summary and how much it matters.
type SinceChip struct {
	Text  string
	Level string // "fail", "warn", "ok" or "" for a plain fact
}

// sinceLooks is how many of a flow's newest runs are read to count what happened since: the library keeps 50 by default.
const sinceLooks = 50

// SinceBackend is what SinceSummary reads.
type SinceBackend interface {
	SavedRunsBackend
	ScheduledNotebooksBackend
}

// SinceSummary counts what happened in the flows of cols after `since`. It reads run reports, so call it off the UI
// goroutine. A report that started in the future of `now` (a clock that went back) is counted: it is still after `since`.
func SinceSummary(b SinceBackend, cols []model.Collection, schedules []model.Schedule, since, now time.Time) Since {
	var out Since
	for _, sc := range schedules {
		if !sc.Disabled {
			out.Schedules++
		}
	}
	for _, f := range FlowOptionsOf(cols) {
		if out.count(b.FlowRuns(flowi.FlowTarget{Collection: f.CollectionID, Flow: f.ID}, sinceLooks), since, now) {
			out.FlowsFailed++
		}
	}
	// A notebook's runs are recorded apart from the flows'. Only the scheduled ones are read, each once.
	var notebooks []NotebookOption
	seen := map[NotebookOption]bool{}
	for _, sc := range schedules {
		if sc.Notebook == "" {
			continue
		}
		if notebooks == nil {
			notebooks = NotebookOptionsOf(b, cols)
		}
		i := MatchNotebookIn(notebooks, sc)
		if i < 0 || seen[notebooks[i]] {
			continue
		}
		seen[notebooks[i]] = true
		if out.count(b.NotebookRuns(notebooks[i].CollectionID, notebooks[i].Name, sinceLooks), since, now) {
			out.NotebooksFailed++
		}
	}
	return out
}

// count adds the runs that started after since, newest first, and says whether one of them went wrong.
func (s *Since) count(runs []flowi.RunSummary, since, now time.Time) (failed bool) {
	fresh := 0
	for _, r := range runs {
		if !r.Counted() || !r.Started.After(since) {
			continue
		}
		fresh++
		s.Runs++
		scheduled := strings.HasPrefix(r.Trigger, "schedule:")
		if scheduled {
			s.Scheduled++
		}
		last := LastRun{Status: settledStatus(r.Status, r.Started, now)}
		switch {
		case last.Bad():
			s.Failed++
			failed = true
			if scheduled {
				s.ScheduledFailed++
			}
		case last.Status == "passed":
			s.Passed++
		}
	}
	// Reports come newest first and are not pruned by age: if every one read is newer than the moment, older ones may be too.
	if len(runs) == sinceLooks && fresh == len(runs) {
		s.Capped = true
	}
	return failed
}

// Quiet says nothing ran since: there is nothing to report but that.
func (s Since) Quiet() bool { return s.Runs == 0 }

// Chips says what happened, worst first.
func (s Since) Chips() []SinceChip {
	var out []SinceChip
	more := ""
	if s.Capped {
		more = "at least "
	}
	if s.FlowsFailed > 0 {
		out = append(out, SinceChip{Text: more + plural(s.FlowsFailed, "flow") + " failed", Level: "fail"})
	}
	if s.NotebooksFailed > 0 {
		out = append(out, SinceChip{Text: more + plural(s.NotebooksFailed, "notebook") + " failed", Level: "fail"})
	}
	switch {
	case s.Scheduled > 0:
		level := "ok"
		if s.ScheduledFailed > 0 {
			level = "warn"
		}
		text := more + plural(s.Scheduled, "scheduled run") + " fired"
		if s.ScheduledFailed == 0 {
			text += ", all passed"
		} else {
			text += fmt.Sprintf(", %d failed", s.ScheduledFailed)
		}
		out = append(out, SinceChip{Text: text, Level: level})
	case s.Schedules > 0:
		// Schedules fire only while the window or `flowi serve` runs: say it rather than leave the person to assume.
		out = append(out, SinceChip{Text: "no scheduled run fired", Level: "warn"})
	}
	if other := s.Runs - s.Scheduled; other > 0 {
		out = append(out, SinceChip{Text: more + plural(other, "run") + " by hand, the command line or a trigger"})
	}
	return out
}
