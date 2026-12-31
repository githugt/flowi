// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"cmp"
	"context"
	"fmt"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// NotebookList lists NotebookNames of the collection.
func (f *Backend) NotebookList(collection model.ID) ([]flowi.NotebookInfo, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []flowi.NotebookInfo
	for _, name := range f.NotebookNames[collection] {
		out = append(out, flowi.NotebookInfo{Name: name})
	}
	return out, nil
}

// NotebookRuns returns NotebookRunList of the notebook.
func (f *Backend) NotebookRuns(_ model.ID, name string, _ int) []flowi.RunSummary {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return append([]flowi.RunSummary(nil), f.NotebookRunList[name]...)
}

// RunNotebook records a run of the notebook, or returns NotebookErr.
func (f *Backend) RunNotebook(_ context.Context, _ model.ID, name, env string) (flowi.NotebookRun, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NotebookErr != nil {
		return flowi.NotebookRun{}, f.NotebookErr
	}
	if f.NotebookRunList == nil {
		f.NotebookRunList = map[string][]flowi.RunSummary{}
	}
	run := flowi.RunSummary{ID: fmt.Sprintf("NB-%d", len(f.NotebookRunList[name])+1), Env: env, Trigger: "app",
		Status: cmp.Or(f.NotebookStatus, "passed"), Started: time.Now(), Duration: time.Second}
	f.NotebookRunList[name] = append([]flowi.RunSummary{run}, f.NotebookRunList[name]...)
	return flowi.NotebookRun{Name: name}, nil
}
