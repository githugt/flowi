// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// A request imported from a spec kept in its collection can save its edits
// to the spec, as an overlay beside it; the window marks the fields
// overlays set and updates the collection from the spec again. The
// view-model's backend knows none of this, so the workspace is handed in
// apart (WithSpecOverlays), as for the workspace's own file.

// SpecOverlays is what the window needs of the workspace's kept specs.
type SpecOverlays interface {
	SpecOrigin(t flowi.RequestTarget, label string) (flowi.SpecOrigin, error)
	PreviewSpecOverlay(t flowi.RequestTarget, v model.RequestVersion) (flowi.OverlayPlan, error)
	ApplySpecOverlay(p flowi.OverlayPlan, chosen []int) error
	KeptSpecs(collection model.ID) ([]flowi.KeptSpec, error)
	PreviewSpecUpdate(collection model.ID, name string, data []byte) (flowi.ImportPlan, error)
	// SyncSpec says what a newer version of the kept spec name changes and reaches; ApplySpecSync writes it.
	SyncSpec(collection model.ID, name string, next []byte) (flowi.SpecSync, error)
	ApplySpecSync(s flowi.SpecSync, confirmed bool) error
	ApplyImport(p flowi.ImportPlan, o flowi.ApplyOptions) error
	SpecTexts(collection model.ID, name string) ([]flowi.SpecText, error)
	SetSpecText(collection model.ID, name, item, field, value string) error
}

// WithSpecOverlays lets the window save edits to spec overlays and update
// collections from their specs.
func WithSpecOverlays(s SpecOverlays) Option {
	return func(o *appOptions) { o.specs = s }
}

var errNoSpecs = errors.New("specs are not available here")

// fetchTimeout bounds downloading a newer spec for Update from spec.
const fetchTimeout = 30 * time.Second

// OverlayFieldView is a field of the request an overlay sets.
type OverlayFieldView struct {
	Section string `json:"section"` // docs, body, query or header
	Key     string `json:"key"`     // the parameter's name; "" for docs and body
	File    string `json:"file"`    // the overlay, relative to the collection
}

// SpecOriginView is the kept spec a request comes from; Spec is "" when it
// comes from none.
type SpecOriginView struct {
	Spec       string             `json:"spec"`
	Name       string             `json:"name"`
	Collection string             `json:"collection"`
	Fields     []OverlayFieldView `json:"fields"`
}

// OverlayChangeView is one change saving to the overlay would make.
type OverlayChangeView struct {
	What   string `json:"what"`
	Target string `json:"target"`
	Saved  bool   `json:"saved"` // the overlay already has it
}

// OverlayNoteView is an edit the overlay does not carry, and why.
type OverlayNoteView struct {
	What string `json:"what"`
	Why  string `json:"why"`
}

// OverlayPreviewView is what Save to spec overlay would write.
type OverlayPreviewView struct {
	Spec       string              `json:"spec"`
	Edits      string              `json:"edits"` // the overlay it writes, relative to the collection
	Changes    []OverlayChangeView `json:"changes"`
	NotCarried []OverlayNoteView   `json:"notCarried"`
}

// SpecOrigin says which kept spec the request's selected version comes
// from, and which of its fields overlays set.
func (s *RequestService) SpecOrigin(node string) SpecOriginView {
	v := SpecOriginView{Fields: []OverlayFieldView{}}
	if s.app.specs == nil {
		return v
	}
	// The request is read on the actor and the spec is read here, off it: reading it is disk and parsing.
	var t flowi.RequestTarget
	var label string
	found := false
	s.with(node, func(o *openRequest) { t, label, found = o.req.Target(), o.req.SelectedLabel(), true })
	if !found {
		return v
	}
	origin, err := s.app.specs.SpecOrigin(t, label)
	if err != nil {
		return v // from no spec (ErrNotFromSpec), or one that no longer reads: nothing to mark
	}
	v.Spec, v.Name, v.Collection = origin.Spec, origin.Name, string(t.Collection)
	for _, f := range origin.Fields {
		v.Fields = append(v.Fields, OverlayFieldView{Section: f.Section, Key: f.Key, File: f.File})
	}
	return v
}

// PreviewOverlay says what saving the selected version, as edited, to its
// spec's overlay would change.
func (s *RequestService) PreviewOverlay(node string) (OverlayPreviewView, error) {
	var view OverlayPreviewView
	plan, err := s.overlayPlan(node)
	if err != nil {
		return view, err
	}
	view = OverlayPreviewView{Spec: plan.Spec.Rel, Edits: "descriptions/" + filepath.Base(plan.Spec.Edits),
		Changes: []OverlayChangeView{}, NotCarried: []OverlayNoteView{}}
	for _, ch := range plan.Changes {
		view.Changes = append(view.Changes, OverlayChangeView{What: ch.What, Target: ch.Target, Saved: ch.Saved})
	}
	for _, n := range plan.NotCarried {
		view.NotCarried = append(view.NotCarried, OverlayNoteView{What: n.What, Why: n.Why})
	}
	return view, nil
}

// OverlayYAML is the overlay as it would be written with the chosen
// changes (indexes into PreviewOverlay's).
func (s *RequestService) OverlayYAML(node string, chosen []int) (string, error) {
	plan, err := s.overlayPlan(node)
	if err != nil {
		return "", err
	}
	return plan.YAML(chosen)
}

// SaveToOverlay saves the request, then writes the chosen changes to its
// spec's overlay. The outcome is a notice; "spec-origin" says the request's
// markers changed.
func (s *RequestService) SaveToOverlay(node string, chosen []int) error {
	plan, err := s.overlayPlan(node)
	if err != nil {
		return err
	}
	s.with(node, func(o *openRequest) {
		o.req.SaveThen(false, func() {
			// Writing the overlay is disk: it runs on the worker, not on the UI goroutine this callback is called on.
			s.app.worker.Post(func() {
				if err := s.app.specs.ApplySpecOverlay(plan, chosen); err != nil {
					s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)})
					return
				}
				s.app.emit("notice", Notice{Level: "info", Text: "Saved, and written to " + "descriptions/" + filepath.Base(plan.Spec.Edits)})
				s.app.emit("spec-origin", node)
			})
		})
	})
	return nil
}

// overlayPlan previews the selected version, as edited, against its spec.
func (s *RequestService) overlayPlan(node string) (flowi.OverlayPlan, error) {
	if s.app.specs == nil {
		return flowi.OverlayPlan{}, errNoSpecs
	}
	var t flowi.RequestTarget
	var cur model.RequestVersion
	found := false
	s.with(node, func(o *openRequest) { t, cur, found = o.req.Target(), o.req.Current(), true })
	if !found {
		return flowi.OverlayPlan{}, fmt.Errorf("previewing the spec overlay: request %s is not open", node)
	}
	// The preview reads the spec: off the actor.
	plan, err := s.app.specs.PreviewSpecOverlay(t, cur)
	if err != nil {
		return flowi.OverlayPlan{}, fmt.Errorf("previewing the spec overlay: %w", err)
	}
	return plan, nil
}

// KeptSpecView is a spec kept in a collection.
type KeptSpecView struct {
	Name     string   `json:"name"`
	Spec     string   `json:"spec"`     // relative to the collection
	Overlays []string `json:"overlays"` // relative to the collection, in the order they apply, the edits last
}

// SpecUpdateView is the preview of Update from spec, and what Check for changes shows.
type SpecUpdateView struct {
	Spec    string   `json:"spec"`
	Added   []string `json:"added"`   // files the update adds
	Changed []string `json:"changed"` // files it rewrites
	Removed []string `json:"removed"` // files it removes
	Notes   []string `json:"notes"`   // what did not carry over, and edits kept where the spec changed too
	// Source is what the preview is of: "" for the kept copy, else the file or address of the newer spec. Update
	// passes it back, and is refused if it is not what was previewed.
	Source string `json:"source"`
	// Review is what the newer spec changes in the API and what each change reaches in the collection.
	Review SpecReviewView `json:"review"`
}

// pendingSpecUpdate is the last previewed update, applied by ApplySpecUpdate.
type pendingSpecUpdate struct {
	collection, name string
	source           string // what was previewed, as the person gave it
	plan             flowi.ImportPlan
	sync             *flowi.SpecSync // the comparison with a newer spec; nil for the kept copy
}

// KeptSpecs lists the specs kept in a collection.
func (s *ManagerService) KeptSpecs(collection string) ([]KeptSpecView, error) {
	out := []KeptSpecView{}
	if s.app.specs == nil {
		return out, nil
	}
	specs, err := s.app.specs.KeptSpecs(model.ID(collection)) // reads files: off the actor
	if err != nil {
		return nil, fmt.Errorf("listing the kept specs: %w", err)
	}
	for _, k := range specs {
		v := KeptSpecView{Name: k.Name, Spec: k.Rel, Overlays: []string{}}
		for _, o := range k.Overlays {
			v.Overlays = append(v.Overlays, "descriptions/"+filepath.Base(o))
		}
		if _, err := os.Stat(k.Edits); err == nil {
			v.Overlays = append(v.Overlays, "descriptions/"+filepath.Base(k.Edits))
		}
		out = append(out, v)
	}
	return out, nil
}

// PreviewSpecUpdate previews importing the kept spec name again: from the
// kept copy when source is "", else from a newer document at source (a
// file or an http(s) URL), which then becomes the kept copy. For a newer
// spec the preview is a review: what changes in the API, which of it breaks a
// caller, and what each change reaches in the collection's requests and flows.
func (s *ManagerService) PreviewSpecUpdate(collection, name, source string) (SpecUpdateView, error) {
	v, p, err := s.review(collection, name, source)
	if err != nil {
		return SpecUpdateView{}, err
	}
	s.app.actor.Do(func() { s.pending = p })
	return v, nil
}

// CheckSpecChanges is the review of a newer spec and nothing more: it prepares nothing to write, so it can be shown
// to anyone who may only look. Update from spec begins the same way.
func (s *ManagerService) CheckSpecChanges(collection, name, source string) (SpecUpdateView, error) {
	if strings.TrimSpace(source) == "" {
		return SpecUpdateView{}, errors.New("choose the newer spec to compare with")
	}
	v, _, err := s.review(collection, name, source)
	return v, err
}

// review reads the newer spec (or the kept copy, for ""), compares it with the kept one and plans the update.
func (s *ManagerService) review(collection, name, source string) (SpecUpdateView, *pendingSpecUpdate, error) {
	if s.app.specs == nil {
		return SpecUpdateView{}, nil, errNoSpecs
	}
	source = strings.TrimSpace(source)
	data, err := readSource(source)
	if err != nil {
		return SpecUpdateView{}, nil, err
	}
	p := &pendingSpecUpdate{collection: collection, name: name, source: source}
	var v SpecUpdateView
	if source == "" {
		// Reads and parses the spec: off the actor. The kept copy is not compared with anything.
		if p.plan, err = s.app.specs.PreviewSpecUpdate(model.ID(collection), name, nil); err != nil {
			return SpecUpdateView{}, nil, fmt.Errorf("previewing the update: %w", err)
		}
		v = specUpdateView(name, p.plan)
		v.Review = keptCopyReview(name, p.plan)
	} else {
		// Before: "Spec change" (what breaks) and "Update from spec" (what files change) were two previews, and neither
		// said which change breaks a caller or what it reaches. One comparison gives both.
		sync, err := s.app.specs.SyncSpec(model.ID(collection), name, data)
		if err != nil {
			return SpecUpdateView{}, nil, fmt.Errorf("previewing the update: %w", err)
		}
		p.plan, p.sync = sync.Plan, &sync
		v = specUpdateView(name, p.plan)
		v.Review = reviewOf(name, source, sync)
	}
	v.Source = source
	return v, p, nil
}

// ApplySpecUpdate applies the update last previewed for the spec, replacing
// the files it rewrites (requests are merged with their edits). source is the
// one the preview was of: an update never applies a different document than the
// one the person looked at. A newer spec with breaking changes is applied only
// when confirmed says the person read them.
func (s *ManagerService) ApplySpecUpdate(collection, name, source string, confirmed bool) error {
	var err error
	var pending *pendingSpecUpdate
	s.app.actor.Do(func() {
		p := s.pending
		switch {
		case p == nil || p.collection != collection || p.name != name:
			err = errors.New("preview the update first")
			return
		case p.source != strings.TrimSpace(source):
			err = errors.New("the source is not the one previewed: preview the update again")
			return
		case p.sync != nil && p.sync.Breaking > 0 && !confirmed:
			err = errors.New("the newer spec has breaking changes: confirm that you have read them first")
			return
		}
		s.pending = nil
		pending = p
	})
	if err == nil && pending.sync != nil {
		err = s.app.specs.ApplySpecSync(*pending.sync, true) // writes the files: off the actor
	} else if err == nil {
		err = s.app.specs.ApplyImport(pending.plan, flowi.ApplyOptions{Overwrite: true})
	}
	if err != nil {
		return fmt.Errorf("updating from the spec: %w", err)
	}
	return nil
}

// readSource reads a newer spec: nil for "" (the kept copy).
func readSource(source string) ([]byte, error) {
	switch {
	case source == "":
		return nil, nil
	case strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://"):
		ctx, cancel := context.WithTimeoutCause(context.Background(), fetchTimeout, errors.New("downloading the spec took too long"))
		defer cancel()
		data, _, err := flowi.FetchImportSource(ctx, source)
		if err != nil {
			return nil, fmt.Errorf("downloading %s: %w", redactedAddress(source), err)
		}
		return data, nil
	}
	data, err := os.ReadFile(filepath.Clean(source))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", source, err)
	}
	return data, nil
}

// redactedAddress is an address as it can be shown: a password in it is hidden.
func redactedAddress(source string) string {
	u, err := url.Parse(source)
	if err != nil {
		return "the address"
	}
	return u.Redacted()
}

func specUpdateView(name string, plan flowi.ImportPlan) SpecUpdateView {
	v := SpecUpdateView{Spec: name, Added: []string{}, Changed: []string{}, Removed: []string{}, Notes: []string{}, Review: SpecReviewView{Changes: []SpecChangeItemView{}, Summary: []SpecSummaryRowView{}}}
	for _, f := range plan.Files {
		switch {
		case f.Same:
			continue // written back as it is
		case f.Remove:
			v.Removed = append(v.Removed, f.Rel)
		case f.Exists:
			v.Changed = append(v.Changed, f.Rel)
		default:
			v.Added = append(v.Added, f.Rel)
		}
	}
	for _, d := range plan.Diags {
		msg, _ := diag.English().Message(d) // a code without English text shows as its code
		if msg == "" {
			msg = string(d.Code)
		}
		v.Notes = append(v.Notes, msg)
	}
	return v
}
