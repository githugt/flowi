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
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/replay"
)

// ExamplesTarget is the request an Examples tab belongs to: the request, and the version the schemas are kept for.
type ExamplesTarget struct {
	Target  flowi.RequestTarget
	Version model.RequestVersion
}

// Examples is the logic of the Examples tab of a request and of the replayer feed. It holds no state of the screen:
// each call reads what it needs, so the front end only renders what comes back. Its methods read and write files:
// call them off the UI goroutine.
type Examples struct{ be Backend }

// NewExamples returns the logic over be.
func NewExamples(be Backend) *Examples { return &Examples{be: be} }

// ExampleHeader is a header of an example's answer.
type ExampleHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// ExampleDoc is an example as the editor holds it: the fields a person changes.
type ExampleDoc struct {
	Name     string             `json:"name"` // the file's name; "" for one not saved yet
	Version  string             `json:"version"`
	Title    string             `json:"title"`
	Scenario string             `json:"scenario"`
	Outcome  string             `json:"outcome"` // the key of an outcome of its kind: "201", "ack"
	Default  bool               `json:"default"`
	When     []examplefile.When `json:"when"`
	CallBody string             `json:"callBody"`
	Headers  []ExampleHeader    `json:"headers"`
	Body     string             `json:"body"`
	DelayMs  int                `json:"delayMs"`
	Count    int                `json:"count"`
	EveryMs  int                `json:"everyMs"`
}

// ExampleEdit is what the editor of one example opens with.
type ExampleEdit struct {
	Doc  ExampleDoc  `json:"doc"`
	Kind ExampleKind `json:"kind"`
	// Used says when the example answers, in words, as it is saved.
	Used string `json:"used"`
}

func docOf(k ExampleKind, name string, f examplefile.File) ExampleDoc {
	d := ExampleDoc{Name: name, Version: f.Version, Title: f.Title, Scenario: f.Scenario, Outcome: k.KeyOf(f.Status, f.Outcome), Default: f.Default,
		When: slices.Clone(f.When), Headers: []ExampleHeader{}, Body: examplefile.BodyText(f.Body), DelayMs: f.DelayMs, Count: f.Count, EveryMs: f.EveryMs}
	if d.When == nil {
		d.When = []examplefile.When{}
	}
	if d.Title == "" {
		d.Title = name
	}
	if f.Call != nil {
		d.CallBody = f.Call.Body
	}
	for _, h := range f.Headers {
		d.Headers = append(d.Headers, ExampleHeader{Name: h.Name, Value: h.Value})
	}
	return d
}

// ErrExampleBody is returned for a body that starts like JSON and is not.
var ErrExampleBody = errors.New("the body is not valid JSON")

// ErrExampleWhen is returned for a "used when" condition that is malformed: a regular expression that does not
// compile or a JSONPath that does not parse. The replayer would skip a file that held one.
var ErrExampleWhen = errors.New("a “used when” condition cannot work")

func fileOf(k ExampleKind, d ExampleDoc) (examplefile.File, error) {
	body := strings.TrimSpace(d.Body)
	if body != "" && (body[0] == '{' || body[0] == '[') && !json.Valid([]byte(body)) {
		return examplefile.File{}, fmt.Errorf("%w: fix it or write it as plain text", ErrExampleBody)
	}
	f := examplefile.File{Version: d.Version, Title: strings.TrimSpace(d.Title), Scenario: d.Scenario, Default: d.Default, Body: examplefile.BodyRaw(d.Body),
		DelayMs: max(d.DelayMs, 0), Count: d.Count, EveryMs: max(d.EveryMs, 0)}
	out := k.OutcomeOf(d.Outcome)
	if out.Status != 0 {
		f.Status = out.Status
	}
	if k.Shape != ShapeHTTP {
		f.Outcome = d.Outcome
	}
	if f.Title == "" {
		f.Title = out.Label
	}
	for _, w := range d.When {
		if strings.TrimSpace(w.Path) == "" {
			continue
		}
		// missing and present have no value, and only a JSONPath test has an expression: a value left over from a
		// test the person changed away from is dropped, the ones contains, regex and jsonpath compare are kept.
		if w.Test == examplefile.TestMissing || w.Test == examplefile.TestPresent {
			w.Value = ""
		}
		if w.Test != examplefile.TestJSONPath {
			w.Expr = ""
		}
		if err := examplefile.Check(w); err != nil {
			return examplefile.File{}, fmt.Errorf("%w: %w", ErrExampleWhen, err)
		}
		f.When = append(f.When, w)
	}
	if strings.TrimSpace(d.CallBody) != "" {
		f.Call = &examplefile.Call{Body: d.CallBody}
	}
	for _, h := range d.Headers {
		if strings.TrimSpace(h.Name) != "" {
			f.Headers = append(f.Headers, examplefile.Header{Name: strings.TrimSpace(h.Name), Value: h.Value})
		}
	}
	return f, nil
}

func (e *Examples) shape(tg ExamplesTarget) ExampleKind {
	return ExampleKindOf(ExampleShapeOf(tg.Version))
}

// Open reads one example for the editor.
func (e *Examples) Open(tg ExamplesTarget, name string) (ExampleEdit, error) {
	k := e.shape(tg)
	f, err := e.be.ReadExample(tg.Target, name)
	if err != nil {
		return ExampleEdit{}, err
	}
	return ExampleEdit{Doc: docOf(k, name, f), Kind: k, Used: examplefile.Describe(f.When)}, nil
}

// Save writes an example from the editor and returns the name it was saved under (a new example gets one).
func (e *Examples) Save(tg ExamplesTarget, d ExampleDoc) (string, error) {
	f, err := fileOf(e.shape(tg), d)
	if err != nil {
		return "", err
	}
	return e.be.SaveExample(tg.Target, d.Name, f)
}

// Delete removes an example from the collection's files.
func (e *Examples) Delete(tg ExamplesTarget, name string) error {
	return e.be.DeleteStoredResponse(tg.Target, flowi.StoredExample, "", name)
}

// Duplicate copies an example under a new name and title; the copy is never the default.
func (e *Examples) Duplicate(tg ExamplesTarget, name string) (string, error) {
	f, err := e.be.ReadExample(tg.Target, name)
	if err != nil {
		return "", err
	}
	f.Title, f.Default = cmp.Or(f.Title, name)+" copy", false
	return e.be.SaveExample(tg.Target, "", f)
}

// SetDefault marks an example as the default, or (an example that already is) clears the mark.
func (e *Examples) SetDefault(tg ExamplesTarget, name string, on bool) error {
	if !on {
		return e.be.SetDefaultExample(tg.Target, "")
	}
	return e.be.SetDefaultExample(tg.Target, name)
}

// The ways to make a new example.
const (
	NewByHand    = "hand"
	NewFromSaved = "saved"
	NewGenerated = "schema"
)

// New makes an example and returns its name. By hand: an empty one for the kind's usual outcome. From a saved
// response (version and saved say which): a copy of it. Generated: a body that fits what the examples have in
// common. The first example of a request is its default.
func (e *Examples) New(tg ExamplesTarget, how, version, saved string) (string, error) {
	k := e.shape(tg)
	existing, err := e.be.ListExamples(tg.Target)
	if err != nil {
		return "", err
	}
	first := len(existing) == 0
	switch how {
	case NewFromSaved:
		return e.fromSaved(tg, k, version, saved, first)
	case NewGenerated:
		view := e.Schema(tg, ExampleDoc{Outcome: k.OK}, false)
		body := sampleBodyOf(view.Inferred, k.Table)
		return e.make(tg, k, "Generated", k.OK, body, first)
	}
	return e.make(tg, k, "New example", k.OK, k.Blank, first)
}

func (e *Examples) make(tg ExamplesTarget, k ExampleKind, title, key, body string, first bool) (string, error) {
	f, err := fileOf(k, ExampleDoc{Title: title, Scenario: k.ScenarioFor(key), Outcome: key, Body: body, Default: first, Headers: defaultHeaders(k)})
	if err != nil {
		return "", err
	}
	return e.be.SaveExample(tg.Target, "", f)
}

func defaultHeaders(k ExampleKind) []ExampleHeader {
	if k.NoHeaders || !k.Served && k.Shape != ShapeGraphQL {
		return nil
	}
	return []ExampleHeader{{Name: "Content-Type", Value: "application/json"}}
}

func (e *Examples) fromSaved(tg ExamplesTarget, k ExampleKind, version, saved string, first bool) (string, error) {
	list, err := e.be.StoredResponses(tg.Target)
	if err != nil {
		return "", err
	}
	key := k.OK
	for _, s := range list {
		if s.Kind == flowi.StoredSaved && s.Version == version && s.Name == saved {
			key = k.KeyOf(s.Status, saved)
		}
	}
	name, err := e.be.ExampleFromSaved(tg.Target, version, saved, examplefile.File{Title: "From v" + version, Scenario: k.ScenarioFor(key), Outcome: outcomeFieldOf(k, key)})
	if err != nil || !first {
		return name, err
	}
	return name, e.be.SetDefaultExample(tg.Target, name)
}

func outcomeFieldOf(k ExampleKind, key string) string {
	if k.Shape == ShapeHTTP {
		return ""
	}
	return key
}

// ExampleRow is an example in the list: facts about it, no body.
type ExampleRow struct {
	Name         string `json:"name"`
	Title        string `json:"title"`
	Scenario     string `json:"scenario"`
	Outcome      string `json:"outcome"`
	OutcomeLabel string `json:"outcomeLabel"`
	Tone         string `json:"tone"`
	Default      bool   `json:"default"`
	Used         string `json:"used"` // when it answers, in words
	Preview      string `json:"preview"`
	Size         int64  `json:"size"`
	Problem      string `json:"problem,omitempty"`
	// Schema says how it stands with the schema (Advanced): "" not asked, "inferred", "matches" or "problems".
	Schema   string `json:"schema,omitempty"`
	Problems int    `json:"problems,omitempty"`
}

// SavedRow is a response a send kept, in the list under the examples.
type SavedRow struct {
	Version      string `json:"version"`
	Name         string `json:"name"`
	OutcomeLabel string `json:"outcomeLabel"`
	Tone         string `json:"tone"`
	At           string `json:"at"`
	Size         int64  `json:"size"`
	// Drift is the first field this response has that most others of its outcome do not (Advanced); Problems counts
	// where it does not fit a specified schema.
	Drift    string `json:"drift,omitempty"`
	Problems int    `json:"problems,omitempty"`
}

// ExamplesList is the Examples tab of a request.
type ExamplesList struct {
	Kind         ExampleKind  `json:"kind"`
	Examples     []ExampleRow `json:"examples"`
	Saved        []SavedRow   `json:"saved"`
	DefaultLabel string       `json:"defaultLabel"` // the outcome of the default example; "" when none is marked
	// Answer says what the replayer answers with when there is no example: AnswerSaved (a response a send kept),
	// AnswerSchema (a body made from the schema the sends learned) or AnswerNothing (no response matches). "" when
	// examples answer, and for kinds it does not serve.
	Answer string `json:"answer"`
}

// What the replayer answers a request with, when it has no example.
const (
	AnswerSaved   = "saved"
	AnswerSchema  = "schema"
	AnswerNothing = "nothing"
)

const timeLayout = "2006-01-02 15:04"

// List is what the tab shows of a request. Advanced adds how each example stands with its schema and the drift of
// each saved response.
func (e *Examples) List(tg ExamplesTarget, advanced bool) (ExamplesList, error) {
	k := e.shape(tg)
	infos, err := e.be.ListExamples(tg.Target)
	if err != nil {
		return ExamplesList{}, err
	}
	out := ExamplesList{Kind: k, Examples: []ExampleRow{}, Saved: []SavedRow{}}
	for _, i := range infos {
		key := k.KeyOf(i.Status, i.Outcome)
		o := k.OutcomeOf(key)
		row := ExampleRow{Name: i.Name, Title: i.Title, Scenario: i.Scenario, Outcome: key, OutcomeLabel: o.Label, Tone: o.Tone, Default: i.Default,
			Used: usedWhen(i), Preview: i.Preview, Size: i.Size, Problem: i.Problem}
		if i.Default {
			out.DefaultLabel = o.Label
		}
		out.Examples = append(out.Examples, row)
	}
	if len(out.Examples) == 0 && k.Served {
		// The replayer's own choosing says it: a response a send kept, or a schema learned from one, keeps answering after
		// the example made from it is deleted, and "no examples" must not read as "the replayer can serve this".
		out.Answer = AnswerNothing
		if ex, err := e.be.TryExampleCall(tg.Target, tg.Version.Label, flowi.ExampleCall{}); err == nil && ex.Found {
			out.Answer = AnswerSaved
			if ex.Source == replay.SourceSynthesized {
				out.Answer = AnswerSchema
			}
		}
	}
	stored, _ := e.be.StoredResponses(tg.Target)
	for _, s := range stored {
		if s.Kind != flowi.StoredSaved {
			continue
		}
		label, tone := s.Name, ""
		if s.Status != 0 {
			o := k.OutcomeOf(k.KeyOf(s.Status, ""))
			label, tone = o.Label, o.Tone
		}
		out.Saved = append(out.Saved, SavedRow{Version: s.Version, Name: s.Name, OutcomeLabel: label, Tone: tone, At: s.At.Local().Format(timeLayout), Size: s.Size})
	}
	if advanced {
		e.addSchemaState(tg, k, &out, stored)
	}
	return out, nil
}

func usedWhen(i flowi.ExampleInfo) string {
	switch {
	case len(i.When) > 0:
		return examplefile.Describe(i.When)
	case i.Default:
		return "always (the default)"
	}
	return "only when asked (header or status)"
}

// addSchemaState fills in how each row stands with the schema of its outcome, one outcome at a time.
func (e *Examples) addSchemaState(tg ExamplesTarget, k ExampleKind, out *ExamplesList, stored []flowi.StoredResponse) {
	byOutcome := map[string]SchemaView{}
	viewOf := func(key string) SchemaView {
		v, ok := byOutcome[key]
		if !ok {
			v = e.Schema(tg, ExampleDoc{Outcome: key}, false)
			byOutcome[key] = v
		}
		return v
	}
	for i, row := range out.Examples {
		v := viewOf(row.Outcome)
		switch {
		case !v.Available:
		case !v.HasSpec:
			out.Examples[i].Schema = "inferred"
		default:
			n := countProblems(v.Problems, func(p SchemaProblem) bool { return !p.Saved && p.Name == row.Name })
			out.Examples[i].Problems, out.Examples[i].Schema = n, "matches"
			if n > 0 {
				out.Examples[i].Schema = "problems"
			}
		}
	}
	for i, row := range out.Saved {
		var status int
		for _, s := range stored {
			if s.Kind == flowi.StoredSaved && s.Version == row.Version && s.Name == row.Name {
				status = s.Status
			}
		}
		v := viewOf(k.KeyOf(status, row.Name))
		if !v.Available {
			continue
		}
		out.Saved[i].Problems = countProblems(v.Problems, func(p SchemaProblem) bool { return p.Saved && p.Name == row.Name && p.Version == row.Version })
		out.Saved[i].Drift = v.Drift[row.Version+"/"+row.Name]
	}
}

func countProblems(ps []SchemaProblem, keep func(SchemaProblem) bool) int {
	n := 0
	for _, p := range ps {
		if keep(p) {
			n++
		}
	}
	return n
}

// ExampleTryView says which example the replayer would answer a sample call with, and why.
type ExampleTryView struct {
	Steps  []ExampleTryStep `json:"steps"`
	Found  bool             `json:"found"`
	Name   string           `json:"name"`
	Title  string           `json:"title"`
	Status int              `json:"status"`
	Label  string           `json:"label"`
	Tone   string           `json:"tone"`
	Why    string           `json:"why"`
	Body   string           `json:"body"`
	Delay  int              `json:"delayMs"`
}

// ExampleTryStep is one test the replayer made.
type ExampleTryStep struct {
	Mark string `json:"mark"` // yes, no or none
	Text string `json:"text"`
}

// Try runs the replayer's own choosing over the request's files for a call with a body and a query, optionally
// steered by a header (an example's name, or a status).
func (e *Examples) Try(tg ExamplesTarget, body, query, steerExample string, steerStatus int, sequence bool) (ExampleTryView, error) {
	k := e.shape(tg)
	ex, err := e.be.TryExampleCall(tg.Target, tg.Version.Label, flowi.ExampleCall{Body: body, Query: query, Example: steerExample, Status: steerStatus, Sequence: sequence})
	if err != nil {
		return ExampleTryView{}, err
	}
	v := ExampleTryView{Steps: []ExampleTryStep{}, Found: ex.Found, Name: ex.Name, Status: ex.Status, Why: ex.Why, Body: ex.Body, Delay: ex.DelayMs}
	for _, s := range ex.Steps {
		v.Steps = append(v.Steps, ExampleTryStep{Mark: s.Mark, Text: s.Text})
	}
	if ex.Found {
		o := k.OutcomeOf(k.KeyOf(ex.Status, ""))
		v.Label, v.Tone, v.Title = o.Label, o.Tone, ex.Name
		if f, err := e.be.ReadExample(tg.Target, ex.Name); err == nil && f.Title != "" {
			v.Title = f.Title
		}
	}
	return v, nil
}

// bodyJSON decodes a body typed in an editor; ok is false when it is not JSON.
func bodyJSON(text string) (any, bool) {
	text = strings.TrimSpace(text)
	if text == "" || (text[0] != '{' && text[0] != '[') {
		return nil, false
	}
	d := json.NewDecoder(bytes.NewReader([]byte(text)))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}
