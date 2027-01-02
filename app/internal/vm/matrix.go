// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
)

// MaxMatrixCells keeps a mistake from starting a thousand runs.
const MaxMatrixCells = 100

// MatrixDim is one axis of a matrix run: env, overlay or input.<name>, and the values it takes.
type MatrixDim struct {
	Name   string
	Values []string
}

// MatrixCell is one combination and how its run ended: Status is passed, failed, error or cancelled, and Why the first
// thing that went wrong.
type MatrixCell struct {
	Labels []string // the value taken on each dimension, in the order of the dimensions
	Status string
	Why    string
	Detail string // what a passed cell shows besides the mark: the response status of a request, say
	Run    string // the run's id in the history, "" when it has none
}

// RunMatrix runs the flow once for every combination of the dimensions' values (the first dimension varies slowest)
// and reports each. Cells run one after the other; a cell that cannot start (an unknown environment) is an error cell
// and the others still run. It must be called off the UI goroutine, since it waits for every run.
func RunMatrix(ctx context.Context, b MatrixBackend, t flowi.FlowTarget, base flowi.RunOptions, dims []MatrixDim) ([]MatrixCell, error) {
	return RunMatrixProgress(ctx, b, t, base, dims, nil)
}

// MatrixProgress is told how many cells have ended and how many there are, before the first cell and after each.
type MatrixProgress func(done, total int)

// RunMatrixProgress is RunMatrix that reports progress (nil for none). When ctx is cancelled it returns the cells that
// ended with ctx's error, so what ran is not lost.
// Before: a matrix showed only "busy" until the last cell, and the cells already run were thrown away when it stopped.
func RunMatrixProgress(ctx context.Context, b MatrixBackend, t flowi.FlowTarget, base flowi.RunOptions, dims []MatrixDim, progress MatrixProgress) ([]MatrixCell, error) {
	if err := checkMatrix(dims, "input"); err != nil {
		return nil, err
	}
	return eachCell(ctx, dims, progress, func(labels []string) MatrixCell {
		return runCell(ctx, b, t, cellOptions(base, dims, labels), labels)
	})
}

// eachCell runs one cell for every combination, one after the other, and stops at a cancelled context.
func eachCell(ctx context.Context, dims []MatrixDim, progress MatrixProgress, cell func(labels []string) MatrixCell) ([]MatrixCell, error) {
	all := combinations(dims)
	note := func(done int) {
		if progress != nil {
			progress(done, len(all))
		}
	}
	var out []MatrixCell
	note(0)
	for _, labels := range all {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		out = append(out, cell(labels))
		note(len(out))
	}
	return out, nil
}

// RunRequestMatrix sends the saved request once for every combination of the dimensions' values (env, overlay or
// with.<name>, a value for one of the request's bare names) and reports each. The responses are not saved: a matrix is
// a check, not a history. It must be called off the UI goroutine, since it waits for every send.
func RunRequestMatrix(ctx context.Context, b MatrixBackend, t flowi.RequestTarget, base flowi.SendOptions, dims []MatrixDim) ([]MatrixCell, error) {
	return RunRequestMatrixProgress(ctx, b, t, base, dims, nil)
}

// RunRequestMatrixProgress is RunRequestMatrix that reports progress (nil for none) and returns the cells that ended
// when ctx is cancelled.
func RunRequestMatrixProgress(ctx context.Context, b MatrixBackend, t flowi.RequestTarget, base flowi.SendOptions, dims []MatrixDim, progress MatrixProgress) ([]MatrixCell, error) {
	if err := checkMatrix(dims, "with"); err != nil {
		return nil, err
	}
	base.Save = "none"
	return eachCell(ctx, dims, progress, func(labels []string) MatrixCell {
		return sendCell(ctx, b, t, sendCellOptions(base, dims, labels), labels)
	})
}

// checkMatrix checks the dimensions; valueDim is what a dimension of the form <valueDim>.<name> is called: input for
// a flow's inputs, with for a request's values.
func checkMatrix(dims []MatrixDim, valueDim string) error {
	if len(dims) == 0 {
		return fmt.Errorf("choose at least one thing to vary")
	}
	cells := 1
	for i, d := range dims {
		input, isInput := strings.CutPrefix(d.Name, valueDim+".")
		if d.Name != "env" && d.Name != "overlay" && (!isInput || input == "") {
			return fmt.Errorf("a matrix varies env, overlay or %s.<name>, not %q", valueDim, d.Name)
		}
		if slices.ContainsFunc(dims[:i], func(o MatrixDim) bool { return o.Name == d.Name }) {
			return fmt.Errorf("%s is listed twice: give its values once", d.Name)
		}
		if len(d.Values) == 0 || slices.Contains(d.Values, "") {
			return fmt.Errorf("%s needs at least one value, and none may be empty", d.Name)
		}
		if len(slices.Compact(slices.Sorted(slices.Values(d.Values)))) != len(d.Values) {
			return fmt.Errorf("the values of %s must be different from each other", d.Name)
		}
		cells *= len(d.Values)
	}
	if cells > MaxMatrixCells {
		return fmt.Errorf("the matrix has %d cells; the most one run does is %d", cells, MaxMatrixCells)
	}
	return nil
}

func combinations(dims []MatrixDim) [][]string {
	out := [][]string{{}}
	for _, d := range dims {
		var next [][]string
		for _, prefix := range out {
			for _, v := range d.Values {
				next = append(next, append(slices.Clone(prefix), v))
			}
		}
		out = next
	}
	return out
}

// cellOptions is base with one combination's values set; base is not changed.
func cellOptions(base flowi.RunOptions, dims []MatrixDim, labels []string) flowi.RunOptions {
	o := base
	o.Inputs = make(map[string]string, len(base.Inputs)+1)
	for k, v := range base.Inputs {
		o.Inputs[k] = v
	}
	for i, d := range dims {
		switch d.Name {
		case "env":
			o.Env = labels[i]
		case "overlay":
			o.Overlay = labels[i]
		default:
			o.Inputs[strings.TrimPrefix(d.Name, "input.")] = labels[i]
		}
	}
	return o
}

func runCell(ctx context.Context, b MatrixBackend, t flowi.FlowTarget, o flowi.RunOptions, labels []string) MatrixCell {
	cell := MatrixCell{Labels: labels}
	running, err := b.RunFlow(ctx, t, o)
	if err != nil {
		cell.Status, cell.Why = "error", ErrorText(err)
		return cell
	}
	for range running.Events() { //nolint:revive // a cell shows nothing of its own: draining lets the run end
	}
	res := running.Wait()
	cell.Status, cell.Run = cellStatus(res.Status), res.RunID
	if cell.Status != "passed" {
		cell.Why = firstProblem(res)
	}
	return cell
}

// sendCellOptions is base with one combination's values set; base is not changed.
func sendCellOptions(base flowi.SendOptions, dims []MatrixDim, labels []string) flowi.SendOptions {
	o := base
	o.With = make(map[string]string, len(base.With)+1)
	for k, v := range base.With {
		o.With[k] = v
	}
	for i, d := range dims {
		switch d.Name {
		case "env":
			o.Env = labels[i]
		case "overlay":
			o.Overlay = labels[i]
		default:
			o.With[strings.TrimPrefix(d.Name, "with.")] = labels[i]
		}
	}
	return o
}

func sendCell(ctx context.Context, b MatrixBackend, t flowi.RequestTarget, o flowi.SendOptions, labels []string) MatrixCell {
	cell := MatrixCell{Labels: labels}
	sending, err := b.Send(ctx, t, o)
	if err != nil {
		cell.Status, cell.Why = "error", ErrorText(err)
		return cell
	}
	for range sending.Events() { //nolint:revive // a cell shows nothing of its own: draining lets the send end
	}
	res := sending.Wait()
	cell.Status = cellStatus(res.Status)
	if res.Record != nil && res.Record.Status > 0 {
		cell.Detail = strconv.Itoa(res.Record.Status)
	}
	if cell.Status != "passed" {
		cell.Why = problemOf(res.Status, res.Diags)
	}
	return cell
}

func cellStatus(s engine.Status) string {
	switch s {
	case engine.StatusPassed:
		return "passed"
	case engine.StatusFailed:
		return "failed"
	case engine.StatusCancelled, engine.StatusAborted:
		return "cancelled"
	}
	return "error"
}

// firstProblem is the first error of a run, as a sentence with its code, or the run's own status.
func firstProblem(res engine.RunResult) string { return problemOf(res.Status, res.Diags) }

func problemOf(status engine.Status, diags diag.List) string {
	for _, d := range diags {
		if d.Severity == diag.SeverityError {
			return string(d.Code) + " " + diag.Text(d)
		}
	}
	return "the run " + string(status)
}

// MatrixBackend is what Matrix uses of the workspace.
type MatrixBackend interface {
	RequestsBackend
	RunnerBackend
}

// rowDim is the dimension of a matrix that runs rows of data: its values are row numbers, from 1.
const rowDim = "row"

// RunRowsMatrix runs the flow once for each of the rows numbered in only (all of rows when only is empty), for each
// combination of dims: a row fills several inputs together. The row's number is the last label of a cell.
func RunRowsMatrix(ctx context.Context, b MatrixBackend, t flowi.FlowTarget, base flowi.RunOptions, dims []MatrixDim, rows []map[string]string, only []int, progress MatrixProgress) ([]MatrixCell, error) {
	numbers := make([]string, 0, len(rows))
	for i := range rows {
		if len(only) == 0 || slices.Contains(only, i+1) {
			numbers = append(numbers, strconv.Itoa(i+1))
		}
	}
	if len(numbers) == 0 {
		return nil, fmt.Errorf("there is no row to run")
	}
	all := append(slices.Clone(dims), MatrixDim{Name: rowDim, Values: numbers})
	cells := 1
	for _, d := range all {
		cells *= len(d.Values)
	}
	if cells > MaxMatrixCells {
		return nil, fmt.Errorf("that is %d runs; the most one matrix does is %d", cells, MaxMatrixCells)
	}
	return eachCell(ctx, all, progress, func(labels []string) MatrixCell {
		o := cellOptions(base, dims, labels[:len(dims)])
		if n, err := strconv.Atoi(labels[len(dims)]); err == nil {
			maps.Copy(o.Inputs, rows[n-1])
		}
		return runCell(ctx, b, t, o, labels)
	})
}
