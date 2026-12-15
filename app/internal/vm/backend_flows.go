// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// FlowsBackend is flows: their files, source text, layout and checks. It is part of Backend; its methods block (disk, network, vault): call them
// only through a Worker.
type FlowsBackend interface {
	DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error)
	// MoveFlow renames a flow or moves it to another folder of its collection, keeping its id and its saved runs.
	MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error)
	DeleteFlow(t flowi.FlowTarget) error
	DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error)
	// ExportMermaid is the saved flow as a Mermaid flowchart.
	ExportMermaid(t flowi.FlowTarget) (string, error)
	ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error)
	// FlowSource shows f (flow t with unsaved edits) as text; ParseFlowSource reads such text back.
	FlowSource(t flowi.FlowTarget, f model.Flow) (flowi.FlowText, error)
	ParseFlowSource(t flowi.FlowTarget, text string) (model.Flow, diag.List, error)
	// ParseFlowSnippet reads steps copied from a flow, whose requests may be named by path alone, as a portable copy writes.
	ParseFlowSnippet(t flowi.FlowTarget, text string) (model.Flow, diag.List, error)
	// CheckFlowDraft validates f in place of flow t and returns the problems in that flow.
	CheckFlowDraft(t flowi.FlowTarget, f model.Flow) diag.List
	// KeepFlowEdits stores a flow's unsaved edits for the next start; KeptFlowEdits returns them as source text and forgets them.
	KeepFlowEdits(t flowi.FlowTarget, f model.Flow) error
	KeptFlowEdits(t flowi.FlowTarget) (string, bool, error)
	// SaveFlow writes f. expect is the FlowSum from when the flow was loaded: when the file has changed since, the
	// save is refused with FLW-WRITE-005; "" saves over whatever is there.
	SaveFlow(t flowi.FlowTarget, f model.Flow, dropComments bool, expect string) error
	// FlowSum fingerprints the flow's file as it is on disk now, for SaveFlow's expect.
	FlowSum(t flowi.FlowTarget) (string, error)
	// FlowCompatibility lists the steps of a flow only Flowi can run (FLW-ARAZZO-002).
	FlowCompatibility(t flowi.FlowTarget) diag.List
	// PreflightFlow lists what a run of the flow (the draft, when given) reads from env that env does not have.
	PreflightFlow(t flowi.FlowTarget, env string, draft *model.Flow) ([]flowi.Need, error)
	// FlowWrites lists the steps of the flow (the draft, when given) that change data, subflows included.
	FlowWrites(t flowi.FlowTarget, draft *model.Flow) ([]flowi.FlowWrite, error)
	// DraftFlowWrites is FlowWrites for a flow that has no file yet (the chain builder's draft).
	DraftFlowWrites(collection model.ID, draft model.Flow) ([]flowi.FlowWrite, error)
	NewFlow(collection model.ID, path string) (flowi.FlowTarget, error)
	// PreviewNewFlow shows f as NewFlow and SaveFlow would write it at path, with what validation says, writing nothing.
	PreviewNewFlow(collection model.ID, path string, f model.Flow) (flowi.FlowPreview, error)
	NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error)
	FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error)
	SaveFlowLayout(t flowi.FlowTarget, l model.Layout) error
	Completions(collection model.ID, f model.Flow, nodePath string) ([]flowi.Completion, error)
	FlowActivity(t flowi.FlowTarget) (flowi.Activity, error)
}
