// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ImportKindView is a document kind the wizard offers.
type ImportKindView struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Group   string `json:"group"`  // the menu section the kind is listed in
	Source  string `json:"source"` // file, folder or paste (a file or pasted text)
	Overlay bool   `json:"overlay"`
}

// ImportProblemView is a diagnostic found in an imported document.
type ImportProblemView struct {
	Severity string   `json:"severity"`
	Text     string   `json:"text"`
	Hint     string   `json:"hint,omitempty"`
	Where    string   `json:"where,omitempty"`
	Excerpt  []string `json:"excerpt,omitempty"`
}

// ImportItemView is one item of the report.
type ImportItemView struct {
	Name     string              `json:"name"`
	Skipped  bool                `json:"skipped"`
	Problems []ImportProblemView `json:"problems"`
}

// ImportFileView is a file the import writes.
type ImportFileView struct {
	Rel    string `json:"rel"`
	Exists bool   `json:"exists"`
	Remove bool   `json:"remove"`
	// Kind is request, flow, environment, auth, example, schema, document, proto or other; Name is the title of a
	// request or flow, "" for a file with none; Status is new, same (exists, would be written back as it is), differs
	// (exists and would change) or remove.
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Status string `json:"status"`
	// ExistingName is the title of the different request or flow already at this path, "" when none.
	ExistingName string `json:"existingName"`
	// Verb is what a request shows where an HTTP request shows its method (GET, MQTT, SQS …), "" for the rest.
	Verb string `json:"verb"`
	// Left says it is left out of the import.
	Left bool `json:"left"`
}

// ImportDupView is a request of the preview that the collection already has, and what is chosen for it.
type ImportDupView struct {
	Rel      string `json:"rel"`
	Name     string `json:"name"`
	BaseName string `json:"baseName"`
	// SamePath says the collection's request is the file the import writes: a re-import. Then Action "" follows the
	// choice for files that exist.
	SamePath bool `json:"samePath"`
	// Action is leave, separate, version, scenario or overwrite; Proposed is what the comparison suggested and Why what
	// differs, in words.
	Action   string `json:"action"`
	Proposed string `json:"proposed"`
	Why      string `json:"why"`
}

// ImportChange says what an action chosen for a duplicate would do to a request the collection has.
type ImportChange struct {
	Request string   `json:"request"`
	Action  string   `json:"action"`
	Lines   []string `json:"lines"`
}

// ImportView is the import wizard.
type ImportView struct {
	Kinds []ImportKindView `json:"kinds"`
	Kind  string           `json:"kind"`
	File  string           `json:"file"`
	Paste string           `json:"paste"`
	// Pasted is true when the source is text handed over by the window (a pasted curl command or
	// document), so the screen shows no file to choose.
	Pasted      bool     `json:"pasted"`
	Collections []Choice `json:"collections"`
	Collection  string   `json:"collection"`
	// Folder is the folder of the collection the import goes into ("demo/websocket"), "" for the top. Target says where
	// it goes in words ("Shop / demo / websocket") and TargetRow is the row of the Import into dialog that stands for it.
	Folder    string `json:"folder"`
	Target    string `json:"target"`
	TargetRow string `json:"targetRow"`
	// Previewing is true while a preview is being made; CanPreview says there is a source and a place to preview it for.
	Previewing bool `json:"previewing"`
	CanPreview bool `json:"canPreview"`
	// Waiting says what a preview needs that is missing, "" when none: shown where the preview would be.
	Waiting   string           `json:"waiting"`
	Previewed bool             `json:"previewed"`
	Summary   string           `json:"summary"`
	Files     []ImportFileView `json:"files"`
	Items     []ImportItemView `json:"items"`
	Lossy     []ImportLossView `json:"lossy"`
	// SetUp is what the import sets up (or set up) besides requests and flows.
	SetUp     []ImportSetUpView `json:"setUp"`
	Skipped   int               `json:"skipped"`
	Existing  int               `json:"existing"`
	CanImport bool              `json:"canImport"`
	Error     string            `json:"error,omitempty"`
	Done      string            `json:"done,omitempty"`
	// Notes say what the last import did apart from writing: what it kept because it exists, what it replaced.
	// Wrote is how many requests, flows and the like it wrote.
	Notes []string `json:"notes"`
	// Details are what it did as a matter of course, such as the copy of the document it kept.
	Details []string `json:"details"`
	Wrote   int      `json:"wrote"`
	// Detected says what the source was recognised as ("OpenAPI 3.1.0"), when it was and the kind was set from it.
	Detected string `json:"detected,omitempty"`
	// Duplicates are the requests of the preview that the collection already has. Undoable says the last import
	// changed requests it had and they can be put back; Notice says what Undo did.
	Duplicates []ImportDupView `json:"duplicates"`
	Undoable   bool            `json:"undoable"`
	Notice     string          `json:"notice,omitempty"`
}

// ImportLossView is one line of what did not carry over, with the reports it stands for when it stands for several.
type ImportLossView struct {
	Text  string   `json:"text"`
	Lines []string `json:"lines"`
}

// ImportSetUpView is one thing an import sets up.
type ImportSetUpView struct {
	Label       string `json:"label"` // "Environment", "Auth" or "" for a value
	Name        string `json:"name"`
	Text        string `json:"text"`
	Secret      string `json:"secret"` // a declared secret with no value yet, "" for none
	Environment string `json:"environment"`
}

// ImportService is the import wizard.
type ImportService struct {
	app   *App
	vm    *vm.ImportWizard
	first *firstLoad
	kept  bool // the values of the finished import are held (keepPasted)
}

// newImportService builds the service for the import wizard.
func newImportService(a *App) *ImportService {
	s := &ImportService{app: a, vm: vm.NewImportWizard(a.backend, a.worker, a.workspace), first: newFirstLoad(a.opened)}
	s.vm.SetScheduler(a.scheduler)
	sweepPasted(os.TempDir(), stalePasteAge, time.Now())
	s.vm.OnChange(func() {
		s.keepPasted()
		s.first.mark()
		a.emit("import", s.view())
	})
	return s
}

// keepPasted holds the passwords and tokens of a pasted command once its import wrote something, so the imported
// request offers to save them. A preview that is cancelled keeps nothing.
//
// Before: "Import as new" lost the value the paste had brought.
func (s *ImportService) keepPasted() {
	w := s.vm
	if w.Done() == "" {
		s.kept = false
		return
	}
	if s.kept || !w.Pasted() || w.Outcome().Wrote == 0 {
		return
	}
	s.kept = true
	pasted, err := firstPastedRequest(string(w.Kind()), w.Paste())
	if err != nil {
		return // a kind whose values are not kept (a document, a recording)
	}
	s.app.pasted.Keep(pasted.held, pasted.version, func(model.RequestVersion) {})
}

// State loads the collections and returns the wizard; changes arrive as the "import" event.
func (s *ImportService) State() ImportView {
	var v ImportView
	s.app.actor.Do(func() {
		if s.vm.Done() != "" {
			s.vm.StartOver() // the import is finished: the screen starts a new one
		}
		s.vm.Load()
	})
	s.first.wait()
	s.app.actor.Do(func() { v = s.view() })
	return v
}

// SetKind chooses the document kind.
func (s *ImportService) SetKind(kind string) {
	s.app.actor.Do(func() { s.vm.SetKind(flowi.ImportKind(kind)) })
}

// SetFile chooses the document: a file path, a folder (Bruno), or an http(s) URL. A file or folder on disk is
// recognised, and the kind is set to what it is: the screen says so.
func (s *ImportService) SetFile(path string) {
	found, ok := detectSource(path) // reads the start of the file: outside the actor
	s.app.actor.Do(func() {
		s.vm.SetFile(path)
		if ok {
			s.vm.SetDetected(found.Kind, found.Label)
		}
	})
}

// SetPaste sets pasted text, used instead of the file when not empty. Text that is recognised sets the kind.
func (s *ImportService) SetPaste(text string) {
	found, ok := flowi.DetectImportKind("", []byte(text[:min(len(text), flowi.DetectHeadBytes)]))
	s.app.actor.Do(func() {
		s.vm.SetPaste(text)
		if ok {
			s.vm.SetDetected(found.Kind, found.Label)
		}
	})
}

// maxDropped is the largest file taken from a drop: the window hands its whole text over.
const maxDropped = 16 << 20

var errDroppedTooLarge = errors.New("that file is too large to drop here (over 16 MB): choose it with Browse instead")

// Drop takes the text of a file dropped on the window, which has a name and no path. It is recognised by both, and used
// as pasted text is.
func (s *ImportService) Drop(name, text string) error {
	if len(text) > maxDropped {
		return errDroppedTooLarge
	}
	found, ok := flowi.DetectImportKind(filepath.Base(name), []byte(text[:min(len(text), flowi.DetectHeadBytes)]))
	s.app.actor.Do(func() {
		s.vm.SetPaste(text)
		if ok {
			s.vm.SetDetected(found.Kind, found.Label)
		}
	})
	return nil
}

// SetLeftOut leaves a request or flow of the preview out of the import, or takes it back in.
func (s *ImportService) SetLeftOut(rel string, left bool) {
	s.app.actor.Do(func() { s.vm.SetLeftOut(rel, left) })
}

// detectSource recognises what the file or folder at path is. An address (http, https) is not fetched just to look.
func detectSource(path string) (flowi.Detected, bool) {
	path = strings.TrimSpace(path)
	if path == "" || flowi.IsImportURL(path) {
		return flowi.Detected{}, false
	}
	info, err := os.Stat(path)
	if err != nil {
		return flowi.Detected{}, false
	}
	if info.IsDir() {
		entries, err := os.ReadDir(path)
		if err != nil {
			return flowi.Detected{}, false
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return flowi.DetectImportDir(names)
	}
	f, err := os.Open(path) //nolint:gosec // the person chose this file in the window
	if err != nil {
		return flowi.Detected{}, false
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, flowi.DetectHeadBytes)
	n, _ := io.ReadFull(f, head)
	return flowi.DetectImportKind(filepath.Base(path), head[:n])
}

// SetOverlay sets overlay files or URLs, separated by ";".
func (s *ImportService) SetOverlay(refs string) { s.app.actor.Do(func() { s.vm.SetOverlay(refs) }) }

// SetCollection chooses the collection the import goes into, at its top.
func (s *ImportService) SetCollection(id string) {
	s.app.actor.Do(func() { s.vm.SetCollection(model.ID(id)) })
}

// SetTarget chooses where the import goes from a row of the Import into dialog: a collection (its top) or one of
// the folders in it, at any depth. A row that is neither is ignored.
func (s *ImportService) SetTarget(row string) {
	s.app.actor.Do(func() {
		if collection, folder, ok := placeDestination(s.app.workspace, strings.TrimSpace(row), "requests"); ok {
			s.vm.SetTarget(collection, folder)
		}
	})
}

// StartOver clears the source and the result of the last import, to import something else into the same place.
func (s *ImportService) StartOver() { s.app.actor.Do(s.vm.StartOver) }

// Preview reads the source and plans the import. The wizard also does it by itself shortly after a choice changes;
// this is for refreshing it, for a source that changed on disk.
func (s *ImportService) Preview() { s.app.actor.Do(s.vm.Preview) }

// Import writes the previewed files. existing is refuse, overwrite or skip;
// partial imports the rest when some items cannot be imported.
func (s *ImportService) Import(existing string, partial bool) {
	mode := map[string]vm.ExistingFiles{"refuse": vm.ImportRefuseExisting, "overwrite": vm.ImportOverwrite, "skip": vm.ImportSkipExisting}[existing]
	s.app.actor.Do(func() { s.vm.Import(mode, partial) })
}

// SetAction chooses what is done with a duplicate request of the preview: leave, separate, version, scenario or
// overwrite; "" for one at the same path follows the choice for files that exist.
func (s *ImportService) SetAction(rel, action string) {
	s.app.actor.Do(func() { s.vm.SetAction(rel, action) })
}

// SetActionAll chooses the same action for every duplicate; one it does not fit keeps what it had.
func (s *ImportService) SetActionAll(action string) {
	s.app.actor.Do(func() { s.vm.SetActionAll(action) })
}

// Changes says what the actions chosen would change in the requests the collection has. Nothing is written.
func (s *ImportService) Changes() []ImportChange {
	var plan flowi.ImportPlan
	var actions map[string]string
	s.app.actor.Do(func() { plan, actions = s.vm.PlanActions() })
	out := []ImportChange{}
	for _, l := range s.app.backend.PreviewImportActions(plan, actions) {
		out = append(out, ImportChange{Request: l.Request, Action: l.Action, Lines: append([]string{}, l.Lines...)})
	}
	return out
}

// Undo puts back the requests the last import replaced, and takes away the versions it added.
func (s *ImportService) Undo() { s.app.actor.Do(s.vm.Undo) }

func (s *ImportService) view() ImportView {
	w := s.vm
	v := ImportView{
		Kinds: []ImportKindView{}, Kind: string(w.Kind()), File: w.File(), Paste: w.Paste(), Collections: []Choice{}, Collection: string(w.Collection()),
		Files: []ImportFileView{}, Items: []ImportItemView{}, Lossy: []ImportLossView{}, SetUp: []ImportSetUpView{}, Summary: w.Summary(), Skipped: w.Skipped(),
		Existing: w.Existing(), CanImport: w.CanImport(), Error: w.Err(), Done: w.Done(), Detected: w.Detected(), Waiting: w.Waiting(),
	}
	v.Pasted = w.Pasted()
	v.Folder, v.Previewing, v.CanPreview, v.Notes, v.Details, v.Wrote = w.Folder(), w.Previewing(), w.HasSource(), nonNil(w.Outcome().Notes), nonNil(w.Outcome().Details), w.Outcome().Wrote
	v.Target = s.vm.TargetName()
	v.TargetRow = targetRow(s.app.workspace, w.Collection(), w.Folder())
	v.Previewed = w.Summary() != "" // the summary exists once a preview is shown
	v.Duplicates = []ImportDupView{}
	for _, d := range w.Duplicates() {
		v.Duplicates = append(v.Duplicates, ImportDupView{Rel: d.Rel, Name: d.Name, BaseName: d.BaseName, SamePath: d.SamePath, Action: d.Action, Proposed: d.Proposed, Why: d.Why})
	}
	v.Undoable, v.Notice = w.Undoable(), w.Notice()
	for _, k := range flowi.ImportKinds() {
		v.Kinds = append(v.Kinds, ImportKindView{ID: string(k.Kind), Label: k.Label, Group: k.Group, Source: string(k.Source), Overlay: vm.SupportsOverlay(k.Kind)})
	}
	for _, c := range w.Choices() {
		v.Collections = append(v.Collections, Choice{ID: string(c.ID), Label: c.Name, Path: c.Name})
	}
	for _, l := range w.Lossy() {
		v.Lossy = append(v.Lossy, ImportLossView{Text: l.Text, Lines: nonNil(l.Lines)})
	}
	for _, u := range w.SetUp() {
		v.SetUp = append(v.SetUp, ImportSetUpView{Label: u.Label, Name: u.Name, Text: u.Text, Secret: u.Secret, Environment: u.Environment})
	}
	for _, r := range w.Rows() {
		v.Files = append(v.Files, ImportFileView{Rel: r.Rel, Exists: r.Exists, Remove: r.Remove, Kind: string(r.Kind), Name: r.Name, Status: fileStatus(r), ExistingName: r.ExistingName, Verb: r.Verb, Left: r.Left})
	}
	for _, it := range w.Items() {
		item := ImportItemView{Name: it.Name, Skipped: it.Skipped, Problems: []ImportProblemView{}}
		for _, p := range it.Problems {
			item.Problems = append(item.Problems, ImportProblemView{Severity: p.Severity, Text: p.Text, Hint: p.Hint, Where: p.Where, Excerpt: p.Excerpt})
		}
		v.Items = append(v.Items, item)
	}
	return v
}

// fileStatus says what the import does to a file by itself: write a new one, find the same, change one, remove one.
func fileStatus(r vm.ImportRow) string {
	switch {
	case r.Remove:
		return "remove"
	case !r.Exists:
		return "new"
	case r.Same:
		return "same"
	}
	return "differs"
}

// targetRow is the row of the Import into dialog for a collection and a folder of its requests ("" for the top): the
// collection's own row, else the row of the folder, found at any depth. "" when the collection is not chosen.
func targetRow(ws *vm.Workspace, collection model.ID, folder string) string {
	for _, id := range ws.Children("") {
		n := ws.Node(id)
		if n.Kind != vm.NodeCollection || n.Collection != collection {
			continue
		}
		if folder == "" {
			return id
		}
		if row, ok := findFolder(ws, id, folder); ok {
			return row
		}
		return id // a folder the import will make: the dialog shows its collection
	}
	return ""
}

// findFolder walks the rows below row for the folder of the requests tree at path.
func findFolder(ws *vm.Workspace, row, path string) (string, bool) {
	for _, id := range ws.Children(row) {
		n := ws.Node(id)
		if n.Kind == vm.NodeFolder && n.Tree == "requests" && n.Path == path {
			return id, true
		}
		if n.Kind == vm.NodeRequestsGroup || n.Kind == vm.NodeFolder {
			if found, ok := findFolder(ws, id, path); ok {
				return found, true
			}
		}
	}
	return "", false
}
