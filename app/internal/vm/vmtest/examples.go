// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
	"github.com/githugt/flowi/lib/serve/replay"
)

// SavedBody is a saved response the fake's ExampleSamples can read: the status or outcome it ended in, and its body.
type SavedBody struct {
	Status  int
	Outcome string
	flowi.ExampleSample
}

// ExampleFake is what the examples calls of Backend work on: the examples of a request (one request's worth, for
// every target), the saved bodies, and the canned answers for the calls that need the files of a real workspace.
type ExampleFake struct {
	Files map[string]examplefile.File // by name
	Order []string                    // the names, in the order made
	Saved []SavedBody
	// User marks the parts of SchemaStore that were written by hand (ReplaceSchema), so SchemaFor says so.
	User map[flowi.SchemaPart]bool
	// Explained is what TryExampleCall returns; Overview what ExamplesOverview returns.
	Explained replay.Explanation
	Overview  []flowi.RequestExamples
	Generated []string // the names GenerateExample makes, one per call
	// Plans is what PlanMockExamples returns, by "collection/description"; PlanErr and ApplyErr make the calls fail.
	Plans    map[string]flowi.SpecMock
	PlanErr  map[string]error
	ApplyErr error
}

// ListExamples lists Files in the order they were made, the default first.
func (f *Backend) ListExamples(flowi.RequestTarget) ([]flowi.ExampleInfo, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []flowi.ExampleInfo
	for _, name := range f.Examples.Order {
		ex := f.Examples.Files[name]
		info := flowi.ExampleInfo{Name: name, Title: name, Scenario: ex.Scenario, Status: ex.Status, Outcome: ex.Outcome, Default: ex.Default, When: ex.When, Preview: strings.Join(strings.Fields(examplefile.BodyText(ex.Body)), " ")}
		if ex.Title != "" {
			info.Title = ex.Title
		}
		out = append(out, info)
	}
	slices.SortStableFunc(out, func(a, b flowi.ExampleInfo) int {
		if a.Default != b.Default && a.Default {
			return -1
		}
		if a.Default != b.Default {
			return 1
		}
		return 0
	})
	return out, nil
}

// ReadExample returns the example, or flowi.ErrExampleMissing.
func (f *Backend) ReadExample(_ flowi.RequestTarget, name string) (examplefile.File, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	ex, ok := f.Examples.Files[name]
	if !ok {
		return examplefile.File{}, flowi.ErrExampleMissing
	}
	return ex, nil
}

// SaveExample keeps the example; an empty name makes one from the title.
func (f *Backend) SaveExample(_ flowi.RequestTarget, name string, ex examplefile.File) (string, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if name == "" {
		base := strings.ReplaceAll(strings.ToLower(ex.Title), " ", "-")
		name = base
		for i := 2; f.Examples.Files[name].Body != nil; i++ {
			name = base + "-" + string(rune('0'+i))
		}
	}
	if f.Examples.Files == nil {
		f.Examples.Files = map[string]examplefile.File{}
	}
	if ex.Default {
		for n, other := range f.Examples.Files {
			other.Default = false
			f.Examples.Files[n] = other
		}
	}
	if _, there := f.Examples.Files[name]; !there {
		f.Examples.Order = append(f.Examples.Order, name)
	}
	f.Examples.Files[name] = ex
	f.calls = append(f.calls, "SaveExample "+name)
	return name, f.NewErr
}

// SetDefaultExample marks one example the default, or none for "".
func (f *Backend) SetDefaultExample(_ flowi.RequestTarget, name string) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.calls = append(f.calls, "SetDefaultExample "+name)
	for n, ex := range f.Examples.Files {
		ex.Default = n == name
		f.Examples.Files[n] = ex
	}
	return nil
}

// ExampleFromSaved makes an example from SavedRecord's status.
func (f *Backend) ExampleFromSaved(t flowi.RequestTarget, _, _ string, with examplefile.File) (string, error) {
	f.Mu.Lock()
	rec := f.SavedRecord
	f.Mu.Unlock()
	if rec == nil {
		return "", errors.New("no such saved response")
	}
	with.Status, with.Version = rec.Status, ""
	with.Body = examplefile.BodyRaw(string(rec.Body.Text))
	return f.SaveExample(t, "", with)
}

// ExampleSamples reads the JSON bodies of Files and Saved that end in the status or outcome.
func (f *Backend) ExampleSamples(_ flowi.RequestTarget, status int, outcome string) ([]flowi.ExampleSample, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	var out []flowi.ExampleSample
	for _, name := range f.Examples.Order {
		ex := f.Examples.Files[name]
		if (outcome != "" && ex.Outcome != outcome) || (outcome == "" && ex.Status != status) {
			continue
		}
		if body, ok := decodeBody(ex.Body); ok {
			title := ex.Title
			if title == "" {
				title = name
			}
			out = append(out, flowi.ExampleSample{From: title, Name: name, Body: body})
		}
	}
	for _, s := range f.Examples.Saved {
		if (outcome != "" && s.Outcome != outcome) || (outcome == "" && s.Status != status) {
			continue
		}
		out = append(out, s.ExampleSample)
	}
	return out, nil
}

// TryExampleCall returns Examples.Explained.
func (f *Backend) TryExampleCall(flowi.RequestTarget, string, flowi.ExampleCall) (replay.Explanation, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Examples.Explained, nil
}

// ExamplesOverview returns Examples.Overview.
func (f *Backend) ExamplesOverview() []flowi.RequestExamples {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Examples.Overview)
}

// GenerateExample returns the next of Examples.Generated, "" when none is left.
func (f *Backend) GenerateExample(flowi.RequestTarget) (string, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.calls = append(f.calls, "GenerateExample")
	if len(f.Examples.Generated) == 0 {
		return "", nil
	}
	name := f.Examples.Generated[0]
	f.Examples.Generated = f.Examples.Generated[1:]
	return name, nil
}

// PlanMockExamples returns the plan Examples.Plans has for the description, or its Err.
func (f *Backend) PlanMockExamples(collection model.ID, name string) (flowi.SpecMock, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.calls = append(f.calls, "PlanMockExamples "+string(collection)+" "+name)
	if err, bad := f.Examples.PlanErr[string(collection)+"/"+name]; bad {
		return flowi.SpecMock{}, err
	}
	return f.Examples.Plans[string(collection)+"/"+name], nil
}

// ApplyMockExamples notes that a plan was written.
func (f *Backend) ApplyMockExamples(plan flowi.SpecMock) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.calls = append(f.calls, fmt.Sprintf("ApplyMockExamples %s %d", plan.Name, len(plan.Examples)))
	return f.Examples.ApplyErr
}

// ReplaceSchema keeps the schema in SchemaStore, marked as the person's own.
func (f *Backend) ReplaceSchema(_ flowi.RequestTarget, _ string, part flowi.SchemaPart, s schemainfer.Schema) error {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.calls = append(f.calls, "ReplaceSchema")
	if f.SchemaStore == nil {
		f.SchemaStore = Schemas{}
	}
	if f.Examples.User == nil {
		f.Examples.User = map[flowi.SchemaPart]bool{}
	}
	f.SchemaStore[part] = s
	f.Examples.User[part] = true
	return nil
}

// decodeBody reads a body kept in an example as decoded JSON; ok is false for text.
func decodeBody(raw []byte) (any, bool) {
	text := strings.TrimSpace(examplefile.BodyText(raw))
	if text == "" || (text[0] != '{' && text[0] != '[') {
		return nil, false
	}
	var v any
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return nil, false
	}
	return v, true
}
