// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/runs"
)

// startNotebook runs a notebook for a caller or a schedule of `flowi serve`. It writes no results into the notebook's
// file: the run is read at /runs/<id>, and a record of how it ended is kept (Notebooks.Runs).
func (w *Workspace) startNotebook(ctx context.Context, r runs.Request) (runs.Handle, error) {
	collection, err := w.notebookCollection(r.Notebook, r.Collection)
	if err != nil {
		return nil, err
	}
	trigger := r.Source
	if trigger == "" {
		trigger = "trigger"
	}
	done := make(chan runs.Outcome, 1)
	// Goroutine ownership: it ends when the notebook's run does; ctx cancels it.
	go func() {
		out := runs.Outcome{Status: "error", Messages: []string{"the notebook could not be run"}}
		defer func() {
			_ = recover() // the run is reported as an error; one notebook does not end the server
			done <- out
		}()
		run, err := w.Notebooks().Run(ctx, collection, r.Notebook, NotebookRunOptions{Env: r.Env, Trigger: trigger})
		switch {
		case ctx.Err() != nil:
			out = runs.Outcome{Status: "cancelled"}
		case err == nil:
			out = notebookOutcome(run)
		}
	}()
	return notebookHandle(done), nil
}

// notebookCollection is the collection whose notebook is meant: the one named, or the only one that has it.
func (w *Workspace) notebookCollection(notebook, collection string) (model.ID, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.findNotebook(notebook, collection)
}

// findNotebook is notebookCollection for callers that hold mu.
func (w *Workspace) findNotebook(notebook, collection string) (model.ID, error) {
	named, err := w.collectionsNamed(collection)
	if err != nil {
		return "", asStartError(err)
	}
	var found []model.ID
	for _, c := range named {
		if !validNotebookName(notebook) {
			break
		}
		if info, err := os.Stat(filepath.Join(c.Root, notebooksDir, filepath.FromSlash(notebook)+".md")); err == nil && info.Mode().IsRegular() {
			found = append(found, c.Manifest.ID)
		}
	}
	switch len(found) {
	case 0:
		return "", &runs.StartError{Kind: runs.KindNotFound, Message: fmt.Sprintf("there is no notebook %q", notebook)}
	case 1:
		return found[0], nil
	}
	return "", &runs.StartError{Kind: runs.KindAmbiguous, Message: fmt.Sprintf("several collections have a notebook %q: name one with ?collection=", notebook)}
}

func notebookOutcome(run NotebookRun) runs.Outcome {
	out := runs.Outcome{Status: "passed"}
	if run.Failed > 0 {
		out.Status = "failed"
	}
	for _, b := range run.Results {
		why := b.Problem
		if why == "" {
			why = b.Summary
		}
		if (b.Status == "failed" || b.Status == "error" || b.Problem != "") && len(out.Messages) < maxOutcomeMessages {
			out.Messages = append(out.Messages, fmt.Sprintf("block %d: %s", b.Index+1, why))
		}
	}
	return out
}

type notebookHandle chan runs.Outcome

func (h notebookHandle) Wait() runs.Outcome { return <-h }
