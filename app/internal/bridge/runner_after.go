// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// What can be done once a list has run: run again what did not pass, compare with the run before, and hand the list on
// as a k6 script.

// RerunFailed runs only the steps of the last run that did not pass (see vm.PlanRerun), and shows them among the
// results the others already had.
func (s *RunnerService) RerunFailed(confirmed bool) (RunWindow, error) {
	return s.runWith(confirmed, runMode{failed: true})
}

// planRerun reads what a rerun stands on: which steps, the last run's result and the servers it had answered from
// saved responses.
func (s *RunnerService) planRerun() (plan vm.Rerun, last vm.RunnerResult, saved []string, err error) {
	s.app.actor.Do(func() {
		x := s.sess
		if x == nil || x.result == nil || x.phase != runFinished {
			err = errors.New("there is no finished run to run again")
			return
		}
		last, saved = *x.result, x.saved
		plan = vm.PlanRerun(x.run.Steps(), last)
		if len(plan.Only) == 0 {
			err = errors.New("every step passed")
		}
	})
	return plan, last, saved, err
}

// keepForComparison remembers the result that is about to be replaced. On the actor.
func (x *runnerSession) keepForComparison() {
	if x.result != nil && x.phase == runFinished {
		x.previous, x.previousEnv = x.result, x.ranEnv
	}
}

// ran says a step got as far as passing or failing.
func ran(st *vm.RunnerStepResult) bool {
	return st != nil && (st.State == vm.ResultPassed || st.State == vm.ResultFailed)
}

// compare marks what differs from the run before on each row, and sums it up once the run has ended.
func (x *runnerSession) compare(view *RunWindow, steps []vm.RunnerStep) {
	if x.result == nil || x.previous == nil {
		return
	}
	nodeOf := map[string]string{}
	for _, st := range steps {
		nodeOf[st.ID] = st.Node
	}
	failing, fixed, shared := 0, 0, 0
	for _, g := range view.Groups {
		for i := range g.Steps {
			row := &g.Steps[i]
			now, before := x.result.Steps[nodeOf[row.ID]], x.previous.Steps[nodeOf[row.ID]]
			if row.Result == nil || !ran(now) || !ran(before) {
				continue
			}
			shared++
			switch {
			case now.State != before.State:
				row.Result.Was = "was " + before.State
				if now.State == vm.ResultFailed {
					failing++
				} else {
					fixed++
				}
			case now.HTTP != before.HTTP && now.HTTP > 0 && before.HTTP > 0:
				row.Result.Was = "was " + strconv.Itoa(before.HTTP)
			case muchSlower(now.Millis, before.Millis) || muchSlower(before.Millis, now.Millis):
				row.Result.Was = fmt.Sprintf("was %d ms", before.Millis)
			}
		}
	}
	if view.Result == nil || x.phase != runFinished || shared == 0 {
		return
	}
	var parts []string
	if failing > 0 {
		parts = append(parts, runCount(failing, "step now fails", "steps now fail"))
	}
	if fixed > 0 {
		parts = append(parts, runCount(fixed, "step now passes", "steps now pass"))
	}
	text := "Same results as the run before."
	if len(parts) > 0 {
		text = "Since the run before: " + strings.Join(parts, ", ") + "."
	}
	if x.previousEnv != x.ranEnv {
		text += " That one ran on " + x.previousEnv + "."
	}
	view.Result.Compared = text
}

// muchSlower is a difference in time worth saying: more than double, and by more than a tenth of a second.
func muchSlower(a, b int64) bool { return a > 2*b && a-b > 100 }

// RunnerK6 is the list as a k6 load-test script.
type RunnerK6 struct {
	File        string   `json:"file"` // the name to save it under
	Script      string   `json:"script"`
	Unsupported []string `json:"unsupported"` // what the script does not say, one line each
	EnvVars     []string `json:"envVars"`     // what k6 must be given with -e
}

// K6 writes the ticked steps as a k6 script, once through: how often and by how many is said to k6 itself.
func (s *RunnerService) K6() (RunnerK6, error) {
	var (
		coll  model.ID
		draft model.Flow
		name  string
		err   error
	)
	s.app.actor.Do(func() {
		x := s.sess
		if x == nil {
			err = errors.New("the Run window is not open")
			return
		}
		if len(x.run.Reach()) > 0 {
			err = errors.New("a k6 script covers one collection, and this list has requests of several")
			return
		}
		coll, name = x.run.Collection().Manifest.ID, x.nameOrDefault()
		draft, err = x.run.Draft(name, true)
	})
	if err != nil {
		return RunnerK6{}, err
	}
	var out flowi.K6Export
	if out, err = s.app.backend.ExportK6(coll, draft); err != nil {
		return RunnerK6{}, errors.New(vm.ErrorText(err))
	}
	return RunnerK6{File: slugOf(name) + ".k6.js", Script: out.Script, Unsupported: nonNil(out.Unsupported), EnvVars: nonNil(out.EnvVars)}, nil
}

// slugOf is name as a file name: letters and digits, with a dash for anything else.
func slugOf(name string) string {
	words := strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !slices.Contains([]rune("abcdefghijklmnopqrstuvwxyz0123456789"), r)
	})
	if len(words) == 0 {
		return "run"
	}
	return strings.Join(words, "-")
}

// SaveK6 asks where to save the script and writes it there. It returns the file, "" when the person cancelled.
func (s *RunnerService) SaveK6(file, script string) (string, error) {
	if s.app.pickers.Save == nil {
		return "", errNoDialogs
	}
	path, err := s.app.pickers.Save("Save the k6 script", file)
	if err != nil || path == "" {
		return "", err
	}
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		return "", fmt.Errorf("saving the k6 script: %w", err)
	}
	return path, nil
}
