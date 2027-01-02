// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
	"github.com/githugt/flowi/lib/internal/mdhtml"
	"github.com/githugt/flowi/lib/internal/notebook"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// A notebook is a Markdown page in the collection's notebooks/ folder, with live blocks in it: a runbook, an onboarding
// guide, a "how do I call this" page. See package notebook for the format. Opening or reading one runs nothing; Run
// runs its blocks, and writes what they said under them only when it is asked to.

// notebooksDir is where a collection keeps its notebooks.
const notebooksDir = "notebooks"

// Errors of Notebooks.
var (
	ErrNotebookName   = errors.New("a notebook is named with letters, digits, dots, dashes, underscores and spaces, and may sit in folders written folder/name")
	ErrNoNotebook     = errors.New("this collection has no such notebook")
	ErrNotebookExists = errors.New("this collection already has a notebook of that name")
)

// Notebooks groups the methods of Workspace that deal with a collection's notebooks.
//
// Locks: w.mu to read the snapshot; a run holds nothing while it sends.
type Notebooks struct{ w *Workspace }

// Notebooks returns the Notebooks facade of the workspace.
func (w *Workspace) Notebooks() Notebooks { return Notebooks{w} }

// NotebookInfo is one notebook in a list.
type NotebookInfo struct {
	Name     string // the file name without .md
	Rel      string // slash-separated, relative to the collection root
	Title    string // the page's first heading, "" when it has none
	Blocks   int
	Problems int // blocks that cannot run
}

// NotebookBlock is one live block of a notebook.
type NotebookBlock struct {
	Index int
	// Number is what the block is shown with: one more than the block above, unless it says number: (StartsAt).
	Number   int
	StartsAt int // what the block writes as number:, 0 for none
	Line     int // of its opening fence, from 1
	Name     string
	Kind     string // request or flow
	Target   string // the path it runs
	Problem  string // why it cannot run, "" when it can
	Env      string
	Version  string
	// Values are the request's with or the flow's inputs, as written.
	Values map[string]string
	Expect string
	Assert []string
}

// NotebookPart is one stretch of a page: text, or a block with the result a run saved under it.
type NotebookPart struct {
	Text  string // the text; "" for a block
	Block int    // the index of the block; -1 for text
	Saved string // the result saved under the block, as Markdown
}

// NotebookPage is a notebook read.
type NotebookPage struct {
	Name   string
	Text   string
	Blocks []NotebookBlock
	// Parts are the page in order, text and blocks, for a screen that draws each as it likes.
	Parts []NotebookPart
}

// NotebookRunOptions configure Notebooks.Run.
type NotebookRunOptions struct {
	Env string // the environment every block runs in, unless the block names its own; "" uses the default
	// Only runs just these blocks (by index). nil runs them all. A block that uses a value of one that was not run is a
	// problem of its own, named: it never goes out with a hole in it.
	Only []int
	// Write puts the results under their blocks in the notebook's file. Without it nothing is written and the run
	// only returns the page.
	Write bool
	// Stop ends the run at the first block that did not pass.
	Stop bool
	// ReadOnly makes the run leave no trace in the collection: sends keep no response and learn no schema, and flows
	// learn none either. The tool server sets it when it may not write.
	ReadOnly bool
	// Trigger, when set, names who started the run ("app", "schedule:<name>", "trigger:<token>"): Run then keeps a record
	// of how it ended, which Runs lists. RunIn, which runs a draft, records nothing.
	Trigger string
}

// NotebookBlockResult is what one block said.
type NotebookBlockResult struct {
	Index    int
	Status   string // passed, failed, error or skipped
	Summary  string
	HTTP     int // the status of the response, for a request
	Duration time.Duration
	Problem  string // why a block that could not run did not
	// What the page shows under the block, so a screen can show it without reading the page back.
	Lines  []string
	Body   string // the response body, as the page shows it: redacted and clipped
	Lang   string // json or text
	Values map[string]string
	Checks []NotebookCheck // the request's checks and the block's own
	Steps  []NotebookCheck // a flow's steps
}

// NotebookCheck is a check of a request or a step of a flow, with its verdict.
type NotebookCheck struct {
	Name   string
	Status string // passed, failed, error, skipped
	Note   string
}

func notebookChecks(in []notebook.Check) []NotebookCheck {
	var out []NotebookCheck
	for _, c := range in {
		out = append(out, NotebookCheck{Name: c.Name, Status: c.Status, Note: c.Note})
	}
	return out
}

// NotebookRun is the outcome of running a notebook.
type NotebookRun struct {
	Name    string
	Page    string // the notebook with the results of this run under their blocks
	Results []NotebookBlockResult
	Passed  int
	Failed  int // failed, error or could not run
	Written bool
}

var notebookName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]*$`)

// validNotebookName reports whether name is a notebook's name: one or more parts separated by "/", the last the page and
// the ones before it its folders, as flows are kept. Each part is letters, digits, dots, dashes, underscores and spaces.
func validNotebookName(name string) bool {
	for _, part := range strings.Split(name, "/") {
		if !notebookName.MatchString(part) || strings.Contains(part, "..") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
	}
	return true
}

// notebookFile is the file of the notebook called name, or ErrNotebookName.
func (w *Workspace) notebookFile(collection model.ID, name string) (string, error) {
	if !validNotebookName(name) {
		return "", fmt.Errorf("%q: %w", name, ErrNotebookName)
	}
	root, err := w.collectionRoot(collection)
	if err != nil {
		return "", err
	}
	return filepath.Join(root, notebooksDir, filepath.FromSlash(name)+".md"), nil
}

// List lists the collection's notebooks by name, those in folders included (a folder's notebook is "folder/name").
func (fa Notebooks) List(collection model.ID) ([]NotebookInfo, error) {
	w := fa.w

	root, err := w.collectionRoot(collection)
	if err != nil {
		return nil, err
	}
	base := filepath.Join(root, notebooksDir)
	if _, err := os.Stat(base); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	// The walk is scoped to the notebooks folder, so a link inside it cannot lead it out.
	dir, err := os.OpenRoot(base)
	if err != nil {
		return nil, fmt.Errorf("reading the notebooks: %w", err)
	}
	defer dir.Close()
	files := dir.FS()
	var out []NotebookInfo
	err = fs.WalkDir(files, ".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			if file == "." {
				return err
			}
			return nil // a folder or file that cannot be read has no notebooks to show
		}
		if d.IsDir() {
			return nil
		}
		name, ok := strings.CutSuffix(file, ".md")
		if !ok || !validNotebookName(name) {
			return nil
		}
		data, err := fs.ReadFile(files, file)
		if err != nil {
			return nil
		}
		info := NotebookInfo{Name: name, Rel: notebooksDir + "/" + name + ".md"}
		if m := pageTitle.FindStringSubmatch(string(data)); m != nil {
			info.Title = m[1]
		}
		for _, b := range notebook.Parse(string(data)).Blocks() {
			info.Blocks++
			if b.Problem != "" {
				info.Problems++
			}
		}
		out = append(out, info)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reading the notebooks: %w", err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// pageTitle is a page's first-level heading, which is what the page is called on screen.
var pageTitle = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)

// Read reads a notebook. It runs nothing.
func (fa Notebooks) Read(collection model.ID, name string) (NotebookPage, error) {
	w := fa.w

	file, err := w.notebookFile(collection, name)
	if err != nil {
		return NotebookPage{}, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return NotebookPage{}, fmt.Errorf("%q: %w", name, ErrNoNotebook)
	}
	if err != nil {
		return NotebookPage{}, fmt.Errorf("reading %s: %w", file, err)
	}
	return pageOf(name, string(data)), nil
}

// pageOf is the page text makes: its parts, in order, and its blocks. Nothing is read from disk or run.
func pageOf(name, text string) NotebookPage {
	page := NotebookPage{Name: name, Text: text}
	nb := notebook.Parse(text)
	for _, sg := range nb.Segments() {
		page.Parts = append(page.Parts, NotebookPart{Text: sg.Text, Block: sg.Block, Saved: sg.Saved})
	}
	number := 0
	for _, b := range nb.Blocks() {
		values := b.With
		if b.Flow != "" {
			values = b.Inputs
		}
		number++
		if b.Number > 0 {
			number = b.Number
		}
		page.Blocks = append(page.Blocks, NotebookBlock{Index: b.Index, Number: number, StartsAt: b.Number, Line: b.Line, Name: b.Name, Kind: b.Kind(), Target: b.Target(), Problem: b.Problem,
			Env: b.Env, Version: b.Version, Values: values, Expect: b.Expect, Assert: b.Assert})
	}
	return page
}

// Move renames a notebook to the name to, which may put it in another folder (folder/name); the folders it needs are made
// and the ones it leaves empty are removed. A name that is taken is ErrNotebookExists, one that is not there ErrNoNotebook.
//
// Before: a notebook could be made and edited but not renamed, moved between folders or copied.
func (fa Notebooks) Move(collection model.ID, from, to string) error {
	w := fa.w

	src, err := w.notebookFile(collection, from)
	if err != nil {
		return err
	}
	dst, err := w.notebookFile(collection, to)
	if err != nil {
		return err
	}
	have, err := os.Stat(src)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("%q: %w", from, ErrNoNotebook)
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", src, err)
	}
	if there, err := os.Stat(dst); err == nil && !os.SameFile(have, there) {
		return fmt.Errorf("%q: %w", to, ErrNotebookExists)
	}
	for _, end := range []string{src, dst} {
		if err := rootpath.Removable(end); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return fmt.Errorf("making the folder for %s: %w", to, err)
	}
	if err := w.renameNotebook(collection, from, to, src, dst); err != nil {
		return err
	}
	w.moveNotebookRuns(collection, from, to)
	pruneEmptyFolders(filepath.Dir(src), w, collection)
	return nil
}

// renameNotebook renames the file and points the schedules that run it at the new name. When they cannot be saved the
// file goes back, so that no schedule is left naming a notebook that is not there.
func (w *Workspace) renameNotebook(collection model.ID, from, to, src, dst string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	next := w.model
	next.Schedules = slices.Clone(w.model.Schedules)
	changed := false
	for i, s := range next.Schedules {
		if s.Notebook != from {
			continue
		}
		// Asked before the rename: a schedule of another collection's notebook of this name keeps it.
		if id, err := w.findNotebook(s.Notebook, s.Collection); err == nil && id == collection {
			next.Schedules[i].Notebook, changed = to, true
		}
	}
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("moving %s to %s: %w", from, to, err)
	}
	if !changed {
		return nil
	}
	if err := w.saveModel(next); err != nil {
		return errors.Join(fmt.Errorf("pointing the schedules at %s: %w", to, err), os.Rename(dst, src))
	}
	return nil
}

// pruneEmptyFolders removes dir and the folders above it that are empty, up to (not including) the notebooks folder.
func pruneEmptyFolders(dir string, w *Workspace, collection model.ID) {
	root, err := w.collectionRoot(collection)
	if err != nil {
		return
	}
	top := filepath.Join(root, notebooksDir)
	for dir != top && strings.HasPrefix(dir, top+string(filepath.Separator)) {
		if rootpath.Removable(dir) != nil || os.Remove(dir) != nil { // not empty (or not ours to remove): the folders above are not empty either
			return
		}
		dir = filepath.Dir(dir)
	}
}

// Duplicate copies a notebook next to the original as name-copy (name-copy-2 …, the first that is free) and returns the new
// name. The copy has the results the original had saved.
func (fa Notebooks) Duplicate(collection model.ID, name string) (string, error) {
	page, err := fa.Read(collection, name)
	if err != nil {
		return "", err
	}
	for n := 1; ; n++ {
		copied := name + "-copy"
		if n > 1 {
			copied = fmt.Sprintf("%s-copy-%d", name, n)
		}
		err := fa.Save(collection, copied, page.Text, true)
		if errors.Is(err, ErrNotebookExists) {
			continue
		}
		if err != nil {
			return "", err
		}
		return copied, nil
	}
}

// Save writes the text of a notebook, making it when it is not there and ErrNotebookExists when create is true and
// it is.
func (fa Notebooks) Save(collection model.ID, name, text string, create bool) error {
	w := fa.w

	file, err := w.notebookFile(collection, name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(file); err == nil && create {
		return fmt.Errorf("%q: %w", name, ErrNotebookExists)
	}
	return store.Apply([]store.FileChange{{File: file, New: []byte(text)}})
}

// Run runs the blocks of a notebook in order. A block that names a request or flow the collection lacks, or that uses
// a value an earlier block did not leave, is an error of its own; the blocks after it still run unless Stop is set.
func (fa Notebooks) Run(ctx context.Context, collection model.ID, name string, o NotebookRunOptions) (NotebookRun, error) {
	w := fa.w

	file, err := w.notebookFile(collection, name)
	if err != nil {
		return NotebookRun{}, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return NotebookRun{}, fmt.Errorf("%q: %w", name, ErrNoNotebook)
	}
	if err != nil {
		return NotebookRun{}, fmt.Errorf("reading %s: %w", file, err)
	}
	started := time.Now()
	run, err := fa.RunIn(ctx, collection, name, string(data), o)
	if err != nil {
		return run, err
	}
	if o.Trigger != "" {
		w.recordNotebookRun(ctx, collection, run, o, started)
	}
	if o.Write {
		if err := store.Apply([]store.FileChange{{File: file, New: []byte(run.Page)}}); err != nil {
			return run, err
		}
		run.Written = true
	}
	return run, nil
}

// RunIn runs the blocks of the notebook text as it is given, which may be a draft that is not saved. It writes nothing:
// Page is the text with the results under their blocks, for the caller to keep or not.
func (fa Notebooks) RunIn(ctx context.Context, collection model.ID, name, text string, o NotebookRunOptions) (NotebookRun, error) {
	w := fa.w

	nb := notebook.Parse(text)
	run := NotebookRun{Name: name}
	rendered := map[int]notebook.Result{}
	done := map[string]notebook.Lookup{}
	for _, b := range nb.Blocks() {
		if o.Only != nil && !slices.Contains(o.Only, b.Index) {
			continue
		}
		if ctx.Err() != nil {
			break
		}
		res, br, lookup := w.runNotebookBlock(ctx, collection, b, o, done)
		rendered[b.Index] = res
		br.Lines, br.Body, br.Lang, br.Values, br.Checks, br.Steps = res.Lines, res.Code, res.Lang, res.Values, notebookChecks(res.Checks), notebookChecks(res.Steps)
		run.Results = append(run.Results, br)
		if b.Name != "" && b.Problem == "" {
			done[b.Name] = lookup
		}
		if br.Status == string(engine.StatusPassed) {
			run.Passed++
		} else {
			run.Failed++
			if o.Stop {
				break
			}
		}
	}
	run.Page = nb.Render(rendered)
	return run, nil
}

// failedBlock is the result of a block that did not run, and what it says under the block.
func failedBlock(b notebook.Block, why string) (notebook.Result, NotebookBlockResult, notebook.Lookup) {
	return notebook.Result{Status: "error", Summary: why},
		NotebookBlockResult{Index: b.Index, Status: string(engine.StatusError), Summary: why, Problem: why}, notebook.Lookup{}
}

func (w *Workspace) runNotebookBlock(ctx context.Context, collection model.ID, b notebook.Block, o NotebookRunOptions, done map[string]notebook.Lookup) (notebook.Result, NotebookBlockResult, notebook.Lookup) {
	if b.Problem != "" {
		return failedBlock(b, b.Problem)
	}
	env := b.Env
	if env == "" {
		env = o.Env
	}
	values := b.With
	if b.Flow != "" {
		values = b.Inputs
	}
	resolved := make(map[string]string, len(values))
	for k, v := range values {
		r, err := notebook.Resolve(v, done)
		if err != nil {
			return failedBlock(b, err.Error())
		}
		resolved[k] = r
	}
	if b.Flow != "" {
		return w.runNotebookFlow(ctx, collection, b, env, resolved, o.ReadOnly)
	}
	return w.runNotebookRequest(ctx, collection, b, env, resolved, o.ReadOnly)
}

func (w *Workspace) runNotebookRequest(ctx context.Context, collection model.ID, b notebook.Block, env string, with map[string]string, readOnly bool) (notebook.Result, NotebookBlockResult, notebook.Lookup) {
	target, err := w.Requests().Find(b.Request, string(collection))
	if err != nil {
		return failedBlock(b, errText(err))
	}
	opts := SendOptions{Env: env, Version: b.Version, With: with, Expect: b.Expect, Assert: b.Assert}
	if readOnly {
		opts.Save = "none" // Before: a read-only tool server still learned schemas and kept responses through a notebook
	}
	send, err := w.startSend(ctx, target, opts, !readOnly)
	if err != nil {
		return failedBlock(b, errText(err))
	}
	for range send.Events() { // read to the end: a full buffer would stop the send
	}
	res := send.Wait()
	out := notebook.Result{Status: string(res.Status)}
	br := NotebookBlockResult{Index: b.Index, Status: string(res.Status)}
	var lookup notebook.Lookup
	if rec := res.Record; rec != nil {
		br.HTTP, br.Duration = rec.Status, rec.Timings.Total
		out.Summary = fmt.Sprintf("%s · %s (version %s)", requestLine(*rec, br.Duration), b.Request, rec.Version)
		out.Code, out.Lang = bodyText(*rec)
		out.Values = valueStrings(rec.Outputs)
		lookup = notebook.Lookup{Status: rec.Status, Outputs: rec.Outputs, Body: rec.Body.Parsed()}
	} else {
		out.Summary = "nothing was sent · " + b.Request
	}
	for _, c := range res.Checks {
		out.Checks = append(out.Checks, notebook.Check{Name: c.Line, Status: c.Verdict, Note: c.Note})
	}
	if res.Diags.HasErrors() {
		out.Lines = append(out.Lines, errText(res.Diags.Err()))
	}
	br.Summary = out.Summary
	return out, br, lookup
}

func (w *Workspace) runNotebookFlow(ctx context.Context, collection model.ID, b notebook.Block, env string, inputs map[string]string, readOnly bool) (notebook.Result, NotebookBlockResult, notebook.Lookup) {
	target, err := w.Flows().Find(b.Flow, string(collection))
	if err != nil {
		return failedBlock(b, errText(err))
	}
	run, err := w.Flows().Run(ctx, target, RunOptions{Env: env, Inputs: inputs, Trigger: "notebook", PreferVersion: b.Version, SkipSchemas: readOnly})
	if err != nil {
		return failedBlock(b, errText(err))
	}
	for range run.Events() {
	}
	res := run.Wait()
	rep := res.Report
	out := notebook.Result{Status: string(res.Status), Summary: fmt.Sprintf("flow %s · %s in %s", res.Status, b.Flow, rep.Duration.Round(time.Millisecond))}
	br := NotebookBlockResult{Index: b.Index, Status: string(res.Status), Summary: out.Summary, Duration: rep.Duration}
	outputs := map[string]any{}
	for _, v := range rep.Outputs {
		outputs[v.Name] = v.Value
	}
	out.Values = valueStrings(outputs)
	for _, n := range rep.Nodes {
		label := n.Name
		if label == "" {
			label = n.ID
		}
		out.Steps = append(out.Steps, notebook.Check{Name: label, Status: n.Status, Note: n.Reason})
	}
	if res.Diags.HasErrors() {
		out.Lines = append(out.Lines, errText(res.Diags.Err()))
	}
	return out, br, notebook.Lookup{Outputs: outputs}
}

// requestLine says what a block's request did. A query or a message has no status code, so none is shown.
func requestLine(rec engine.Record, d time.Duration) string {
	line := fmt.Sprintf("%s in %s", rec.Request.Method, d.Round(time.Millisecond))
	if rec.Status == 0 {
		return line
	}
	return fmt.Sprintf("%d %s", rec.Status, line)
}

// maxNotebookBody bounds the body a result keeps: a runbook is not the place to keep a download.
const maxNotebookBody = 4 << 10

// bodyText is the response body for a result, pretty when it is JSON, and its language.
func bodyText(rec engine.Record) (text, lang string) {
	if rec.HasMessages() {
		return "", ""
	}
	if v := rec.Body.Parsed(); v != nil {
		clean, _ := importers.RedactJSON(v) // a notebook is a file in the collection: no credential goes into it
		if data, err := json.MarshalIndent(clean, "", "  "); err == nil {
			return clip(string(data)), "json"
		}
	}
	if rec.Body.Text != "" {
		return clip(redactFormText(rec.Body.Text, rec.Body.ContentType)), "text"
	}
	if rec.Body.Size > 0 {
		return fmt.Sprintf("(%d bytes, not shown)", rec.Body.Size), "text"
	}
	return "", ""
}

func clip(s string) string {
	if len(s) <= maxNotebookBody {
		return s
	}
	cut := maxNotebookBody
	for cut > 0 && s[cut]&0xC0 == 0x80 { // not in the middle of a character
		cut--
	}
	return s[:cut] + fmt.Sprintf("\n… %d more bytes", len(s)-cut)
}

// redactFormText replaces the value of every credential-named field of a form-encoded body; other text is as it is.
func redactFormText(text, contentType string) string {
	if !strings.Contains(contentType, "x-www-form-urlencoded") {
		return text
	}
	parts := strings.Split(text, "&")
	for i, p := range parts {
		name, value, has := strings.Cut(p, "=")
		decoded, err := url.QueryUnescape(name)
		if err != nil {
			decoded = name
		}
		if has && value != "" && credname.Sensitive(decoded) {
			parts[i] = name + "=" + importers.Redacted
		}
	}
	return strings.Join(parts, "&")
}

// valueStrings is what a block extracted or a flow output, as text for the page: a credential-named one is not shown.
func valueStrings(m map[string]any) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		if credname.Sensitive(k) {
			out[k] = importers.Redacted
			continue
		}
		s := fmt.Sprint(v)
		if len(s) > 200 {
			cut := 200
			for cut > 0 && !utf8.RuneStart(s[cut]) { // not in the middle of a character
				cut--
			}
			s = s[:cut] + "…"
		}
		out[k] = s
	}
	return out
}

// errText is an error as one line of words.
func errText(err error) string {
	var le *diag.ListError
	if errors.As(err, &le) {
		var parts []string
		for _, d := range le.List {
			if d.Severity != diag.SeverityError {
				continue
			}
			msg, _ := diag.English().Message(d)
			parts = append(parts, string(d.Code)+": "+msg)
		}
		if len(parts) > 0 {
			return strings.Join(parts, "; ")
		}
	}
	return err.Error()
}

// HTML writes a notebook page as one self-contained HTML document: no script and nothing fetched, so it can be mailed or
// opened from a folder. Text that is HTML in the page is shown as text. text is the page as Run returns it (results
// under their blocks) or as it is saved.
func (fa Notebooks) HTML(name, text string) string {
	body := notebook.Parse(text).Display()
	title := name
	if m := regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`).FindStringSubmatch(body); m != nil {
		title = m[1]
	}
	return "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n<title>" +
		html.EscapeString(title) + "</title>\n<style>" + docStyle + "</style></head><body><main>\n" + mdhtml.Render(body) + "</main></body></html>\n"
}

// docStyle is the look of the pages Flowi writes for people outside it: one column, plain type, light or dark by the
// reader's setting.
const docStyle = `:root{color-scheme:light dark}body{margin:0;font:16px/1.55 system-ui,sans-serif;background:Canvas;color:CanvasText}` +
	`main{max-width:60rem;margin:0 auto;padding:2rem 1.25rem}h1,h2,h3,h4,h5,h6{line-height:1.25}pre{overflow:auto;padding:.75rem 1rem;border:1px solid color-mix(in srgb,CanvasText 20%,transparent);border-radius:.4rem;background:color-mix(in srgb,CanvasText 5%,transparent)}` +
	// The colours of the app's written text (app.css, --md-*): one per heading level, bold, italics and inline code.
	`h1{color:light-dark(#a8102f,#ff9db0)}h2{color:light-dark(#8a4200,#ffb787)}h3{color:light-dark(#24611a,#a6e3a1)}h4{color:light-dark(#075e69,#86dbe4)}h5{color:light-dark(#1d4ea8,#a8c6ff)}h6{color:light-dark(#6d319c,#d6baff)}` +
	`strong{color:light-dark(#9d1c5c,#ffa3ce)}em{color:light-dark(#63389a,#dcbdf7)}del{opacity:.65}mark{background:color-mix(in srgb,#e0a43a 35%,transparent);color:inherit}` +
	`code{font:.9em ui-monospace,monospace;color:light-dark(#8a3512,#f6c6a0)}pre code{color:inherit}blockquote{margin:1rem 0;padding:.1rem 1rem;border-left:.3rem solid color-mix(in srgb,CanvasText 30%,transparent)}` +
	`.callout{--tone:light-dark(#0c6780,#5eb0ef);margin:1rem 0;padding:.4rem 1rem;border-left:.3rem solid var(--tone);border-radius:.4rem;background:color-mix(in srgb,var(--tone) 9%,transparent)}` +
	`.c-tip,.c-example{--tone:light-dark(#6d28d9,#b299fb)}.c-ok{--tone:light-dark(#156b46,#4caf84)}.c-warn{--tone:light-dark(#895306,#e0a43a)}.c-bad{--tone:light-dark(#c62f2f,#ff7b72)}.c-quote{--tone:light-dark(#5b6472,#aab2c0)}.c-idea{--tone:light-dark(#8a6100,#f2c94c)}.callout-bulb{width:1.2em;height:1.2em;vertical-align:-.22em}` +
	// A folding callout reads mark, title, chevron.
	`summary.callout-title{display:block;list-style:none;cursor:pointer}summary.callout-title::-webkit-details-marker{display:none}summary.callout-title::after{content:"";display:inline-block;width:.4em;height:.4em;margin-left:.6em;border-right:2px solid;border-bottom:2px solid;transform:translateY(-.15em) rotate(-45deg)}details[open]>summary.callout-title::after{transform:translateY(-.2em) rotate(45deg)}` +
	`.callout-title{font-weight:700;color:var(--tone);margin:.2rem 0}li.task{list-style:none}hr{border:0;border-top:1px solid color-mix(in srgb,CanvasText 25%,transparent)}.mid{text-align:center}.end{text-align:right}` +
	`table{border-collapse:collapse;margin:1rem 0}th,td{border:1px solid color-mix(in srgb,CanvasText 25%,transparent);padding:.3rem .6rem}th:not(.mid,.end),td:not(.mid,.end){text-align:left}a{color:LinkText}`
