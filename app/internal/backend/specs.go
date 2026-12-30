// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.SpecsBackend = (*Workspace)(nil)

func (b *Workspace) LintSpecs(collection model.ID) (diag.List, error) {
	b.guard.Check("LintSpecs")
	return b.w().Specs().Lint(collection)
}

func (b *Workspace) Coverage(collection model.ID) (analysis.Coverage, error) {
	b.guard.Check("Coverage")
	cov, _, err := b.w().Analysis().Coverage(collection)
	return cov, err
}

func (b *Workspace) ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error) {
	b.guard.Check("ImpactAgainst")
	res, _, err := b.w().Specs().ImpactAgainst(collection, name, spec)
	return res, err
}

func (b *Workspace) SpecLintRules(collection model.ID) ([]flowi.SpecRule, error) {
	b.guard.Check("SpecLintRules")
	return b.w().Specs().LintRules(collection)
}

func (b *Workspace) SetSpecLintRule(collection model.ID, rule, level string) error {
	b.guard.Check("SetSpecLintRule")
	return b.w().Specs().SetLintRule(collection, rule, level)
}

func (b *Workspace) IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error) {
	b.guard.Check("IgnoredProblems")
	return b.w().Analysis().IgnoredProblems(collection)
}

func (b *Workspace) IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error {
	b.guard.Check("IgnoreProblem")
	return b.w().Analysis().IgnoreProblem(collection, rule)
}

func (b *Workspace) LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error) {
	b.guard.Check("LinkDecisions")
	return b.w().Analysis().LinkDecisions(collection)
}

func (b *Workspace) DecideLink(collection model.ID, d flowi.LinkDecision) error {
	b.guard.Check("DecideLink")
	return b.w().Analysis().DecideLink(collection, d)
}

func (b *Workspace) ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error {
	b.guard.Check("ForgetLinkDecision")
	return b.w().Analysis().ForgetLinkDecision(collection, d)
}

func (b *Workspace) StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error {
	b.guard.Check("StopIgnoringProblem")
	return b.w().Analysis().StopIgnoringProblem(collection, rule)
}

func (b *Workspace) SpecNames(collection model.ID) []string {
	b.guard.Check("SpecNames")
	specs, err := b.w().Specs().Kept(collection)
	if err != nil {
		return nil
	}
	out := make([]string, len(specs))
	for i, s := range specs {
		out[i] = s.Name
	}
	return out
}

func (b *Workspace) DescriptionFiles(collection model.ID) []string {
	b.guard.Check("DescriptionFiles")
	files, _ := b.w().Specs().DescriptionFiles(collection)
	return files
}

func (b *Workspace) DescriptionRequests(collection model.ID) map[string]int {
	b.guard.Check("DescriptionRequests")
	counts, _ := b.w().Collections().DescriptionRequests(collection)
	return counts
}

func (b *Workspace) RemoveDescription(collection model.ID, file string) error {
	b.guard.Check("RemoveDescription")
	return b.w().Collections().RemoveDescription(collection, file)
}

func (b *Workspace) ExportItems(collection model.ID) ([]flowi.ExportItem, error) {
	b.guard.Check("ExportItems")
	return b.w().Exports().Items(collection)
}

func (b *Workspace) ExportK6(collection model.ID, draft model.Flow) (flowi.K6Export, error) {
	b.guard.Check("ExportK6")
	return b.w().Exports().K6Draft(collection, draft)
}

func (b *Workspace) ExportDescription(collection model.ID, id string) ([]byte, error) {
	b.guard.Check("ExportDescription")
	return b.w().Exports().Description(collection, id)
}
