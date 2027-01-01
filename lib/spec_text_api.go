// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"

	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
	"github.com/githugt/flowi/lib/store"
)

// The texts of a kept OpenAPI description (the API's title and description, each operation's summary and description)
// can be edited without touching the description: an edit is saved to the description's edits overlay
// (<name>.edits.overlay.yaml), the same file a request's edits go to, so a re-import, a colleague's import or another
// tool reading the description sees it. The spec linter reads the description with its overlays, so an edit that fills
// in a missing text clears the finding.

// SpecTextInfo is the item of the API itself in Specs.Texts; an operation is "METHOD /path".
const SpecTextInfo = "info"

// ErrSpecText is returned for a text that cannot be edited.
var ErrSpecText = errors.New("that text cannot be edited here")

// textEditMark starts the description of an overlay action made by Specs.SetText, so saving a request to its overlay
// leaves it alone, and a person reading the overlay knows where it came from.
const textEditMark = "Text edited in Flowi: "

// SpecTextField is one text of a SpecText.
type SpecTextField struct {
	Name     string // title or description of the API; summary or description of an operation
	Value    string // what the description says with all of its overlays
	Original string // what it says with its kept overlays but not Flowi's edits
	Edited   bool   // the edits overlay changes it
}

// SpecText is the editable texts of the API itself or of one of its operations.
type SpecText struct {
	Item        string // SpecTextInfo, or "METHOD /path"
	Label       string // "The API", or the operation named as its request is (summary, then operationId, then Item) with Item after it
	OperationID string // "" for the API and for an operation without one
	Fields      []SpecTextField
}

// infoFields and operationFields are the texts that can be edited.
func infoFields() []string      { return []string{"title", "description"} }
func operationFields() []string { return []string{"summary", "description"} }

// Texts lists the texts of the kept OpenAPI description called name: the API's, then each operation's, in the
// order the description has them. A Swagger 2.0 description is ErrSwagger2 (convert it first).
func (fa Specs) Texts(collection model.ID, name string) ([]SpecText, error) {
	w := fa.w

	m, err := w.keptMatch(collection, name)
	if err != nil {
		return nil, err
	}
	now, err := m.overlaid(m.editActions())
	if err != nil {
		return nil, err
	}
	orig, err := m.overlaid(nil)
	if err != nil {
		return nil, err
	}
	return textsOf(now, orig)
}

// SetText saves the text field of item in the description called name to its edits overlay: a text that is not
// what the description says without the edits is written, and one that is the same again is taken out, so editing a
// text back to its original leaves no trace. The description itself is not changed.
func (fa Specs) SetText(collection model.ID, name, item, field, value string) error {
	w := fa.w

	m, err := w.keptMatch(collection, name)
	if err != nil {
		return err
	}
	now, err := m.overlaid(m.editActions())
	if err != nil {
		return err
	}
	orig, err := m.overlaid(nil)
	if err != nil {
		return err
	}
	target, original, err := textTarget(now, orig, item, field)
	if err != nil {
		return err
	}
	actions := withTextEdit(m.editActions(), target, field, value, original)
	after, err := m.overlaid(actions)
	if err != nil {
		return err
	}
	// An action whose target matches nothing is only a warning, so look at what the description says now.
	if texts, err := textsOf(after, orig); err != nil || textValue(texts, item, field) != value {
		return fmt.Errorf("saving the %s of %s to the overlay had no effect on the description: %w", field, item, ErrSpecText)
	}
	return writeEdits(m.kept, actions)
}

// keptMatch reads the kept description called name.
func (w *Workspace) keptMatch(collection model.ID, name string) (specMatch, error) {
	specs, err := w.Specs().Kept(collection)
	if err != nil {
		return specMatch{}, err
	}
	i := slices.IndexFunc(specs, func(k KeptSpec) bool { return k.Name == name })
	if i < 0 {
		return specMatch{}, fmt.Errorf("the collection keeps no description called %q: %w", name, ErrNotFromSpec)
	}
	return readSpec(specs[i])
}

// textsOf reads the texts of the description now and, beside them, what it said without the edits.
func textsOf(now, orig []byte) ([]SpecText, error) {
	nowOps, err := openapi.OperationsOf(now)
	if err != nil {
		return nil, err
	}
	origOps, err := openapi.OperationsOf(orig)
	if err != nil {
		return nil, err
	}
	nowInfo, origInfo := infoOf(now), infoOf(orig)
	out := []SpecText{{Item: SpecTextInfo, Label: "The API"}}
	for _, f := range infoFields() {
		out[0].Fields = append(out[0].Fields, textField(f, nowInfo[f], origInfo[f]))
	}
	for _, op := range nowOps {
		item := operationItem(op)
		t := SpecText{Item: item, Label: operationLabel(textOf(op.Op["summary"]), op.OperationID, item), OperationID: op.OperationID}
		var before map[string]any
		if j := slices.IndexFunc(origOps, func(o openapi.OperationRef) bool { return operationItem(o) == item }); j >= 0 {
			before = origOps[j].Op
		}
		for _, f := range operationFields() {
			t.Fields = append(t.Fields, textField(f, op.Op[f], before[f]))
		}
		out = append(out, t)
	}
	return out, nil
}

func textField(name string, now, orig any) SpecTextField {
	v, o := textOf(now), textOf(orig)
	return SpecTextField{Name: name, Value: v, Original: o, Edited: v != o}
}

func textOf(v any) string {
	s, _ := v.(string)
	return s
}

// operationLabel names an operation as its request is named in the sidebar: by its summary, else its operationId, with
// the method and path after it. An operation with neither is the method and path alone.
//
// Before: the list of operations said "GET /events" for the request the sidebar calls "Listen to the event stream".
func operationLabel(summary, operationID, item string) string {
	name := strings.TrimSpace(summary)
	if name == "" {
		name = operationID
	}
	if name == "" || name == item {
		return item
	}
	return name + " (" + item + ")"
}

func operationItem(op openapi.OperationRef) string { return strings.ToUpper(op.Method) + " " + op.Path }

// infoOf is the description's info object.
func infoOf(doc []byte) map[string]any {
	var root map[string]any
	if err := yaml.Unmarshal(doc, &root); err != nil {
		return nil
	}
	info, _ := root["info"].(map[string]any)
	return info
}

func textValue(texts []SpecText, item, field string) string {
	for _, t := range texts {
		if t.Item != item {
			continue
		}
		for _, f := range t.Fields {
			if f.Name == field {
				return f.Value
			}
		}
	}
	return ""
}

// textTarget is the JSONPath of item and what field says there without the edits.
func textTarget(now, orig []byte, item, field string) (target, original string, err error) {
	if item == SpecTextInfo {
		if !slices.Contains(infoFields(), field) {
			return "", "", fmt.Errorf("the API has no %q to edit: %w", field, ErrSpecText)
		}
		return "$.info", textOf(infoOf(orig)[field]), nil
	}
	if !slices.Contains(operationFields(), field) {
		return "", "", fmt.Errorf("an operation has no %q to edit: %w", field, ErrSpecText)
	}
	ops, err := openapi.OperationsOf(now)
	if err != nil {
		return "", "", err
	}
	i := slices.IndexFunc(ops, func(o openapi.OperationRef) bool { return operationItem(o) == item })
	if i < 0 {
		return "", "", fmt.Errorf("the description has no operation %s: %w", item, ErrSpecText)
	}
	var before string
	if origOps, err := openapi.OperationsOf(orig); err == nil {
		if j := slices.IndexFunc(origOps, func(o openapi.OperationRef) bool { return operationItem(o) == item }); j >= 0 {
			before = textOf(origOps[j].Op[field])
		}
	}
	return operationTarget(ops[i]), before, nil
}

// isTextEdit says whether a is an action Specs.SetText made.
func isTextEdit(a overlayAction) bool { return strings.HasPrefix(a.Description, textEditMark) }

// withTextEdit is actions with field of target set to value. The action for the target is the last one, so what the
// person edited last wins over an earlier action of a request's edits; it is left out when it would set nothing.
func withTextEdit(actions []overlayAction, target, field, value, original string) []overlayAction {
	update := map[string]any{}
	out := slices.DeleteFunc(slices.Clone(actions), func(a overlayAction) bool {
		if !isTextEdit(a) || a.Target != target {
			return false
		}
		if m, ok := a.Update.(map[string]any); ok {
			for k, v := range m {
				update[k] = v
			}
		}
		return true
	})
	if value == original {
		delete(update, field)
	} else {
		update[field] = value
	}
	if len(update) == 0 {
		return out
	}
	keys := make([]string, 0, len(update))
	for k := range update {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return append(out, overlayAction{Target: target, Description: textEditMark + strings.Join(keys, ", "), Update: update})
}

// writeEdits saves actions as the edits overlay of kept, or removes the overlay when it no longer says anything.
func writeEdits(kept KeptSpec, actions []overlayAction) error {
	if len(actions) == 0 {
		if err := rootpath.Removable(kept.Edits); err != nil {
			return err
		}
		if err := os.Remove(kept.Edits); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing %s: %w", kept.Edits, err)
		}
		return nil
	}
	data, err := encodeOverlay(actions)
	if err != nil {
		return err
	}
	return store.Apply([]store.FileChange{{File: kept.Edits, New: data}})
}
