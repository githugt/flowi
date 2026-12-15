// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// SchemaView is the Schema panel of an example: what its outcome's schema is, what an edit would change in it, and
// what does not fit it.
type SchemaView struct {
	// Available is false when no schema is kept for this kind of request or outcome; Why says so.
	Available bool   `json:"available"`
	Why       string `json:"why,omitempty"`
	Title     string `json:"title"`
	// Inferred is learned from the examples and saved responses of the outcome; Specified is the person's own, nil
	// (HasSpec false) until they write one.
	Inferred  []SchemaRow `json:"inferred"`
	Specified []SchemaRow `json:"specified"`
	HasSpec   bool        `json:"hasSpec"`
	// Impact is what the edit in the editor changes in the inferred schema.
	Impact []SchemaChange `json:"impact"`
	// Problems are the places an example or a saved response does not fit the specified schema.
	Problems []SchemaProblem `json:"problems"`
	// Drift names, for each saved response ("version/name"), a field it has that others of its outcome do not.
	Drift    map[string]string `json:"drift"`
	Examples int               `json:"examples"`
	Saved    int               `json:"saved"`
	// NewFields is set when "Add the new fields" would fix a problem.
	NewFields bool `json:"newFields"`
	// Table says rows are columns.
	Table bool `json:"table"`
	// Body says whether the body in the editor is valid JSON; DraftProblems counts where it does not fit the
	// specified schema.
	Body          BodyCheck `json:"body"`
	DraftProblems int       `json:"draftProblems"`
}

// BodyCheck is what the editor says under the body.
type BodyCheck struct {
	// Kind is "json" (valid JSON), "text" (a body that is not JSON, kept as text), "empty" or "invalid".
	Kind    string `json:"kind"`
	Message string `json:"message,omitempty"`
}

// CheckBody says what a body typed in the editor is.
func CheckBody(text string) BodyCheck {
	body := strings.TrimSpace(text)
	switch {
	case body == "":
		return BodyCheck{Kind: "empty"}
	case body[0] != '{' && body[0] != '[':
		return BodyCheck{Kind: "text"}
	}
	var v any
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		return BodyCheck{Kind: "invalid", Message: err.Error()}
	}
	return BodyCheck{Kind: "json"}
}

// BeautifyBody indents a JSON body; a body that is not JSON is left as it is, and the reason is returned.
func BeautifyBody(text string) (string, error) {
	var out bytes.Buffer
	if err := json.Indent(&out, []byte(strings.TrimSpace(text)), "", "  "); err != nil {
		return text, fmt.Errorf("the body is not valid JSON: %w", err)
	}
	return out.String(), nil
}

// schemaSpot is where a schema is kept for an outcome.
type schemaSpot struct {
	part    flowi.SchemaPart
	status  int
	outcome string
}

func spotFor(k ExampleKind, key string) (schemaSpot, bool) {
	o := k.OutcomeOf(key)
	switch k.SchemaPart {
	case "response":
		spot := schemaSpot{part: flowi.SchemaPart{Kind: "response", Status: o.Status}, status: o.Status}
		if k.Shape == ShapeGraphQL {
			spot.status, spot.outcome = 0, key
		}
		return spot, o.Status != 0
	case "message":
		return schemaSpot{part: flowi.SchemaPart{Kind: "message"}, outcome: key}, key == k.OK
	}
	return schemaSpot{}, false
}

// Schema works out the panel for the outcome of doc. With the doc's body and outcome as they are in the editor, it
// also says what saving would change; a doc with no body (the list) only asks about the outcome.
func (e *Examples) Schema(tg ExamplesTarget, doc ExampleDoc, withDraft bool) SchemaView {
	k := e.shape(tg)
	label := k.OutcomeOf(doc.Outcome).Label
	view := SchemaView{Body: CheckBody(doc.Body), Title: "Schema for " + label, Inferred: []SchemaRow{}, Specified: []SchemaRow{}, Impact: []SchemaChange{}, Problems: []SchemaProblem{}, Drift: map[string]string{}, Table: k.Table}
	spot, ok := spotFor(k, doc.Outcome)
	switch {
	case k.SchemaPart == "":
		view.Why = "No schema is kept for this kind of request yet."
		return view
	case !ok && k.SchemaPart == "message":
		view.Why = "The schema describes the payload of “" + k.OutcomeOf(k.OK).Label + "”."
		return view
	case !ok:
		view.Why = "A schema is kept for an outcome that has an HTTP status."
		return view
	}
	view.Available = true
	samples, err := e.be.ExampleSamples(tg.Target, spot.status, spot.outcome)
	if err != nil {
		view.Available, view.Why = false, "The examples could not be read."
		return view
	}
	base := make([]exampleFields, 0, len(samples))
	for _, s := range samples {
		f := exampleFieldsOf(s.Body)
		f.from, f.name, f.saved, f.version = s.From, s.Name, s.Saved, s.Version
		base = append(base, f)
		if s.Saved {
			view.Saved++
		} else {
			view.Examples++
		}
	}
	after := base
	if withDraft {
		after = withDraftSample(base, doc)
		view.Impact = diffExampleRows(inferExampleRows(base), inferExampleRows(after))
	}
	view.Inferred = inferExampleRows(after)
	if stored, src, found := e.be.SchemaFor(tg.Target, tg.Version.Label, spot.part); found && src == flowi.SchemaUser {
		view.HasSpec, view.Specified = true, rowsOfSchema(stored)
		for _, f := range after {
			view.Problems = append(view.Problems, exampleProblemsOf(f, view.Specified)...)
		}
		view.NewFields = slices.ContainsFunc(view.Problems, func(p SchemaProblem) bool { return p.Unknown != "" })
	}
	if withDraft {
		view.DraftProblems = countProblems(view.Problems, func(p SchemaProblem) bool { return !p.Saved && p.Name == doc.Name })
	}
	for _, f := range after {
		if f.saved {
			view.Drift[f.version+"/"+f.name] = firstDrift(f, view.Inferred)
		}
	}
	return view
}

// withDraftSample is the samples with the example being edited as the editor has it: its saved copy is replaced.
// A body that is half typed (not valid JSON yet) leaves the schema as it is, instead of reading as the removal of
// every field.
func withDraftSample(base []exampleFields, doc ExampleDoc) []exampleFields {
	if CheckBody(doc.Body).Kind == "invalid" {
		return base
	}
	out := slices.DeleteFunc(slices.Clone(base), func(f exampleFields) bool { return !f.saved && doc.Name != "" && f.name == doc.Name })
	if body, ok := bodyJSON(doc.Body); ok {
		f := exampleFieldsOf(body)
		f.from, f.name = cmp.Or(doc.Title, "This example"), doc.Name
		out = append(out, f)
	}
	return out
}

// firstDrift is the first field the sample has that not every sample has: a field that appeared in a later send.
func firstDrift(f exampleFields, rows []SchemaRow) string {
	for _, r := range rows {
		if _, has := f.by[r.Path]; has && r.Seen < r.Total {
			return r.Path
		}
	}
	return ""
}

var errNoSchema = errors.New("there is no schema for this outcome")

// Specify keeps what is inferred for doc's outcome as the person's own schema: examples and saved responses are
// checked against it from then on.
func (e *Examples) Specify(tg ExamplesTarget, doc ExampleDoc) error {
	k := e.shape(tg)
	spot, ok := spotFor(k, doc.Outcome)
	if !ok {
		return errNoSchema
	}
	view := e.Schema(tg, doc, true)
	return e.be.ReplaceSchema(tg.Target, tg.Version.Label, spot.part, schemaOfRows(view.Inferred, k.Table))
}

// SetSchemaRow changes the type or the "required" of one field of the specified schema.
func (e *Examples) SetSchemaRow(tg ExamplesTarget, doc ExampleDoc, path, typ string, required bool) error {
	k := e.shape(tg)
	spot, ok := spotFor(k, doc.Outcome)
	if !ok {
		return errNoSchema
	}
	rows := e.Schema(tg, doc, true).Specified
	i := slices.IndexFunc(rows, func(r SchemaRow) bool { return r.Path == path })
	if i < 0 {
		return errNoSchema
	}
	rows[i].Type, rows[i].Required = typ, required
	return e.be.ReplaceSchema(tg.Target, tg.Version.Label, spot.part, schemaOfRows(rows, k.Table))
}

// AddNewFields adds to the specified schema the fields the examples have and it does not, as optional ones.
func (e *Examples) AddNewFields(tg ExamplesTarget, doc ExampleDoc) error {
	k := e.shape(tg)
	spot, ok := spotFor(k, doc.Outcome)
	if !ok {
		return errNoSchema
	}
	view := e.Schema(tg, doc, true)
	rows := slices.Clone(view.Specified)
	for _, p := range view.Problems {
		if p.Unknown == "" || slices.ContainsFunc(rows, func(r SchemaRow) bool { return r.Path == p.Unknown }) {
			continue
		}
		if i := slices.IndexFunc(view.Inferred, func(r SchemaRow) bool { return r.Path == p.Unknown }); i >= 0 {
			added := view.Inferred[i]
			added.Required = false
			rows = append(rows, added)
		}
	}
	return e.be.ReplaceSchema(tg.Target, tg.Version.Label, spot.part, schemaOfRows(rows, k.Table))
}

// DropSpecified removes the person's schema; the schema is learned again from the examples and the sends.
func (e *Examples) DropSpecified(tg ExamplesTarget, doc ExampleDoc) error {
	spot, ok := spotFor(e.shape(tg), doc.Outcome)
	if !ok {
		return errNoSchema
	}
	return e.be.DeleteSchema(tg.Target, tg.Version.Label, spot.part)
}
