// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Notebooks is the library's notebooks: Markdown pages in a collection with live blocks. The edits and the run work on
// the page text the window holds, which may be a draft that is not saved; only NotebookSave and NotebookNew write.
type Notebooks interface {
	NotebookTargets(collection model.ID) ([]flowi.NotebookTarget, error)
	NotebookList(collection model.ID) ([]flowi.NotebookInfo, error)
	NotebookRead(collection model.ID, name string) (flowi.NotebookPage, error)
	NotebookSave(collection model.ID, name, text string, create bool) error
	NotebookRun(ctx context.Context, collection model.ID, name, text string, o flowi.NotebookRunOptions) (flowi.NotebookRun, error)
	NotebookHTML(name, text string) string
	NotebookPreview(name, text string) flowi.NotebookPage
	NotebookNeeds(collection model.ID, text, kind, target string, before int) ([]flowi.NotebookNeed, error)
	NotebookSetBlock(text string, index int, e flowi.NotebookBlockEdit) (string, error)
	NotebookAddStep(collection model.ID, text string, after int, s flowi.NotebookStep) (string, int, error)
	NotebookRemoveBlock(text string, index int) (string, error)
	// NotebookMove renames a notebook, folders included (a/b/name); NotebookDuplicate copies it beside itself and returns the
	// copy's name; NotebookDelete moves it to the trash (restorable).
	NotebookMove(collection model.ID, from, to string) error
	NotebookDuplicate(collection model.ID, name string) (string, error)
	NotebookDelete(collection model.ID, name string) error
	NotebookNew(collection model.ID, name, title string, style flowi.NotebookStyle, steps []flowi.NotebookStep) (flowi.NotebookPage, error)
}

// WithNotebooks lets the window read, edit and run the notebooks of the collections.
func WithNotebooks(n Notebooks) Option {
	return func(o *appOptions) { o.notebooks = n }
}

var errNoNotebooks = errors.New("notebooks are not available here")

// NotebookTargetView is a request or flow a block can run.
type NotebookTargetView struct {
	Kind string `json:"kind"` // request or flow
	Path string `json:"path"`
	Node string `json:"node"` // the row of the request or flow in the tree, to open it
	// Gives are the names of what a run leaves for the blocks below, known before it is sent.
	Gives       []string `json:"gives"`
	Description string   `json:"description"`
	Label       string   `json:"label"`
	Method      string   `json:"method"` // of a request; "" for a flow
}

// NotebookInfoView is one notebook in a list.
type NotebookInfoView struct {
	Name     string `json:"name"`
	Blocks   int    `json:"blocks"`
	Problems int    `json:"problems"`
}

// NotebookScopeView is the notebooks of one collection, and what they can run.
type NotebookScopeView struct {
	Scope     string               `json:"scope"`
	Label     string               `json:"label"`
	Notebooks []NotebookInfoView   `json:"notebooks"`
	Targets   []NotebookTargetView `json:"targets"`
}

// NotebookStyleView is a shape a new notebook can start in.
type NotebookStyleView struct {
	Style string `json:"style"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
	// Steps says what the style asks for: none, one request or flow, or any number.
	Steps string `json:"steps"`
}

// NotebooksView is every notebook of every collection.
type NotebooksView struct {
	Scopes []NotebookScopeView `json:"scopes"`
	Styles []NotebookStyleView `json:"styles"`
}

// NotebookBlockView is one live block as a form shows it.
type NotebookBlockView struct {
	Index    int    `json:"index"`
	Number   int    `json:"number"`   // what the block is shown with
	StartsAt int    `json:"startsAt"` // the number the block sets; 0 when it follows the one above
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Target   string `json:"target"`
	Label    string `json:"label"` // what the request or flow is called
	Method   string `json:"method"`
	Node     string `json:"node"` // the tree row of what it runs; "" when that is gone
	// Gives are what a run will leave for the blocks below (names), known before it runs; Description is the request's own.
	Gives       []string          `json:"gives"`
	Description string            `json:"description"`
	Problem     string            `json:"problem"`
	Env         string            `json:"env"`
	Version     string            `json:"version"`
	Values      map[string]string `json:"values"`
	Expect      string            `json:"expect"`
	Assert      []string          `json:"assert"`
}

// NotebookPartView is one stretch of a page: text, or a block with the result a run saved under it.
type NotebookPartView struct {
	Text  string `json:"text"`
	Block int    `json:"block"` // the block's index; -1 for text
	Saved string `json:"saved"`
}

// NotebookPageView is a notebook opened.
type NotebookPageView struct {
	Scope  string              `json:"scope"`
	Name   string              `json:"name"`
	Title  string              `json:"title"`
	Text   string              `json:"text"`
	Parts  []NotebookPartView  `json:"parts"`
	Blocks []NotebookBlockView `json:"blocks"`
}

// NotebookNeedView is one value a block must give its request or flow.
type NotebookNeedView struct {
	Name    string   `json:"name"`
	Where   string   `json:"where"`
	Default string   `json:"default"`
	FromEnv bool     `json:"fromEnv"`
	Suggest []string `json:"suggest"`
}

// NotebookBlockForm is what a block's form writes.
type NotebookBlockForm struct {
	// Number is the number the block is shown with, as typed; empty follows the block above.
	Number  string            `json:"number"`
	Name    string            `json:"name"`
	Kind    string            `json:"kind"`
	Target  string            `json:"target"`
	Env     string            `json:"env"`
	Version string            `json:"version"`
	Values  map[string]string `json:"values"`
	Expect  string            `json:"expect"`
	Assert  []string          `json:"assert"`
}

// NotebookEditView is a page text after an edit that added a block, and the index of the block.
type NotebookEditView struct {
	Text  string `json:"text"`
	Index int    `json:"index"`
}

// NotebookStepForm is a request or flow a new notebook runs.
type NotebookStepForm struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
}

// NotebookCheckView is a check of a request or a step of a flow, with its verdict.
type NotebookCheckView struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Note   string `json:"note"`
}

// NotebookValueView is a value a block left, in the order the page shows them.
type NotebookValueView struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// NotebookResultView is what one block said.
type NotebookResultView struct {
	Index   int                 `json:"index"`
	Status  string              `json:"status"`
	Summary string              `json:"summary"`
	HTTP    int                 `json:"http"`
	Millis  int64               `json:"millis"`
	Problem string              `json:"problem"`
	Lines   []string            `json:"lines"`
	Body    string              `json:"body"`
	Lang    string              `json:"lang"`
	Values  []NotebookValueView `json:"values"`
	Checks  []NotebookCheckView `json:"checks"`
	Steps   []NotebookCheckView `json:"steps"`
}

// NotebookRunView is how a run of a notebook, or of some of its blocks, went.
type NotebookRunView struct {
	Results   []NotebookResultView `json:"results"`
	Passed    int                  `json:"passed"`
	Failed    int                  `json:"failed"`
	Cancelled bool                 `json:"cancelled"`
	// Page is the page text with the results under their blocks: the window keeps it when it saves the results.
	Page string `json:"page"`
}

// NotebooksService reads, edits and runs the notebooks of the collections.
type NotebooksService struct {
	app *App

	mu     sync.Mutex
	cancel context.CancelFunc // of the run going, nil when none
}

func newNotebooksService(a *App) *NotebooksService { return &NotebooksService{app: a} }

// notebookStyles are the shapes a new notebook can start in, with what each asks for.
func notebookStyles() []NotebookStyleView {
	return []NotebookStyleView{
		{Style: string(flowi.NotebookHowTo), Label: "How do I call this?", Hint: "One request: what it is for, what it needs, and a block to try it.", Steps: "one"},
		{Style: string(flowi.NotebookSteps), Label: "Steps I pick", Hint: "A block for each request or flow you pick, in order. Each can use what the one above it left.", Steps: "many"},
		{Style: string(flowi.NotebookBlank), Label: "Blank page", Hint: "A title and a sentence. Add blocks as you go.", Steps: "none"},
	}
}

// State lists the notebooks of every collection, and the requests and flows a block of each can run.
func (s *NotebooksService) State() NotebooksView {
	v := NotebooksView{Scopes: []NotebookScopeView{}, Styles: notebookStyles()}
	if s.app.notebooks == nil {
		return v
	}
	var cols []model.Collection
	s.app.actor.Do(func() { cols = s.app.workspace.Collections() })
	for _, c := range cols {
		if c.Manifest.Name == "" || strings.HasPrefix(string(c.Manifest.ID), "scratch") {
			continue
		}
		scope := NotebookScopeView{Scope: string(c.Manifest.ID), Label: c.Manifest.Name, Notebooks: []NotebookInfoView{}, Targets: s.targets(c.Manifest.ID)}
		list, _ := s.app.notebooks.NotebookList(c.Manifest.ID) // a collection whose folder cannot be read has none to show
		for _, n := range list {
			scope.Notebooks = append(scope.Notebooks, NotebookInfoView{Name: n.Name, Blocks: n.Blocks, Problems: n.Problems})
		}
		v.Scopes = append(v.Scopes, scope)
	}
	return v
}

// targets are the requests and flows of a collection a block can run.
func (s *NotebooksService) targets(collection model.ID) []NotebookTargetView {
	list, _ := s.app.notebooks.NotebookTargets(collection) // a collection that cannot be read has none to offer
	out := make([]NotebookTargetView, 0, len(list))
	for _, t := range list {
		prefix := "r:"
		if t.Kind == "flow" {
			prefix = "f:"
		}
		out = append(out, NotebookTargetView{Kind: t.Kind, Path: t.Path, Node: prefix + string(collection) + ":" + string(t.ID), Label: t.Name, Method: methodOf(t), Gives: nonNil(t.Gives), Description: t.Description})
	}
	return out
}

// methodOf is what the pill of a request says: its HTTP method, or for a request that is not plain HTTP the verb the tree
// lists it with (GQL, GRPC, MQTT, WS, POSTGRES …). A flow has none, and the window writes FLOW there.
//
// Before: the method of the version was passed on whatever the request was, so a database query showed a pill such as "Query"
// in the notebook's pickers; and then the verb was left out for every request that is not plain HTTP, so a GraphQL, gRPC or
// message request showed a grey "REQ" in the pickers and in the notebook's blocks.
func methodOf(t flowi.NotebookTarget) string {
	if t.Kind == "flow" {
		return ""
	}
	if v := vm.Verb(t.Version); v != "" {
		return v
	}
	return t.Method
}

func nameOr(name, path string) string {
	if name != "" {
		return name
	}
	return path
}

var titleLine = regexp.MustCompile(`(?m)^#\s+(.+?)\s*$`)

func (s *NotebooksService) labels(scope string) (requests, flows map[string]NotebookTargetView) {
	requests, flows = map[string]NotebookTargetView{}, map[string]NotebookTargetView{}
	for _, t := range s.targets(model.ID(scope)) {
		if t.Kind == "flow" {
			flows[t.Path] = t
		} else {
			requests[t.Path] = t
		}
	}
	return requests, flows
}

// Open reads a notebook from its file. It runs nothing.
func (s *NotebooksService) Open(scope, name string) (NotebookPageView, error) {
	if s.app.notebooks == nil {
		return NotebookPageView{}, errNoNotebooks
	}
	page, err := s.app.notebooks.NotebookRead(model.ID(scope), name)
	if err != nil {
		return NotebookPageView{}, errors.New(vm.ErrorText(err))
	}
	return s.pageView(scope, name, page), nil
}

// Preview reads the page the text makes, which may be a draft that is not saved. It runs nothing and reads no file.
func (s *NotebooksService) Preview(scope, name, text string) (NotebookPageView, error) {
	if s.app.notebooks == nil {
		return NotebookPageView{}, errNoNotebooks
	}
	return s.pageView(scope, name, s.app.notebooks.NotebookPreview(name, text)), nil
}

func (s *NotebooksService) pageView(scope, name string, page flowi.NotebookPage) NotebookPageView {
	reqs, flows := s.labels(scope)
	v := NotebookPageView{Scope: scope, Name: name, Title: path.Base(name), Text: page.Text, Parts: []NotebookPartView{}, Blocks: []NotebookBlockView{}}
	if m := titleLine.FindStringSubmatch(page.Text); m != nil {
		v.Title = m[1]
	}
	for _, p := range page.Parts {
		v.Parts = append(v.Parts, NotebookPartView{Text: p.Text, Block: p.Block, Saved: p.Saved})
	}
	for _, b := range page.Blocks {
		t := reqs[b.Target]
		if b.Kind == "flow" {
			t = flows[b.Target]
		}
		values := b.Values
		if values == nil {
			values = map[string]string{}
		}
		v.Blocks = append(v.Blocks, NotebookBlockView{Index: b.Index, Number: b.Number, StartsAt: b.StartsAt, Name: b.Name, Kind: b.Kind, Target: b.Target, Label: nameOr(t.Label, b.Target), Method: t.Method, Node: t.Node, Gives: nonNil(t.Gives), Description: t.Description,
			Problem: b.Problem, Env: b.Env, Version: b.Version, Values: values, Expect: b.Expect, Assert: nonNil(b.Assert)})
	}
	return v
}

// Needs says what a request or flow takes that a block has to give it, and what the blocks above block before (or the
// end of the page, for -1) leave that would fit, in the page text as it is now. Nothing is sent.
func (s *NotebooksService) Needs(scope, text, kind, target string, before int) ([]NotebookNeedView, error) {
	if s.app.notebooks == nil {
		return nil, errNoNotebooks
	}
	got, err := s.app.notebooks.NotebookNeeds(model.ID(scope), text, kind, target, before)
	if err != nil {
		return nil, errors.New(vm.ErrorText(err))
	}
	out := make([]NotebookNeedView, 0, len(got))
	for _, n := range got {
		out = append(out, NotebookNeedView{Name: n.Name, Where: n.Where, Default: n.Default, FromEnv: n.FromEnv, Suggest: nonNil(n.Suggest)})
	}
	return out, nil
}

func blockEdit(f NotebookBlockForm) (flowi.NotebookBlockEdit, error) {
	number := 0
	if typed := strings.TrimSpace(f.Number); typed != "" {
		n, err := strconv.Atoi(typed)
		if err != nil || n < 1 {
			return flowi.NotebookBlockEdit{}, errors.New("the number of a block is a whole number of 1 or more")
		}
		number = n // too large a number is refused with the block's own problem
	}
	values := map[string]string{}
	for k, v := range f.Values {
		if strings.TrimSpace(k) != "" && v != "" {
			values[strings.TrimSpace(k)] = v
		}
	}
	var checks []string
	for _, a := range f.Assert {
		if a = strings.TrimSpace(a); a != "" {
			checks = append(checks, a)
		}
	}
	return flowi.NotebookBlockEdit{Number: number, Name: strings.TrimSpace(f.Name), Kind: f.Kind, Target: f.Target, Env: f.Env, Version: strings.TrimSpace(f.Version),
		Values: values, Expect: strings.TrimSpace(f.Expect), Assert: checks}, nil
}

// changed tells the screens the notebooks are not as they were.
func (s *NotebooksService) changed() { s.app.emit("notebooks", s.State()) }

// SetBlock is the page text with block index rewritten from the form. A block that would not run is refused with the
// reason. Nothing is written: the window keeps the text as a draft until the person saves it.
func (s *NotebooksService) SetBlock(text string, index int, f NotebookBlockForm) (string, error) {
	if s.app.notebooks == nil {
		return "", errNoNotebooks
	}
	edit, err := blockEdit(f)
	if err != nil {
		return "", err
	}
	next, err := s.app.notebooks.NotebookSetBlock(text, index, edit)
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	return next, nil
}

// AddStep is the page text with a block for a request or flow put after block after (-1 for the end), named after it and
// filled in with what it needs, and the block's index. Nothing is written.
func (s *NotebooksService) AddStep(scope, text string, after int, st NotebookStepForm) (NotebookEditView, error) {
	if s.app.notebooks == nil {
		return NotebookEditView{}, errNoNotebooks
	}
	next, i, err := s.app.notebooks.NotebookAddStep(model.ID(scope), text, after, flowi.NotebookStep{Kind: st.Kind, Target: st.Target})
	if err != nil {
		return NotebookEditView{}, errors.New(vm.ErrorText(err))
	}
	return NotebookEditView{Text: next, Index: i}, nil
}

// RemoveBlock is the page text without block index and its result; the text around it stays. Nothing is written.
func (s *NotebooksService) RemoveBlock(text string, index int) (string, error) {
	if s.app.notebooks == nil {
		return "", errNoNotebooks
	}
	next, err := s.app.notebooks.NotebookRemoveBlock(text, index)
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	return next, nil
}

// SaveText writes the whole page as it was typed. A notebook that is not there is made.
func (s *NotebooksService) SaveText(scope, name, text string) error {
	if s.app.notebooks == nil {
		return errNoNotebooks
	}
	if err := s.app.notebooks.NotebookSave(model.ID(scope), name, text, false); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.changed()
	return nil
}

// Move renames a notebook, or moves it to another folder by giving a name with the folder in front. A name that is taken
// is refused. Only the file moves: a tab of it must be closed (or saved) first, so no draft is left under the old name.
func (s *NotebooksService) Move(scope, from, to string) error {
	if s.app.notebooks == nil {
		return errNoNotebooks
	}
	if err := s.app.notebooks.NotebookMove(model.ID(scope), from, strings.TrimSpace(to)); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.changed()
	return nil
}

// Duplicate copies a notebook beside itself and returns the copy's name.
func (s *NotebooksService) Duplicate(scope, name string) (string, error) {
	if s.app.notebooks == nil {
		return "", errNoNotebooks
	}
	copied, err := s.app.notebooks.NotebookDuplicate(model.ID(scope), name)
	if err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	s.changed()
	return copied, nil
}

// Delete moves a notebook to the trash, from where the Trash screen can put it back.
func (s *NotebooksService) Delete(scope, name string) error {
	if s.app.notebooks == nil {
		return errNoNotebooks
	}
	if err := s.app.notebooks.NotebookDelete(model.ID(scope), name); err != nil {
		return errors.New(vm.ErrorText(err))
	}
	s.changed()
	s.app.trash.changed() // the Trash screen lists it now
	return nil
}

// New makes a notebook and returns its name. A name that is taken is refused.
func (s *NotebooksService) New(scope, name, title, style string, steps []NotebookStepForm) (string, error) {
	if s.app.notebooks == nil {
		return "", errNoNotebooks
	}
	list := make([]flowi.NotebookStep, 0, len(steps))
	for _, st := range steps {
		list = append(list, flowi.NotebookStep{Kind: st.Kind, Target: st.Target})
	}
	name = strings.TrimSpace(name)
	if _, err := s.app.notebooks.NotebookNew(model.ID(scope), name, title, flowi.NotebookStyle(style), list); err != nil {
		return "", errors.New(vm.ErrorText(err))
	}
	s.changed()
	return name, nil
}

// HTML is the page as one self-contained HTML document, for mailing or opening from a folder.
func (s *NotebooksService) HTML(name, text string) string {
	if s.app.notebooks == nil {
		return ""
	}
	return s.app.notebooks.NotebookHTML(name, text)
}

// notebookRunTimeout bounds a run: each block is a request or a flow, and one that never answers must not hold the screen for good.
const notebookRunTimeout = 10 * time.Minute

// Run runs some blocks of the page text as it is now (a draft is run as it stands), or all of them when only is empty.
// env "" uses the collection's default. Nothing is written: Page in the answer is the text with the results under their
// blocks, for the window to keep when it saves them. A second run while one is going is refused.
func (s *NotebooksService) Run(scope, name, text, env string, only []int, stop bool) (NotebookRunView, error) {
	if s.app.notebooks == nil {
		return NotebookRunView{}, errNoNotebooks
	}
	ctx, cancel := context.WithTimeout(context.Background(), notebookRunTimeout)
	s.mu.Lock()
	if s.cancel != nil {
		s.mu.Unlock()
		cancel()
		return NotebookRunView{}, errors.New("a notebook is running. Stop it, or wait for it to end, to run another")
	}
	s.cancel = cancel
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.cancel = nil
		s.mu.Unlock()
		cancel()
	}()

	var picked []int
	if len(only) > 0 {
		picked = only
	}
	run, err := s.app.notebooks.NotebookRun(ctx, model.ID(scope), name, text, flowi.NotebookRunOptions{Env: env, Only: picked, Stop: stop})
	v := notebookRunView(run)
	v.Cancelled = errors.Is(ctx.Err(), context.Canceled)
	if err != nil {
		return v, errors.New(vm.ErrorText(err))
	}
	return v, nil
}

// StopRun stops the run that is going; nothing when none is.
func (s *NotebooksService) StopRun() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

func notebookChecksView(in []flowi.NotebookCheck) []NotebookCheckView {
	out := make([]NotebookCheckView, 0, len(in))
	for _, c := range in {
		out = append(out, NotebookCheckView{Name: c.Name, Status: c.Status, Note: c.Note})
	}
	return out
}

func notebookRunView(run flowi.NotebookRun) NotebookRunView {
	v := NotebookRunView{Results: []NotebookResultView{}, Passed: run.Passed, Failed: run.Failed, Page: run.Page}
	for _, r := range run.Results {
		values := make([]NotebookValueView, 0, len(r.Values))
		for k, val := range r.Values {
			values = append(values, NotebookValueView{Name: k, Value: val})
		}
		slices.SortFunc(values, func(a, b NotebookValueView) int { return strings.Compare(a.Name, b.Name) })
		v.Results = append(v.Results, NotebookResultView{Index: r.Index, Status: r.Status, Summary: r.Summary, HTTP: r.HTTP, Millis: r.Duration.Milliseconds(), Problem: r.Problem,
			Lines: nonNil(r.Lines), Body: r.Body, Lang: r.Lang, Values: values, Checks: notebookChecksView(r.Checks), Steps: notebookChecksView(r.Steps)})
	}
	return v
}
