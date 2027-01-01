// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"fmt"
	"os"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// ChecksService backs the Checks screen: how much of the API descriptions the flows use, and what a changed
// description would break. Both read files and may take a moment, so they run on the caller, not the actor.
type ChecksService struct{ app *App }

// StatusView is a documented status and whether a saved run ever got it.
type StatusView struct {
	Status int  `json:"status"`
	Seen   bool `json:"seen"`
}

// OperationView is one operation of an imported description.
type OperationView struct {
	// ID, Method and Path are of the request the operation was imported as, to show it as the description names it
	// and to act on it; empty when it cannot be found.
	ID         string       `json:"id"`
	Method     string       `json:"method"`
	Path       string       `json:"path"`
	Collection string       `json:"collection"`
	Request    string       `json:"request"`
	Version    string       `json:"version"`
	Used       []string     `json:"used"` // the flows that call it
	Statuses   []StatusView `json:"statuses"`
	Read       []string     `json:"read"`   // response fields a flow reads
	Unread     []string     `json:"unread"` // response fields no flow reads
	// Undocumented are the statuses a run got that the description does not document.
	Undocumented []int `json:"undocumented"`
}

// TagView is how many of a tag's operations some flow calls.
type TagView struct {
	Name  string `json:"name"`
	Used  int    `json:"used"`
	Total int    `json:"total"`
}

// CoverageView is the coverage of the flows against the descriptions, with its totals.
type CoverageView struct {
	Operations      []OperationView `json:"operations"`
	Tags            []TagView       `json:"tags"` // the operations by tag, in name order
	OperationsUsed  int             `json:"operationsUsed"`
	OperationsTotal int             `json:"operationsTotal"`
	StatusesSeen    int             `json:"statusesSeen"`
	StatusesTotal   int             `json:"statusesTotal"`
	FieldsRead      int             `json:"fieldsRead"`
	FieldsTotal     int             `json:"fieldsTotal"`
	// UndocumentedStatuses counts the statuses runs got that no description documents.
	UndocumentedStatuses int `json:"undocumentedStatuses"`
}

// ReadView is one read a change breaks, and why.
type ReadView struct {
	Expr string `json:"expr"`
	Why  string `json:"why"`
}

// BreakageView is one consumer a changed description breaks.
type BreakageView struct {
	Request string     `json:"request"`
	Version string     `json:"version"`
	Where   string     `json:"where"`  // "flow checkout › step pay"
	Reason  string     `json:"reason"` // set when the whole request is gone from the new description
	Reads   []ReadView `json:"reads"`
}

// SpecChangeView is what a changed description would break.
type SpecChangeView struct {
	Spec      string         `json:"spec"`
	Broken    bool           `json:"broken"`
	Breakages []BreakageView `json:"breakages"`
}

// Targets are the collections the checks can look at (not the Scratch draft).
func (s *ChecksService) Targets() []Choice {
	out := []Choice{}
	for _, c := range s.app.workspace.Collections() {
		if s.app.workspace.IsDraftCollection(c.Manifest.ID) {
			continue
		}
		out = append(out, Choice{ID: string(c.Manifest.ID), Label: c.Manifest.Name, Path: c.Manifest.Name})
	}
	return out
}

// Specs are the API descriptions a collection kept at import, by name.
func (s *ChecksService) Specs(collection string) []string {
	return append([]string{}, s.app.backend.SpecNames(model.ID(collection))...)
}

// Coverage measures the flows of a collection ("" for all of them) against its descriptions.
func (s *ChecksService) Coverage(collection string) (CoverageView, error) {
	cov, err := s.app.backend.Coverage(model.ID(collection))
	if err != nil {
		return CoverageView{}, err
	}
	v := CoverageView{Operations: []OperationView{}, Tags: []TagView{}}
	collections := s.app.backend.Collections()
	var tags []vm.TagCoverage
	for _, op := range cov.Operations {
		o := OperationView{Collection: op.Collection, Request: op.Request, Version: op.Version, Used: nonNil(op.Used), Read: nonNil(op.Read), Unread: nonNil(op.Unread), Undocumented: append([]int{}, op.Undocumented...), Statuses: []StatusView{}}
		for _, st := range op.Statuses {
			o.Statuses = append(o.Statuses, StatusView{Status: st.Status, Seen: st.Seen})
		}
		o.ID, o.Method, o.Path = operationRequest(collections, model.ID(collection), op)
		tags = vm.CountByTag(tags, op.Request, len(op.Used) > 0)
		v.Operations = append(v.Operations, o)
	}
	for _, t := range tags {
		v.Tags = append(v.Tags, TagView{Name: t.Name, Used: t.Used, Total: t.Total})
	}
	t := cov.Totals()
	v.OperationsUsed, v.OperationsTotal, v.StatusesSeen, v.StatusesTotal, v.FieldsRead, v.FieldsTotal = t.Used, t.Operations, t.SeenStatuses, t.Statuses, t.ReadFields, t.Fields
	v.UndocumentedStatuses = t.UndocumentedStatuses
	return v, nil
}

// operationRequest finds the request an operation was imported as: its id, its method and its path.
func operationRequest(collections []model.Collection, collection model.ID, op analysis.OperationCoverage) (id, method, path string) {
	for _, c := range collections {
		if (collection != "" && c.Manifest.ID != collection) || c.Manifest.Name != op.Collection {
			continue
		}
		for _, r := range c.Requests {
			if r.Path != op.Request {
				continue
			}
			for _, v := range r.Versions {
				if v.Label == op.Version {
					return string(r.ID), v.Method, vm.OperationPath(v.URL)
				}
			}
		}
	}
	return "", "", ""
}

// maxDescription is the largest description that can be dropped on the screen, as the Import screen takes.
const maxDescription = 16 << 20

// SpecChangeDropped is SpecChange for a description dropped on the window, which has its text and no path.
func (s *ChecksService) SpecChangeDropped(collection, name, file, text string) (SpecChangeView, error) {
	if len(text) > maxDescription {
		return SpecChangeView{}, fmt.Errorf("%s is larger than 16 MB: choose it with Browse instead", file)
	}
	return s.specChange(collection, name, []byte(text))
}

// SpecChange says what the OpenAPI description at ref (a file or an http(s) address) would break if it replaced the
// one the collection kept as name ("" when it kept one). Nothing is written.
func (s *ChecksService) SpecChange(collection, name, ref string) (SpecChangeView, error) {
	data, err := readSpec(ref)
	if err != nil {
		return SpecChangeView{}, err
	}
	return s.specChange(collection, name, data)
}

func (s *ChecksService) specChange(collection, name string, data []byte) (SpecChangeView, error) {
	if collection == "" {
		return SpecChangeView{}, fmt.Errorf("choose the collection whose flows to check")
	}
	res, err := s.app.backend.ImpactAgainst(model.ID(collection), name, data)
	if err != nil {
		return SpecChangeView{}, err
	}
	return SpecChangeView{Spec: res.Spec, Broken: res.Broken(), Breakages: breakagesOf(res)}, nil
}

// breakagesOf lists what a changed description breaks, one entry per consumer.
func breakagesOf(res flowi.SpecImpact) []BreakageView {
	out := []BreakageView{}
	for _, b := range res.Breakages {
		bv := BreakageView{Request: b.Request, Version: b.Version, Where: consumerWhere(b.Consumer), Reason: b.Consumer.Reason, Reads: []ReadView{}}
		for _, r := range b.Consumer.Reads {
			bv.Reads = append(bv.Reads, ReadView{Expr: r.Expr, Why: r.Reason})
		}
		out = append(out, bv)
	}
	return out
}

// readSpec reads the description from a file, or downloads it.
func readSpec(ref string) ([]byte, error) {
	if flowi.IsImportURL(ref) {
		data, _, err := flowi.FetchImportSource(context.Background(), ref)
		return data, err
	}
	data, err := os.ReadFile(ref) //nolint:gosec // the person named the file in the window
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", ref, err)
	}
	return data, nil
}

// consumerWhere says where a consumer is written, the way the command line does.
func consumerWhere(c analysis.Consumer) string {
	switch {
	case c.Kind == analysis.KindRequest:
		return "the request's own extract and assert"
	case c.Kind == analysis.KindHook:
		return "hook " + c.Hook
	case c.Flow != "":
		return "flow " + c.Flow + " › step " + c.Node
	}
	return "hook " + c.Hook + " › step " + c.Node
}
