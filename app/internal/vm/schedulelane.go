// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"slices"
	"time"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

// A schedule's lane is one day wide with now a little left of the middle: what ran in the hours behind, and what fires in
// the hours ahead. At nine in the morning it is exactly today, and at any other hour it is never an empty strip.
const (
	laneSpan   = 24 * time.Hour
	laneBehind = 9 * time.Hour
	// laneSlot is the narrowest thing a lane draws: a schedule that fires every minute is one mark per half hour.
	laneSlot  = 30 * time.Minute
	weekSpan  = 7 * 24 * time.Hour
	laneHours = 8 // the labels over the lanes, one every three hours
)

// LaneMark is one mark on a lane: where it sits (0 to 1) and, for a run that happened, how it ended.
type LaneMark struct {
	At     float64
	Status string
}

// Lane is one schedule's day.
type Lane struct {
	Past  []LaneMark
	Ahead []LaneMark
	// Note says when it fires next, for a schedule that neither ran nor fires within the lane: "next run Monday 06:00".
	Note string
}

// LaneStart is the time at the left edge of the lanes: a whole hour, nine hours or so behind now.
func LaneStart(now time.Time) time.Time {
	t := now.Add(-laneBehind)
	// Not Truncate: it cuts in UTC, which in a zone half an hour off is half past on the clock.
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), 0, 0, 0, t.Location())
}

// LaneNow is where now sits on the lanes, 0 to 1.
func LaneNow(now time.Time) float64 { return laneAt(now, LaneStart(now)) }

// LaneHours are the clock times written over the lanes.
func LaneHours(now time.Time) []string {
	start := LaneStart(now)
	out := make([]string, laneHours)
	for i := range out {
		out[i] = start.Add(time.Duration(i) * laneSpan / laneHours).Format("15:04")
	}
	return out
}

// ScheduleLane lays one schedule's recent runs and coming firings on its lane. runs are the runs of its flow in its
// environment, in any order.
func ScheduleLane(s model.Schedule, runs []RunMark, now time.Time) Lane {
	start := LaneStart(now)
	lane := Lane{Past: pastMarks(runs, start, now), Ahead: []LaneMark{}}
	if s.Disabled {
		return lane
	}
	job, err := scheduler.NewJob(s)
	if err != nil {
		return lane
	}
	end, last := start.Add(laneSpan), -1
	next := job.Next(now)
	for at := next; !at.IsZero() && at.Before(end); at = job.Next(at) {
		if slot := int(at.Sub(start) / laneSlot); slot != last {
			lane.Ahead, last = append(lane.Ahead, LaneMark{At: laneAt(at, start)}), slot
		}
	}
	if len(lane.Past) == 0 && len(lane.Ahead) == 0 && !next.IsZero() {
		lane.Note = "next run " + next.Local().Format("Monday 15:04")
	}
	return lane
}

// pastMarks is one mark per slot that had a run, in the colour of the worst of them.
func pastMarks(runs []RunMark, start, now time.Time) []LaneMark {
	worst := map[int]RunMark{}
	for _, r := range runs {
		if r.At.Before(start) || r.At.After(now) {
			continue
		}
		slot := int(r.At.Sub(start) / laneSlot)
		if have, ok := worst[slot]; !ok || rankOf(r.Status) > rankOf(have.Status) {
			worst[slot] = r
		}
	}
	slots := make([]int, 0, len(worst))
	for slot := range worst {
		slots = append(slots, slot)
	}
	slices.Sort(slots)
	out := make([]LaneMark, 0, len(slots))
	for _, slot := range slots {
		out = append(out, LaneMark{At: laneAt(worst[slot].At, start), Status: worst[slot].Status})
	}
	return out
}

func rankOf(status string) int {
	switch {
	case (LastRun{Status: status}).Bad():
		return 2
	case status == "passed":
		return 0
	}
	return 1
}

func laneAt(at, start time.Time) float64 { return float64(at.Sub(start)) / float64(laneSpan) }

// ScheduleSummary is the four figures over the schedules.
type ScheduleSummary struct {
	PassRate  int // the share of the last week's finished runs that passed, 0 to 100; -1 when none finished
	Attention int // enabled schedules whose last run went wrong, whose next will, or whose flow is gone
	NextName  string
	NextIn    string // "44 m", "1 h 44 m" or "3 d"; "" when nothing will fire
}

// SummariseSchedules reads the figures from where the schedules stand. A run that two schedules share counts once.
func SummariseSchedules(standings []ScheduleStanding, schedules []model.Schedule, now time.Time) ScheduleSummary {
	out := ScheduleSummary{PassRate: -1}
	seen := map[string]bool{}
	passed, finished := 0, 0
	for _, st := range standings {
		if !st.Disabled && needsAttention(st) {
			out.Attention++
		}
		for _, r := range st.Runs {
			key := string(st.Flow.ID) + "/" + r.ID
			if seen[key] || now.Sub(r.At) > weekSpan || r.Status == StatusRunning || r.Status == "cancelled" || r.Status == "skipped" {
				continue
			}
			seen[key], finished = true, finished+1
			if r.Status == "passed" {
				passed++
			}
		}
	}
	if finished > 0 {
		out.PassRate = passed * 100 / finished
	}
	var soonest time.Time
	for _, s := range schedules {
		if next, _ := ScheduleOutlook(s, now); !next.IsZero() && (soonest.IsZero() || next.Before(soonest)) {
			soonest, out.NextName = next, s.Name
		}
	}
	if !soonest.IsZero() {
		out.NextIn = untilWords(soonest.Sub(now))
	}
	return out
}

func needsAttention(st ScheduleStanding) bool {
	return !st.Found || len(st.Needs) > 0 || (st.Last != nil && st.Last.Bad())
}

// untilWords is a wait in the two largest parts that matter.
func untilWords(d time.Duration) string {
	minutes := max(1, int((d+time.Minute-1)/time.Minute))
	switch {
	case minutes < 60:
		return fmt.Sprintf("%d m", minutes)
	case minutes < 24*60:
		return fmt.Sprintf("%d h %d m", minutes/60, minutes%60)
	}
	return fmt.Sprintf("%d d", minutes/(24*60))
}

// AgoWords says how long ago something happened: "just now", "5 m ago", "2 h ago", then by the calendar.
func AgoWords(then, now time.Time) string {
	d := now.Sub(then)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d m ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d/time.Hour))
	}
	day := func(t time.Time) time.Time {
		y, m, dd := t.In(now.Location()).Date()
		return time.Date(y, m, dd, 12, 0, 0, 0, time.UTC)
	}
	if days := int(day(now).Sub(day(then)) / (24 * time.Hour)); days > 1 {
		return fmt.Sprintf("%d days ago", days)
	}
	return "yesterday"
}
