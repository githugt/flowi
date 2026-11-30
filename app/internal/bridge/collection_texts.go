// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// SpecTextFieldView is one text of the API or of an operation of a kept description.
type SpecTextFieldView struct {
	Name     string `json:"name"`     // title or description; summary or description
	Value    string `json:"value"`    // what it says with the edits
	Original string `json:"original"` // what it says without Flowi's edits
	Edited   bool   `json:"edited"`
}

// SpecTextView is the texts of the API or of one operation.
type SpecTextView struct {
	Item        string              `json:"item"` // "info", or "METHOD /path"
	Label       string              `json:"label"`
	OperationID string              `json:"operationId"`
	Fields      []SpecTextFieldView `json:"fields"`
}

// SpecTexts lists the texts of the kept description name that the page can edit.
func (s *CollectionService) SpecTexts(collection, name string) ([]SpecTextView, error) {
	out := []SpecTextView{}
	if s.app.specs == nil {
		return out, errNoSpecs
	}
	var texts []flowi.SpecText
	var err error
	s.app.actor.Do(func() { texts, err = s.app.specs.SpecTexts(model.ID(collection), name) })
	if err != nil {
		return nil, fmt.Errorf("reading the texts of %s: %w", name, err)
	}
	for _, t := range texts {
		v := SpecTextView{Item: t.Item, Label: t.Label, OperationID: t.OperationID, Fields: []SpecTextFieldView{}}
		for _, f := range t.Fields {
			v.Fields = append(v.Fields, SpecTextFieldView{Name: f.Name, Value: f.Value, Original: f.Original, Edited: f.Edited})
		}
		out = append(out, v)
	}
	return out, nil
}

// SetSpecText saves a text of the kept description name to its edits overlay (the text as it was written in the
// description removes the edit). The description itself and the collection's requests are not changed: the requests
// follow at the next Update from spec. The workspace is read again so the findings follow at once.
func (s *CollectionService) SetSpecText(collection, name, item, field, value string) error {
	if s.app.specs == nil {
		return errNoSpecs
	}
	var err error
	s.app.actor.Do(func() {
		if err = s.app.specs.SetSpecText(model.ID(collection), name, item, field, value); err == nil {
			s.app.workspace.Load()
		}
	})
	if err != nil {
		return fmt.Errorf("saving the text: %s", vm.ErrorText(err))
	}
	return nil
}
