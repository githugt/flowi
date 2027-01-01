// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/schemainfer"
)

// testFlags are the flags of `flowi test`: the run flags it shares with `flowi run`, and the gates.
type testFlags struct {
	run              runFlags
	failUnder        int
	failUndocumented bool
	drift            bool
	driftFailOn      []string
}

func newTestCommand(i do.Injector) *cobra.Command {
	var f testFlags
	cmd := &cobra.Command{
		Use:   "test",
		Short: "Validate, run every flow, check coverage and drift: one report, one exit code",
		Long: "Everything a CI job checks, in one command and one report:\n\n" +
			"  1. validate     every mounted collection (like `flowi validate`); an error ends the command\n" +
			"  2. flows        every flow, or those the --tag / --skip-tag filters select (like `flowi run --all`)\n" +
			"  3. coverage     with --fail-under N: at least N percent of the OpenAPI operations are used by a flow;\n" +
			"                  with --fail-undocumented: no run got a status the description does not document.\n" +
			"                  The statuses come from the runs just made.\n" +
			"  4. drift        with --drift: every flow is run once more, without learning, and its responses are\n" +
			"                  compared with the schemas learned before (like `flowi drift`). It sends the requests twice, and the flows of\n" +
			"                  stage 2 do not learn schemas then, so the baseline is the one you committed.\n\n" +
			"--jobs N runs N flows at once; --fail-fast stops starting flows after the first that does not pass and\n" +
			"skips the stages after a failed one. --report junit=… and html=… are one file for the whole command, with\n" +
			"a suite or a section per flow and per stage. A table at the end lists each stage.\n\n" +
			"Exit codes (the first stage that failed decides, in this order): 3 cancelled, 2 validation found errors or\n" +
			"the usage was wrong, 1 flows failed, 4 a system failure in a flow (5 when some flows failed and others hit a\n" +
			"system failure), 6 the coverage gate failed, 7 drift was found, 0 everything passed.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return runTest(cmd, i, f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.run.collection, "collection", "", "collection (name or id) to test (default: all mounted)")
	fl.StringVar(&f.run.env, "env", "", "environment (default: the defaults.environment setting); also checks what it lacks for the flows")
	fl.StringArrayVar(&f.run.tags, "tag", nil, "only the flows that carry this tag (repeatable: a flow with any of them runs)")
	fl.StringArrayVar(&f.run.skipTags, "skip-tag", nil, "leave out the flows that carry this tag (repeatable)")
	fl.IntVar(&f.run.jobs, "jobs", 1, "run this many flows at once; each flow's output is shown whole, in the order of the flows")
	fl.BoolVar(&f.run.failFast, "fail-fast", false, "stop starting flows after the first that does not pass, and skip the stages after a failed one")
	fl.StringArrayVar(&f.run.inputs, "input", nil, "value for a flow input, as name=value (a template; repeatable)")
	fl.Uint64Var(&f.run.seed, "seed", 0, "seed for generated values (default: random)")
	fl.DurationVar(&f.run.grace, "grace", 0, "how long a cancelled run may take to stop (default: the run.grace setting)")
	fl.StringVar(&f.run.validate, "validate-responses", "", "check responses against the OpenAPI description of their request: off, warn or error (default: the validate_responses setting)")
	fl.StringArrayVar(&f.run.reports, "report", nil, "write the report, as format=path: junit and html are one file for the command; json, markdown, text, mermaid and har one file per flow")
	fl.BoolVar(&f.run.quiet, "quiet", false, "print only each flow's final status line")
	fl.IntVar(&f.failUnder, "fail-under", 0, "coverage gate: fail (exit 6) when fewer than this percent of the operations are used by a flow (0 turns it off)")
	fl.BoolVar(&f.failUndocumented, "fail-undocumented", false, "coverage gate: fail (exit 6) when a run got a status its OpenAPI description does not document")
	fl.BoolVar(&f.drift, "drift", false, "also run every flow once more, without learning, and fail (exit 7) when the responses drifted from the learned schemas")
	fl.StringSliceVar(&f.driftFailOn, "drift-fail-on", []string{"missing", "changed"}, "the kinds of drift that fail the check: new, missing, changed")
	return cmd
}

// testStage is how one stage of `flowi test` ended.
type testStage struct {
	Name   string `json:"name"`
	Result string `json:"result"` // passed, failed or skipped
	Detail string `json:"detail,omitempty"`
	Code   int    `json:"exit_code"`
}

const (
	stagePassed  = "passed"
	stageFailed  = "failed"
	stageSkipped = "skipped"
)

// testRun is what the stages of one `flowi test` hold between them.
type testRun struct {
	cmd    *cobra.Command
	i      do.Injector
	s      *Session
	f      testFlags
	stages []testStage
	// gates are the stages as report suites, so the one JUnit or HTML file holds the whole command.
	gates []report.Run
}

func runTest(cmd *cobra.Command, i do.Injector, f testFlags) error {
	if err := f.check(); err != nil {
		return err
	}
	opts, reports, err := f.run.options()
	if err != nil {
		return err
	}
	kinds, err := parseDriftKinds(f.driftFailOn)
	if err != nil {
		return err
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	// Before: the flows stage learned the schemas from the responses it got, so by the time the drift stage compared
	// them, every change in the API had already been written into the baseline and no drift was ever found.
	opts.SkipSchemas = opts.SkipSchemas || f.drift
	t := &testRun{cmd: cmd, i: i, s: s, f: f}
	perFlow, merged := splitMerged(reports)

	if code := t.validate(); code != ExitOK {
		return t.finish(merged, nil, code)
	}
	targets, err := s.Workspace.Flows().Select(f.run.selection(""))
	if err != nil {
		return err
	}
	// Before: the flows learned the drifted responses first, widening the schemas the drift stage then compared with,
	// so a changed API passed. With --drift the flows leave the stored schemas as they are.
	opts.SkipSchemas = opts.SkipSchemas || f.drift
	fr := executeFlows(cmd, i, s, targets, opts, perFlow, f.run, true)
	if fr.err != nil {
		return fr.err
	}
	flowsCode := t.flowsStage(fr, len(targets))
	code := flowsCode
	skip := func() bool { return code != ExitOK && f.run.failFast }
	if !skip() {
		if c := t.coverageStage(fr); code == ExitOK {
			code = c
		}
	} else {
		t.skipped("coverage")
	}
	if !skip() {
		if c := t.driftStage(fr, targets, opts, kinds); code == ExitOK {
			code = c
		}
	} else if f.drift {
		t.skipped("drift")
	}
	if cmd.Context().Err() != nil && code == ExitOK {
		code = ExitCancelled
	}
	return t.finish(merged, fr.runsOf(), code)
}

// check refuses flag values that cannot work before anything runs.
func (f testFlags) check() error {
	switch {
	case f.run.jobs < 0:
		return &UsageError{Err: fmt.Errorf("--jobs wants 1 or more, got %d", f.run.jobs)}
	case f.failUnder < 0 || f.failUnder > 100:
		return &UsageError{Err: fmt.Errorf("--fail-under is a percent from 0 to 100, got %d", f.failUnder)}
	}
	return nil
}

// validate is the first stage: every mounted collection must validate, and with --env the environment must have
// what the flows read. Errors end the command: flows of an invalid collection cannot run.
func (t *testRun) validate() int {
	diags := t.s.Workspace.Maintenance().Validate()
	if t.f.run.env != "" {
		needs, err := t.s.Workspace.Flows().PreflightAll(t.f.run.env)
		if err != nil {
			t.cmd.PrintErrf("warning: checking environment %s: %v\n", t.f.run.env, err)
		}
		diags = append(diags, needs...)
	}
	g := do.MustInvoke[*GlobalOptions](t.i)
	env := do.MustInvoke[Env](t.i)
	if err := PrintDiagnostics(t.cmd.ErrOrStderr(), OutputText, env.Cwd, diags); err != nil {
		t.cmd.PrintErrf("warning: %v\n", err)
	}
	if g.Output != OutputJSON && wantsAnnotations(g.Output, env.Environ) {
		if err := PrintDiagnostics(t.cmd.ErrOrStderr(), OutputGitHub, env.Cwd, diags); err != nil {
			t.cmd.PrintErrf("warning: %v\n", err)
		}
	}
	detail := summarise(diags)
	if diags.HasErrors() {
		t.record(testStage{Name: "validate", Result: stageFailed, Detail: detail, Code: ExitUsage}, diagnosticsOf(diags))
		return ExitUsage
	}
	t.record(testStage{Name: "validate", Result: stagePassed, Detail: detail}, nil)
	return ExitOK
}

// flowsStage records how the flows ended and returns their exit code.
func (t *testRun) flowsStage(fr flowsRun, total int) int {
	writeFlowTable(t.cmd.ErrOrStderr(), fr)
	ran, notPassed := 0, 0
	for _, r := range fr.results {
		if r.ran {
			ran++
			if r.code != ExitOK {
				notPassed++
			}
		}
	}
	code := combineExits(fr.codes())
	detail := fmt.Sprintf("%d of %d flows ran, %d did not pass", ran, total, notPassed)
	// The flows are suites of their own in the report, so this stage is only a line of the summary.
	if code == ExitOK {
		t.stages = append(t.stages, testStage{Name: "flows", Result: stagePassed, Detail: detail})
		return ExitOK
	}
	t.stages = append(t.stages, testStage{Name: "flows", Result: stageFailed, Detail: detail, Code: code})
	return code
}

// coverageStage is the coverage gate. It measures with the statuses of the runs just made, so a CI job with no history
// still sees which documented statuses its flows got, and which undocumented ones.
func (t *testRun) coverageStage(fr flowsRun) int {
	f := t.f
	if f.failUnder == 0 && !f.failUndocumented {
		return ExitOK
	}
	collection := model.ID("")
	if f.run.collection != "" {
		c, err := t.s.Workspace.Collections().Find(f.run.collection)
		if err != nil {
			t.record(testStage{Name: "coverage", Result: stageFailed, Detail: err.Error(), Code: ExitUsage}, nil)
			return ExitUsage
		}
		collection = c
	}
	cov, _, err := t.s.Workspace.Analysis().CoverageFromRuns(collection, fr.runsOf())
	if err != nil {
		t.record(testStage{Name: "coverage", Result: stageFailed, Detail: err.Error(), Code: ExitUsage}, nil)
		return ExitUsage
	}
	totals := cov.Totals()
	var problems []string
	if used := percent(totals.Used, totals.Operations); f.failUnder > 0 && totals.Operations > 0 && used < f.failUnder {
		problems = append(problems, fmt.Sprintf("%d%% of the operations are used by a flow, the gate wants %d%%", used, f.failUnder))
	}
	if f.failUndocumented && totals.UndocumentedStatuses > 0 {
		problems = append(problems, fmt.Sprintf("%d undocumented status(es) seen", totals.UndocumentedStatuses))
		writeUndocumented(t.cmd.ErrOrStderr(), cov)
	}
	detail := fmt.Sprintf("%d of %d operations used (%d%%), %d undocumented status(es) seen", totals.Used, totals.Operations, percent(totals.Used, totals.Operations), totals.UndocumentedStatuses)
	if len(problems) == 0 {
		t.record(testStage{Name: "coverage", Result: stagePassed, Detail: detail}, nil)
		return ExitOK
	}
	t.record(testStage{Name: "coverage", Result: stageFailed, Detail: strings.Join(problems, "; "), Code: ExitCoverage},
		[]report.Diagnostic{{Code: "FLW-CI-COVERAGE", Severity: "error", Message: strings.Join(problems, "; ")}})
	return ExitCoverage
}

// writeUndocumented lists, per operation, the statuses runs got that the description does not document.
func writeUndocumented(w io.Writer, cov analysis.Coverage) {
	for _, op := range cov.Operations {
		if len(op.Undocumented) > 0 {
			fmt.Fprintf(w, "undocumented: %s (version %s) answered %s\n", op.Request, op.Version, joinInts(op.Undocumented))
		}
	}
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

// driftStage runs the drift check on every flow that ran, when asked for.
func (t *testRun) driftStage(fr flowsRun, targets []flowi.FlowTarget, opts flowi.RunOptions, kinds []schemainfer.DriftKind) int {
	if !t.f.drift {
		return ExitOK
	}
	var drifted, unchecked []string
	var codes []int
	for idx, r := range fr.results {
		if !r.ran || r.err != nil || t.cmd.Context().Err() != nil {
			continue
		}
		rep, err := t.s.Workspace.Sending().CheckDrift(t.cmd.Context(), targets[idx], flowi.DriftOptions{Env: opts.Env, Inputs: opts.Inputs, Seed: opts.Seed})
		if err != nil {
			t.cmd.PrintErrf("warning: drift check of %s: %s\n", r.path, errorLine(err))
			unchecked, codes = append(unchecked, r.path), append(codes, ExitSystem)
			continue
		}
		code := statusExitCode(rep.RunStatus)
		if code != ExitOK {
			unchecked, codes = append(unchecked, r.path), append(codes, code)
		}
		if rep.Has(kinds...) {
			drifted = append(drifted, r.path)
		}
		if code != ExitOK || rep.Has(kinds...) {
			writeDrift(t.cmd.ErrOrStderr(), rep, kinds)
		}
	}
	st, code := driftOutcome(drifted, unchecked, codes)
	var diags []report.Diagnostic
	if code != ExitOK {
		diags = []report.Diagnostic{{Code: "FLW-CI-DRIFT", Severity: "error", Message: st.Detail}}
	}
	t.record(st, diags)
	return code
}

// driftOutcome is the drift stage and its exit code: drift wins, and a flow whose check did not finish (its run did not
// pass) fails the stage rather than count as clean.
func driftOutcome(drifted, unchecked []string, codes []int) (testStage, int) {
	var parts []string
	if len(drifted) > 0 {
		parts = append(parts, fmt.Sprintf("%d flow(s) drifted: %s", len(drifted), strings.Join(drifted, ", ")))
	}
	if len(unchecked) > 0 {
		parts = append(parts, fmt.Sprintf("%d flow(s) could not be checked in full: %s", len(unchecked), strings.Join(unchecked, ", ")))
	}
	code := ExitDrift
	switch {
	case len(parts) == 0:
		return testStage{Name: "drift", Result: stagePassed, Detail: "no response drifted from its learned schema"}, ExitOK
	case len(drifted) == 0:
		code = combineExits(codes)
	}
	return testStage{Name: "drift", Result: stageFailed, Detail: strings.Join(parts, "; "), Code: code}, code
}

func (t *testRun) skipped(name string) {
	t.record(testStage{Name: name, Result: stageSkipped, Detail: "after a failure, with --fail-fast"}, nil)
}

// record adds a stage to the summary and to the report as a one-step suite.
func (t *testRun) record(st testStage, diags []report.Diagnostic) {
	t.stages = append(t.stages, st)
	status := map[string]string{stagePassed: "passed", stageFailed: "failed", stageSkipped: "skipped"}[st.Result]
	node := report.Node{Path: st.Name, ID: st.Name, Type: "stage", Name: st.Detail, Status: status, Diagnostics: diags}
	t.gates = append(t.gates, report.Run{Kind: "stage", FlowName: "flowi test: " + st.Name, FlowPath: st.Name, Status: status, Nodes: []report.Node{node}})
}

// finish writes the merged reports, prints the stages and returns the exit code.
func (t *testRun) finish(merged []reportSpec, flowRuns []report.Run, code int) error {
	// The suites of the stages come first when validation stopped the command, else after the flows' own.
	all := append(append([]report.Run{}, flowRuns...), t.gates...)
	if err := writeMergedReports(merged, all); err != nil {
		t.cmd.PrintErrf("error: %v\n", err)
		if code == ExitOK {
			code = ExitSystem
		}
	}
	g := do.MustInvoke[*GlobalOptions](t.i)
	if g.Output == OutputJSON {
		if err := writeNamed(t.cmd.OutOrStdout(), "TestResult", testResultOut{Stages: t.stages, ExitCode: code}); err != nil {
			t.cmd.PrintErrf("warning: %v\n", err)
		}
	}
	writeStages(t.cmd.ErrOrStderr(), t.stages, code)
	if code != ExitOK {
		return Exit(code)
	}
	return nil
}

type testResultOut struct {
	Stages   []testStage `json:"stages"`
	ExitCode int         `json:"exit_code"`
}

// writeStages prints one line per stage and the exit code.
func writeStages(w io.Writer, stages []testStage, code int) {
	fmt.Fprintln(w)
	for _, st := range stages {
		mark := map[string]string{stagePassed: "✓", stageFailed: "✗", stageSkipped: "○"}[st.Result]
		line := fmt.Sprintf("%s %-9s %s", mark, st.Name, st.Detail)
		if st.Code != ExitOK {
			line += fmt.Sprintf(" (exit %d)", st.Code)
		}
		fmt.Fprintln(w, line)
	}
	fmt.Fprintf(w, "flowi test: exit %d\n", code)
}

// diagnosticsOf renders diagnostics for a report.
func diagnosticsOf(l diag.List) []report.Diagnostic {
	out := make([]report.Diagnostic, 0, len(l))
	for _, d := range l {
		msg, _ := diag.English().Message(d)
		out = append(out, report.Diagnostic{Code: string(d.Code), Severity: d.Severity.String(), Message: msg, File: d.File, Line: d.Pos.Line, Column: d.Pos.Column})
	}
	return out
}
