// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// standingBackend answers FlowRuns and PreflightFlow per flow and per environment, which the fake does not.
type standingBackend struct {
	*vmtest.Backend
	runs      map[model.ID][]flowi.RunSummary
	needs     map[string][]flowi.Need // by environment
	vaultDown bool
	asked     map[model.ID]int // FlowRuns calls by flow
	limits    []int
}

func (b *standingBackend) FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary {
	if b.asked == nil {
		b.asked = map[model.ID]int{}
	}
	b.asked[t.Flow]++
	b.limits = append(b.limits, limit)
	return b.runs[t.Flow]
}

func (b *standingBackend) PreflightFlow(_ flowi.FlowTarget, env string, _ *model.Flow) ([]flowi.Need, error) {
	return append([]flowi.Need(nil), b.needs[env]...), nil
}

func (b *standingBackend) Secrets() ([]flowi.SecretInfo, error) {
	if b.vaultDown {
		return nil, errors.New("the vault is locked")
	}
	return nil, nil
}

func shopCollections() []model.Collection {
	return []model.Collection{{
		Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}},
		Flows: []model.Flow{
			{Meta: model.Meta{ID: "F1", Name: "Soak"}, Path: "soak"},
			{Meta: model.Meta{ID: "F2", Name: "Checkout"}, Path: "checkout"},
		},
	}}
}

func at() time.Time { return time.Date(2026, 12, 4, 3, 0, 0, 0, time.UTC) }

func run(id, status, trigger, env string, ago time.Duration) flowi.RunSummary {
	return flowi.RunSummary{ID: id, Status: status, Trigger: trigger, Env: env, Started: at().Add(-ago), Duration: 6*time.Minute + 12*time.Second}
}

func TestScheduleStandings_Given_a_failed_last_run_When_read_Then_the_schedule_carries_it(t *testing.T) {
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{
		"F1": {run("R3", "failed", "schedule:nightly", "staging", time.Hour), run("R2", "passed", "schedule:nightly", "staging", 25*time.Hour)},
	}}
	schedules := []model.Schedule{{Name: "nightly", Flow: "soak", Collection: "Shop", Env: "staging"}}

	got := vm.ScheduleStandings(b, schedules, shopCollections())

	if len(got) != 1 || !got[0].Found || got[0].Flow.ID != "F1" {
		t.Fatalf("standing %+v", got)
	}
	last := got[0].Last
	if last == nil || last.ID != "R3" || !last.Bad() || last.Duration != 6*time.Minute+12*time.Second {
		t.Fatalf("last run %+v", last)
	}
}

func TestScheduleStandings_Given_a_part_run_newer_than_the_whole_one_When_read_Then_the_whole_run_is_the_result(t *testing.T) {
	// Before: nothing read the runs of a schedule at all. The newest report may be one step made for debugging, which is
	// not the schedule's state, as the collection page already holds.
	part := run("R9", "passed", "app", "staging", time.Minute)
	part.Purpose = "step"
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": {part, run("R8", "failed", "schedule:nightly", "staging", time.Hour)}}}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "nightly", Flow: "soak", Env: "staging"}}, shopCollections())

	if got[0].Last == nil || got[0].Last.ID != "R8" {
		t.Fatalf("last run %+v, want the whole run R8", got[0].Last)
	}
}

func TestScheduleStandings_Given_a_run_in_another_environment_When_the_schedule_names_one_Then_it_is_not_its_result(t *testing.T) {
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": {run("R2", "passed", "app", "local", time.Minute), run("R1", "failed", "schedule:nightly", "staging", time.Hour)}}}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "nightly", Flow: "soak", Env: "staging"}}, shopCollections())

	if got[0].Last == nil || got[0].Last.ID != "R1" {
		t.Fatalf("last run %+v, want R1: a pass against local says nothing about staging", got[0].Last)
	}
}

func TestScheduleStandings_Given_two_schedules_of_one_flow_When_read_Then_its_runs_are_read_once(t *testing.T) {
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{}}
	schedules := []model.Schedule{{Name: "a", Flow: "soak"}, {Name: "b", Flow: "soak"}}

	vm.ScheduleStandings(b, schedules, shopCollections())

	if b.asked["F1"] != 1 {
		t.Fatalf("FlowRuns asked %d times", b.asked["F1"])
	}
}

func TestScheduleStandings_Given_a_flow_that_does_not_exist_Then_it_is_not_found(t *testing.T) {
	b := &standingBackend{Backend: &vmtest.Backend{}}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "ghost", Flow: "nowhere"}}, shopCollections())

	if got[0].Found || got[0].Last != nil {
		t.Fatalf("standing %+v", got[0])
	}
}

func TestScheduleStandings_Given_a_missing_secret_value_but_a_locked_vault_Then_it_is_not_reported(t *testing.T) {
	// Before (in the library): a vault that could not be read made every declared secret "have no value". On the Home page
	// that would be a warning for every schedule the moment the vault is locked.
	needs := map[string][]flowi.Need{"staging": {{Kind: flowi.NeedSecretValue, Name: "token"}, {Kind: flowi.NeedVariable, Name: "region"}}}
	schedules := []model.Schedule{{Name: "nightly", Flow: "soak", Env: "staging"}}

	locked := vm.ScheduleStandings(&standingBackend{Backend: &vmtest.Backend{}, needs: needs, vaultDown: true}, schedules, shopCollections())
	open := vm.ScheduleStandings(&standingBackend{Backend: &vmtest.Backend{}, needs: needs}, schedules, shopCollections())

	if len(locked[0].Needs) != 1 || locked[0].Needs[0].Name != "region" {
		t.Errorf("locked vault: needs %+v, want only the variable", locked[0].Needs)
	}
	if len(open[0].Needs) != 2 {
		t.Errorf("open vault: needs %+v", open[0].Needs)
	}
}

func TestScheduleStandings_Given_no_environment_or_a_disabled_schedule_Then_nothing_is_checked(t *testing.T) {
	needs := map[string][]flowi.Need{"": {{Kind: flowi.NeedVariable, Name: "x"}}, "staging": {{Kind: flowi.NeedVariable, Name: "x"}}}
	b := &standingBackend{Backend: &vmtest.Backend{}, needs: needs}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "d", Flow: "soak"}, {Name: "off", Flow: "soak", Env: "staging", Disabled: true}}, shopCollections())

	if len(got[0].Needs)+len(got[1].Needs) != 0 {
		t.Fatalf("needs %+v %+v", got[0].Needs, got[1].Needs)
	}
}

func TestUnattendedFailures_Given_flows_run_by_others_When_listed_Then_only_a_recent_failure_of_an_unscheduled_flow_shows(t *testing.T) {
	now := at().Add(time.Hour)
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{
		"F1": {run("A", "failed", "schedule:nightly", "staging", time.Hour)}, // scheduled: the schedule reports it
		"F2": {run("B", "failed", "trigger:ci", "staging", 2*time.Hour)},
	}}
	schedules := []model.Schedule{{Name: "nightly", Flow: "soak"}}

	got := vm.UnattendedFailures(b, shopCollections(), schedules, now, 14*24*time.Hour)

	if len(got) != 1 || got[0].Flow.ID != "F2" || got[0].Last.ID != "B" {
		t.Fatalf("unattended %+v", got)
	}
	for _, l := range b.limits {
		if l == 0 {
			t.Fatalf("every flow's whole history was read (limit 0): %v", b.limits)
		}
	}
}

func TestUnattendedFailures_Given_my_own_run_or_an_old_or_passing_one_Then_it_stays_quiet(t *testing.T) {
	now := at().Add(time.Hour)
	cases := map[string]flowi.RunSummary{
		"by the window":  run("A", "failed", "app", "staging", time.Hour),
		"trigger absent": run("B", "failed", "", "staging", time.Hour),
		"passed":         run("C", "passed", "cli", "staging", time.Hour),
		"cancelled":      run("D", "cancelled", "cli", "staging", time.Hour),
		"old":            run("E", "failed", "cli", "staging", 30*24*time.Hour),
	}
	for name, r := range cases {
		b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F2": {r}}}

		got := vm.UnattendedFailures(b, shopCollections(), nil, now, 14*24*time.Hour)

		if len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

func TestNeedsYou_Given_nothing_wrong_Then_it_is_empty(t *testing.T) {
	standings := []vm.ScheduleStanding{{Name: "ok", Found: true, Last: &vm.LastRun{ID: "R1", Status: "passed"}}, {Name: "off", Disabled: true, Found: true, Last: &vm.LastRun{ID: "R2", Status: "failed"}}}

	got := vm.NeedsYou(standings, nil)

	if len(got) != 0 {
		t.Fatalf("a passing schedule and a disabled one said %+v", got)
	}
}

func TestNeedsYou_Given_failures_and_missing_values_When_listed_Then_the_worst_come_first_with_what_opens_them(t *testing.T) {
	flow := vm.FlowOption{Collection: "Shop", CollectionID: "C1", ID: "F1", Path: "soak"}
	standings := []vm.ScheduleStanding{
		{Name: "weekly", Env: "prod", Found: true, Flow: flow, Needs: []flowi.Need{{Kind: flowi.NeedSecretValue, Name: "token"}, {Kind: flowi.NeedVariable, Name: "region"}}},
		{Name: "older", Found: true, Flow: flow, Last: &vm.LastRun{ID: "R1", Status: "failed", Env: "staging", Trigger: "schedule:older", At: at().Add(-5 * time.Hour), Duration: 1500 * time.Millisecond}},
		{Name: "nightly", Found: true, Flow: flow, Last: &vm.LastRun{ID: "R7", Status: "aborted", Env: "staging", Trigger: "schedule:nightly", At: at(), Duration: 6*time.Minute + 12*time.Second}},
		{Name: "ghost"},
	}

	got := vm.NeedsYou(standings, nil)

	var titles []string
	for _, i := range got {
		titles = append(titles, i.Title)
	}
	want := []string{"nightly did not finish", "older failed", "ghost runs a flow that cannot be found", "weekly will fail in prod"}
	if len(got) != 4 || got[0].Title != want[0] || got[1].Title != want[1] {
		t.Fatalf("titles %q, want fails first, newest first, then warnings: %q", titles, want)
	}
	nightly := got[0]
	if nightly.Run != "R7" || nightly.Flow.ID != "F1" || nightly.Kind != vm.AttentionUnfinished || nightly.Level != "fail" || nightly.ID != "unfinished:R7" {
		t.Errorf("nightly %+v", nightly)
	}
	if nightly.Detail != "Ran soak in staging, started by schedule nightly, 6 m 12 s." {
		t.Errorf("detail %q", nightly.Detail)
	}
	weekly := got[3]
	if weekly.Kind != vm.AttentionMissing || weekly.Env != "prod" || len(weekly.Missing) != 2 {
		t.Fatalf("weekly %+v", weekly)
	}
	if m := weekly.Missing[0]; m.Name != "token" || !m.Secret || !m.Declared {
		t.Errorf("a secret that has no value is a row that exists: %+v", m)
	}
	if m := weekly.Missing[1]; m.Name != "region" || m.Secret || m.Declared {
		t.Errorf("a plain variable is a row to add: %+v", m)
	}
	if weekly.Detail != "Missing: token (no value) · region (not defined)." {
		t.Errorf("detail %q", weekly.Detail)
	}
}

func TestNeedsYou_Given_a_new_run_for_the_same_schedule_Then_the_item_id_changes(t *testing.T) {
	// A dismissal is keyed on the id, so a schedule that fails again tomorrow is not hidden by today's dismissal.
	flow := vm.FlowOption{ID: "F1", Path: "soak"}
	first := vm.NeedsYou([]vm.ScheduleStanding{{Name: "n", Found: true, Flow: flow, Last: &vm.LastRun{ID: "R1", Status: "failed"}}}, nil)
	second := vm.NeedsYou([]vm.ScheduleStanding{{Name: "n", Found: true, Flow: flow, Last: &vm.LastRun{ID: "R2", Status: "failed"}}}, nil)

	if first[0].ID == second[0].ID {
		t.Fatalf("both are %q", first[0].ID)
	}
}

func TestNeedsYou_Given_an_unattended_failure_Then_it_names_the_flow_and_opens_its_run(t *testing.T) {
	u := vm.UnattendedRun{Flow: vm.FlowOption{CollectionID: "C1", ID: "F2", Path: "checkout"}, Last: vm.LastRun{ID: "B", Status: "error", Trigger: "trigger:ci", Env: "staging", At: at(), Duration: 800 * time.Millisecond}}

	got := vm.NeedsYou(nil, []vm.UnattendedRun{u})

	if len(got) != 1 || got[0].Title != "checkout ended with an error" || got[0].Run != "B" || got[0].Schedule != "" {
		t.Fatalf("items %+v", got)
	}
}

func TestSchedules_Standings_Given_a_failed_run_of_the_flow_When_loaded_Then_the_screen_can_say_so(t *testing.T) {
	// Before: Load read the schedules and the trigger, and the screen had no way to say what the last run did.
	b := sampleBackend()
	b.ScheduleList = []model.Schedule{nightlySchedule()}
	b.RunList = []flowi.RunSummary{run("R1", "failed", "schedule:nightly", "local", time.Hour)}
	s, _ := newSchedules(t, b)

	got := s.Standings()

	if len(got) != 1 || got[0].Name != "nightly" || !got[0].Found || got[0].Last == nil || got[0].Last.Status != "failed" {
		t.Fatalf("standings %+v", got)
	}
}

func TestScheduleStandings_Given_a_run_with_no_ending_When_it_is_old_Then_it_is_unfinished_and_bad_and_when_recent_it_is_running(t *testing.T) {
	// Before: only "aborted" counted as not finished; a report with no status read as a word the screens had no text for.
	now := at().Add(time.Hour)
	old := run("OLD", "", "schedule:nightly", "staging", 10*time.Hour) // started 9 h before now
	recent := run("NEW", "running", "schedule:nightly", "staging", 30*time.Minute)
	schedules := []model.Schedule{{Name: "nightly", Flow: "soak", Env: "staging"}}

	stale := vm.ScheduleStandingsAt(&standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": {old}}}, schedules, shopCollections(), now)
	going := vm.ScheduleStandingsAt(&standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": {recent}}}, schedules, shopCollections(), now)

	if l := stale[0].Last; l.Status != vm.StatusUnfinished || !l.Bad() || !l.Unfinished() {
		t.Errorf("old report without an ending: %+v", l)
	}
	if l := going[0].Last; l.Status != vm.StatusRunning || l.Bad() || !l.Going() {
		t.Errorf("recent report without an ending: %+v", l)
	}
	items := vm.NeedsYou(stale, nil)
	if len(items) != 1 || items[0].Kind != vm.AttentionUnfinished || items[0].Title != "nightly did not finish" || !strings.Contains(items[0].Detail, "records no ending") {
		t.Errorf("items %+v", items)
	}
	if len(vm.NeedsYou(going, nil)) != 0 {
		t.Errorf("a run that is still going is not a problem")
	}
}

func TestScheduleStandings_Given_no_environment_named_When_a_default_is_set_Then_the_default_is_checked(t *testing.T) {
	// Before: a schedule with no environment was never checked, so a missing variable surfaced as a failed 3 a.m. run.
	fake := &vmtest.Backend{Values: map[string]any{"defaults.environment": "staging"}, Cols: shopCollections()}
	fake.Cols[0].Environments = []model.Environment{{Meta: model.Meta{Name: "staging"}, File: "staging.yaml"}}
	b := &standingBackend{Backend: fake, needs: map[string][]flowi.Need{"staging": {{Kind: flowi.NeedVariable, Name: "region"}}}}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "n", Flow: "soak"}}, shopCollections())

	if got[0].CheckEnv != "staging" || !got[0].CheckEnvDefault || len(got[0].Needs) != 1 {
		t.Fatalf("standing %+v", got[0])
	}
	items := vm.NeedsYou(got, nil)
	if len(items) != 1 || items[0].Env != "staging" || items[0].Title != "n will fail in staging" || !strings.Contains(items[0].Detail, "default environment") {
		t.Errorf("items %+v", items)
	}
}

func TestScheduleStandings_Given_no_environment_and_no_usable_default_Then_nothing_is_checked_and_it_says_why(t *testing.T) {
	needs := map[string][]flowi.Need{"ghost": {{Kind: flowi.NeedVariable, Name: "x"}}}
	noDefault := &standingBackend{Backend: &vmtest.Backend{}, needs: needs}
	missing := &standingBackend{Backend: &vmtest.Backend{Values: map[string]any{"defaults.environment": "ghost"}}, needs: needs}
	schedules := []model.Schedule{{Name: "n", Flow: "soak"}}

	a := vm.ScheduleStandings(noDefault, schedules, shopCollections())[0]
	c := vm.ScheduleStandings(missing, schedules, shopCollections())[0]

	if a.CheckEnv != "" || len(a.Needs) != 0 || !strings.Contains(a.CheckNote, "no default is set") {
		t.Errorf("no default: %+v", a)
	}
	if c.CheckEnv != "" || len(c.Needs) != 0 || !strings.Contains(c.CheckNote, "ghost does not exist") {
		t.Errorf("default that does not exist: %+v", c)
	}
}

func TestScheduleStandings_Given_many_runs_When_read_Then_the_strip_holds_the_newest_fourteen_oldest_first(t *testing.T) {
	var runs []flowi.RunSummary
	for i := 0; i < 20; i++ {
		runs = append(runs, run(fmt.Sprintf("R%02d", 20-i), "passed", "schedule:n", "staging", time.Duration(i+1)*time.Hour))
	}
	part := run("PART", "failed", "app", "staging", 30*time.Minute)
	part.Partial = true
	other := run("LOCAL", "failed", "app", "local", 40*time.Minute)
	b := &standingBackend{Backend: &vmtest.Backend{}, runs: map[model.ID][]flowi.RunSummary{"F1": append([]flowi.RunSummary{part, other}, runs...)}}

	got := vm.ScheduleStandings(b, []model.Schedule{{Name: "n", Flow: "soak", Env: "staging"}}, shopCollections())

	h := got[0].History
	if len(h) != 14 || h[0].ID != "R07" || h[13].ID != "R20" {
		t.Fatalf("history %+v", h)
	}
}

// Before: what had run lately was read one schedule at a time.
func TestRecentRuns_Given_two_schedules_of_one_flow_When_listed_Then_each_run_stands_once_newest_first(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 12, 22, h, 0, 0, 0, time.UTC) }
	flow := vm.FlowOption{ID: "F1"}
	standings := []vm.ScheduleStanding{
		{Name: "any", Flow: flow, History: []vm.RunMark{{ID: "R1", At: at(1)}, {ID: "R2", At: at(2)}}},
		{Name: "staging", Env: "staging", Flow: flow, History: []vm.RunMark{{ID: "R2", At: at(2)}}},
	}

	got := vm.RecentRuns(standings, 8)

	if len(got) != 2 || got[0].Mark.ID != "R2" || got[0].Schedule != "staging" || got[1].Schedule != "any" {
		t.Errorf("RecentRuns = %+v", got)
	}
}
