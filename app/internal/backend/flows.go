// SPDX-License-Identifier: AGPL-3.0-or-later

package backend

import (
	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

var _ vm.FlowsBackend = (*Workspace)(nil)

func (b *Workspace) DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error) {
	b.guard.Check("DeleteFlowToTrash")
	return b.w().DeleteFlowToTrash(t)
}

func (b *Workspace) MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	b.guard.Check("MoveFlow")
	return b.w().MoveFlow(t, path)
}

func (b *Workspace) DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	b.guard.Check("DuplicateFlow")
	return b.w().DuplicateFlow(t, path)
}

func (b *Workspace) DeleteFlow(t flowi.FlowTarget) error {
	b.guard.Check("DeleteFlow")
	return b.w().DeleteFlow(t)
}

func (b *Workspace) ExportMermaid(t flowi.FlowTarget) (string, error) {
	b.guard.Check("ExportMermaid")
	return b.w().ExportMermaid(t)
}

func (b *Workspace) ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error) {
	b.guard.Check("ExportArazzo")
	return b.w().ExportArazzo(t)
}

func (b *Workspace) FlowSource(t flowi.FlowTarget, f model.Flow) (flowi.FlowText, error) {
	b.guard.Check("FlowSource")
	return b.w().FlowSource(t, f)
}

func (b *Workspace) CheckFlowDraft(t flowi.FlowTarget, f model.Flow) diag.List {
	b.guard.Check("CheckFlowDraft")
	return b.w().CheckFlowDraft(t, f)
}

// ParseFlowSnippet reads copied steps, which may name their requests by path alone.
func (b *Workspace) ParseFlowSnippet(t flowi.FlowTarget, text string) (model.Flow, diag.List, error) {
	b.guard.Check("ParseFlowSnippet")
	return b.w().ParseFlowSnippet(t, text)
}

func (b *Workspace) ParseFlowSource(t flowi.FlowTarget, text string) (model.Flow, diag.List, error) {
	b.guard.Check("ParseFlowSource")
	return b.w().ParseFlowSource(t, text)
}

// FlowSum fingerprints the flow's file as it is on disk now.
func (b *Workspace) FlowSum(t flowi.FlowTarget) (string, error) {
	b.guard.Check("FlowSum")
	return b.w().FlowSum(t)
}

func (b *Workspace) PreflightFlow(t flowi.FlowTarget, env string, draft *model.Flow) ([]flowi.Need, error) {
	b.guard.Check("PreflightFlow")
	return b.w().PreflightFlow(t, env, draft)
}

func (b *Workspace) FlowWrites(t flowi.FlowTarget, draft *model.Flow) ([]flowi.FlowWrite, error) {
	b.guard.Check("FlowWrites")
	return b.w().FlowWrites(t, draft)
}

func (b *Workspace) DraftFlowWrites(collection model.ID, draft model.Flow) ([]flowi.FlowWrite, error) {
	b.guard.Check("DraftFlowWrites")
	return b.w().DraftFlowWrites(collection, draft)
}

func (b *Workspace) SaveFlow(t flowi.FlowTarget, f model.Flow, dropComments bool, expect string) error {
	b.guard.Check("SaveFlow")
	return b.w().SaveFlow(t, f, flowi.SaveOptions{DropComments: dropComments, Expect: expect})
}

func (b *Workspace) FlowCompatibility(t flowi.FlowTarget) diag.List {
	b.guard.Check("FlowCompatibility")
	return b.w().FlowCompatibility(t)
}

func (b *Workspace) NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error) {
	b.guard.Check("NewUntitledFlow")
	return b.w().NewUntitledFlow(collection)
}

func (b *Workspace) NewFlow(collection model.ID, path string) (flowi.FlowTarget, error) {
	b.guard.Check("NewFlow")
	return b.w().NewFlow(collection, path)
}

func (b *Workspace) PreviewNewFlow(collection model.ID, path string, f model.Flow) (flowi.FlowPreview, error) {
	b.guard.Check("PreviewNewFlow")
	return b.w().PreviewNewFlow(collection, path, f)
}

func (b *Workspace) FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error) {
	b.guard.Check("FlowLayout")
	return b.w().FlowLayout(t)
}

func (b *Workspace) SaveFlowLayout(t flowi.FlowTarget, l model.Layout) error {
	b.guard.Check("SaveFlowLayout")
	return b.w().SaveFlowLayout(t, l)
}

func (b *Workspace) Completions(collection model.ID, f model.Flow, nodePath string) ([]flowi.Completion, error) {
	b.guard.Check("Completions")
	return b.w().CompletionsIn(collection, f, nodePath)
}

// FlowActivity is where flow t came from and how its runs went.
func (b *Workspace) FlowActivity(t flowi.FlowTarget) (flowi.Activity, error) {
	b.guard.Check("FlowActivity")
	return b.w().FlowActivity(t)
}

func (b *Workspace) KeepFlowEdits(t flowi.FlowTarget, f model.Flow) error {
	b.guard.Check("KeepFlowEdits")
	return b.w().KeepFlowEdits(t, f)
}

func (b *Workspace) KeptFlowEdits(t flowi.FlowTarget) (string, bool, error) {
	b.guard.Check("KeptFlowEdits")
	return b.w().KeptFlowEdits(t)
}
