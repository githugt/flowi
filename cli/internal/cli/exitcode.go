// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/store"
	"github.com/githugt/flowi/lib/workspace"
)

// Process exit codes. Scripts and CI rely on these values; do not renumber.
const (
	ExitOK        = 0 // command succeeded (warnings allowed)
	ExitFailed    = 1 // flow or assertion failed, or a check found differences
	ExitUsage     = 2 // invalid usage, input files or configuration
	ExitCancelled = 3 // interrupted or aborted
	ExitSystem    = 4 // I/O, network or other system failure

	// The codes below say which part of a multi-flow run or of `flowi test` went wrong, so one failure does not hide
	// another: before, a run of many flows ended with the highest code, and a network error (4) hid every failed
	// assertion (1).

	ExitMixed    = 5 // some flows failed (1) and others hit a system error (4)
	ExitCoverage = 6 // the coverage gate failed: too few operations used, or an undocumented status seen
	ExitDrift    = 7 // a response drifted from the schema learned before
)

// StoppedError ends a long-running command that was asked to stop (a
// signal) and did so cleanly: the exit code is 0 although the command's
// context was cancelled.
type StoppedError struct{}

func (*StoppedError) Error() string { return "stopped" }

// UsageError marks an error caused by how the command was invoked.
type UsageError struct{ Err error }

func (e *UsageError) Error() string { return e.Err.Error() }
func (e *UsageError) Unwrap() error { return e.Err }

// ExitError ends a command with a code after it has already reported the
// problem itself; nothing more is printed.
type ExitError struct{ Code int }

func (e *ExitError) Error() string { return "exit status" }

// Exit returns an ExitError for code.
func Exit(code int) error { return &ExitError{Code: code} }

// userErrors are library errors caused by what the user asked for.
func userErrors() []error {
	return []error{
		workspace.ErrAlreadyMounted, workspace.ErrNotMounted,
		store.ErrAlreadyCollection, store.ErrNotCollection,
		flowi.ErrNotIgnorable,
		flowi.ErrNotebookName, flowi.ErrNoNotebook, flowi.ErrNotebookExists, flowi.ErrNotebookBlock,
		flowi.ErrStreamPath, flowi.ErrNoCapture, flowi.ErrStreamNotMessages, flowi.ErrDocsPath,
	}
}

// ExitCodeFor maps a command result to a process exit code. Cancellation
// wins over any error it caused.
func ExitCodeFor(ctx context.Context, err error) int {
	var stopped *StoppedError
	if errors.As(err, &stopped) {
		return ExitOK
	}
	if ctx.Err() != nil {
		return ExitCancelled
	}
	if err == nil {
		return ExitOK
	}
	var exit *ExitError
	if errors.As(err, &exit) {
		return exit.Code
	}
	if isUserError(err) {
		return ExitUsage
	}
	return ExitSystem
}

func isUserError(err error) bool {
	var usage *UsageError
	var diags *diag.ListError
	if errors.As(err, &usage) || errors.As(err, &diags) {
		return true
	}
	for _, target := range userErrors() {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}

// IsReported reports whether the command already printed its own error.
func IsReported(err error) bool {
	var exit *ExitError
	var stopped *StoppedError
	return errors.As(err, &exit) || errors.As(err, &stopped)
}

// combineExits is the exit code of several flows run together. A cancelled run (3) wins, since what follows it is
// not a result. Failures (1) and system errors (4) together are 5, so neither hides the other. Any other mix keeps
// the highest code, as usage errors (2) end a run before it starts.
func combineExits(codes []int) int {
	failed, system, worst := false, false, ExitOK
	for _, c := range codes {
		failed = failed || c == ExitFailed
		system = system || c == ExitSystem
		worst = max(worst, c)
	}
	switch {
	case slices.Contains(codes, ExitCancelled):
		return ExitCancelled
	case failed && system:
		return ExitMixed
	}
	return worst
}
