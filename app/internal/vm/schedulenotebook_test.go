// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func notebookSchedule() model.Schedule {
	return model.Schedule{Name: "morning", Notebook: "guides/morning", Cron: "0 8 * * *", Env: "local"}
}

// morningBackend has one notebook whose last scheduled run failed.
func morningBackend(started time.Time) *vmtest.Backend {
	return &vmtest.Backend{
		NotebookNames: map[model.ID][]string{"C1": {"guides/morning"}},
		NotebookRunList: map[string][]flowi.RunSummary{"guides/morning": {
			{ID: "n2", Status: "failed", Note: "block 1: 500 Internal Server Error", Trigger: "schedule:morning", Env: "local", Started: started},
		}},
	}
}

// Before: a schedule was only ever looked up among the flows, so one that ran a notebook read as broken.
func TestScheduleStandings_Given_a_notebook_schedule_When_read_Then_it_carries_the_notebooks_last_run(t *testing.T) {
	b := morningBackend(at().Add(-time.Hour))

	got := vm.ScheduleStandingsAt(b, []model.Schedule{notebookSchedule()}, shopCollections(), at())

	if len(got) != 1 || !got[0].Found || got[0].Notebook.Label() != "Shop › guides/morning" {
		t.Fatalf("standing %+v", got)
	}
	if last := got[0].Last; last == nil || !last.Bad() || last.Note != "block 1: 500 Internal Server Error" || len(got[0].History) != 1 {
		t.Fatalf("last %+v", last)
	}
	items := vm.NeedsYou(got, nil)
	if len(items) != 1 || items[0].Run != "" || items[0].Notebook.Name != "guides/morning" ||
		!strings.Contains(items[0].Detail, "Ran notebook guides/morning") || !strings.Contains(items[0].Detail, "500 Internal Server Error") {
		t.Fatalf("items %+v", items)
	}
}

func TestScheduleStandings_Given_a_notebook_that_is_not_there_Then_it_needs_a_look(t *testing.T) {
	got := vm.ScheduleStandings(&vmtest.Backend{}, []model.Schedule{notebookSchedule()}, shopCollections())

	items := vm.NeedsYou(got, nil)

	if len(items) != 1 || items[0].Title != "morning runs a notebook that cannot be found" {
		t.Fatalf("items %+v", items)
	}
}

func TestSinceSummary_Given_a_scheduled_notebook_ran_Then_it_is_counted_as_a_notebook(t *testing.T) {
	now := at()
	b := morningBackend(now.Add(-time.Hour))

	got := vm.SinceSummary(b, shopCollections(), []model.Schedule{notebookSchedule()}, now.Add(-2*time.Hour), now)

	if got.Scheduled != 1 || got.ScheduledFailed != 1 || got.NotebooksFailed != 1 || got.FlowsFailed != 0 || got.Chips()[0].Text != "1 notebook failed" {
		t.Fatalf("since %+v %+v", got, got.Chips())
	}
}

func TestSchedules_Given_a_notebook_schedule_When_run_now_Then_the_run_is_recorded_and_listed(t *testing.T) {
	b := sampleBackend()
	b.NotebookNames = map[model.ID][]string{b.Cols[0].Manifest.ID: {"guides/morning"}}
	b.ScheduleList = []model.Schedule{notebookSchedule()}
	s, w := newSchedules(t, b)

	if err := s.RunNotebookNow("morning"); err != nil {
		t.Fatal(err)
	}
	w.Wait()

	got := s.Standings()
	if s.NotebookRunning("morning") || len(got) != 1 || got[0].Last == nil || got[0].Last.Trigger != "app" || got[0].Last.Env != "local" {
		t.Fatalf("standing %+v", got)
	}
}

func TestSchedules_Given_a_notebook_that_cannot_run_When_run_now_Then_the_reason_is_shown(t *testing.T) {
	b := sampleBackend()
	b.NotebookNames = map[model.ID][]string{b.Cols[0].Manifest.ID: {"guides/morning"}}
	b.ScheduleList = []model.Schedule{notebookSchedule()}
	b.NotebookErr = errors.New("the notebook cannot be read")
	s, w := newSchedules(t, b)

	err := s.RunNotebookNow("morning")
	w.Wait()

	if err != nil || s.NotebookRunning("morning") || !strings.Contains(s.Err(), "cannot be read") {
		t.Fatalf("err %v, shown %q", err, s.Err())
	}
	if s.RunNotebookNow("nobody") == nil {
		t.Fatal("an unknown schedule ran")
	}
}
