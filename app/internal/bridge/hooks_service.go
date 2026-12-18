// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"

	flowi "github.com/githugt/flowi/lib"

	"github.com/githugt/flowi/app/internal/vm"
)

// HooksView is the editor of a request's own hooks: the pre and post steps
// are two flow documents, edited with the flow editor's commands.
type HooksView struct {
	Request    string   `json:"request"` // the request row it belongs to
	Pre        string   `json:"pre"`     // the flow row of the pre-hooks document
	Post       string   `json:"post"`
	Message    string   `json:"message"`    // the flow row of the message hooks: they run for each message a message request keeps
	OthersPre  int      `json:"othersPre"`  // hook steps that run but are not edited here
	OthersPost int      `json:"othersPost"` // likewise
	OthersMsg  int      `json:"othersMessage"`
	ShowMsg    bool     `json:"showMessage"` // the request receives messages (or already has message hooks), so the section is shown
	Dirty      bool     `json:"dirty"`
	Blueprints []Choice `json:"blueprints"` // hook blueprints that can be added
}

type openHooks struct {
	editor *vm.HookEditor
}

// HooksService edits the hooks a request declares itself.
type HooksService struct {
	app   *App
	hooks map[string]*openHooks // by request row; used on the actor only
}

// newHooksService builds the service for the hook editor.
func newHooksService(a *App) *HooksService {
	return &HooksService{app: a, hooks: map[string]*openHooks{}}
}

func hookRow(request string, p vm.HookPhase) string { return "hooks:" + request + ":" + string(p) }

// extractedFor lists the names the nodes of the document under row can read from the request's extract: block:
// those of the request when row is its post-hooks, none for any other row (nothing is extracted before the
// response, and a message hook runs once per message). Call it on the actor.
func (s *HooksService) extractedFor(row string) []string {
	for request, h := range s.hooks {
		if row == hookRow(request, vm.PhasePost) {
			return h.editor.Extracted()
		}
	}
	return nil
}

// defaultsFor lists the request's own variables that the hooks of the document under row can read: every phase of
// the request sees them. Nothing for a row that is not a hook document. Call it on the actor.
func (s *HooksService) defaultsFor(row string) []string {
	for request, h := range s.hooks {
		for _, p := range vm.HookPhases() {
			if row == hookRow(request, p) {
				return h.editor.Defaults()
			}
		}
	}
	return nil
}

// keptTargetFor is the request whose hook document is under row, whose kept names (the names other sends keep, which
// every phase reads) are then read from the library: not on the actor. False for a row that is not a hook document.
// Call it on the actor.
func (s *HooksService) keptTargetFor(row string) (flowi.RequestTarget, bool) {
	for request := range s.hooks {
		for _, p := range vm.HookPhases() {
			if row != hookRow(request, p) {
				continue
			}
			if o, ok := s.app.Requests().reqs[request]; ok {
				return o.req.Target(), true
			}
		}
	}
	return flowi.RequestTarget{}, false
}

// Open opens the hooks of an open request. Its two documents are then open
// in the flow service under the rows in the view.
func (s *HooksService) Open(request string) (HooksView, error) {
	var v HooksView
	var err error
	s.app.actor.Do(func() {
		if h, ok := s.hooks[request]; ok {
			v = s.view(request, h)
			return
		}
		o, ok := s.app.Requests().reqs[request]
		if !ok {
			err = fmt.Errorf("open the request first")
			return
		}
		h := &openHooks{editor: vm.NewHookEditor(s.app.backend, s.app.worker, o.req)}
		for _, p := range vm.HookPhases() {
			row, doc := hookRow(request, p), h.editor.Doc(p)
			s.app.Flows().adopt(row, doc)
			doc.OnChange(func() { s.app.emit("hooks", s.view(request, h)) })
		}
		s.hooks[request] = h
		v = s.view(request, h)
	})
	return v, err
}

// Close closes the hook editor, dropping unsaved edits.
func (s *HooksService) Close(request string) {
	s.app.actor.Do(func() {
		if _, ok := s.hooks[request]; !ok {
			return
		}
		for _, p := range vm.HookPhases() {
			delete(s.app.Flows().docs, hookRow(request, p))
		}
		delete(s.hooks, request)
	})
}

// Save writes the edited hooks into the request and saves it. It returns
// "" when saved, "drops-comments" when the file's comments would be lost
// (call SaveDroppingComments to go on), or the problem.
func (s *HooksService) Save(request string) string { return s.save(request, false) }

// SaveDroppingComments saves although the request file's comments are lost.
func (s *HooksService) SaveDroppingComments(request string) string { return s.save(request, true) }

func (s *HooksService) save(request string, drop bool) string {
	w := s.app.watch()
	ch := make(chan error, 1)
	s.app.actor.Do(func() {
		h, ok := s.hooks[request]
		if !ok {
			ch <- errors.New("the hook editor is not open")
			return
		}
		h.editor.Save(drop, func(err error) { ch <- err })
	})
	err, werr := await(w, ch)
	if werr != nil {
		return vm.ErrorText(werr)
	}
	switch {
	case err == nil:
		return ""
	case vm.IsDropsComments(err):
		return "drops-comments"
	}
	return vm.ErrorText(err)
}

// AddBlueprint appends a hook blueprint's steps to its phase.
func (s *HooksService) AddBlueprint(request, key string) {
	s.app.actor.Do(func() {
		h, ok := s.hooks[request]
		if !ok {
			return
		}
		for _, bp := range h.editor.Blueprints(s.app.workspace) {
			if blueprintKey(bp) == key {
				h.editor.InsertBlueprint(bp)
			}
		}
	})
}

// Blueprints lists the hook blueprints that can be added to a request, for the Hooks section's "Add from a blueprint".
func (s *HooksService) Blueprints() []Choice {
	out := []Choice{}
	s.app.actor.Do(func() {
		for _, bp := range vm.HookBlueprints(s.app.workspace) {
			out = append(out, Choice{ID: blueprintKey(bp), Label: bp.Name + " (" + bp.Phase + ")", Path: bp.Path})
		}
	})
	return out
}

// AddBlueprintNow adds a hook blueprint's steps to an open request and saves it, without the hook editor: the
// Hooks section of the request uses it. It returns "" when added, "drops-comments" when the file's comments
// would be lost (call it again with dropComments), "editor-open" when the request's hook editor is open (add it
// there, or save and close it first), or the problem.
func (s *HooksService) AddBlueprintNow(request, key string, dropComments bool) string {
	w := s.app.watch()
	ch := make(chan error, 1)
	s.app.actor.Do(func() {
		if _, open := s.hooks[request]; open {
			ch <- errEditorOpen
			return
		}
		o, ok := s.app.Requests().reqs[request]
		if !ok {
			ch <- errors.New("open the request first")
			return
		}
		for _, bp := range vm.HookBlueprints(s.app.workspace) {
			if blueprintKey(bp) == key {
				editor := vm.NewHookEditor(s.app.backend, s.app.worker, o.req)
				editor.InsertBlueprint(bp)
				editor.Save(dropComments, func(err error) { ch <- err })
				return
			}
		}
		ch <- errors.New("that blueprint is gone")
	})
	err, werr := await(w, ch)
	switch {
	case werr != nil:
		return vm.ErrorText(werr)
	case err == nil:
		return ""
	case errors.Is(err, errEditorOpen):
		return "editor-open"
	case vm.IsDropsComments(err):
		return "drops-comments"
	}
	return vm.ErrorText(err)
}

var errEditorOpen = errors.New("the hook editor is open for this request")

func (s *HooksService) view(request string, h *openHooks) HooksView {
	v := HooksView{
		Request: request, Pre: hookRow(request, vm.PhasePre), Post: hookRow(request, vm.PhasePost), Message: hookRow(request, vm.PhaseMessage),
		OthersPre: h.editor.Others(vm.PhasePre), OthersPost: h.editor.Others(vm.PhasePost), OthersMsg: h.editor.Others(vm.PhaseMessage),
		ShowMsg: h.editor.ShowsMessages(), Dirty: h.editor.Dirty(), Blueprints: []Choice{},
	}
	for _, bp := range h.editor.Blueprints(s.app.workspace) {
		v.Blueprints = append(v.Blueprints, Choice{ID: blueprintKey(bp), Label: bp.Name + " (" + bp.Phase + ")", Path: bp.Path})
	}
	return v
}
