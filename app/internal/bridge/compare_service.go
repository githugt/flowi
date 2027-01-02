// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

const (
	compareChoices = 100 // how many saved sends and runs are offered, the newest first
	runsPerFlow    = 5
)

// CompareRef names one side: a saved send, an environment, a saved run or pasted text.
type CompareRef struct {
	Kind       string `json:"kind"` // response, env, run or paste
	Collection string `json:"collection,omitempty"`
	Request    string `json:"request,omitempty"`
	Version    string `json:"version,omitempty"`
	Name       string `json:"name,omitempty"`
	Env        string `json:"env,omitempty"`
	Flow       string `json:"flow,omitempty"`
	Run        string `json:"run,omitempty"`
	Text       string `json:"text,omitempty"`
}

// CompareChoice is something that can be put on a side.
type CompareChoice struct {
	Ref   CompareRef `json:"ref"`
	Title string     `json:"title"`
	Sub   string     `json:"sub"`
}

// CompareChoices are what the page offers, and the two sides it opens on when there are two to compare.
type CompareChoices struct {
	Responses []CompareChoice `json:"responses"`
	Envs      []CompareChoice `json:"envs"`
	Runs      []CompareChoice `json:"runs"`
	Start     []CompareChoice `json:"start"`
}

// CompareResult is the comparison with the two sides' headings.
type CompareResult struct {
	A    CompareChoice  `json:"a"`
	B    CompareChoice  `json:"b"`
	View vm.CompareView `json:"view"`
}

// CompareService is the page that puts two things side by side.
type CompareService struct{ app *App }

var errCompareSide = errors.New("one of the two sides is no longer there; choose it again")

// Choices lists the saved sends, environments and saved runs that can be compared.
func (s *CompareService) Choices() CompareChoices {
	out := CompareChoices{Responses: s.responses(), Envs: []CompareChoice{}, Runs: s.runs()}
	for _, e := range s.app.backend.Environments() {
		out.Envs = append(out.Envs, CompareChoice{Ref: CompareRef{Kind: "env", Env: e.Name}, Title: "Environment", Sub: e.Name})
	}
	out.Start = startSides(out.Responses)
	return out
}

// startSides are the two newest sends of the request that has two, the older as A.
func startSides(all []CompareChoice) []CompareChoice {
	seen := map[string]int{}
	for i, c := range all {
		if j, ok := seen[c.Ref.Request]; ok {
			return []CompareChoice{c, all[j]}
		}
		seen[c.Ref.Request] = i
	}
	return []CompareChoice{}
}

type datedChoice struct {
	at     time.Time
	choice CompareChoice
}

func newestFirst(all []datedChoice) []CompareChoice {
	slices.SortStableFunc(all, func(a, b datedChoice) int { return b.at.Compare(a.at) })
	out := make([]CompareChoice, 0, min(len(all), compareChoices))
	for _, d := range all[:min(len(all), compareChoices)] {
		out = append(out, d.choice)
	}
	return out
}

func (s *CompareService) responses() []CompareChoice {
	type kept struct {
		t flowi.RequestTarget
		r model.Request
		s flowi.StoredResponse
	}
	var all []kept
	for _, c := range s.app.backend.Collections() {
		for _, r := range c.Requests {
			t := flowi.RequestTarget{Collection: c.Manifest.ID, Request: r.ID}
			stored, err := s.app.backend.StoredResponses(t)
			if err != nil {
				continue // a request whose responses cannot be listed offers none
			}
			for _, st := range stored {
				if st.Kind == flowi.StoredSaved {
					all = append(all, kept{t, r, st})
				}
			}
		}
	}
	slices.SortStableFunc(all, func(a, b kept) int { return b.s.At.Compare(a.s.At) })
	now := time.Now()
	out := []CompareChoice{}
	for _, k := range all[:min(len(all), compareChoices)] {
		rec, err := s.app.backend.StoredRecord(k.t, k.s.Version, k.s.Name)
		if err != nil {
			continue
		}
		ref := CompareRef{Kind: "response", Collection: string(k.t.Collection), Request: string(k.t.Request), Version: k.s.Version, Name: k.s.Name}
		out = append(out, CompareChoice{Ref: ref, Title: "Saved send", Sub: responseSub(rec, k.r, now)})
	}
	return out
}

func responseSub(rec engine.Record, r model.Request, now time.Time) string {
	what := rec.RequestPath
	if r.Name != "" {
		what = r.Name
	}
	if rec.Request.Method != "" {
		what = rec.Request.Method + " " + what
	}
	parts := []string{what}
	if rec.Status > 0 {
		parts = append(parts, strconv.Itoa(rec.Status))
	}
	if rec.Env != "" {
		parts = append(parts, rec.Env)
	}
	return strings.Join(append(parts, whenText(rec.At, now)), " · ")
}

// whenText is a time as a person says it: today 09:14, yesterday 16:02, else the date.
func whenText(at, now time.Time) string {
	at = at.In(now.Location())
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	switch day(at) {
	case day(now):
		return "today " + at.Format("15:04")
	case day(now.AddDate(0, 0, -1)):
		return "yesterday " + at.Format("15:04")
	}
	return at.Format("2006-01-02 15:04")
}

func (s *CompareService) runs() []CompareChoice {
	now := time.Now()
	var all []datedChoice
	for _, c := range s.app.backend.Collections() {
		for _, f := range c.Flows {
			t := flowi.FlowTarget{Collection: c.Manifest.ID, Flow: f.ID}
			for _, r := range s.app.backend.FlowRuns(t, runsPerFlow) {
				name := f.Name
				if name == "" {
					name = f.Path
				}
				parts := []string{name}
				if r.Env != "" {
					parts = append(parts, r.Env)
				}
				parts = append(parts, r.Status, whenText(r.Started, now))
				ref := CompareRef{Kind: "run", Collection: string(c.Manifest.ID), Flow: string(f.ID), Run: r.ID}
				all = append(all, datedChoice{r.Started, CompareChoice{Ref: ref, Title: "Saved run", Sub: strings.Join(parts, " · ")}})
			}
		}
	}
	return newestFirst(all)
}

// Compare compares side a with side b.
func (s *CompareService) Compare(a, b CompareRef, o vm.CompareOptions) (CompareResult, error) {
	x, err := s.side(a)
	if err != nil {
		return CompareResult{}, err
	}
	y, err := s.side(b)
	if err != nil {
		return CompareResult{}, err
	}
	return CompareResult{
		A:    CompareChoice{Ref: a, Title: x.Title, Sub: x.Sub},
		B:    CompareChoice{Ref: b, Title: y.Title, Sub: y.Sub},
		View: vm.CompareSides(x, y, o),
	}, nil
}

func (s *CompareService) side(ref CompareRef) (vm.CompareSide, error) {
	switch ref.Kind {
	case "paste":
		return vm.PastedSide(ref.Text), nil
	case "env":
		return s.envSide(ref.Env)
	case "response":
		return s.responseSide(ref)
	case "run":
		return s.runSide(ref)
	}
	return vm.CompareSide{}, errCompareSide
}

func (s *CompareService) envSide(name string) (vm.CompareSide, error) {
	for _, e := range s.app.backend.Environments() {
		if e.Name != name {
			continue
		}
		vars := map[string]any{}
		for _, v := range e.Vars {
			if v.Secret {
				vars[v.Name] = "(a secret, not read)"
				continue
			}
			vars[v.Name] = v.Value
		}
		return vm.CompareSide{Title: "Environment", Sub: name, Root: "vars", Value: vars}, nil
	}
	return vm.CompareSide{}, errCompareSide
}

func (s *CompareService) responseSide(ref CompareRef) (vm.CompareSide, error) {
	t := flowi.RequestTarget{Collection: model.ID(ref.Collection), Request: model.ID(ref.Request)}
	rec, err := s.app.backend.StoredRecord(t, ref.Version, ref.Name)
	if err != nil {
		return vm.CompareSide{}, fmt.Errorf("reading the saved response: %w", err)
	}
	var r model.Request
	for _, c := range s.app.backend.Collections() {
		if i := slices.IndexFunc(c.Requests, func(x model.Request) bool { return x.ID == t.Request }); i >= 0 {
			r = c.Requests[i]
		}
	}
	side := vm.CompareSide{Title: "Saved send", Sub: responseSub(rec, r, time.Now()), Root: "body", Headers: rec.Header, Text: rec.Body.Text, Value: rec.Body.Parsed()}
	if rec.Status > 0 {
		side.Status = strconv.Itoa(rec.Status)
	}
	return side, nil
}

// runSide is what a saved run produced: each step's status and outputs.
func (s *CompareService) runSide(ref CompareRef) (vm.CompareSide, error) {
	t := flowi.FlowTarget{Collection: model.ID(ref.Collection), Flow: model.ID(ref.Flow)}
	d, err := s.app.backend.FlowRunDetail(t, ref.Run)
	if err != nil {
		return vm.CompareSide{}, fmt.Errorf("reading the saved run: %w", err)
	}
	steps := map[string]any{}
	for id, st := range d.Steps {
		step := map[string]any{"status": st.Status}
		if len(st.Outputs) > 0 {
			step["outputs"] = st.Outputs
		}
		steps[id] = step
	}
	sub := ref.Run
	for _, c := range s.runs() {
		if c.Ref.Run == ref.Run {
			sub = c.Sub
		}
	}
	return vm.CompareSide{Title: "Saved run", Sub: sub, Root: "steps", Value: steps}, nil
}
