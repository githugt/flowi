// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/runs"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

const brokenNotebook = "# Nightly\n\n```flowi\nrequest: no/such/request\n```\n"

func notebookSchedule() model.Schedule {
	return model.Schedule{Name: "nightly-notes", Notebook: "guides/nightly", Cron: "0 3 * * *", Env: "local"}
}

// Before: a schedule could only name a flow, so a notebook could not be run on a timer.
func TestAddSchedule_Given_a_notebook_When_added_Then_it_is_saved_and_survives_reopening(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	mustMount(t, w, copyCollection(t, "identity"))

	if err := w.Schedules().Add(notebookSchedule()); err != nil {
		t.Fatal(err)
	}

	got := e.open(t).Schedules().List()
	if len(got) != 1 || got[0].Notebook != "guides/nightly" || got[0].Flow != "" {
		t.Fatalf("schedules %+v", got)
	}
	data, err := os.ReadFile(workspaceFile(e))
	if err != nil || !strings.Contains(string(data), "notebook: guides/nightly") || strings.Contains(string(data), "flow:") {
		t.Fatalf("%v\n%s", err, data)
	}
}

func TestAddSchedule_Given_a_flow_and_a_notebook_Then_refused(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	both, inputs := notebookSchedule(), notebookSchedule()
	both.Flow = "user-creation"
	inputs.Inputs = []model.KeyValue{{Key: "email", Value: "a@example.com"}}

	for name, s := range map[string]model.Schedule{"both": both, "inputs": inputs} {
		err := w.Schedules().Add(s)

		var list *diag.ListError
		if !errors.As(err, &list) || list.List[0].Code != diag.CodeServeSchedule {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestValidate_Given_a_schedule_of_a_notebook_that_is_not_there_Then_it_warns(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	mustMount(t, w, copyCollection(t, "identity"))
	if err := w.Schedules().Add(notebookSchedule()); err != nil {
		t.Fatal(err)
	}

	missing := e.open(t).Maintenance().Validate()
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "guides/nightly", brokenNotebook, true); err != nil {
		t.Fatal(err)
	}
	found := e.open(t).Maintenance().Validate()

	has := func(list diag.List) bool {
		for _, d := range list {
			if d.Code == diag.CodeServeScheduleFlow {
				return true
			}
		}
		return false
	}
	if !has(missing) || has(found) {
		t.Fatalf("without the notebook %v, with it %v", codesOf(missing), codesOf(found))
	}
}

// Before: a notebook's run left nothing behind, so a schedule of one could never say how its last run went.
func TestStartRun_Given_a_schedule_of_a_notebook_Then_the_run_is_recorded_with_what_failed(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "guides/nightly", brokenNotebook, true); err != nil {
		t.Fatal(err)
	}

	h, err := w.startRun(context.Background(), runs.Request{Notebook: "guides/nightly", Env: "local", Source: "schedule:nightly-notes"})
	if err != nil {
		t.Fatal(err)
	}
	h.Wait()

	got := w.Notebooks().Runs(id, "guides/nightly", 0)
	if len(got) != 1 || got[0].Status != "failed" || got[0].Trigger != "schedule:nightly-notes" || got[0].Env != "local" ||
		!strings.HasPrefix(got[0].Note, "block 1: ") || got[0].Started.IsZero() || !got[0].Counted() {
		t.Fatalf("runs %+v", got)
	}
}

func TestNotebookRuns_Given_more_runs_than_are_kept_Then_the_oldest_go(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "words", "# Words\n\nNothing to run.\n", true); err != nil {
		t.Fatal(err)
	}

	for range keptNotebookRuns + 3 {
		if _, err := w.Notebooks().Run(context.Background(), id, "words", NotebookRunOptions{Trigger: "app"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Notebooks().Run(context.Background(), id, "words", NotebookRunOptions{}); err != nil {
		t.Fatal(err)
	}

	got := w.Notebooks().Runs(id, "words", 2*keptNotebookRuns)
	if len(got) != keptNotebookRuns || got[0].Status != "passed" {
		t.Fatalf("%d runs kept, newest %+v", len(got), got[0])
	}
}

func TestTellDestination_Given_a_notebook_that_failed_When_told_Then_the_destination_hears_which_notebook(t *testing.T) {
	w, collection, rcv := toldWorkspace(t, model.DestSlack)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "guides/nightly", brokenNotebook, true); err != nil {
		t.Fatal(err)
	}
	a := scheduler.Alert{Schedule: "nightly-notes", Notebook: "guides/nightly", Collection: collection, Env: "local",
		Record: runs.Record{Status: "failed", Outcome: runs.Outcome{Messages: []string{"block 1: there is no such request"}}}}

	err := w.tellDestination(context.Background(), a, "team", false)

	if err != nil || len(rcv.got) != 1 {
		t.Fatalf("err %v, got %v", err, rcv.got)
	}
	if text, _ := rcv.got[0]["text"].(string); !strings.Contains(text, "guides/nightly") || !strings.Contains(text, "there is no such request") || !strings.Contains(text, "failed") {
		t.Errorf("message %v", rcv.got[0])
	}
}
