// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ScheduleView is a cron schedule of workspace.yaml. It runs a flow or a notebook: one of Flow and Notebook is set.
type ScheduleView struct {
	Name       string `json:"name"`
	Flow       string `json:"flow"`
	Notebook   string `json:"notebook"` // the notebook's name, "" for a schedule of a flow
	Collection string `json:"collection"`
	Cron       string `json:"cron"`
	Env        string `json:"env"`
	Inputs     string `json:"inputs"` // one name=value line each
	TZ         string `json:"tz"`
	Disabled   bool   `json:"disabled"`
	OnFailure  string `json:"onFailure"` // who is told when a run fails: a destination of the flow's collection, or an older address or env:NAME; "" tells nobody
	OnSuccess  string `json:"onSuccess"` // the same for a run that passes
	FlowLabel  string `json:"flowLabel"` // the flow or notebook it runs, as "Collection › path", "" when none matches
	Skips      int    `json:"skips"`     // the steps of that flow left out of every run (saved with the flow), so also out of this schedule's
	When       string `json:"when"`      // the cron in words ("Every day at 03:00"), "" when it is not a common pattern
	NextAt     string `json:"nextAt"`    // when it fires next, RFC 3339; "" when disabled or invalid
	Fires      []int  `json:"fires"`     // minutes from now of each firing in the next 24 hours
	// Node is the tree node of the flow or the tab of the notebook it runs, "" when none matches. Last is how its newest run went in this
	// schedule's environment (nil when it has none), and Needs what the environment lacks for the next one.
	Node  string       `json:"node"`
	Last  *LastRunView `json:"last"`
	Needs []string     `json:"needs"`
	// NeedsEnv is the environment Needs was worked out for: the schedule's own, or the default when it names none. NeedsNote
	// says why nothing was checked ("" when something was, or when the schedule is off).
	NeedsEnv  string `json:"needsEnv"`
	NeedsNote string `json:"needsNote"`
	// History is the newest runs of the flow in this environment, oldest first, at most 14: the strip on the row.
	History []RunMarkView `json:"history"`
	// Running says the flow is running in this window now: its report is saved when it ends, and the row is read again then.
	Running bool `json:"running"`
	// Past and Ahead are the schedule's lane: the runs of the hours behind and the firings ahead, each at 0 to 1 across
	// it. LaneNote says when it fires next, for a lane with neither.
	Past     []LaneMarkView `json:"past"`
	Ahead    []LaneMarkView `json:"ahead"`
	LaneNote string         `json:"laneNote"`
}

// LaneMarkView is one mark on a lane.
type LaneMarkView struct {
	At     float64 `json:"at"`
	Status string  `json:"status"` // how a past run ended; "" for a firing still to come
}

// RunMarkView is one run on a schedule's strip.
type RunMarkView struct {
	Run    string `json:"run"`
	Status string `json:"status"` // passed, failed, error, cancelled, aborted, unfinished or running
	At     string `json:"at"`     // when it started, local time
}

// LastRunView is how a flow's newest run went, in words the screens can show as they are.
type LastRunView struct {
	Status  string `json:"status"`  // passed, failed, error, cancelled, aborted, unfinished (no ending in its report) or running
	Bad     bool   `json:"bad"`     // it went wrong: failed, error, aborted or unfinished
	Run     string `json:"run"`     // the run's id, to open it in the run inspector
	At      string `json:"at"`      // when it started, local time, "2026-10-22 03:00"
	Took    string `json:"took"`    // "6 m 12 s"; "" when no time was kept
	Trigger string `json:"trigger"` // who started it: "schedule nightly", "app", "trigger ci"; "" when the report does not say
	Env     string `json:"env"`
	Note    string `json:"note"` // what did not pass, for a notebook's run; "" for a flow's
}

// FlowChoice is a flow a schedule can run.
type FlowChoice struct {
	Label      string `json:"label"`
	Collection string `json:"collection"` // collection id
	Flow       string `json:"flow"`       // flow id
}

// NotebookChoice is a notebook a schedule can run.
type NotebookChoice struct {
	Label      string `json:"label"`
	Collection string `json:"collection"` // collection id
	Notebook   string `json:"notebook"`
}

// UpcomingView is when a schedule fires next.
type UpcomingView struct {
	Name string `json:"name"`
	At   string `json:"at"` // local time, "2026-10-22 03:00"
}

// RunnerView is the state of the schedules running inside the window.
type RunnerView struct {
	State       string         `json:"state"` // stopped, starting, running or stopping
	Error       string         `json:"error,omitempty"`
	Notes       []string       `json:"notes"`
	Upcoming    []UpcomingView `json:"upcoming"`
	TriggerAddr string         `json:"triggerAddr"` // where triggers listen while it runs
}

// CronPreviewView is what the schedule editor shows under the cron line as it is typed.
type CronPreviewView struct {
	Words string   `json:"words"` // "Every day at 03:00"; "" when it is not a common pattern
	Next  []string `json:"next"`  // the next firings, "Tue 09:00"
	Error string   `json:"error"` // why the line or the zone cannot be used; "" when it can
}

// PreviewCron explains a cron line and time zone without saving anything.
func (s *SchedulesService) PreviewCron(cron, tz string) CronPreviewView {
	p := vm.PreviewCron(cron, tz, time.Now())
	return CronPreviewView{Words: p.Words, Next: nonNil(p.Next), Error: p.Error}
}

// RecentRunView is a run of a scheduled flow or notebook, for the list of what ran lately.
type RecentRunView struct {
	Schedule string `json:"schedule"`
	Flow     string `json:"flow"`     // "Collection › path"
	Notebook bool   `json:"notebook"` // a notebook's run: there is no run inspector for it, the notebook is opened
	Node     string `json:"node"`     // the flow's tree node or the notebook's tab, "" when none matches
	Run      string `json:"run"`
	Status   string `json:"status"`
	At       string `json:"at"` // when it started, local time
}

// SchedulesView is the scheduler mode.
type SchedulesView struct {
	Runner    RunnerView      `json:"runner"`
	Schedules []ScheduleView  `json:"schedules"`
	Recent    []RecentRunView `json:"recent"`
	Flows     []FlowChoice    `json:"flows"`
	// Notebooks are the other thing a schedule can run.
	Notebooks []NotebookChoice `json:"notebooks"`
	// Destinations are who a schedule can tell, each with its collection.
	Destinations []DestinationChoice `json:"destinations"`
	Environments []string            `json:"environments"`
	// DefaultEnv is what a schedule that names no environment runs in, "" when it runs in none.
	DefaultEnv  string `json:"defaultEnv"`
	TriggerAddr string `json:"triggerAddr"`
	HasToken    bool   `json:"hasToken"`
	// Tokens are the HTTP trigger's tokens and Calls what it answered lately, newest first.
	Tokens []TriggerTokenView `json:"tokens"`
	Calls  []TriggerCallView  `json:"calls"`
	Error  string             `json:"error,omitempty"`
	// Hours are the clock times over the lanes and NowAt where now sits on them (0 to 1).
	Hours []string `json:"hours"`
	NowAt float64  `json:"nowAt"`
	// The figures over the list: the share of the last week's runs that passed (-1 when none ran), how many schedules
	// need a look, and which fires next and in how long.
	PassRate  int    `json:"passRate"`
	Attention int    `json:"attention"`
	NextName  string `json:"nextName"`
	NextIn    string `json:"nextIn"`
}

// DestinationChoice is a destination a schedule of that collection can tell.
type DestinationChoice struct {
	Collection string `json:"collection"`
	Name       string `json:"name"`
	Kind       string `json:"kind"`
}

// TriggerTokenView is a token of the HTTP trigger. Its value is never part of it.
type TriggerTokenView struct {
	Name     string `json:"name"`
	Disabled bool   `json:"disabled"`
	Note     string `json:"note"`     // what limits it, "" for nothing
	LastUsed string `json:"lastUsed"` // "2 h ago", "" when it has not called
}

// TriggerCallView is one call to the HTTP trigger.
type TriggerCallView struct {
	Ago     string `json:"ago"`
	Token   string `json:"token"`
	Target  string `json:"target"`  // the flow or notebook asked for
	Refused string `json:"refused"` // why nothing ran, "" when it did
}

// shownCalls is how many calls the screen lists.
const shownCalls = 8

// recentRuns is how many runs the list of what ran lately holds.
const recentRuns = 8

// SchedulesService edits the cron schedules and the HTTP trigger's token, and
// runs them while the window is open when asked to; `flowi serve` runs them
// without a window.
type SchedulesService struct {
	app    *App
	vm     *vm.Schedules
	runner *vm.ScheduleRunner
	first  *firstLoad
}

// newSchedulesService builds the service for the scheduler.
func newSchedulesService(a *App) *SchedulesService {
	s := &SchedulesService{app: a, vm: vm.NewSchedules(a.backend, a.worker, a.workspace), runner: vm.NewScheduleRunner(a.backend, a.worker), first: newFirstLoad(a.opened)}
	s.vm.OnChange(func() {
		s.first.mark()
		a.emit("schedules", s.view())
	})
	s.runner.OnChange(func() { a.emit("schedules", s.view()) })
	return s
}

// StartRunner starts the schedules (and the HTTP triggers, when a token
// exists): they fire while the window is open.
func (s *SchedulesService) StartRunner() { s.app.actor.Do(s.runner.Start) }

// StopRunner stops them; runs in progress finish first.
func (s *SchedulesService) StopRunner() { s.app.actor.Do(s.runner.Stop) }

// Close stops the runner and waits for it. The shell calls it on shutdown, off the actor.
func (s *SchedulesService) Close() { s.runner.Close() }

func runnerStates() map[vm.ScheduleRunnerState]string {
	return map[vm.ScheduleRunnerState]string{
		vm.ScheduleStopped: "stopped", vm.ScheduleStarting: "starting", vm.ScheduleRunning: "running", vm.ScheduleStopping: "stopping",
	}
}

func (s *SchedulesService) runnerView() RunnerView {
	v := RunnerView{State: runnerStates()[s.runner.State()], Error: s.runner.Err(), Notes: nonNil(s.runner.Notes()), Upcoming: []UpcomingView{}, TriggerAddr: s.runner.TriggerAddr()}
	for _, u := range s.runner.Upcoming() {
		v.Upcoming = append(v.Upcoming, UpcomingView{Name: u.Name, At: u.At.Local().Format("2006-01-02 15:04")})
	}
	return v
}

// State loads the schedules and returns them; changes arrive as the "schedules" event.
func (s *SchedulesService) State() SchedulesView {
	var v SchedulesView
	s.app.actor.Do(s.vm.Load)
	s.first.wait()
	s.app.actor.Do(func() { v = s.view() })
	return v
}

// Save adds a schedule (old is "") or replaces the one called old. It
// returns the problem, "" when it was saved.
func (s *SchedulesService) Save(old string, sch ScheduleView) string {
	inputs, err := vm.ParseInputs(sch.Inputs)
	if err != nil {
		return err.Error()
	}
	problem := s.await(func(done func(error)) {
		s.vm.Save(old, model.Schedule{
			Name: sch.Name, Flow: sch.Flow, Notebook: sch.Notebook, Collection: sch.Collection, Cron: sch.Cron, Env: sch.Env, Inputs: inputs, TZ: sch.TZ, Disabled: sch.Disabled,
			OnFailure: strings.TrimSpace(sch.OnFailure), OnSuccess: strings.TrimSpace(sch.OnSuccess),
		}, done)
	})
	if problem == "" {
		s.app.actor.Do(s.runner.Restart) // a running runner fires what it was started with until it is restarted
	}
	return problem
}

// Remove deletes a schedule.
func (s *SchedulesService) Remove(name string) string {
	problem := s.await(func(done func(error)) { s.vm.Remove(name, done) })
	if problem == "" {
		s.app.actor.Do(s.runner.Restart)
	}
	return problem
}

// NewToken makes a trigger token called name and returns its value: the only time it is shown.
func (s *SchedulesService) NewToken(name string) (string, error) {
	type result struct {
		token string
		err   error
	}
	w := s.app.watch()
	ch := make(chan result, 1)
	first := false
	s.app.actor.Do(func() {
		first = len(s.vm.Tokens()) == 0
		s.vm.NewToken(name, func(token string, err error) { ch <- result{token, err} })
	})
	r, werr := await(w, ch)
	if werr != nil {
		return "", werr
	}
	if r.err == nil && first {
		s.app.actor.Do(s.runner.Restart) // a runner started with no token is not listening; later tokens are read per call
	}
	return r.token, r.err
}

// SetTokenDisabled turns a token off, or on again. It returns the problem, "" when done.
func (s *SchedulesService) SetTokenDisabled(name string, disabled bool) string {
	return s.await(func(done func(error)) { s.vm.SetTokenDisabled(name, disabled, done) })
}

// RemoveToken removes a token. It returns the problem, "" when done.
func (s *SchedulesService) RemoveToken(name string) string {
	return s.await(func(done func(error)) { s.vm.RemoveToken(name, done) })
}

// calledWords names what a call asked for. A flow is named as the screens name it, however the caller wrote it.
func (s *SchedulesService) calledWords(c flowi.TriggerCall, flows []vm.FlowOption) string {
	if c.Notebook != "" {
		return "notebook " + c.Notebook
	}
	if i := s.vm.MatchFlow(model.Schedule{Flow: c.Flow}); i >= 0 && i < len(flows) {
		return "flow " + flows[i].Label()
	}
	return "flow " + c.Flow
}

// await runs an action on the actor and waits, off it, for its outcome.
func (s *SchedulesService) await(start func(done func(error))) string {
	w := s.app.watch()
	ch := make(chan error, 1)
	s.app.actor.Do(func() { start(func(err error) { ch <- err }) })
	if err := awaitErr(w, ch); err != nil {
		return vm.ErrorText(err)
	}
	return ""
}

func (s *SchedulesService) view() SchedulesView {
	v := SchedulesView{Runner: s.runnerView(), Schedules: []ScheduleView{}, Flows: []FlowChoice{}, Notebooks: []NotebookChoice{}, Destinations: []DestinationChoice{}, Tokens: []TriggerTokenView{}, Calls: []TriggerCallView{}, Environments: nonNil(s.vm.Environments()), DefaultEnv: s.app.workspace.DefaultEnv(), TriggerAddr: s.vm.TriggerAddr(), HasToken: s.vm.HasToken(), Error: s.vm.Err()}
	flows, standings := s.vm.Flows(), s.vm.Standings()
	now := time.Now()
	sum := vm.SummariseSchedules(standings, s.vm.List(), now)
	v.Hours, v.NowAt = vm.LaneHours(now), vm.LaneNow(now)
	v.PassRate, v.Attention, v.NextName, v.NextIn = sum.PassRate, sum.Attention, sum.NextName, sum.NextIn
	for _, f := range flows {
		v.Flows = append(v.Flows, FlowChoice{Label: f.Label(), Collection: string(f.CollectionID), Flow: string(f.ID)})
	}
	for _, n := range s.vm.Notebooks() {
		v.Notebooks = append(v.Notebooks, NotebookChoice{Label: n.Label(), Collection: string(n.CollectionID), Notebook: n.Name})
	}
	for _, t := range s.vm.Tokens() {
		tv := TriggerTokenView{Name: t.Name, Disabled: t.Disabled, Note: vm.TokenNote(t)}
		if at, ok := s.vm.LastCall(t.Name); ok {
			tv.LastUsed = vm.AgoWords(at, now)
		}
		v.Tokens = append(v.Tokens, tv)
	}
	for i, c := range s.vm.Calls() {
		if i == shownCalls {
			break
		}
		v.Calls = append(v.Calls, TriggerCallView{Ago: vm.AgoWords(c.At, now), Token: c.Token, Target: s.calledWords(c, flows), Refused: c.Refused})
	}
	for _, d := range s.vm.Destinations() {
		v.Destinations = append(v.Destinations, DestinationChoice{Collection: string(d.Collection), Name: d.Name, Kind: d.Kind})
	}
	for _, x := range s.vm.List() {
		sv := ScheduleView{Name: x.Name, Flow: x.Flow, Notebook: x.Notebook, Collection: x.Collection, Cron: x.Cron, Env: x.Env, Inputs: vm.FormatInputs(x.Inputs), TZ: x.TZ, Disabled: x.Disabled, OnFailure: x.OnFailure, OnSuccess: x.OnSuccess, When: vm.DescribeCron(x.Cron), Fires: []int{}}
		if next, fires := vm.ScheduleOutlook(x, time.Now()); !next.IsZero() {
			sv.NextAt = next.Format(time.RFC3339)
			// Before: a schedule with no firing in the next 24 hours (a weekly one) sent null, and the page, which sorts
			// the schedules by how many times each fires, failed to display at all.
			if fires != nil {
				sv.Fires = fires
			}
		}
		if x.Notebook != "" {
			if i := vm.MatchNotebookIn(s.vm.Notebooks(), x); i >= 0 {
				sv.FlowLabel = s.vm.Notebooks()[i].Label()
			}
		} else if i := s.vm.MatchFlow(x); i >= 0 {
			sv.FlowLabel, sv.Skips = flows[i].Label(), flows[i].Skipped
		}
		sv.Needs, sv.History = []string{}, []RunMarkView{}
		if st, ok := standingOf(standings, x.Name); ok {
			sv.Node, sv.Last = ranNodeOf(st.Flow, st.Notebook, st.Found), lastRunViewOf(st.Last)
			sv.Needs, sv.NeedsEnv, sv.NeedsNote = needWordsOf(st.Needs), st.CheckEnv, st.CheckNote
			sv.History = runMarksOf(st.History)
			sv.Running = s.app.flowRunning(sv.Node) || s.vm.NotebookRunning(x.Name)
		}
		st, _ := standingOf(standings, x.Name)
		lane := vm.ScheduleLane(x, st.Runs, now)
		sv.Past, sv.Ahead, sv.LaneNote = laneViewsOf(lane.Past), laneViewsOf(lane.Ahead), lane.Note
		v.Schedules = append(v.Schedules, sv)
	}
	v.Recent = []RecentRunView{}
	for _, r := range vm.RecentRuns(standings, recentRuns) {
		mark := runMarksOf([]vm.RunMark{r.Mark})[0]
		rv := RecentRunView{Schedule: r.Schedule, Flow: r.Flow.Label(), Notebook: r.Notebook.Name != "", Node: ranNodeOf(r.Flow, r.Notebook, true), Run: mark.Run, Status: mark.Status, At: mark.At}
		if rv.Notebook {
			rv.Flow = r.Notebook.Label()
		}
		v.Recent = append(v.Recent, rv)
	}
	return v
}

func laneViewsOf(marks []vm.LaneMark) []LaneMarkView {
	out := make([]LaneMarkView, len(marks))
	for i, m := range marks {
		out[i] = LaneMarkView{At: m.At, Status: m.Status}
	}
	return out
}

// flowRunning says the flow of a tree node is running in this window. Call it on the actor.
func (a *App) flowRunning(node string) bool {
	o, ok := a.flows.docs[node]
	return node != "" && ok && o.run.Running()
}

// runChanged is told, on the actor, that a flow in this window began or ended a run. The rows say "running" while it goes;
// when it ends its report is on disk, so the standings are read again and every row shows the result without the screen
// being reopened.
//
// Before: the rows were read when the screen opened and not again, so a run started from "Run now" finished while the row
// still said the last night's result.
func (s *SchedulesService) runChanged(running bool) {
	if running {
		s.app.emit("schedules", s.view())
		return
	}
	s.vm.Load()
}
