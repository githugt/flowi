// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/githugt/flowi/lib/model"
)

func laneNoon() time.Time { return time.Date(2026, 10, 7, 12, 0, 0, 0, time.Local) } // a Wednesday

// Before: the screen listed when a schedule fired and nothing drew the day, so what had run and what was to come were read
// from two separate lists.
func TestScheduleLane_Given_runs_and_a_cron_When_laid_out_Then_the_past_and_what_is_ahead_sit_on_one_day(t *testing.T) {
	now := laneNoon()
	runs := []RunMark{
		{ID: "old", Status: "failed", At: now.Add(-30 * time.Hour)},
		{ID: "a", Status: "passed", At: now.Add(-6 * time.Hour)},
		{ID: "b", Status: "failed", At: now.Add(-6*time.Hour + time.Minute)},
	}

	lane := ScheduleLane(model.Schedule{Name: "n", Flow: "f", Cron: "0 18 * * *"}, runs, now)

	assert.Equal(t, []LaneMark{{At: 3.0/24 + 1.0/1440, Status: "failed"}}, lane.Past, "one mark per half hour, the worst of it, and nothing older than the lane")
	assert.Equal(t, []LaneMark{{At: 15.0 / 24}}, lane.Ahead)
	assert.InDelta(t, 9.0/24, LaneNow(now), 1e-9)
	assert.Equal(t, []string{"03:00", "06:00", "09:00", "12:00", "15:00", "18:00", "21:00", "00:00"}, LaneHours(now))
}

func TestScheduleLane_Given_a_schedule_far_ahead_When_laid_out_Then_the_lane_says_when(t *testing.T) {
	lane := ScheduleLane(model.Schedule{Name: "n", Flow: "f", Cron: "0 6 * * 1"}, nil, laneNoon())

	assert.Empty(t, lane.Ahead)
	assert.Equal(t, "next run Monday 06:00", lane.Note)
}

func TestScheduleLane_Given_a_schedule_every_minute_When_laid_out_Then_it_draws_one_mark_each_half_hour(t *testing.T) {
	lane := ScheduleLane(model.Schedule{Name: "n", Flow: "f", Cron: "* * * * *"}, nil, laneNoon())

	assert.LessOrEqual(t, len(lane.Ahead), 31)
}

func TestSummariseSchedules_Given_a_week_of_runs_When_summed_Then_it_counts_each_run_once_and_names_the_next(t *testing.T) {
	now := laneNoon()
	failed := RunMark{ID: "r2", Status: "failed", At: now.Add(-time.Hour)}
	shared := []RunMark{failed, {ID: "r1", Status: "passed", At: now.Add(-2 * time.Hour)}, {ID: "r0", Status: "failed", At: now.Add(-9 * 24 * time.Hour)}}
	last := &LastRun{ID: "r2", Status: "failed"}
	flow := FlowOption{ID: "F"}
	standings := []ScheduleStanding{
		{Name: "a", Found: true, Flow: flow, Last: last, Runs: shared},
		{Name: "b", Found: true, Flow: flow, Runs: shared},
		{Name: "off", Disabled: true},
	}

	got := SummariseSchedules(standings, []model.Schedule{{Name: "later", Flow: "f", Cron: "0 18 * * *"}, {Name: "soon", Flow: "f", Cron: "44 12 * * *"}}, now)

	assert.Equal(t, ScheduleSummary{PassRate: 50, Attention: 1, NextName: "soon", NextIn: "44 m"}, got)
}

func TestSummariseSchedules_Given_no_finished_runs_When_summed_Then_there_is_no_rate(t *testing.T) {
	got := SummariseSchedules(nil, nil, laneNoon())

	assert.Equal(t, -1, got.PassRate)
	assert.Empty(t, got.NextIn)
}

func TestAgoWords_Given_times_near_and_far_When_worded_Then_each_reads_as_a_person_would_say_it(t *testing.T) {
	// Before: n/a. The ledger showed only the date and time a run started.
	now := time.Date(2026, 12, 30, 15, 0, 0, 0, time.Local)
	for _, c := range []struct {
		back time.Duration
		want string
	}{{30 * time.Second, "just now"}, {5 * time.Minute, "5 m ago"}, {2*time.Hour + time.Minute, "2 h ago"}, {25 * time.Hour, "yesterday"}, {50 * time.Hour, "2 days ago"}} {
		if got := AgoWords(now.Add(-c.back), now); got != c.want {
			t.Errorf("%s back: got %q, want %q", c.back, got, c.want)
		}
	}
}
