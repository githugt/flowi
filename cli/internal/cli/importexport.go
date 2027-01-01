// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

type importFlags struct {
	collection, init             string
	into                         string // a folder of the collection to put the requests and flows in
	dryRun, force, skip, partial bool
	overlays                     []string // OpenAPI Overlay documents, applied in order
}

// importKind describes one import subcommand.
type importKind struct {
	kind        flowi.ImportKind
	short, long string
	arg         string // the argument's name in usage
}

// importLongs is the long help of each import command.
func importLongs() map[flowi.ImportKind]string {
	return map[flowi.ImportKind]string{
		flowi.ImportOpenAPI: "Import an OpenAPI 3.0/3.1 document: one request per operation (path versions /v1/, /v2/\n" +
			"become request versions), bodies generated from schemas, response schemas kept as the\n" +
			"request's contract for impact analysis, and flows suggested from links.",
		flowi.ImportAsyncAPI: "Import an AsyncAPI 3.x document (2.x as far as it maps): one async request per operation, with the\n" +
			"protocol, server and channel and an example of the message it sends. A server whose protocol Flowi has no\n" +
			"client for is reported (FLW-IMPORT-001) and its operations are left out. The document is kept in descriptions/.",
		flowi.ImportProto: "Import a .proto file: one gRPC request per method of its services, with an example message\n" +
			"(an array of one message for a method that streams from the client). The file and the local files it\n" +
			"imports are copied to protos/ for the requests to compile; set {{env.grpc_server}} (or edit the server)\n" +
			"to call them.",
		flowi.ImportArazzo: "Import Arazzo 1.0/1.1 workflows as flows under flows/arazzo/. Steps call the collection's\n" +
			"requests by OpenAPI operationId, so import the OpenAPI document first. Anything without\n" +
			"a Flowi equivalent is reported (FLW-IMPORT-001) and kept as a note node.",
		flowi.ImportPostman: "Import a Postman v2.0/v2.1 collection (folders, requests, auth, bodies, saved responses as\n" +
			"examples, collection variables as an environment) or a Postman environment file.\n" +
			"Variables become {{env.x}} (or {{secret.x}} for credentials), dynamic variables become\n" +
			"generators; scripts are reported.",
		flowi.ImportBruno: "Import a Bruno collection folder: .bru requests with their folders, environments,\n" +
			"inherited headers and auth, asserts and post-response variables (as extracts).",
		flowi.ImportInsomnia: "Import an Insomnia export (JSON format 4, or the YAML collection of Insomnia 10): folders, requests, auth\n" +
			"(including OAuth 2.0 client credentials and password, digest, Hawk, OAuth 1.0 and AWS) and environments.\n" +
			"{{ _.name }} becomes {{env.name}}; template tags and scripts are reported.",
		flowi.ImportThunderClient: "Import a Thunder Client collection export (folders, requests, auth, bodies, response tests) or an\n" +
			"environment export. {{name}} becomes {{env.name}}; credentials become secret placeholders.",
		flowi.ImportHoppscotch: "Import a Hoppscotch collection export (nested folders, requests, auth and headers inherited from\n" +
			"folders) or an environment export. <<name>> becomes {{env.name}}; scripts are reported.",
		flowi.ImportOpenRPC: "Import an OpenRPC document (the description of a JSON-RPC 2.0 service): one request for each method, which POSTs\n" +
			"the JSON-RPC envelope with example parameters, and the method's examples as pinned responses. The document's\n" +
			"first server becomes the openrpc environment's base_url.",
		flowi.ImportHAR: "Import an HTTP Archive saved from a browser: one request per endpoint (ids in paths become\n" +
			"{{id}}), a 2xx JSON response as each request's example, and a flow replaying the\n" +
			"recording in order. Static resources are left out.",
		flowi.ImportHTTP: "Import a .http or .rest file (VS Code REST Client, JetBrains HTTP Client): one request per ### block,\n" +
			"file variables (@name = value) as an environment, credentials as secret placeholders. Response\n" +
			"handlers and scripts are reported (FLW-IMPORT-001) and left out.",
		flowi.ImportCurl: "Import curl commands (bash or Windows cmd quoting, as \"Copy as cURL\" writes them), one\n" +
			"request per command. Use - to read them from standard input.",
		flowi.ImportMermaid: "Import a Mermaid flowchart as a flow under flows/mermaid/. Labels follow Flowi's\n" +
			"conventions (req: auth/login@2, delay: 2s, extract: token=$.data.token, set: x=1,\n" +
			"assert: …, log: …, note: …); what does not resolve becomes a placeholder note.",
	}
}

// importKinds are the import commands, one per kind in the library's table, in its order.
func importKinds() []importKind {
	longs := importLongs()
	var out []importKind
	for _, k := range flowi.ImportKinds() {
		arg := "<file>"
		switch k.Source {
		case flowi.SourceFolder:
			arg = "<folder>"
		case flowi.SourceFileOrPaste:
			arg = "<file|->"
		}
		out = append(out, importKind{kind: k.Kind, short: k.Short, long: longs[k.Kind], arg: arg})
	}
	return out
}

func newImportCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "import",
		Short: "Import requests and flows from OpenAPI, AsyncAPI, .proto, Arazzo, Postman, Bruno, Insomnia, Thunder Client, Hoppscotch, HAR, .http, curl, Mermaid or a gRPC server's reflection",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	for _, k := range importKinds() {
		cmd.AddCommand(newImportKindCommand(i, k))
	}
	cmd.AddCommand(newImportGRPCCommand(i))
	return cmd
}

func newImportKindCommand(i do.Injector, k importKind) *cobra.Command {
	var f importFlags
	cmd := &cobra.Command{
		Use:   string(k.kind) + " " + k.arg,
		Short: k.short,
		Long: k.long + "\n\nExisting files are never overwritten unless --force; --skip-existing adds only new\n" +
			"files. --dry-run lists the files without writing them. When items cannot be imported,\n" +
			"nothing is written unless --partial; the command then exits 1.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runImport(cmd, i, k.kind, args[0], f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to import into (default: the only one mounted)")
	fl.StringVar(&f.init, "init", "", "create a new collection in this directory and import into it")
	fl.StringVar(&f.into, "into", "", "put the requests and flows in this folder of the collection (\"demo/websocket\"; made when it is not there)")
	fl.BoolVar(&f.dryRun, "dry-run", false, "list the files without writing them")
	fl.BoolVar(&f.force, "force", false, "overwrite files that already exist")
	fl.BoolVar(&f.skip, "skip-existing", false, "write only files that do not exist yet")
	fl.BoolVar(&f.partial, "partial", false, "import what can be imported when some items cannot")
	if k.kind == flowi.ImportOpenAPI || k.kind == flowi.ImportAsyncAPI || k.kind == flowi.ImportArazzo {
		fl.StringArrayVar(&f.overlays, "overlay", nil, "an OpenAPI Overlay file (or URL) applied to the document before import; repeat for several, applied in order")
	}
	return cmd
}

func (f importFlags) check() error {
	switch {
	case f.init != "" && f.collection != "":
		return &UsageError{Err: fmt.Errorf("--init and --collection cannot be used together")}
	case f.force && f.skip:
		return &UsageError{Err: fmt.Errorf("--force and --skip-existing cannot be used together")}
	}
	return nil
}

func runImport(cmd *cobra.Command, i do.Injector, kind flowi.ImportKind, arg string, f importFlags) error {
	if err := f.check(); err != nil {
		return err
	}
	env := do.MustInvoke[Env](i)
	src, err := importSource(cmd, kind, arg, env.Cwd)
	if err != nil {
		return err
	}
	if src.Overlays, err = readOverlays(cmd, f.overlays, env.Cwd); err != nil {
		return err
	}
	src.Into = f.into
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	f.init = initDir(f.init, env.Cwd)
	plan, err := previewImport(cmd, s.Workspace, src, f, env.Cwd)
	if err != nil {
		return err
	}
	skipped, err := reportImport(cmd, i, plan)
	if err != nil {
		return err
	}
	return finishImport(cmd, s.Workspace, plan, f, skipped, do.MustInvoke[*GlobalOptions](i).Output)
}

// importSource reads the argument: a file, an http(s) URL, standard input (-),
// or for Bruno a folder.
func importSource(cmd *cobra.Command, kind flowi.ImportKind, arg, cwd string) (flowi.ImportSource, error) {
	src := flowi.ImportSource{Kind: kind, Name: arg}
	var err error
	switch {
	case kind == flowi.ImportBruno:
		src.Dir = absPath(cwd, arg)
	case arg == "-":
		src.Name = "stdin"
		src.Data, err = io.ReadAll(cmd.InOrStdin())
	case flowi.IsImportURL(arg):
		var name string
		src.Data, name, err = flowi.FetchImportSource(cmd.Context(), arg)
		src.Name = name
	default:
		path := absPath(cwd, arg)
		src.Data, err = os.ReadFile(path)
		src.RefDir = filepath.Dir(path) // a local file may refer to files beside it
	}
	if err != nil {
		err = fmt.Errorf("reading %s: %w", shownRef(arg), err)
		if errors.Is(err, fs.ErrNotExist) && !flowi.IsImportURL(arg) {
			return src, &UsageError{Err: err} // the person named a file that is not there
		}
		return src, err
	}
	return src, nil
}

// shownRef is a file or an address as an error can name it: a password in an address is hidden.
func shownRef(ref string) string {
	if !flowi.IsImportURL(ref) {
		return ref
	}
	u, err := url.Parse(ref)
	if err != nil {
		return "the address"
	}
	return u.Redacted()
}

// readOverlays reads the --overlay files (or URLs).
func readOverlays(cmd *cobra.Command, refs []string, cwd string) ([][]byte, error) {
	var out [][]byte
	for _, ref := range refs {
		var data []byte
		var err error
		if flowi.IsImportURL(ref) {
			data, _, err = flowi.FetchImportSource(cmd.Context(), ref)
		} else {
			data, err = os.ReadFile(absPath(cwd, ref))
		}
		if err != nil {
			err = fmt.Errorf("reading the overlay %s: %w", shownRef(ref), err)
			if errors.Is(err, fs.ErrNotExist) && !flowi.IsImportURL(ref) {
				return nil, &UsageError{Err: err}
			}
			return nil, err
		}
		out = append(out, data)
	}
	return out, nil
}

func initDir(dir, cwd string) string {
	if dir == "" {
		return ""
	}
	return absPath(cwd, dir)
}

// reportImport prints the per-item report (or, for OpenAPI and Arazzo,
// the diagnostics) and returns how many items were skipped.
func reportImport(cmd *cobra.Command, i do.Injector, plan flowi.ImportPlan) (int, error) {
	g, env := do.MustInvoke[*GlobalOptions](i), do.MustInvoke[Env](i)
	if len(plan.Items) == 0 {
		return 0, PrintDiagnostics(cmd.ErrOrStderr(), g.Output, env.Cwd, plan.Diags)
	}
	out := cmd.OutOrStdout()
	if g.Output == OutputJSON {
		out = cmd.ErrOrStderr() // stdout carries only the JSON plan
	}
	return skippedItems(plan), writeImportReport(out, env.Cwd, plan.Items)
}

func skippedItems(plan flowi.ImportPlan) int {
	n := 0
	for _, it := range plan.Items {
		if it.Skipped {
			n++
		}
	}
	return n
}

// finishImport writes the plan (unless a dry run, or items were skipped
// without --partial) and decides the exit status.
func finishImport(cmd *cobra.Command, w *flowi.Workspace, plan flowi.ImportPlan, f importFlags, skipped int, output string) error {
	if f.dryRun {
		if err := writePlan(cmd.OutOrStdout(), output, plan); err != nil {
			return err
		}
		return exitIfSkipped(skipped)
	}
	if skipped > 0 && !f.partial {
		cmd.PrintErrf("%s skipped; nothing was written (use --partial to import the rest)\n", plural(skipped, "item"))
		return Exit(ExitFailed)
	}
	report, err := w.Imports().ApplyReport(plan, flowi.ApplyOptions{Overwrite: f.force, SkipExisting: f.skip})
	if err != nil {
		return err
	}
	cmd.Printf("Imported %s into %s\n", plural(len(report.Written)+len(report.Replaced)+len(report.Unchanged), "file"), importedInto(w, plan.Collection))
	if len(report.Kept) > 0 {
		cmd.Printf("Left %s as they are, because they already exist (--force overwrites them):\n", plural(len(report.Kept), "file"))
		for _, k := range report.Kept {
			cmd.Printf("  = %s\n", k.Rel)
		}
	}
	return exitIfSkipped(skipped)
}

func exitIfSkipped(skipped int) error {
	if skipped > 0 {
		return Exit(ExitFailed)
	}
	return nil
}

// previewImport plans the import into the collection named, or for
// --init into a new one. --init plans first, so a document that cannot
// be imported leaves no empty collection behind.
func previewImport(cmd *cobra.Command, w *flowi.Workspace, src flowi.ImportSource, f importFlags, cwd string) (flowi.ImportPlan, error) {
	if f.init == "" {
		collection, err := w.Collections().Find(f.collection)
		if err != nil {
			return flowi.ImportPlan{}, err
		}
		return w.Imports().Preview(src, collection)
	}
	plan, err := w.Imports().PreviewNew(src, f.init)
	if err != nil || f.dryRun || skippedItems(plan) > 0 && !f.partial {
		return plan, err // nothing will be written: create nothing either
	}
	m, err := w.Collections().Init(f.init, collectionNameFor(f.init), true)
	if err != nil {
		return flowi.ImportPlan{}, err
	}
	cmd.Printf("Created collection %s (%s) at %s\n", m.Name, m.ID, displayPath(cwd, f.init))
	return w.Imports().Preview(src, m.ID)
}

func writePlan(out io.Writer, output string, p flowi.ImportPlan) error {
	if output == OutputJSON {
		data, err := json.MarshalIndent(p.Files, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding import plan: %w", err)
		}
		_, err = fmt.Fprintln(out, string(data))
		return err
	}
	requests, flows, files, removed := 0, 0, 0, 0
	for _, f := range p.Files {
		mark, note := "+", ""
		switch {
		case f.Remove:
			mark, note = "-", " (removed)"
			removed++
		case f.Exists:
			mark, note = "~", " (exists)"
		}
		if _, err := fmt.Fprintf(out, "  %s %s%s\n", mark, f.Rel, note); err != nil {
			return err
		}
		if !f.Remove { // a file that is removed is not one the import writes
			files++
			requests += boolInt(strings.HasSuffix(f.Rel, ".req.yaml"))
			flows += boolInt(strings.HasSuffix(f.Rel, ".arazzo.yaml"))
		}
	}
	gone := ""
	if removed > 0 {
		gone = ", " + plural(removed, "file") + " removed"
	}
	_, err := fmt.Fprintf(out, "%s, %s, %s%s (dry run: nothing written)\n",
		plural(requests, "request"), plural(flows, "flow"), plural(files, "file"), gone)
	return err
}

func newExportCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "export",
		Short: "Export flows to other formats",
		Args:  cobra.NoArgs,
		RunE:  func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	var collection, outFile string
	arazzoCmd := &cobra.Command{
		Use:   "arazzo <flow>",
		Short: "Export a flow, and the subflows it calls, as an Arazzo 1.0.1 document",
		Long: "Write a flow as an Arazzo workflow. Request nodes become steps calling their OpenAPI\n" +
			"operation; asserts and extracts right after a request become its success criteria and\n" +
			"outputs. Nodes and values without an Arazzo equivalent are reported (FLW-EXPORT-001/002)\n" +
			"and listed in x-flowi-skipped.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runExportArazzo(cmd, i, args[0], collection, outFile)
		},
	}
	arazzoCmd.Flags().StringVar(&collection, "collection", "", "collection (name or id) to look in")
	arazzoCmd.Flags().StringVarP(&outFile, "out", "o", "", "write to this file instead of standard output")
	cmd.AddCommand(arazzoCmd, newExportMermaidCommand(i), newExportK6Command(i), newExportDocsCommand(i),
		newExportDescriptionCommand(i, "openapi", "OpenAPI", flowi.ExportGenerated,
			"Write the collection's requests as an OpenAPI description, one operation per request, as Flowi\n"+
				"keeps it in the collection (requests.openapi.yaml)"),
		newExportDescriptionCommand(i, "asyncapi", "AsyncAPI", flowi.ExportGeneratedAsync,
			"Write the collection's message requests as an AsyncAPI description, as Flowi keeps it in the\n"+
				"collection (requests.asyncapi.yaml); a collection without message requests has none"))
	return cmd
}

func newExportMermaidCommand(i do.Injector) *cobra.Command {
	var collection, outFile string
	cmd := &cobra.Command{
		Use:   "mermaid <flow>",
		Short: "Export a flow as a Mermaid flowchart",
		Long: "Write a flow as a Mermaid flowchart. Nodes are labelled with Flowi's conventions\n" +
			"(req: auth/login@2, delay: 2s, …), so `flowi import mermaid` reads them back;\n" +
			"containers are drawn as subgraphs.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			target, err := s.Workspace.Flows().Find(args[0], collection)
			if err != nil {
				return err
			}
			out, err := s.Workspace.Exports().Mermaid(target)
			if err != nil {
				return err
			}
			return writeExport(cmd, do.MustInvoke[Env](i).Cwd, outFile, []byte(out))
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "collection (name or id) to look in")
	cmd.Flags().StringVarP(&outFile, "out", "o", "", "write to this file instead of standard output")
	return cmd
}

func newExportDescriptionCommand(i do.Injector, use, title, item, long string) *cobra.Command {
	var collection, outFile string
	cmd := &cobra.Command{
		Use:   use,
		Short: "Export a collection's requests as an " + title + " description",
		Long:  long + ".\nWrites to standard output, or to the file given with -o.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			id, err := s.Workspace.Collections().Find(collection)
			if err != nil {
				return err
			}
			// The description is derived and kept on disk; bring it up to date with the requests as they are now.
			if err := s.Workspace.Collections().RegenerateDescription(id); err != nil {
				return err
			}
			data, err := s.Workspace.Exports().Description(id, item)
			if err != nil {
				if errors.Is(err, flowi.ErrNoExport) || errors.Is(err, fs.ErrNotExist) {
					return &UsageError{Err: fmt.Errorf("this collection has no %s description to export (it has no requests of that kind)", title)}
				}
				return err
			}
			return writeExport(cmd, do.MustInvoke[Env](i).Cwd, outFile, data)
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "collection (name or id) to export (default: the only one)")
	cmd.Flags().StringVarP(&outFile, "out", "o", "", "write to this file instead of standard output")
	return cmd
}

// writeExport writes data to standard output, or to outFile.
func writeExport(cmd *cobra.Command, cwd, outFile string, data []byte) error {
	if outFile == "" {
		_, err := cmd.OutOrStdout().Write(data)
		return err
	}
	if err := os.WriteFile(absPath(cwd, outFile), data, 0o644); err != nil { //nolint:gosec // an export the user asked for, readable like their other files
		return fmt.Errorf("writing %s: %w", outFile, err)
	}
	return nil
}

func runExportArazzo(cmd *cobra.Command, i do.Injector, ref, collection, outFile string) error {
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	target, err := s.Workspace.Flows().Find(ref, collection)
	if err != nil {
		return err
	}
	data, diags, err := s.Workspace.Exports().Arazzo(target)
	if err != nil {
		return err
	}
	env := do.MustInvoke[Env](i)
	if err := PrintDiagnostics(cmd.ErrOrStderr(), do.MustInvoke[*GlobalOptions](i).Output, env.Cwd, diags); err != nil {
		return err
	}
	return writeExport(cmd, env.Cwd, outFile, data)
}

func importedInto(w *flowi.Workspace, id model.ID) string {
	for _, c := range w.Collections().List() {
		if c.Manifest.ID == id {
			return c.Manifest.Name
		}
	}
	return string(id)
}

func absPath(cwd, p string) string {
	if filepath.IsAbs(p) || cwd == "" {
		return p
	}
	return filepath.Join(cwd, p)
}

func plural(n int, noun string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", noun)
	}
	return fmt.Sprintf("%d %ss", n, noun)
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
