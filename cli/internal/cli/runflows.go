// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/report"
)

// flowResult is how one selected flow ended.
type flowResult struct {
	path string
	ran  bool // false: the run stopped (--fail-fast) before this flow started
	res  engine.RunResult
	code int           // the flow's exit code
	err  error         // set when the flow could not start; it is a usage or system problem, not a result
	took time.Duration // wall time, from start to its files written
}

// flowsRun is the outcome of running a selection of flows.
type flowsRun struct {
	results []flowResult
	// err is the first problem that kept a flow from starting (a missing environment variable, an unknown overlay),
	// in the order of the flows. A flow that could not start ends the run, as it always did.
	err error
}

// codes are the exit codes of the flows that ran.
func (fr flowsRun) codes() []int {
	var out []int
	for _, r := range fr.results {
		if r.ran {
			out = append(out, r.code)
		}
	}
	return out
}

// splitMerged separates the reports that are one file for all flows (junit, html) from those written for each flow.
func splitMerged(specs []reportSpec) (perFlow, merged []reportSpec) {
	for _, s := range specs {
		if s.format == "junit" || s.format == "html" {
			merged = append(merged, s)
		} else {
			perFlow = append(perFlow, s)
		}
	}
	return perFlow, merged
}

// executeFlows runs the flows and returns how each ended. With one job they run one after the other and show
// their progress live, as a single flow does. With more, up to f.jobs run at once, each into buffers that are
// written whole when the flows before it have been, so the log is in the order of the flows whatever the timing.
// --fail-fast stops starting flows after the first that does not pass; the ones already running finish.
func executeFlows(cmd *cobra.Command, i do.Injector, s *Session, targets []flowi.FlowTarget, opts flowi.RunOptions, reports []reportSpec, f runFlags, nameReports bool) flowsRun {
	g := do.MustInvoke[*GlobalOptions](i)
	fr := flowsRun{results: make([]flowResult, len(targets))}
	var stop atomic.Bool
	runIt := func(idx int, c *cobra.Command, ff runFlags) {
		path := flowPath(s, targets[idx])
		if g.Output != OutputJSON && len(targets) > 1 {
			fmt.Fprintf(c.OutOrStdout(), "▶ %s\n", path)
		}
		specs := reports
		if nameReports {
			specs = reportsFor(reports, path)
		}
		started := time.Now()
		res, err := runFlowOnce(c, i, s, targets[idx], opts, specs, bundlePathFor(f.bundle, path, nameReports), ff)
		r := flowResult{path: path, ran: true, res: res, took: time.Since(started)}
		var exit *ExitError
		switch {
		case err == nil:
		case errors.As(err, &exit):
			r.code = exit.Code
		default:
			r.err, r.code = err, ExitCodeFor(c.Context(), err)
		}
		fr.results[idx] = r
		if r.code != ExitOK && (f.failFast || r.err != nil) {
			stop.Store(true) // a flow that could not start ends the run even without --fail-fast
		}
	}
	for idx := range fr.results {
		fr.results[idx].path = flowPath(s, targets[idx])
	}
	if jobs := min(max(f.jobs, 1), len(targets)); jobs <= 1 {
		for idx := range targets {
			if stop.Load() || cmd.Context().Err() != nil {
				break
			}
			runIt(idx, cmd, f)
		}
	} else {
		runParallel(cmd, targets, jobs, f, &stop, runIt)
	}
	for _, r := range fr.results {
		if r.err != nil {
			fr.err = r.err
			break
		}
	}
	return fr
}

// slot is the output of one flow of a parallel run, held until it is that flow's turn.
type slot struct {
	out, err bytes.Buffer
	done     chan struct{}
}

// runParallel runs the flows on jobs workers and writes each flow's output in the order of the flows. Goroutine
// ownership: the workers end when the dispatcher has sent every index and closed the channel, and this function
// returns only after the last flow has been written, so none outlives it.
func runParallel(cmd *cobra.Command, targets []flowi.FlowTarget, jobs int, f runFlags, stop *atomic.Bool, runIt func(int, *cobra.Command, runFlags)) {
	slots := make([]*slot, len(targets))
	for idx := range slots {
		slots[idx] = &slot{done: make(chan struct{})}
	}
	next := make(chan int)
	var wg sync.WaitGroup
	f.buffered = true
	for range jobs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range next {
				if !stop.Load() && cmd.Context().Err() == nil {
					sub := &cobra.Command{}
					sub.SetOut(&slots[idx].out)
					sub.SetErr(&slots[idx].err)
					sub.SetContext(cmd.Context())
					runIt(idx, sub, f)
				}
				close(slots[idx].done)
			}
		}()
	}
	go func() {
		for idx := range targets {
			next <- idx
		}
		close(next)
	}()
	for _, sl := range slots {
		<-sl.done
		copyAll(cmd.OutOrStdout(), &sl.out)
		copyAll(cmd.ErrOrStderr(), &sl.err)
	}
	wg.Wait()
}

// copyAll writes what a flow printed; output is best effort, the exit code carries the outcome.
func copyAll(w io.Writer, b *bytes.Buffer) { _, _ = w.Write(b.Bytes()) }

// finishFlows shows how the flows ended, writes the merged reports and returns the exit code. total is how many
// flows were selected.
func finishFlows(cmd *cobra.Command, fr flowsRun, merged []reportSpec, total int) error {
	codes := fr.codes()
	if reportErr := writeMergedReports(merged, fr.runsOf()); reportErr != nil {
		cmd.PrintErrf("error: %v\n", reportErr)
		codes = append(codes, ExitSystem)
	}
	if total > 1 {
		writeFlowTable(cmd.ErrOrStderr(), fr)
		ran, notPassed := 0, 0
		for _, r := range fr.results {
			if r.ran {
				ran++
				if r.code != ExitOK {
					notPassed++
				}
			}
		}
		cmd.PrintErrf("%d of %d flows ran, %d did not pass\n", ran, total, notPassed)
	}
	if fr.err != nil {
		return fr.err
	}
	code := combineExits(codes)
	if code == ExitOK && cmd.Context().Err() != nil {
		code = ExitCancelled // stopped before the remaining flows started: that is not a pass
	}
	if code != ExitOK {
		return Exit(code)
	}
	return nil
}

// runsOf are the reports of the flows that ran, in the order of the flows.
func (fr flowsRun) runsOf() []report.Run {
	var out []report.Run
	for _, r := range fr.results {
		if r.ran && r.err == nil && r.res.RunID != "" {
			out = append(out, r.res.Report)
		}
	}
	return out
}

// writeMergedReports writes each merged report once, holding every flow that ran.
func writeMergedReports(specs []reportSpec, runs []report.Run) error {
	var errs []error
	for _, s := range specs {
		errs = append(errs, writeMerged(s, runs))
	}
	return errors.Join(errs...)
}

func writeMerged(s reportSpec, runs []report.Run) error {
	write := report.WriteJUnitMerged
	if s.format == "html" {
		write = report.WriteHTMLMerged
	}
	f, err := os.Create(s.path) //nolint:gosec // the user names the report file on the command line
	if err != nil {
		return fmt.Errorf("writing %s report: %w", s.format, err)
	}
	err = write(f, runs)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("writing %s report %s: %w", s.format, s.path, err)
	}
	return nil
}

// writeFlowTable prints one line per flow: how it ended, its name, how long it took and, when it did not pass, why.
func writeFlowTable(w io.Writer, fr flowsRun) {
	width := 0
	for _, r := range fr.results {
		width = max(width, len(r.path))
	}
	for _, r := range fr.results {
		line := fmt.Sprintf("%-*s  %s", width, r.path, flowOutcome(r))
		if r.ran && r.err == nil {
			line += "  " + shortDuration(r.took)
		}
		if why := flowWhy(r); why != "" {
			line += "  " + why
		}
		fmt.Fprintln(w, flowMark(r)+" "+line)
	}
}

func flowMark(r flowResult) string {
	switch {
	case !r.ran:
		return "○"
	case r.err != nil:
		return "!"
	}
	return runMark(r.res.Status, false)
}

// flowOutcome is one word for the table: passed, failed, error, cancelled, not run or not started.
func flowOutcome(r flowResult) string {
	switch {
	case !r.ran:
		return "not run"
	case r.err != nil:
		return "not started"
	case r.res.RunID == "":
		return "ended with exit " + fmt.Sprint(r.code)
	}
	return string(r.res.Status)
}

func flowWhy(r flowResult) string {
	switch {
	case r.err != nil:
		return errorLine(r.err)
	case r.ran && r.res.RunID != "" && r.res.Status != engine.StatusPassed:
		return strings.TrimSpace(whyNotPassed(r.res))
	}
	return ""
}
