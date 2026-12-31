// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"time"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

// unattendedWindow is how far back a failed run nobody watched is still news: a flow that a trigger call or the command
// line ran and that failed longer ago than this is left to the Runs tab.
const unattendedWindow = 14 * 24 * time.Hour

// runClock is how the screens write the time a run started: local time, as the other lists do.
const runClock = "2006-01-02 15:04"

// MissingValueView is a value a schedule's flow reads that its environment lacks.
type MissingValueView struct {
	Name     string `json:"name"`
	Secret   bool   `json:"secret"`   // the row to add is a secret row
	Declared bool   `json:"declared"` // the environment has the row already and only the value is missing
}

// NeedsYouItemView is one thing that needs the person, and what opens it.
type NeedsYouItemView struct {
	ID       string             `json:"id"`    // the same while the same thing is wrong, so a dismissal holds until something new happens
	Kind     string             `json:"kind"`  // failed, unfinished, missing or no-flow
	Level    string             `json:"level"` // fail or warn
	Title    string             `json:"title"`
	Detail   string             `json:"detail"`
	At       string             `json:"at"`       // when the run started, local time; "" for what is not a run
	Schedule string             `json:"schedule"` // the schedule, "" for a flow nobody schedules
	Node     string             `json:"node"`     // the flow's tree node or the notebook's tab, "" when none
	Notebook string             `json:"notebook"` // the notebook's name, "" for what is about a flow
	Run      string             `json:"run"`      // the run to open in the run inspector, "" when none
	Env      string             `json:"env"`
	Missing  []MissingValueView `json:"missing"`
}

// NeedsYouView is what the Home page leads with. Items is empty (not absent) when nothing needs the person.
type NeedsYouView struct {
	Items []NeedsYouItemView `json:"items"`
}

// NeedsYou reads what needs the person: schedules and unattended flows whose newest run went wrong or did not finish,
// and schedules whose environment lacks values. It reads run reports, so it runs off the actor; the page asks when it
// opens, and nothing runs in the background to find out sooner.
func (s *WelcomeService) NeedsYou() NeedsYouView {
	b := s.app.backend
	cols, schedules := b.Collections(), b.Schedules()
	standings := vm.ScheduleStandings(b, schedules, cols)
	unattended := vm.UnattendedFailures(b, cols, schedules, time.Now(), unattendedWindow)
	return needsYouViewOf(vm.NeedsYou(standings, unattended))
}

// SinceChipView is one phrase of "since you were last here".
type SinceChipView struct {
	Text  string `json:"text"`
	Level string `json:"level"` // fail, warn, ok or "" for a plain fact
}

// SinceView is what the flows did while the person was away.
type SinceView struct {
	At    string          `json:"at"`    // the moment asked about, local time, "2026-10-22 03:00"
	Quiet bool            `json:"quiet"` // no run was saved since: the page says so in one line
	Chips []SinceChipView `json:"chips"`
}

// Since reports what the flows did after the moment sinceMs (Unix milliseconds): the runs saved since, how many failed,
// how many a schedule started. The window keeps the moment of the last visit per workspace; Go only counts. It reads run
// reports, so it runs off the actor. A moment that is zero, negative or in the future says nothing is known and reports
// nothing (Quiet, no chips).
func (s *WelcomeService) Since(sinceMs int64) SinceView {
	now := time.Now()
	v := SinceView{Chips: []SinceChipView{}, Quiet: true}
	if sinceMs <= 0 || sinceMs > now.UnixMilli() {
		return v
	}
	since := time.UnixMilli(sinceMs)
	v.At = since.Local().Format(runClock)
	b := s.app.backend
	sum := vm.SinceSummary(b, b.Collections(), b.Schedules(), since, now)
	v.Quiet = sum.Quiet()
	for _, c := range sum.Chips() {
		v.Chips = append(v.Chips, SinceChipView{Text: c.Text, Level: c.Level})
	}
	return v
}

func needsYouViewOf(items []vm.AttentionItem) NeedsYouView {
	v := NeedsYouView{Items: []NeedsYouItemView{}}
	for _, i := range items {
		iv := NeedsYouItemView{ID: i.ID, Kind: i.Kind, Level: i.Level, Title: i.Title, Detail: i.Detail, Schedule: i.Schedule,
			Node: ranNodeOf(i.Flow, i.Notebook, i.Flow.ID != "" || i.Notebook.CollectionID != ""), Notebook: i.Notebook.Name, Run: i.Run, Env: i.Env, Missing: []MissingValueView{}}
		if !i.At.IsZero() {
			iv.At = i.At.Local().Format(runClock)
		}
		for _, m := range i.Missing {
			iv.Missing = append(iv.Missing, MissingValueView{Name: m.Name, Secret: m.Secret, Declared: m.Declared})
		}
		v.Items = append(v.Items, iv)
	}
	return v
}

// flowNodeOf is the tree node id of a flow, as the tree names it; "" when there is no flow.
func flowNodeOf(f vm.FlowOption, found bool) string {
	if !found || f.ID == "" {
		return ""
	}
	return "f:" + string(f.CollectionID) + ":" + string(f.ID)
}

// ranNodeOf is what a schedule runs as the window names it: a flow's tree node, or a notebook's tab; "" when it was not
// found.
func ranNodeOf(f vm.FlowOption, n vm.NotebookOption, found bool) string {
	if n.Name == "" {
		return flowNodeOf(f, found)
	}
	if !found {
		return ""
	}
	return "notebook:" + string(n.CollectionID) + "/" + n.Name
}

func standingOf(standings []vm.ScheduleStanding, name string) (vm.ScheduleStanding, bool) {
	for _, st := range standings {
		if st.Name == name {
			return st, true
		}
	}
	return vm.ScheduleStanding{}, false
}

func lastRunViewOf(r *vm.LastRun) *LastRunView {
	if r == nil {
		return nil
	}
	v := &LastRunView{Status: r.Status, Bad: r.Bad(), Run: r.ID, Took: vm.RunTookText(r.Duration), Trigger: vm.TriggerWords(r.Trigger), Env: r.Env, Note: r.Note}
	if !r.At.IsZero() {
		v.At = r.At.Local().Format(runClock)
	}
	return v
}

func runMarksOf(marks []vm.RunMark) []RunMarkView {
	out := make([]RunMarkView, 0, len(marks))
	for _, m := range marks {
		v := RunMarkView{Run: m.ID, Status: m.Status}
		if !m.At.IsZero() {
			v.At = m.At.Local().Format(runClock)
		}
		out = append(out, v)
	}
	return out
}

func needWordsOf(needs []flowi.Need) []string { return vm.NeedWords(needs) }

// RunNow runs the schedule's notebook or flow once, now. A notebook runs in the background without changing its file
// and the row says how it went; the answer is "" since there is nothing to open. A flow runs as the Run button does and
// with the environment and inputs the schedule names, and its tree node is returned for the window to open: the run shows there as it goes. It is the run the
// schedule would make, started by hand; it is saved with the flow's other runs and so becomes the schedule's latest
// result. A flow that is already running is not started again.
func (s *SchedulesService) RunNow(name string) (string, error) {
	var node string
	var err error
	s.app.actor.Do(func() { node, err = s.runNow(name) })
	return node, err
}

func (s *SchedulesService) runNow(name string) (string, error) {
	sched, ok := s.vm.Find(name)
	if !ok {
		return "", fmt.Errorf("there is no schedule called %q", name)
	}
	if sched.Notebook != "" {
		return "", s.vm.RunNotebookNow(name)
	}
	i := s.vm.MatchFlow(sched)
	if i < 0 {
		return "", fmt.Errorf("the flow of %s cannot be found, so it cannot run", name)
	}
	node := flowNodeOf(s.vm.Flows()[i], true)
	if _, err := s.app.flows.open(node); err != nil {
		return "", fmt.Errorf("opening the flow of %s: %w", name, err)
	}
	o := s.app.flows.docs[node]
	if o.run.Running() {
		return node, fmt.Errorf("%s is already running", sched.Name)
	}
	inputs := make(map[string]string, len(sched.Inputs))
	for _, kv := range sched.Inputs {
		inputs[kv.Key] = kv.Value
	}
	o.run.Run(sched.Env, inputs)
	return node, nil
}
