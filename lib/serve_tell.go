// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

// tellDestination sends the report of a scheduled run to the destination called name of the flow's collection, the way
// a report step of the flow would. recovery sends only to an incident service (see scheduler.Options.Tell).
func (w *Workspace) tellDestination(ctx context.Context, a scheduler.Alert, name string, recovery bool) error {
	collection, target, found, err := w.scheduledFlow(a)
	if err != nil {
		return err
	}
	dests, err := w.Collections().Destinations(collection)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(dests, func(d model.Destination) bool { return d.Name == name })
	if i < 0 {
		return fmt.Errorf("the collection has no destination called %s", name)
	}
	if recovery && dests[i].Kind != model.DestPagerDuty && dests[i].Kind != model.DestOpsgenie {
		return nil
	}
	told := notRunReport(a)
	if found {
		if saved, ok := w.savedReport(target, a.Record.EngineRunID); ok {
			told = saved
		}
	}
	draft := model.Flow{
		Meta: model.Meta{Name: "Schedule " + a.Schedule},
		Nodes: []model.Node{{ID: "tell", Type: "report", Params: []model.Field{
			{Key: "destination", Value: name}, {Key: "send_when", Value: "always"},
		}}},
	}
	run, err := w.Flows().Try(ctx, collection, draft, RunOptions{Env: a.Env, Trigger: "schedule:" + a.Schedule, Purpose: engine.PurposeTest, reportOf: &told})
	if err != nil {
		return err
	}
	for range run.Events() { // the run blocks on a full buffer
	}
	if res := run.Wait(); res.Report.Status != "passed" {
		return errors.New(firstProblem(res.Diags))
	}
	return nil
}

// scheduledFlow finds the collection (and, when it can, the flow) a schedule's alert is about. A flow that cannot be
// found still has a collection when the schedule names one, so the failure to start it can be told.
func (w *Workspace) scheduledFlow(a scheduler.Alert) (model.ID, FlowTarget, bool, error) {
	var target FlowTarget
	var err error
	if a.Notebook != "" {
		// A notebook's run saves no report: what is told comes from what the run manager knows.
		var id model.ID
		if id, err = w.notebookCollection(a.Notebook, a.Collection); err == nil {
			return id, FlowTarget{}, false, nil
		}
	} else if target, err = w.Flows().Find(a.Flow, a.Collection); err == nil {
		return target.Collection, target, true, nil
	}
	w.mu.RLock()
	defer w.mu.RUnlock()
	named, nameErr := w.collectionsNamed(a.Collection)
	if nameErr != nil || len(named) != 1 {
		return "", FlowTarget{}, false, fmt.Errorf("which collection's destination is meant is not known: %w", err)
	}
	return named[0].Manifest.ID, FlowTarget{}, false, nil
}

// savedReport reads the report a run saved.
func (w *Workspace) savedReport(t FlowTarget, run string) (report.Run, bool) {
	var out report.Run
	if run == "" || filepath.Base(run) != run {
		return out, false
	}
	data, err := os.ReadFile(filepath.Join(w.Collections().DataDir(t.Collection), "runs", string(t.Flow), run+".json"))
	if err != nil || json.Unmarshal(data, &out) != nil {
		return report.Run{}, false
	}
	return out, true
}

// notRunReport tells of a run that has no saved report (it could not start), from what the run manager knows.
func notRunReport(a scheduler.Alert) report.Run {
	name := cmp.Or(a.Flow, a.Notebook)
	node := report.Node{ID: "run", Name: name, Status: "error"}
	for _, m := range a.Record.Messages {
		node.Diagnostics = append(node.Diagnostics, report.Diagnostic{Message: m})
	}
	status := a.Record.Status
	ran := status == "passed" || (a.Notebook != "" && status == "failed") // a notebook that ran and failed did not error
	if !ran {
		status = "error"
	}
	r := report.Run{ID: a.Record.EngineRunID, Kind: "flow", FlowName: name, Env: a.Env, Trigger: "schedule:" + a.Schedule, Status: status}
	if status != "passed" {
		r.Nodes = []report.Node{node}
	}
	return r
}
