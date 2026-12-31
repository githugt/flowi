// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/runs"
)

func TestStartRun_Given_a_notebook_When_started_Then_it_runs_and_says_which_block_failed(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "nightly", "# Nightly\n\n```flowi\nrequest: no/such/request\n```\n", true); err != nil {
		t.Fatal(err)
	}

	h, err := w.startRun(context.Background(), runs.Request{Notebook: "nightly", Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	out := h.Wait()

	if out.Status != "failed" || len(out.Messages) != 1 || !strings.HasPrefix(out.Messages[0], "block 1: ") {
		t.Fatalf("outcome %+v", out)
	}
}

func TestServe_Given_a_token_When_a_notebook_is_posted_Then_it_runs_and_the_answer_says_how(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "guides/nightly", "# Nightly\n\n```flowi\nrequest: no/such/request\n```\n", true); err != nil {
		t.Fatal(err)
	}
	token, err := w.Auth().NewTriggerToken()
	if err != nil {
		t.Fatal(err)
	}
	s := serveOnFreePorts(t, w)

	status, _, body := call(t, "POST", "http://"+s.TriggerAddr()+"/notebooks/guides%2Fnightly/run?wait=20s", token, `{"env":"local"}`)

	if status != http.StatusOK || !strings.Contains(body, `"status":"failed"`) || !strings.Contains(body, `"notebook":"guides/nightly"`) {
		t.Fatalf("%d %s", status, body)
	}
}

func TestStartRun_Given_no_such_notebook_Then_not_found(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)

	_, err := w.startRun(context.Background(), runs.Request{Notebook: "../flowi"})

	var se *runs.StartError
	if !errors.As(err, &se) || se.Kind != runs.KindNotFound {
		t.Fatalf("err %v", err)
	}
}

func TestNotebookResult_Given_a_notebook_that_could_not_run_Then_the_reason_is_told(t *testing.T) {
	// Before: every such failure read "the notebook could not be run", and nothing was logged.
	gone := notebookResult(context.Background(), "nightly", NotebookRun{}, fmt.Errorf("%q: %w", "nightly", ErrNoNotebook))
	unread := notebookResult(context.Background(), "nightly", NotebookRun{}, errors.New("reading /home/someone/nightly.md: permission denied"))

	if gone.Status != "error" || !strings.Contains(strings.Join(gone.Messages, ""), `"nightly"`) {
		t.Errorf("a notebook that is gone: %+v", gone)
	}
	// The caller of a trigger is not told the server's paths: the log has them.
	if unread.Status != "error" || len(unread.Messages) != 1 || strings.Contains(unread.Messages[0], "/home/") || !strings.Contains(unread.Messages[0], "log") {
		t.Errorf("a notebook that cannot be read: %+v", unread)
	}
}

func TestNotebooksMove_Given_a_schedule_and_run_history_When_renamed_Then_both_follow(t *testing.T) {
	// Before: the schedule kept the old name and stopped running, and the history stayed under it.
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	for _, name := range []string{"nightly", "weekly"} {
		if err := w.Notebooks().Save(id, name, "# Notes\n", true); err != nil {
			t.Fatal(err)
		}
		if err := w.Schedules().Add(model.Schedule{Name: name, Notebook: name, Cron: "@daily"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := w.Notebooks().Run(context.Background(), id, "nightly", NotebookRunOptions{Trigger: "schedule:nightly"}); err != nil {
		t.Fatal(err)
	}

	if err := w.Notebooks().Move(id, "nightly", "guides/morning"); err != nil {
		t.Fatal(err)
	}

	list := w.Schedules().List()
	if list[0].Notebook != "guides/morning" || list[1].Notebook != "weekly" {
		t.Errorf("schedules %+v", list)
	}
	if moved, left := w.Notebooks().Runs(id, "guides/morning", 0), w.Notebooks().Runs(id, "nightly", 0); len(moved) != 1 || len(left) != 0 {
		t.Errorf("history: %d under the new name, %d under the old", len(moved), len(left))
	}
}
