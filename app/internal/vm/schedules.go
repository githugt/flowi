// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/tokens"
)

// FlowOption is a flow a schedule can run.
type FlowOption struct {
	Collection   string // the collection's name
	CollectionID model.ID
	ID           model.ID
	Path         string
	Skipped      int // the steps the flow leaves out of every run
}

// Label is how the flow is listed.
func (f FlowOption) Label() string { return f.Collection + " › " + f.Path }

// Schedules is the scheduler mode: the cron schedules of workspace.yaml,
// and the HTTP trigger's address and token. The app does not run them;
// `flowi serve` does.
type Schedules struct {
	b        SchedulesBackend
	w        *Worker
	ws       *Workspace
	list     []model.Schedule
	standing []ScheduleStanding
	// notebooks are those a schedule can run; running are the schedules whose notebook Run now started and has not ended.
	notebooks []NotebookOption
	running   map[string]bool
	addr      string
	tokens    []flowi.TriggerTokenInfo
	calls     []flowi.TriggerCall
	err       string
	onChange  listeners
	queue     opQueue
}

// NewSchedules returns the view-model; call Load.
func NewSchedules(b SchedulesBackend, w *Worker, ws *Workspace) *Schedules {
	return &Schedules{b: b, w: w, ws: ws}
}

// OnChange registers f to run after the schedules or the error change.
// It returns the function that removes f again.
func (s *Schedules) OnChange(f func()) (remove func()) { return s.onChange.add(f) }

// List is the schedules, in the order of workspace.yaml.
func (s *Schedules) List() []model.Schedule { return s.list }

// Standings is where each schedule stands (how its flow's newest run went, what its environment lacks), in the order of
// List. They are read with the list, so a run made since is seen the next time the screen asks.
func (s *Schedules) Standings() []ScheduleStanding { return s.standing }

// TriggerAddr is where `flowi serve` listens for HTTP triggers.
func (s *Schedules) TriggerAddr() string { return s.addr }

// HasToken reports that a trigger token exists and is on. Triggers are refused without one.
func (s *Schedules) HasToken() bool {
	return slices.ContainsFunc(s.tokens, func(t flowi.TriggerTokenInfo) bool { return !t.Disabled && !t.Expired })
}

// Tokens are the trigger tokens, by name.
func (s *Schedules) Tokens() []flowi.TriggerTokenInfo { return s.tokens }

// Calls are what the HTTP trigger answered lately, newest first.
func (s *Schedules) Calls() []flowi.TriggerCall { return s.calls }

// LastCall is when the token called name last started or asked for a run; ok is false when it never did (within what
// is remembered).
func (s *Schedules) LastCall(name string) (time.Time, bool) {
	i := slices.IndexFunc(s.calls, func(c flowi.TriggerCall) bool { return c.Token == name })
	if i < 0 {
		return time.Time{}, false
	}
	return s.calls[i].At, true
}

// TokenNote says what limits a token, "" for one that may start anything and never ends.
func TokenNote(t flowi.TriggerTokenInfo) string {
	var parts []string
	if len(t.Flows) > 0 {
		parts = append(parts, "only "+strings.Join(t.Flows, ", "))
	}
	if len(t.Envs) > 0 {
		parts = append(parts, "in "+strings.Join(t.Envs, ", "))
	}
	switch {
	case t.Expired:
		parts = append(parts, "expired")
	case !t.Expires.IsZero():
		parts = append(parts, "expires "+t.Expires.Local().Format("2 Jan 2006"))
	}
	return strings.Join(parts, " · ")
}

// Err is the last problem, or "".
func (s *Schedules) Err() string { return s.err }

// Find returns the schedule called name.
func (s *Schedules) Find(name string) (model.Schedule, bool) {
	i := slices.IndexFunc(s.list, func(x model.Schedule) bool { return x.Name == name })
	if i < 0 {
		return model.Schedule{}, false
	}
	return s.list[i], true
}

// Flows are the flows of every mounted collection.
func (s *Schedules) Flows() []FlowOption { return FlowOptionsOf(s.ws.Collections()) }

// MatchFlow is the index in Flows of the flow a schedule runs, found as the
// library finds it: by id, or by path (with or without flows/ and
// .arazzo.yaml), in the collection the schedule names (by name or id), or in
// any. -1 when no flow matches, or when several collections do (the library
// refuses that too), so the form keeps the schedule's own words.
func (s *Schedules) MatchFlow(x model.Schedule) int { return MatchFlowIn(s.Flows(), x) }

// MatchFlowIn is MatchFlow over any list of flows, for what reads the collections off the UI goroutine.
func MatchFlowIn(flows []FlowOption, x model.Schedule) int {
	ref := strings.TrimSuffix(strings.TrimPrefix(x.Flow, "flows/"), ".arazzo.yaml")
	found, at := 0, -1
	seen := map[model.ID]bool{}
	for i, f := range flows {
		inCollection := x.Collection == "" || x.Collection == f.Collection || x.Collection == string(f.CollectionID)
		if !inCollection || seen[f.CollectionID] || (string(f.ID) != x.Flow && f.Path != ref) {
			continue
		}
		seen[f.CollectionID] = true
		found, at = found+1, i
	}
	if found != 1 {
		return -1
	}
	return at
}

// DestinationOption is a destination a schedule can tell, with the collection it belongs to: a schedule tells only
// destinations of its flow's collection.
type DestinationOption struct {
	Collection model.ID
	Name       string
	Kind       string // as it is written to people: "Slack"
}

// Destinations are the destinations of every mounted collection.
func (s *Schedules) Destinations() []DestinationOption {
	var out []DestinationOption
	kinds := DestinationKinds()
	for _, c := range s.ws.Collections() {
		for _, d := range c.Manifest.Destinations {
			label := d.Kind
			if i := slices.IndexFunc(kinds, func(k DestinationKind) bool { return k.Kind == d.Kind }); i >= 0 {
				label = kinds[i].Short
			}
			out = append(out, DestinationOption{Collection: c.Manifest.ID, Name: d.Name, Kind: label})
		}
	}
	return out
}

// Environments are the environment names of every mounted collection,
// each once.
func (s *Schedules) Environments() []string {
	var out []string
	for _, e := range s.ws.Environment() {
		if !slices.Contains(out, e.Name) {
			out = append(out, e.Name)
		}
	}
	return out
}

// Load reads the schedules and the trigger state in the background.
func (s *Schedules) Load() { s.change(func() error { return nil }, nil) }

// Save adds a schedule (old is "") or replaces the one called old.
func (s *Schedules) Save(old string, sched model.Schedule, done func(error)) {
	s.change(func() error {
		if old == "" {
			return s.b.AddSchedule(sched)
		}
		return s.b.SaveSchedule(old, sched)
	}, done)
}

// Remove deletes the schedule called name.
func (s *Schedules) Remove(name string, done func(error)) {
	s.change(func() error { return s.b.RemoveSchedule(name) }, done)
}

// NewToken makes a trigger token called name and hands its value to done. This is the only time the value exists
// outside the hash that is kept: it is not held here.
func (s *Schedules) NewToken(name string, done func(token string, err error)) {
	name = strings.TrimSpace(name)
	if err := s.checkTokenName(name); err != nil {
		done("", err)
		return
	}
	var token string
	s.change(func() error {
		var err error
		token, err = s.b.NewTriggerToken(name)
		return err
	}, func(err error) { done(token, err) })
}

// checkTokenName refuses in the screen's words what the library would refuse in the command line's.
func (s *Schedules) checkTokenName(name string) error {
	if slices.ContainsFunc(s.tokens, func(t flowi.TriggerTokenInfo) bool { return t.Name == name }) {
		return fmt.Errorf("there is already a token called %s; pick another name", name)
	}
	if name == "default" || tokens.Validate(name, tokens.Scopes{}, 0) != nil {
		return errors.New("a token name is up to 40 lowercase letters, digits, - and _, starting with a letter or digit (not \"default\")")
	}
	return nil
}

// SetTokenDisabled turns a token off, or on again.
func (s *Schedules) SetTokenDisabled(name string, disabled bool, done func(error)) {
	s.change(func() error { return s.b.SetTriggerTokenDisabled(name, disabled) }, done)
}

// RemoveToken removes a token.
func (s *Schedules) RemoveToken(name string, done func(error)) {
	s.change(func() error { return s.b.RemoveTriggerToken(name) }, done)
}

// change runs act, then reads the state, both off the UI goroutine, shows
// it, and tells done how act went.
func (s *Schedules) change(act func() error, done func(error)) {
	s.queue.add(func(finish func()) { s.run(act, done, finish) })
}

func (s *Schedules) run(act func() error, done func(error), finish func()) {
	type loaded struct {
		books    []NotebookOption
		list     []model.Schedule
		standing []ScheduleStanding
		addr     string
		tokens   []flowi.TriggerTokenInfo
		calls    []flowi.TriggerCall
		actErr   error
		err      error
	}
	Run(s.w, func() loaded {
		actErr := act()
		tokens, err := s.b.TriggerTokens()
		calls, _ := s.b.TriggerCalls() // a record that cannot be read leaves only the list of calls empty
		list := s.b.Schedules()
		cols := s.b.Collections()
		return loaded{NotebookOptionsOf(s.b, cols), list, ScheduleStandings(s.b, list, cols), s.b.ServeDefaults().TriggerAddr, tokens, calls, actErr, err}
	}, func(l loaded) {
		s.notebooks = l.books
		s.list, s.standing, s.addr, s.tokens, s.calls, s.err = l.list, l.standing, l.addr, l.tokens, l.calls, ""
		switch {
		case l.actErr != nil:
			s.err = ErrorText(l.actErr)
		case l.err != nil:
			s.err = ErrorText(l.err)
		}
		s.onChange.fire()
		if done != nil {
			done(l.actErr)
		}
		finish()
	})
}

// FormatInputs writes inputs as one key=value line each.
func FormatInputs(in []model.KeyValue) string {
	lines := make([]string, len(in))
	for i, kv := range in {
		lines[i] = kv.Key + "=" + kv.Value
	}
	return strings.Join(lines, "\n")
}

// ParseInputs reads key=value lines (blank lines are skipped; the value is
// everything after the first =).
func ParseInputs(text string) ([]model.KeyValue, error) {
	var out []model.KeyValue
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("line %d: write an input as name=value", i+1)
		}
		out = append(out, model.KeyValue{Key: strings.TrimSpace(key), Value: value})
	}
	return out, nil
}

// SchedulesBackend is what Schedules uses of the workspace.
type SchedulesBackend interface {
	CollectionsBackend
	EnvironmentsBackend
	FlowsBackend
	PreferencesBackend
	SavedRunsBackend
	ServingBackend
	VaultBackend
}
