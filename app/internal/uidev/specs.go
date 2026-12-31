// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// Specs is bridge.SpecOverlays over one made-up kept description, shop: its texts can be edited, in memory, and the
// rest of what the window asks of kept descriptions answers "nothing". Nothing is written.
type Specs struct {
	mu    sync.Mutex
	edits map[[2]string]string // item, field -> edited text
}

// NewSpecs returns the made-up kept descriptions.
func NewSpecs() *Specs { return &Specs{edits: map[[2]string]string{}} }

var errMadeUp = errors.New("not available in the made-up workspace")

// shopTexts are what the description says: item, label, operation id, then the fields' texts.
type shopText struct {
	item, label, id string
	fields          [][2]string // name, text
}

func shopTexts() []shopText {
	return []shopText{
		{flowi.SpecTextInfo, "The API", "", [][2]string{{"title", "Shop"}, {"description", ""}}},
		{"GET /orders", "GET /orders", "listOrders", [][2]string{{"summary", "List orders"}, {"description", "Orders, newest first."}}},
		{"POST /orders", "POST /orders", "createOrder", [][2]string{{"summary", ""}, {"description", ""}}},
		{"GET /orders/{id}", "GET /orders/{id}", "getOrder", [][2]string{{"summary", "One order"}, {"description", ""}}},
		{"DELETE /orders/{id}", "DELETE /orders/{id}", "", [][2]string{{"summary", "Cancel an order"}, {"description", "Only while it is not shipped."}}},
	}
}

// KeptSpecs is the one description the made-up collection keeps.
func (s *Specs) KeptSpecs(model.ID) ([]flowi.KeptSpec, error) {
	return []flowi.KeptSpec{{Name: "shop", Rel: "descriptions/shop.openapi.yaml", Edits: "/made-up/descriptions/shop.edits.overlay.yaml"}}, nil
}

// SpecTexts are the made-up description's texts with the edits made so far.
func (s *Specs) SpecTexts(_ model.ID, name string) ([]flowi.SpecText, error) {
	if name != "shop" {
		return nil, flowi.ErrNotFromSpec
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []flowi.SpecText
	for _, t := range shopTexts() {
		st := flowi.SpecText{Item: t.item, Label: t.label, OperationID: t.id}
		for _, f := range t.fields {
			if f[0] == "summary" && t.item != flowi.SpecTextInfo { // the label is what the sidebar calls the request, as in the real list
				name := f[1]
				if e, ok := s.edits[[2]string{t.item, f[0]}]; ok {
					name = e
				}
				if name = cmp.Or(strings.TrimSpace(name), t.id); name != "" {
					st.Label = name + " (" + t.item + ")"
				}
			}
			v, edited := f[1], false
			if e, ok := s.edits[[2]string{t.item, f[0]}]; ok {
				v, edited = e, e != f[1]
			}
			st.Fields = append(st.Fields, flowi.SpecTextField{Name: f[0], Value: v, Original: f[1], Edited: edited})
		}
		out = append(out, st)
	}
	return out, nil
}

// SetSpecText remembers an edit until the app closes.
func (s *Specs) SetSpecText(_ model.ID, name, item, field, value string) error {
	if name != "shop" {
		return flowi.ErrNotFromSpec
	}
	i := slices.IndexFunc(shopTexts(), func(t shopText) bool { return t.item == item })
	if i < 0 || !slices.ContainsFunc(shopTexts()[i].fields, func(f [2]string) bool { return f[0] == field }) {
		return fmt.Errorf("no %s of %s: %w", field, item, flowi.ErrSpecText)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.edits[[2]string{item, field}] = value
	return nil
}

// SpecOrigin says no request comes from the description.
func (s *Specs) SpecOrigin(flowi.RequestTarget, string) (flowi.SpecOrigin, error) {
	return flowi.SpecOrigin{}, flowi.ErrNotFromSpec
}

// PreviewSpecOverlay is not available here.
func (s *Specs) PreviewSpecOverlay(flowi.RequestTarget, model.RequestVersion) (flowi.OverlayPlan, error) {
	return flowi.OverlayPlan{}, errMadeUp
}

// ApplySpecOverlay is not available here.
func (s *Specs) ApplySpecOverlay(flowi.OverlayPlan, []int) error { return errMadeUp }

// PreviewSpecUpdate answers for the kept copy with a plan that changes nothing, so a card reads "spec up to date"; a
// newer document is not something the fake can compare.
func (s *Specs) PreviewSpecUpdate(_ model.ID, _ string, data []byte) (flowi.ImportPlan, error) {
	if data != nil {
		return flowi.ImportPlan{}, errMadeUp
	}
	return flowi.ImportPlan{}, nil
}

// SyncSpec is not available here.
func (s *Specs) SyncSpec(model.ID, string, []byte) (flowi.SpecSync, error) {
	return flowi.SpecSync{}, errMadeUp
}

// ApplySpecSync is not available here.
func (s *Specs) ApplySpecSync(flowi.SpecSync, bool) error { return errMadeUp }

// ApplyImport is not available here.
func (s *Specs) ApplyImport(flowi.ImportPlan, flowi.ApplyOptions) error { return errMadeUp }
