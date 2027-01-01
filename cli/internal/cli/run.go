// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/report"

	"github.com/githugt/flowi/cli/internal/buildinfo"
	"github.com/githugt/flowi/cli/internal/tui"
)

type runFlags struct {
	collection, env, prefer, bundle, overlay string
	// tags select the flows that carry any of them; skipTags drop the flows that carry any of them.
	tags, skipTags []string
	matrix         []string
	data           string
	inputs         []string
	skipSteps      []string // node ids of one saved flow that the run leaves out
	reports        []string
	seed           uint64
	grace          time.Duration
	quiet, all     bool
	failFast       bool
	// jobs is how many flows run at once when several are selected (0 and 1: one after the other).
	jobs int
	// validate overrides validate_responses for the run: off, warn or error; "" leaves it to the setting.
	validate string
	// approve goes on at every approve step without asking: someone has said so for this run. Without it an approve step
	// fails the run, since a run from the command line has nobody to ask.
	approve bool
	// buffered says the flows of this run write to buffers that are shown in order afterwards, so the live view,
	// which owns the terminal, is not used.
	buffered bool
}

func newRunCommand(i do.Injector) *cobra.Command {
	var f runFlags
	cmd := &cobra.Command{
		Use:   "run <flow> | <folder> | --tag <tag> | --all",
		Short: "Run a flow, a folder of flows, every flow with a tag, or every flow",
		Long: "Run a flow (by path, e.g. user-creation, or id) and show each node as it finishes.\n\n" +
			"Several flows run with a folder (`flowi run billing`), --tag or --all. --tag can be repeated: a flow runs\n" +
			"when it carries any of the tags (its own `tags:` or its folder's). --skip-tag can be repeated too and leaves\n" +
			"out the flows that carry any of them; on its own it means every flow but those. --fail-fast stops starting\n" +
			"flows after the first that does not pass. --jobs N runs N flows at once: each flow's output is shown whole,\n" +
			"in the order of the flows, so the log reads the same as a run one after the other. A table at the end shows\n" +
			"how each flow ended, and a line counts them.\n\n" +
			"--report writes one file per flow for json, markdown, text, mermaid and har, with the flow's path added to the\n" +
			"name (out.json becomes out-user-creation.json). For several flows junit and html are one merged file under the\n" +
			"name given, with a suite or a section per flow.\n\n" +
			"--validate-responses off|warn|error checks every response of a request that came from an OpenAPI description\n" +
			"against it (status, content type, body) for this run, in place of the validate_responses setting.\n\n" +
			"Exit codes: 0 passed, 1 a node failed, 2 bad usage or input, 3 cancelled or aborted,\n" +
			"4 a transport or system failure (including a report that could not be written), 5 some flows failed and\n" +
			"others hit a system failure (so neither hides the other).\n" +
			"Every run's report is saved in the workspace; --report also writes it as junit, json,\n" +
			"markdown or text, as a Mermaid sequence diagram of the calls, or as a HAR file of the requests and\n" +
			"responses (secrets masked).",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runRun(cmd, i, args, f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in")
	fl.StringVar(&f.env, "env", "", "environment (default: the defaults.environment setting)")
	fl.StringVar(&f.bundle, "bundle", "", "also write the run as a bundle (.flowi-run): the flow, seed, inputs and every call, secrets masked; `flowi run <bundle>` plays it back offline")
	fl.StringVar(&f.overlay, "overlay", "", "lay this flowi overlay (or a stack, vip+slow) over every request step that names none of its own")
	fl.StringArrayVar(&f.matrix, "matrix", nil, "run the flow once for every combination, as dimension=value,value: env, overlay or input.<name> (repeatable); prints a grid of passes and failures")
	fl.StringVar(&f.data, "data", "", "run the flow once for each row of this CSV (header line, one column per flow input) or JSON array of objects; prints the result of each row")
	fl.StringArrayVar(&f.tags, "tag", nil, "run every flow that carries this tag instead of naming one (repeatable: a flow with any of them runs)")
	fl.StringArrayVar(&f.skipTags, "skip-tag", nil, "leave out the flows that carry this tag (repeatable; alone it means every other flow)")
	fl.IntVar(&f.jobs, "jobs", 1, "run this many flows at once when several are selected; each flow's output is shown whole, in the order of the flows")
	fl.BoolVar(&f.approve, "approve", false, "go on at the approve steps of the flow (without it each one fails the run: nobody is there to ask)")
	fl.StringVar(&f.validate, "validate-responses", "", "check responses against the OpenAPI description of their request: off, warn or error (default: the validate_responses setting)")
	fl.StringVar(&f.prefer, "prefer-version", "", "run this version of each request that has it")
	fl.StringArrayVar(&f.inputs, "input", nil, "value for a flow input, as name=value (a template; repeatable)")
	fl.Uint64Var(&f.seed, "seed", 0, "seed for generated values (default: random, printed)")
	fl.DurationVar(&f.grace, "grace", 0, "how long a cancelled run may take to stop (default: the run.grace setting)")
	fl.StringArrayVar(&f.reports, "report", nil, "also write the report, as format=path: junit, json, markdown, text, html (one page to share), mermaid (a sequence diagram) or har (repeatable)")
	fl.StringSliceVar(&f.skipSteps, "skip-step", nil, "do not run this step (a node id; repeatable); a later step that reads what it would have made is reported before the run starts")
	fl.BoolVar(&f.all, "all", false, "run every flow instead of naming one")
	fl.BoolVar(&f.failFast, "fail-fast", false, "with several flows, stop starting flows after the first that does not pass")
	fl.BoolVar(&f.quiet, "quiet", false, "print only the final status line")
	return cmd
}

func runRun(cmd *cobra.Command, i do.Injector, args []string, f runFlags) error {
	if err := f.checkTarget(args); err != nil {
		return err
	}
	opts, reports, err := f.options()
	if err != nil {
		return err
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	if f.selecting() && len(args) == 0 {
		return runSelected(cmd, i, s, opts, reports, f, f.selection(""))
	}
	if len(args) == 1 && !flowi.IsBundleRef(args[0]) && !flowi.IsArazzoRef(args[0]) && s.Workspace.Flows().IsFolder(args[0], f.collection) {
		if len(f.matrix) > 0 || f.data != "" {
			return &UsageError{Err: errors.New("--matrix and --data run one saved flow, not a folder")}
		}
		return runSelected(cmd, i, s, opts, reports, f, f.selection(args[0]))
	}
	if f.selecting() {
		return &UsageError{Err: errors.New("name a flow or use --tag, not both")}
	}
	if f.failFast && !flowi.IsArazzoRef(args[0]) {
		return &UsageError{Err: errors.New("--fail-fast needs a folder, --tag or --all: one flow has nothing to stop before")}
	}
	if flowi.IsBundleRef(args[0]) {
		return runBundle(cmd, i, s, args[0], reports, f)
	}
	if flowi.IsArazzoRef(args[0]) {
		return runArazzo(cmd, i, s, args[0], opts, reports, f)
	}
	target, err := s.Workspace.Flows().Find(args[0], f.collection)
	if err != nil {
		return err
	}
	if err := checkSkipSteps(cmd, i, s, target, f.skipSteps); err != nil {
		return err
	}
	if len(f.matrix) > 0 {
		return runMatrix(cmd, s, target, opts, reports, f)
	}
	if f.data != "" {
		return runData(cmd, s, target, opts, reports, f, do.MustInvoke[Env](i).Cwd)
	}
	return runOne(cmd, i, s, target, opts, reports, f.bundle, f)
}

// selecting says whether --all, --tag or --skip-tag choose the flows.
func (f runFlags) selecting() bool { return f.all || len(f.tags) > 0 || len(f.skipTags) > 0 }

// selection is what the flags and an optional folder ask of the workspace.
func (f runFlags) selection(folder string) flowi.FlowSelection {
	return flowi.FlowSelection{Collection: f.collection, Folder: folder, Tags: f.tags, SkipTags: f.skipTags}
}

// checkTarget wants a flow or a selection, not both and not neither, and a matrix only for one flow of its own.
func (f runFlags) checkTarget(args []string) error {
	switch {
	case f.jobs < 0:
		return &UsageError{Err: fmt.Errorf("--jobs wants 1 or more, got %d", f.jobs)}
	case f.all && (len(args) == 1 || len(f.matrix) > 0):
		return &UsageError{Err: errors.New("--all runs every flow; leave out the flow name and --matrix")}
	case f.failFast && !f.selecting() && len(args) == 0:
		return &UsageError{Err: errors.New("--fail-fast needs --tag or --all")}
	case len(f.matrix) > 0 && (f.selecting() || len(args) == 1 && (flowi.IsArazzoRef(args[0]) || flowi.IsBundleRef(args[0]))):
		return &UsageError{Err: errors.New("--matrix runs one saved flow; it does not combine with --tag, an Arazzo file or a bundle")}
	case f.data != "" && (f.selecting() || len(f.matrix) > 0 || len(args) == 1 && (flowi.IsArazzoRef(args[0]) || flowi.IsBundleRef(args[0]))):
		return &UsageError{Err: errors.New("--data runs one saved flow once per row of the file, so it cannot be combined with --tag, --all, --matrix, an Arazzo file or a bundle; name a single saved flow, or run the data-driven flows one command each")}
	case len(f.matrix) > 0 && (f.env != "" || f.overlay != ""):
		return &UsageError{Err: errors.New("--matrix sets the environment and the overlay itself; leave --env and --overlay out, or list them as dimensions")}
	case len(f.skipSteps) > 0 && (f.selecting() || len(args) == 1 && (flowi.IsArazzoRef(args[0]) || flowi.IsBundleRef(args[0]))):
		return &UsageError{Err: errors.New("--skip-step names steps of one saved flow, so it does not combine with --tag, --skip-tag, --all, an Arazzo file or a bundle")}
	case len(args) == 0 && !f.selecting():
		return &UsageError{Err: errors.New("run wants a flow, a folder, --tag <tag> or --all")}
	}
	return nil
}

// runBundle plays a bundled run back from its recording. It decides the environment, seed and inputs itself,
// so options that would change them are refused rather than ignored.
func runBundle(cmd *cobra.Command, i do.Injector, s *Session, file string, reports []reportSpec, f runFlags) error {
	for flag, set := range map[string]bool{"--env": f.env != "", "--seed": f.seed != 0, "--input": len(f.inputs) > 0, "--prefer-version": f.prefer != "", "--bundle": f.bundle != "", "--overlay": f.overlay != "", "--matrix": len(f.matrix) > 0, "--data": f.data != ""} {
		if set {
			return &UsageError{Err: fmt.Errorf("%s does not apply to a replay: it uses the recorded environment, seed and inputs, and a replay is not bundled again", flag)}
		}
	}
	data, err := os.ReadFile(file) //nolint:gosec // the person names the bundle to play
	if err != nil {
		return &UsageError{Err: fmt.Errorf("reading %s: %w", file, err)}
	}
	br, err := s.Workspace.Runs().OpenBundle(data)
	if err != nil {
		return &UsageError{Err: err}
	}
	defer br.Close()
	m := br.Manifest
	cmd.PrintErrf("Replaying %s (%s) as recorded %s: environment %s, seed %d. No request is sent.\n", m.FlowName, m.FlowPath, m.At.Format("2006-01-02 15:04"), m.Env, m.Seed)
	return runOne(cmd, i, s, br.Target, br.Options, reports, "", f)
}

// runArazzo runs the workflows of an Arazzo document that is not part of any collection: its OpenAPI
// sources become a temporary collection that is gone when the command ends. A document with one
// workflow keeps the report names as given; with several, each report gets the workflow's name.
func runArazzo(cmd *cobra.Command, i do.Injector, s *Session, ref string, opts flowi.RunOptions, reports []reportSpec, f runFlags) error {
	doc, err := s.Workspace.Runs().OpenArazzo(cmd.Context(), ref)
	if err != nil {
		return &UsageError{Err: err}
	}
	defer doc.Close()
	if err := PrintDiagnostics(cmd.ErrOrStderr(), OutputText, do.MustInvoke[Env](i).Cwd, doc.Diags); err != nil {
		return err
	}
	if opts.Env == "" && !f.envSet() {
		opts.Env = doc.Env
	}
	return runTargets(cmd, i, s, doc.Flows, opts, reports, f, len(doc.Flows) > 1)
}

// envSet says whether the person chose an environment, by flag or setting.
func (f runFlags) envSet() bool { return f.env != "" }

// runSelected runs the flows a selection names.
func runSelected(cmd *cobra.Command, i do.Injector, s *Session, opts flowi.RunOptions, reports []reportSpec, f runFlags, sel flowi.FlowSelection) error {
	targets, err := s.Workspace.Flows().Select(sel)
	if err != nil {
		return err
	}
	return runTargets(cmd, i, s, targets, opts, reports, f, true)
}

// runTargets runs the flows (see executeFlows), shows how each ended and ends with the exit code that says
// what went wrong in them all. nameReports says the flows are a selection: each flow's own report files get the
// flow's path in their names, and junit and html are one merged file.
func runTargets(cmd *cobra.Command, i do.Injector, s *Session, targets []flowi.FlowTarget, opts flowi.RunOptions, reports []reportSpec, f runFlags, nameReports bool) error {
	perFlow, merged := reports, []reportSpec(nil)
	if nameReports {
		perFlow, merged = splitMerged(reports)
	}
	fr := executeFlows(cmd, i, s, targets, opts, perFlow, f, nameReports)
	return finishFlows(cmd, fr, merged, len(targets))
}

func runOne(cmd *cobra.Command, i do.Injector, s *Session, target flowi.FlowTarget, opts flowi.RunOptions, reports []reportSpec, bundlePath string, f runFlags) error {
	_, err := runFlowOnce(cmd, i, s, target, opts, reports, bundlePath, f)
	return err
}

// runFlowOnce runs one flow, shows it, writes its files and returns its result with the error that sets the exit
// code. The result is empty when the flow could not start.
func runFlowOnce(cmd *cobra.Command, i do.Injector, s *Session, target flowi.FlowTarget, opts flowi.RunOptions, reports []reportSpec, bundlePath string, f runFlags) (engine.RunResult, error) {
	run, err := s.Workspace.Flows().Run(cmd.Context(), target, opts)
	if err != nil {
		return engine.RunResult{}, err
	}
	res := renderRun(cmd, i, run, f)
	logRun(i, target, res)
	return res, finishRun(cmd, i, res, errors.Join(writeReports(reports, res), writeBundle(s, bundlePath, target, opts, res)))
}

// bundlePathFor adds the flow's path to the bundle's name when several flows are run: runs.flowi-run
// becomes runs-billing-refund.flowi-run.
func bundlePathFor(path, flow string, several bool) string {
	if path == "" || !several {
		return path
	}
	ext := filepath.Ext(path)
	return strings.TrimSuffix(path, ext) + "-" + strings.ReplaceAll(flow, "/", "-") + ext
}

// writeBundle writes the run as a bundle when one was asked for.
func writeBundle(s *Session, path string, target flowi.FlowTarget, opts flowi.RunOptions, res engine.RunResult) error {
	if path == "" {
		return nil
	}
	out, err := os.Create(path) //nolint:gosec // the user names the bundle file on the command line
	if err != nil {
		return fmt.Errorf("writing the bundle: %w", err)
	}
	err = s.Workspace.Runs().WriteBundle(out, target, opts, res)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("writing the bundle %s: %w", path, err)
	}
	return nil
}

// flowPath is the path of the flow a target names, or its id when the flow is gone.
func flowPath(s *Session, t flowi.FlowTarget) string {
	for _, c := range s.Workspace.Collections().List() {
		if c.Manifest.ID != t.Collection {
			continue
		}
		for _, f := range c.Flows {
			if f.ID == t.Flow {
				return f.Path
			}
		}
	}
	return string(t.Flow)
}

// reportsFor adds the flow's path to each report's file name: out.xml becomes out-billing-refund.xml.
func reportsFor(specs []reportSpec, flow string) []reportSpec {
	out := make([]reportSpec, 0, len(specs))
	suffix := "-" + strings.ReplaceAll(flow, "/", "-")
	for _, s := range specs {
		ext := filepath.Ext(s.path)
		out = append(out, reportSpec{format: s.format, path: strings.TrimSuffix(s.path, ext) + suffix + ext})
	}
	return out
}

// options turns flags into run options; bad values are usage errors.
func (f runFlags) options() (flowi.RunOptions, []reportSpec, error) {
	inputs, err := parsePairs("--input", f.inputs)
	if err != nil {
		return flowi.RunOptions{}, nil, err
	}
	reports, err := parseReports(f.reports)
	if err != nil {
		return flowi.RunOptions{}, nil, err
	}
	if f.grace < 0 {
		return flowi.RunOptions{}, nil, &UsageError{Err: errors.New("--grace must not be negative")}
	}
	if !slices.Contains([]string{"", engine.ConformOff, engine.ConformWarn, engine.ConformError}, f.validate) {
		return flowi.RunOptions{}, nil, &UsageError{Err: fmt.Errorf("--validate-responses wants off, warn or error, got %q", f.validate)}
	}
	o := flowi.RunOptions{Env: f.env, PreferVersion: f.prefer, Inputs: inputs, Seed: f.seed, Grace: f.grace, Overlay: f.overlay, Skip: f.skipSteps, Trigger: "cli", ValidateResponses: f.validate}
	if f.approve {
		o.Approve = func(context.Context, engine.Approval) (bool, string) { return true, "" }
	}
	return o, reports, nil
}

func parsePairs(flag string, pairs []string) (map[string]string, error) {
	out := map[string]string{}
	for _, p := range pairs {
		k, v, ok := strings.Cut(p, "=")
		if !ok || k == "" {
			return nil, &UsageError{Err: fmt.Errorf("%s wants name=value, got %q", flag, p)}
		}
		out[k] = v
	}
	return out, nil
}

// reportSpec is one --report format=path.
type reportSpec struct{ format, path string }

func reportWriters() map[string]func(io.Writer, report.Run) error {
	return map[string]func(io.Writer, report.Run) error{
		"junit": report.WriteJUnit, "json": report.WriteJSON, "markdown": report.WriteMarkdown, "text": report.WriteText,
		"mermaid": report.WriteMermaid, "html": report.WriteHTML,
	}
}

// harFormat is the one report that needs the whole result, not only the report: it holds the requests
// and responses as they went over the wire (secrets masked).
const harFormat = "har"

func parseReports(flags []string) ([]reportSpec, error) {
	writers := reportWriters()
	out := make([]reportSpec, 0, len(flags))
	for _, f := range flags {
		format, path, ok := strings.Cut(f, "=")
		if _, known := writers[format]; !ok || (!known && format != harFormat) || path == "" {
			return nil, &UsageError{Err: fmt.Errorf("--report wants format=path with format junit, json, markdown, text, html, mermaid or har, got %q", f)}
		}
		out = append(out, reportSpec{format: format, path: path})
	}
	return out, nil
}

// writeReports writes every requested report, even after one fails.
func writeReports(specs []reportSpec, res engine.RunResult) error {
	var errs []error
	for _, s := range specs {
		errs = append(errs, writeReport(s, res))
	}
	return errors.Join(errs...)
}

func writeReport(s reportSpec, res engine.RunResult) error {
	f, err := os.Create(s.path) //nolint:gosec // the user names the report file on the command line
	if err != nil {
		return fmt.Errorf("writing %s report: %w", s.format, err)
	}
	err = writeFormat(f, s.format, res)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("writing %s report %s: %w", s.format, s.path, err)
	}
	return nil
}

// renderRun shows the run's progress and returns its result: NDJSON, live
// progress on a terminal (the plain record is printed after), or plain
// lines.
func renderRun(cmd *cobra.Command, i do.Injector, run *engine.Run, f runFlags) engine.RunResult {
	g := do.MustInvoke[*GlobalOptions](i)
	console := do.MustInvoke[Console](i)
	p := runText{out: cmd.OutOrStdout(), err: cmd.ErrOrStderr(), quiet: f.quiet}
	// A buffered flow (several run at once) cannot own the terminal: it prints plain lines for its turn.
	switch tui.ChooseRenderer(g.Output, f.quiet, console.OutTTY && !f.buffered, console.ErrTTY && !f.buffered) {
	case tui.RendererJSON:
		res, err := writeRunNDJSON(cmd.OutOrStdout(), run)
		if err != nil {
			cmd.PrintErrf("warning: %v\n", err)
		}
		return res
	case tui.RendererLive:
		return p.live(run, console.UseColor(g.Color))
	}
	return p.render(run)
}

// finishRun prints problems and maps the outcome to an exit code.
func finishRun(cmd *cobra.Command, i do.Injector, res engine.RunResult, reportErr error) error {
	g := do.MustInvoke[*GlobalOptions](i)
	if g.Output != OutputJSON {
		failures := slices.DeleteFunc(slices.Clone(res.Diags), func(d diag.Diagnostic) bool { return d.Severity != diag.SeverityError })
		env := do.MustInvoke[Env](i)
		if err := PrintDiagnostics(cmd.ErrOrStderr(), OutputText, env.Cwd, failures); err != nil {
			return err
		}
		// Before: a failed run in a pull request left only a log to read. Annotations put each failure on the file.
		if wantsAnnotations(g.Output, env.Environ) {
			if err := PrintDiagnostics(cmd.ErrOrStderr(), OutputGitHub, env.Cwd, failures); err != nil {
				return err
			}
		}
		if err := writeStepSummary(env.Environ, res, env.Cwd, failures); err != nil {
			cmd.PrintErrf("warning: %v\n", err)
		}
	}
	code := runExitCode(res)
	switch {
	case res.ReportFile == "":
		// Every run's report is saved (design §7.7); not saving it is a
		// system failure (exit 4), with the cause in res.Err.
		cmd.PrintErrf("error: the run report could not be saved: %v\n", res.Err)
		code = max(code, ExitSystem)
	case res.Err != nil:
		cmd.PrintErrf("warning: %v\n", res.Err)
	}
	if reportErr != nil {
		cmd.PrintErrf("error: %v\n", reportErr)
		code = max(code, ExitSystem)
	}
	if code != ExitOK {
		return Exit(code)
	}
	return nil
}

// runExitCode follows design §12: a failed node is 1, cancelled or aborted
// 3, a transport or system failure 4.
func runExitCode(res engine.RunResult) int { return statusExitCode(res.Status) }

// statusExitCode is runExitCode for a run known only by how it ended.
func statusExitCode(status engine.Status) int {
	codes := map[engine.Status]int{
		engine.StatusPassed: ExitOK, engine.StatusFailed: ExitFailed, engine.StatusError: ExitSystem,
		engine.StatusCancelled: ExitCancelled, engine.StatusAborted: ExitCancelled,
	}
	if code, ok := codes[status]; ok {
		return code
	}
	return ExitFailed
}

func writeFormat(w io.Writer, format string, res engine.RunResult) error {
	if format == harFormat {
		return engine.WriteHAR(w, res.Captured, buildinfo.Version())
	}
	return reportWriters()[format](w, res.Report)
}

// runMatrix runs the flow once for each combination and prints a grid. Cells run one after the other and
// print nothing of their own; the grid says which failed and why. The exit code is the worst of the cells.
func runMatrix(cmd *cobra.Command, s *Session, target flowi.FlowTarget, base flowi.RunOptions, reports []reportSpec, f runFlags) error {
	dims, err := parseMatrix(f.matrix)
	if err != nil {
		return err
	}
	if err := checkMatrixSize(dims); err != nil {
		return err
	}
	var results []cellResult
	worst := ExitOK
	for _, c := range matrixCells(dims) {
		r, code := runCell(cmd, s, target, c.options(base, dims), cellFiles{reports: reports, bundle: f.bundle, label: c.label()})
		r.cell = c
		results = append(results, r)
		worst = max(worst, code)
	}
	renderGrid(cmd.OutOrStdout(), dims, results)
	if worst != ExitOK {
		return Exit(worst)
	}
	return nil
}

// cellFiles are the report and bundle files a cell writes, named after the cell.
type cellFiles struct {
	reports []reportSpec
	bundle  string
	label   string
}

func runCell(cmd *cobra.Command, s *Session, target flowi.FlowTarget, opts flowi.RunOptions, files cellFiles) (cellResult, int) {
	run, err := s.Workspace.Flows().Run(cmd.Context(), target, opts)
	if err != nil {
		return cellResult{outcome: outcomeError, why: errorLine(err)}, ExitCodeFor(cmd.Context(), err)
	}
	for range run.Events() { //nolint:revive // a cell prints nothing of its own: draining lets the run end
	}
	res := run.Wait()
	suffix := cellSuffix(files.label)
	specs := reportsFor(files.reports, suffix)
	if err := errors.Join(writeReports(specs, res), writeBundle(s, bundlePathFor(files.bundle, suffix, true), target, opts, res)); err != nil {
		return cellResult{outcome: outcomeError, why: err.Error()}, ExitSystem
	}
	return cellResult{outcome: outcomeOf(res), why: whyNotPassed(res)}, runExitCode(res)
}

// cellSuffix makes a cell's label safe to put in a file name.
func cellSuffix(label string) string {
	return strings.Trim(strings.NewReplacer(" · ", "-", "/", "-", " ", "-", "@", "-").Replace(label), "-")
}

func outcomeOf(res engine.RunResult) outcome {
	switch runExitCode(res) {
	case ExitOK:
		return outcomePassed
	case ExitFailed:
		return outcomeFailed
	case ExitCancelled:
		return outcomeStopped
	}
	return outcomeError
}

// whyNotPassed is the first thing that went wrong in a run: the failed step and its first message, or the
// run's own first error.
func whyNotPassed(res engine.RunResult) string {
	if res.Status == engine.StatusPassed {
		return ""
	}
	for _, d := range res.Diags {
		if d.Severity == diag.SeverityError {
			msg, _ := diag.English().Message(d)
			return string(d.Code) + " " + msg
		}
	}
	return "the run " + string(res.Status)
}

// errorLine is an error as one line, with the codes of the problems it holds.
func errorLine(err error) string {
	var list *diag.ListError
	if !errors.As(err, &list) {
		return err.Error()
	}
	parts := make([]string, 0, len(list.List))
	for _, d := range list.List {
		msg, _ := diag.English().Message(d)
		parts = append(parts, string(d.Code)+" "+msg)
	}
	return strings.Join(parts, "; ")
}
