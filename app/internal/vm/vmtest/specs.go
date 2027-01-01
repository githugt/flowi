// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"fmt"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.SpecsBackend, over the state in Backend.

// LintSpecs answers with SpecFindings: the spec findings of every collection, notes included.
func (f *Backend) LintSpecs(model.ID) (diag.List, error) {
	f.record("LintSpecs")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.SpecFindings, nil
}

func (f *Backend) Coverage(collection model.ID) (analysis.Coverage, error) {
	f.record("Coverage " + string(collection))
	return f.Check.Coverage, f.Check.Err
}

func (f *Backend) ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error) {
	f.record("ImpactAgainst " + string(collection) + " " + name + " " + string(spec))
	return f.Check.Impact, f.Check.Err
}

func (f *Backend) SpecNames(model.ID) []string { return f.Check.Specs }

func (f *Backend) DescriptionFiles(model.ID) []string { return f.Check.Files }

func (f *Backend) DescriptionRequests(model.ID) map[string]int { return f.Check.Counts }

func (f *Backend) RemoveDescription(collection model.ID, file string) error {
	f.record("RemoveDescription " + string(collection) + " " + file)
	return f.Check.Err
}

func (f *Backend) ExportItems(model.ID) ([]flowi.ExportItem, error) {
	return f.Check.Exports, f.Check.Err
}

func (f *Backend) ExportK6(model.ID, model.Flow) (flowi.K6Export, error) {
	f.record("ExportK6")
	return flowi.K6Export{}, nil
}

func (f *Backend) ExportDescription(collection model.ID, id string) ([]byte, error) {
	f.record("ExportDescription " + string(collection) + " " + id)
	text, ok := f.Check.Exported[id]
	if !ok {
		return nil, flowi.ErrNoExport
	}
	return []byte(text), f.Check.Err
}

func (f *Backend) SpecLintRules(collection model.ID) ([]flowi.SpecRule, error) {
	f.record("SpecLintRules " + string(collection))
	return f.Check.Rules, f.Check.Err
}

func (f *Backend) SetSpecLintRule(collection model.ID, rule, level string) error {
	f.record("SetSpecLintRule " + string(collection) + " " + rule + " " + level)
	return f.Check.Err
}

func (f *Backend) IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error) {
	f.record("IgnoredProblems " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Ignored), f.Check.Err
}

func (f *Backend) LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error) {
	f.record("LinkDecisions " + string(collection))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.Links), f.Check.Err
}

func (f *Backend) DecideLink(collection model.ID, d flowi.LinkDecision) error {
	f.record("DecideLink " + string(collection) + " " + d.Request + " " + d.Input + " " + d.From + " " + d.Field + " " + fmt.Sprint(d.Rejected))
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Links = slices.DeleteFunc(f.Links, func(x flowi.LinkDecision) bool {
		return x.Request == d.Request && x.Input == d.Input && x.From == d.From && x.Field == d.Field
	})
	f.Links = append(f.Links, d)
	return nil
}

func (f *Backend) ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error {
	f.record("ForgetLinkDecision " + string(collection) + " " + d.Request + " " + d.Input + " " + d.From + " " + d.Field)
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Links = slices.DeleteFunc(f.Links, func(x flowi.LinkDecision) bool {
		return x.Request == d.Request && x.Input == d.Input && x.From == d.From && x.Field == d.Field
	})
	return nil
}

func (f *Backend) IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error {
	f.record("IgnoreProblem " + string(collection) + " " + string(rule.Code) + " " + rule.File + " " + rule.Host)
	if f.Check.Err != nil {
		return f.Check.Err
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if !slices.Contains(f.Ignored, rule) {
		f.Ignored = append(f.Ignored, rule)
	}
	return nil
}

func (f *Backend) StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error {
	f.record("StopIgnoringProblem " + string(collection) + " " + string(rule.Code) + " " + rule.File + " " + rule.Host)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Ignored = slices.DeleteFunc(f.Ignored, func(r flowi.IgnoreRule) bool { return r == rule })
	return f.Check.Err
}
