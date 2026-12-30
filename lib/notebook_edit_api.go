// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/notebook"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// A block is edited from a form, not typed as YAML: these methods read what a block needs, write the block from the
// fields of the form, and make a page from the requests and flows a person picks.

// ErrNotebookBlock is returned when an edited block cannot be written because it would not read back as a block that can
// run. The error says why.
var ErrNotebookBlock = errors.New("the block cannot be written")

// NotebookNeed is one value a request or flow takes that the block has to give it.
type NotebookNeed struct {
	Name  string
	Where string // where a request reads it: the url, the body, a header…; "" for a flow's input
	// Default is the value the request or flow takes when the block gives none; "" when it has none.
	Default string
	// FromEnv is true when an environment holds the name, so a block need not give it.
	FromEnv bool
	// Suggest are values an earlier, named block of the page leaves for it: {{blocks.login.token}}.
	Suggest []string
}

// NotebookBlockEdit is the form of one block.
type NotebookBlockEdit struct {
	// Number is the number the block is shown with, which the blocks below count on from; 0 follows the block above.
	Number  int
	Name    string
	Kind    string // request or flow
	Target  string // the path of what it runs
	Env     string
	Version string
	// Values are the request's with or the flow's inputs.
	Values map[string]string
	Expect string
	Assert []string
}

func (e NotebookBlockEdit) block() notebook.Block {
	b := notebook.Block{Number: e.Number, Name: e.Name, Env: e.Env, Version: e.Version, Expect: e.Expect, Assert: e.Assert}
	values := map[string]string(nil)
	if len(e.Values) > 0 {
		values = e.Values
	}
	if e.Kind == "flow" {
		b.Flow, b.Inputs = e.Target, values
	} else {
		b.Request, b.With = e.Target, values
	}
	return b
}

// NotebookTarget is a request or flow a block can run.
type NotebookTarget struct {
	Kind   string // request or flow
	ID     model.ID
	Path   string
	Name   string // what it is called; its path when it has no name
	Method string // of the version a request opens on; "" for a flow
	// Version is the version a request opens on, for a caller that says what kind of request it is (a GraphQL query, a
	// message, a gRPC call, a database query) and not only its HTTP method.
	Version model.RequestVersion
	// Gives are the names of what a run leaves for the blocks below: a request's extractions, a flow's outputs. They are
	// known from the request or flow, before anything is sent.
	Gives []string
	// Description is what the request or flow says of itself, "" for none.
	Description string
}

// Targets lists the requests and flows of a collection a block can run, by path.
func (fa Notebooks) Targets(collection model.ID) ([]NotebookTarget, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	out := make([]NotebookTarget, 0, len(c.Requests)+len(c.Flows))
	for _, r := range c.Requests {
		out = append(out, NotebookTarget{Kind: "request", ID: r.ID, Path: r.Path, Name: cmp.Or(r.Name, r.Path), Method: reachVersion(r).Method, Version: reachVersion(r), Gives: requestGives(r), Description: r.Description})
	}
	for _, f := range c.Flows {
		out = append(out, NotebookTarget{Kind: "flow", ID: f.ID, Path: f.Path, Name: cmp.Or(f.Name, f.Path), Gives: flowGives(f), Description: f.Description})
	}
	slices.SortStableFunc(out, func(a, b NotebookTarget) int { return cmp.Compare(a.Path, b.Path) })
	return out, nil
}

// Needs lists what a request or flow takes that a block must give it, with what earlier blocks of the notebook leave
// that would fit. before is the index of the block being filled in, or notebook.End (-1) for one that goes last; only
// blocks above it are offered. notebook may be "" for none. Nothing is sent.
func (fa Notebooks) Needs(collection model.ID, name, kind, target string, before int) ([]NotebookNeed, error) {
	text := ""
	if name != "" {
		_, t, err := fa.w.readNotebookText(collection, name)
		if err != nil && !errors.Is(err, ErrNoNotebook) {
			return nil, err
		}
		text = t
	}
	return fa.NeedsIn(collection, text, kind, target, before)
}

// NeedsIn is Needs for the notebook text as it is given, which may be a draft that is not saved. text may be "" for none.
func (fa Notebooks) NeedsIn(collection model.ID, text, kind, target string, before int) ([]NotebookNeed, error) {
	w := fa.w

	var out []NotebookNeed
	switch kind {
	case "flow":
		t, err := w.Flows().Find(target, string(collection))
		if err != nil {
			return nil, err
		}
		_, f, err := w.flowFor(t)
		if err != nil {
			return nil, err
		}
		for _, in := range f.Inputs {
			out = append(out, NotebookNeed{Name: in.Name, Default: in.Default})
		}
	default:
		t, err := w.Requests().Find(target, string(collection))
		if err != nil {
			return nil, err
		}
		c, r, err := w.requestFor(t)
		if err != nil {
			return nil, err
		}
		out = requestNeeds(r, w.reachEnvNames(c))
	}
	if text != "" {
		earlier := fa.earlierGives(collection, text, before)
		for i := range out {
			out[i].Suggest = earlier[out[i].Name]
		}
	}
	return out, nil
}

// requestNeeds are the names the default version of r reads from with or bare, once each, in the order it reads them.
func requestNeeds(r model.Request, env map[string]bool) []NotebookNeed {
	v := reachVersion(r)
	var out []NotebookNeed
	for _, in := range analysis.RequestInputs(r.File, v) {
		if strings.HasPrefix(in.Expr, "vars.") || slices.ContainsFunc(out, func(n NotebookNeed) bool { return n.Name == in.Name }) {
			continue
		}
		n := NotebookNeed{Name: in.Name, Where: in.Where, FromEnv: in.Expr == in.Name && env[in.Name]}
		for _, kv := range v.Variables {
			if kv.Key == in.Name {
				n.Default = kv.Value
			}
		}
		out = append(out, n)
	}
	return out
}

// requestGives names what a request's extractions leave for the blocks below.
func requestGives(r model.Request) []string {
	var names []string
	for _, e := range reachVersion(r).Extract {
		names = append(names, e.Name)
	}
	return names
}

// flowGives names the outputs of a flow.
func flowGives(f model.Flow) []string {
	var names []string
	for _, o := range f.Outputs {
		names = append(names, o.Name)
	}
	return names
}

// earlierGives maps a name to the {{blocks.x.name}} expressions of the named blocks above before that leave a value of
// that name: a request's extractions, a flow's outputs.
func (fa Notebooks) earlierGives(collection model.ID, text string, before int) map[string][]string {
	w := fa.w

	page := pageOf("", text)
	gives := map[string][]string{}
	for _, b := range page.Blocks {
		if (before != notebook.End && b.Index >= before) || b.Name == "" || b.Problem != "" {
			continue
		}
		var names []string
		if b.Kind == "flow" {
			if t, err := w.Flows().Find(b.Target, string(collection)); err == nil {
				if _, f, err := w.flowFor(t); err == nil {
					names = flowGives(f)
				}
			}
		} else if t, err := w.Requests().Find(b.Target, string(collection)); err == nil {
			if _, r, err := w.requestFor(t); err == nil {
				names = requestGives(r)
			}
		}
		for _, n := range names {
			gives[n] = append(gives[n], "{{blocks."+b.Name+"."+n+"}}")
		}
	}
	return gives
}

// readNotebookText reads the text of a notebook, ErrNoNotebook when it is not there.
func (w *Workspace) readNotebookText(collection model.ID, name string) (file string, text string, err error) {
	file, err = w.notebookFile(collection, name)
	if err != nil {
		return "", "", err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%q: %w", name, ErrNoNotebook)
	}
	if err != nil {
		return "", "", fmt.Errorf("reading %s: %w", file, err)
	}
	return file, string(data), nil
}

// checkedBlocks is the text of next, unless the block at index (the one just written) cannot run.
func checkedBlocks(next notebook.Notebook, index int) (string, error) {
	if index >= 0 {
		if b := next.Blocks()[index]; b.Problem != "" {
			return "", fmt.Errorf("%s: %w", b.Problem, ErrNotebookBlock)
		}
	}
	return next.Source(), nil
}

// SetBlock rewrites block index of a notebook from e and leaves the rest of the page as it was. The block is written in
// the order a form shows it; comments inside the block are not kept. A block that would not read back as one that can
// run is ErrNotebookBlock and nothing is written.
func (fa Notebooks) SetBlock(collection model.ID, name string, index int, e NotebookBlockEdit) error {
	file, text, err := fa.w.readNotebookText(collection, name)
	if err != nil {
		return err
	}
	next, err := fa.SetBlockIn(text, index, e)
	if err != nil {
		return err
	}
	return store.Apply([]store.FileChange{{File: file, New: []byte(next)}})
}

// SetBlockIn is SetBlock on the notebook text as it is given: the text with block index rewritten, nothing written.
func (fa Notebooks) SetBlockIn(text string, index int, e NotebookBlockEdit) (string, error) {
	next, err := notebook.Parse(text).ReplaceBlock(index, e.block())
	if err != nil {
		return "", err
	}
	return checkedBlocks(next, index)
}

// AddBlock puts a block after block after (notebook.End for the end of the page), with lead as the text above it, and
// returns its index.
func (fa Notebooks) AddBlock(collection model.ID, name string, after int, e NotebookBlockEdit, lead string) (int, error) {
	file, text, err := fa.w.readNotebookText(collection, name)
	if err != nil {
		return 0, err
	}
	next, index, err := fa.AddBlockIn(text, after, e, lead)
	if err != nil {
		return 0, err
	}
	return index, store.Apply([]store.FileChange{{File: file, New: []byte(next)}})
}

// AddBlockIn is AddBlock on the notebook text as it is given: the text with the block put in, and its index.
func (fa Notebooks) AddBlockIn(text string, after int, e NotebookBlockEdit, lead string) (string, int, error) {
	next, err := notebook.Parse(text).InsertBlock(after, e.block(), lead)
	if err != nil {
		return "", 0, err
	}
	index := after + 1
	if after == notebook.End {
		index = len(next.Blocks()) - 1
	}
	out, err := checkedBlocks(next, index)
	return out, index, err
}

// RemoveBlock takes block index and its result out of a notebook. The text around it stays.
func (fa Notebooks) RemoveBlock(collection model.ID, name string, index int) error {
	file, text, err := fa.w.readNotebookText(collection, name)
	if err != nil {
		return err
	}
	next, err := fa.RemoveBlockIn(text, index)
	if err != nil {
		return err
	}
	return store.Apply([]store.FileChange{{File: file, New: []byte(next)}})
}

// RemoveBlockIn is RemoveBlock on the notebook text as it is given.
func (fa Notebooks) RemoveBlockIn(text string, index int) (string, error) {
	next, err := notebook.Parse(text).RemoveBlock(index)
	if err != nil {
		return "", err
	}
	return next.Source(), nil
}

// NotebookStep is a request or flow a new notebook runs.
type NotebookStep struct {
	Kind   string // request or flow
	Target string // its path
}

// NotebookStyle is the shape a new notebook starts in.
type NotebookStyle string

// The styles of a new notebook.
const (
	NotebookBlank NotebookStyle = "blank" // a title and a sentence, no block
	NotebookSteps NotebookStyle = "steps" // a block for each step, in order
	NotebookHowTo NotebookStyle = "howto" // one request: what it is for, what it needs, and a block to try it
)

// New makes a notebook called name, titled title, with a block for each of steps. Each block gets a name later blocks can
// use, and a value for every input it needs: the request's own default, or what an earlier block leaves, or an empty
// one to fill in. ErrNotebookExists when the name is taken.
func (fa Notebooks) New(collection model.ID, name, title string, style NotebookStyle, steps []NotebookStep) (NotebookPage, error) {
	if title = strings.TrimSpace(title); title == "" {
		title = name
	}
	if style == "" {
		style = NotebookSteps
	}
	if style == NotebookBlank {
		steps = nil
	}
	if style == NotebookHowTo && len(steps) > 1 {
		steps = steps[:1]
	}
	text := "# " + title + "\n\n" + newIntro(style, steps) + "\n"
	for _, s := range steps {
		next, _, err := fa.addStepIn(collection, text, notebook.End, s, style)
		if err != nil {
			return NotebookPage{}, fmt.Errorf("adding %s: %w", s.Target, err)
		}
		text = next
	}
	if err := fa.Save(collection, name, text, true); err != nil {
		return NotebookPage{}, err
	}
	return fa.Read(collection, name)
}

// AddStep puts a block that runs step after block after (notebook.End for the end of the page), named after what it runs
// and filled in as New fills in a step: the request's own default, or what an earlier block leaves, or an empty value.
// It returns the index of the block.
func (fa Notebooks) AddStep(collection model.ID, name string, after int, s NotebookStep) (int, error) {
	file, text, err := fa.w.readNotebookText(collection, name)
	if err != nil {
		return 0, err
	}
	next, index, err := fa.AddStepIn(collection, text, after, s)
	if err != nil {
		return 0, err
	}
	return index, store.Apply([]store.FileChange{{File: file, New: []byte(next)}})
}

// AddStepIn is AddStep on the notebook text as it is given: the text with the block put in, and its index.
func (fa Notebooks) AddStepIn(collection model.ID, text string, after int, s NotebookStep) (string, int, error) {
	return fa.addStepIn(collection, text, after, s, NotebookSteps)
}

func (fa Notebooks) addStepIn(collection model.ID, text string, after int, s NotebookStep, style NotebookStyle) (string, int, error) {
	e, lead, err := fa.stepBlock(collection, text, s, style, after)
	if err != nil {
		return "", 0, err
	}
	return fa.AddBlockIn(text, after, e, lead)
}

func newIntro(style NotebookStyle, steps []NotebookStep) string {
	switch {
	case style == NotebookBlank:
		return "Say here what this page is for. Add a block to run a request or a flow."
	case style == NotebookHowTo:
		return "How to call this, with a block to try it."
	case len(steps) == 0:
		return "Add a block to run a request or a flow."
	}
	return "Run the steps in order; each one can use what the one above it left."
}

// stepBlock is the block for step s of the notebook text, and the sentence above it.
func (fa Notebooks) stepBlock(collection model.ID, text string, s NotebookStep, style NotebookStyle, after int) (NotebookBlockEdit, string, error) {
	w := fa.w

	before := notebook.End
	if after != notebook.End {
		before = after + 1
	}
	needs, err := fa.NeedsIn(collection, text, s.Kind, s.Target, before)
	if err != nil {
		return NotebookBlockEdit{}, "", err
	}
	e := NotebookBlockEdit{Kind: s.Kind, Target: s.Target, Values: map[string]string{}}
	var lines []string
	for _, n := range needs {
		if n.FromEnv && len(n.Suggest) == 0 {
			continue
		}
		switch {
		case len(n.Suggest) > 0:
			e.Values[n.Name] = n.Suggest[len(n.Suggest)-1]
		default:
			e.Values[n.Name] = n.Default
		}
		line := "- `" + n.Name + "`"
		if n.Default != "" {
			line += " (default " + n.Default + ")"
		}
		lines = append(lines, line)
	}
	label, desc := s.Target, ""
	if s.Kind == "flow" {
		if t, err := w.Flows().Find(s.Target, string(collection)); err == nil {
			if _, f, err := w.flowFor(t); err == nil {
				label, desc = cmp.Or(f.Name, label), f.Description
			}
		}
	} else if t, err := w.Requests().Find(s.Target, string(collection)); err == nil {
		if _, r, err := w.requestFor(t); err == nil {
			label, desc = cmp.Or(r.Name, label), r.Description
		}
	}
	e.Name = freeBlockName(text, slugWord(label))
	lead := "**" + label + ".** " + strings.TrimSpace(desc)
	if style == NotebookHowTo && len(lines) > 0 {
		lead += "\n\nIt needs:\n\n" + strings.Join(lines, "\n")
	}
	return e, strings.TrimSpace(lead), nil
}

// freeBlockName is base, or base_2, base_3… when a block of the page already has it.
func freeBlockName(text, base string) string {
	taken := map[string]bool{}
	for _, b := range notebook.Parse(text).Blocks() {
		taken[b.Name] = true
	}
	free := base
	for i := 2; taken[free]; i++ {
		free = fmt.Sprintf("%s_%d", base, i)
	}
	return free
}

// slugWord makes a name a block can have (letters, digits and _) from a title.
func slugWord(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" || out[0] >= '0' && out[0] <= '9' {
		out = "step_" + out
	}
	return strings.TrimRight(out, "_")
}

// Preview is the page the notebook text makes, for a draft that is not saved: its parts and blocks. Nothing is read from
// disk or run; name is only what the page is called.
func (fa Notebooks) Preview(name, text string) NotebookPage {
	return pageOf(name, text)
}
