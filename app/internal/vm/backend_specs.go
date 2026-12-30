// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// SpecsBackend is API descriptions, the spec linter and what a collection chose to ignore. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type SpecsBackend interface {
	// LintSpecs is what the spec linter finds in the descriptions a collection kept, notes included: the findings the
	// collection's page lists. Validate has the ones that are problems.
	LintSpecs(collection model.ID) (diag.List, error)
	// Coverage measures how much of the imported API descriptions the flows use ("" measures every collection).
	Coverage(collection model.ID) (analysis.Coverage, error)
	// ImpactAgainst says what a changed OpenAPI description would break; name picks a kept description ("" when
	// there is one).
	ImpactAgainst(collection model.ID, name string, spec []byte) (flowi.SpecImpact, error)
	// SpecNames are the OpenAPI descriptions a collection kept at import.
	SpecNames(collection model.ID) []string
	// DescriptionFiles are the API descriptions it kept and the linter reads (OpenAPI, Swagger, AsyncAPI, OpenRPC, .proto), relative to it.
	DescriptionFiles(collection model.ID) []string
	// DescriptionRequests says how many requests each kept OpenAPI or AsyncAPI description makes, by its file relative to
	// the collection; a description whose count is not known has no entry. RemoveDescription deletes one with its overlays.
	DescriptionRequests(collection model.ID) map[string]int
	RemoveDescription(collection model.ID, file string) error
	// ExportItems lists the API descriptions a collection can hand to others; ExportDescription returns the text of one.
	ExportItems(collection model.ID) ([]flowi.ExportItem, error)
	ExportDescription(collection model.ID, id string) ([]byte, error)
	// ExportK6 writes a flow of the collection, saved or not, as a k6 load-test script.
	ExportK6(collection model.ID, draft model.Flow) (flowi.K6Export, error)
	// SpecLintRules lists the spec linter's rules with the level the collection set; SetSpecLintRule changes one ("" for the default).
	SpecLintRules(collection model.ID) ([]flowi.SpecRule, error)
	SetSpecLintRule(collection model.ID, rule, level string) error
	// IgnoredProblems lists what the collection chose not to be told about; IgnoreProblem adds a choice and
	// StopIgnoringProblem takes one back.
	IgnoredProblems(collection model.ID) ([]flowi.IgnoreRule, error)
	IgnoreProblem(collection model.ID, rule flowi.IgnoreRule) error
	StopIgnoringProblem(collection model.ID, rule flowi.IgnoreRule) error
	// LinkDecisions lists what the collection's people decided about where a request's inputs come from; DecideLink
	// records one and ForgetLinkDecision takes it back.
	LinkDecisions(collection model.ID) ([]flowi.LinkDecision, error)
	DecideLink(collection model.ID, d flowi.LinkDecision) error
	ForgetLinkDecision(collection model.ID, d flowi.LinkDecision) error
}
