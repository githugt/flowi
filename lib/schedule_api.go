// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

// List lists the cron schedules in workspace.yaml.
func (fa Schedules) List() []model.Schedule {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	return slices.Clone(w.model.Schedules)
}

// Add saves a schedule in workspace.yaml. Problems with the
// schedule itself are FLW-SERVE-001 (a *diag.ListError) and nothing is
// saved. A flow that cannot be found yet is allowed: collections come and
// go, and Validate warns (FLW-SERVE-002).
func (fa Schedules) Add(s model.Schedule) error {
	w := fa.w

	w.mu.Lock()
	defer w.mu.Unlock()
	problems := append(scheduleProblems(s), w.destinationProblems(s)...)
	if slices.ContainsFunc(w.model.Schedules, func(x model.Schedule) bool { return x.Name == s.Name }) {
		problems = append(problems, scheduleDiag(s.Name, "", "a schedule with this name already exists"))
	}
	if len(problems) > 0 {
		return problems.Err()
	}
	next := w.model
	next.Schedules = append(slices.Clone(w.model.Schedules), s)
	return w.saveModel(next)
}

// Save replaces the schedule called old with s, in the same place in
// workspace.yaml, in one write. s may carry a new name, as long as no other
// schedule has it. Problems are reported as Schedules.Add does and nothing is
// saved.
func (fa Schedules) Save(old string, s model.Schedule) error {
	w := fa.w

	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.model.Schedules, func(x model.Schedule) bool { return x.Name == old })
	if i < 0 {
		return diag.List{scheduleDiag(old, "", "there is no schedule with this name")}.Err()
	}
	problems := append(scheduleProblems(s), w.destinationProblems(s)...)
	for j, x := range w.model.Schedules {
		if j != i && x.Name == s.Name {
			problems = append(problems, scheduleDiag(s.Name, "", "a schedule with this name already exists"))
		}
	}
	if len(problems) > 0 {
		return problems.Err()
	}
	next := w.model
	next.Schedules = slices.Clone(w.model.Schedules)
	next.Schedules[i] = s
	return w.saveModel(next)
}

// Remove deletes the schedule called name from workspace.yaml.
func (fa Schedules) Remove(name string) error {
	w := fa.w

	w.mu.Lock()
	defer w.mu.Unlock()
	i := slices.IndexFunc(w.model.Schedules, func(x model.Schedule) bool { return x.Name == name })
	if i < 0 {
		return diag.List{scheduleDiag(name, "", "there is no schedule with this name")}.Err()
	}
	next := w.model
	next.Schedules = slices.Delete(slices.Clone(w.model.Schedules), i, i+1)
	return w.saveModel(next)
}

// Check says whether what a schedule runs can be found: its flow, or its notebook.
func (fa Schedules) Check(s model.Schedule) error {
	if s.Notebook != "" {
		_, err := fa.w.notebookCollection(s.Notebook, s.Collection)
		return err
	}
	_, err := fa.Resolve(s)
	return err
}

// Resolve finds the flow a schedule runs: FLW-FLOW-002/003 or
// FLW-WS-005 as Flows.Find reports them.
func (fa Schedules) Resolve(s model.Schedule) (FlowTarget, error) {
	w := fa.w

	return w.Flows().Find(s.Flow, s.Collection)
}

func scheduleProblems(s model.Schedule) diag.List {
	var out diag.List
	for _, p := range scheduler.Check(s) {
		out = append(out, scheduleDiag(s.Name, p.Field, p.Detail))
	}
	return out
}

func scheduleDiag(name, field, detail string) diag.Diagnostic {
	if field != "" {
		detail = field + " " + detail
	}
	return diag.New(diag.CodeServeSchedule, diag.Location{}, map[string]string{"name": name, "detail": detail})
}

// destinationProblems reports a destination a schedule names that its flow's collection does not have. A flow that
// cannot be found yet is left alone, as Add does. Callers hold mu.
func (w *Workspace) destinationProblems(s model.Schedule) diag.List {
	collection, ok := w.scheduleCollection(s)
	if !ok {
		return nil
	}
	c, ok := w.collection(collection)
	if !ok {
		return nil
	}
	var out diag.List
	for _, told := range []struct{ field, value string }{{"on_failure", s.OnFailure}, {"on_success", s.OnSuccess}} {
		if !model.IsDestinationName(told.value) || slices.ContainsFunc(c.Manifest.Destinations, func(d model.Destination) bool { return d.Name == told.value }) {
			continue
		}
		out = append(out, scheduleDiag(s.Name, told.field, fmt.Sprintf("names the destination %q, which %s does not have", told.value, c.Manifest.Name)))
	}
	return out
}

// scheduleCollection is the collection of what a schedule runs; ok is false when that cannot be found. Callers hold mu.
func (w *Workspace) scheduleCollection(s model.Schedule) (model.ID, bool) {
	if s.Notebook != "" {
		id, err := w.findNotebook(s.Notebook, s.Collection)
		return id, err == nil
	}
	target, err := w.findFlow(s.Flow, s.Collection)
	return target.Collection, err == nil
}

// scheduleDiags are the problems in workspace.yaml's schedules, positioned
// at their lines. Callers hold mu.
func (w *Workspace) scheduleDiags() diag.List {
	var out diag.List
	dups := scheduler.Duplicates(w.model.Schedules)
	for i, s := range w.model.Schedules {
		at := func(field string) diag.Location {
			return diag.Location{File: w.model.File, Path: fmt.Sprintf("$.schedules[%d].%s", i, field)}
		}
		for _, p := range scheduler.Check(s) {
			out = append(out, diag.New(diag.CodeServeSchedule, at(p.Field), map[string]string{"name": s.Name, "detail": p.Field + " " + p.Detail}))
		}
		if slices.Contains(dups, i) {
			out = append(out, diag.New(diag.CodeServeSchedule, at("name"), map[string]string{"name": s.Name, "detail": "another schedule already uses this name"}))
		}
		for _, d := range w.destinationProblems(s) {
			d.Location = at("on_failure")
			out = append(out, d)
		}
		if s.Notebook != "" && s.Flow == "" {
			if _, err := w.findNotebook(s.Notebook, s.Collection); err != nil {
				out = append(out, diag.New(diag.CodeServeScheduleFlow, at("notebook"), map[string]string{"name": s.Name, "detail": flowProblem(err)}))
			}
			continue
		}
		if s.Flow == "" {
			continue
		}
		if _, err := w.findFlow(s.Flow, s.Collection); err != nil {
			out = append(out, diag.New(diag.CodeServeScheduleFlow, at("flow"), map[string]string{"name": s.Name, "detail": flowProblem(err)}))
		}
	}
	return out
}

// flowProblem is the one-line reason a flow reference did not resolve.
func flowProblem(err error) string {
	var list *diag.ListError
	if errors.As(err, &list) && len(list.List) > 0 {
		msg, _ := diag.English().Message(list.List[0])
		return msg
	}
	return err.Error()
}
