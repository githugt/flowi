// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"fmt"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.FlowsBackend, over the state in Backend.

// DeleteFlowToTrash removes the flow and keeps it in Trash, as the real backend does.
func (f *Backend) DeleteFlowToTrash(t flowi.FlowTarget) (flowi.TrashedItem, error) {
	f.record("DeleteFlowToTrash " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return flowi.TrashedItem{}, err
	}
	var item flowi.TrashedItem
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, fl := range f.Cols[ci].Flows {
			if fl.ID == t.Flow {
				item = flowi.TrashedItem{ID: "trash-" + string(fl.ID), Kind: flowi.TrashFlow, Name: fl.Name, Path: fl.Path, Collection: t.Collection}
				f.Trash = append(f.Trash, item)
				if f.trashedFlows == nil {
					f.trashedFlows = map[string]model.Flow{}
				}
				f.trashedFlows[item.ID] = fl
			}
		}
		f.Cols[ci].Flows = slices.DeleteFunc(slices.Clone(f.Cols[ci].Flows), func(fl model.Flow) bool { return fl.ID == t.Flow })
	}
	return item, nil
}

// DuplicateFlow adds a copy of the flow to the fake's collection.
func (f *Backend) DuplicateFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	f.record("DuplicateFlow " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	copyID := t.Flow + "-copy"
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		for _, fl := range f.Cols[ci].Flows {
			if fl.ID == t.Flow {
				fl.ID, fl.Path = copyID, path
				f.Cols[ci].Flows = append(slices.Clone(f.Cols[ci].Flows), fl)
				break
			}
		}
	}
	return flowi.FlowTarget{Collection: t.Collection, Flow: copyID}, nil
}

// MoveFlow gives the flow its new path in the fake's collection; it keeps its id.
func (f *Backend) MoveFlow(t flowi.FlowTarget, path string) (flowi.FlowTarget, error) {
	f.record("MoveFlow " + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		flows := slices.Clone(f.Cols[ci].Flows)
		for i := range flows {
			if flows[i].ID == t.Flow {
				flows[i].Path = path
			}
		}
		f.Cols[ci].Flows = flows
	}
	return t, nil
}

// DeleteFlow removes the flow from the fake's collection.
func (f *Backend) DeleteFlow(t flowi.FlowTarget) error {
	f.record("DeleteFlow " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if err := f.deleteFailure(); err != nil {
		return err
	}
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID == t.Collection {
			f.Cols[ci].Flows = slices.DeleteFunc(slices.Clone(f.Cols[ci].Flows), func(fl model.Flow) bool { return fl.ID == t.Flow })
		}
	}
	return nil
}

// FlowCompatibility returns Compat.
func (f *Backend) FlowCompatibility(flowi.FlowTarget) diag.List {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Compat
}

// ExportMermaid returns a fixed chart for any flow.
func (f *Backend) ExportMermaid(t flowi.FlowTarget) (string, error) {
	f.record("ExportMermaid " + string(t.Flow))
	return "flowchart TD\n", nil
}

// ExportArazzo returns a fixed document, with ArazzoNotes as what had no equivalent.
func (f *Backend) ExportArazzo(t flowi.FlowTarget) ([]byte, diag.List, error) {
	f.record("ExportArazzo " + string(t.Flow))
	return []byte("arazzo: 1.0.1\n"), f.ArazzoNotes, f.ArazzoErr
}

// FlowSource shows a flow as "nodes: <count>"; its Arazzo file is a fixed document.
func (f *Backend) FlowSource(t flowi.FlowTarget, fl model.Flow) (flowi.FlowText, error) {
	f.record("FlowSource " + string(t.Flow))
	f.SourcedFlow = fl
	return flowi.FlowText{Flow: fmt.Sprintf("nodes: %d\n", len(fl.Nodes)), File: "arazzo: 1.1.0\n"}, nil
}

// CheckFlowDraft reports DraftDiags.
func (f *Backend) CheckFlowDraft(t flowi.FlowTarget, _ model.Flow) diag.List {
	f.record("CheckFlowDraft " + string(t.Flow))
	return f.DraftDiags
}

// ParseFlowSource returns ParsedFlow, with SourceDiags as what is wrong with the text.
func (f *Backend) ParseFlowSource(t flowi.FlowTarget, _ string) (model.Flow, diag.List, error) {
	f.record("ParseFlowSource " + string(t.Flow))
	if f.ParsedFlow != nil {
		return *f.ParsedFlow, f.SourceDiags, nil
	}
	return model.Flow{}, f.SourceDiags, nil
}

// ParseFlowSnippet answers as ParseFlowSource does.
func (f *Backend) ParseFlowSnippet(t flowi.FlowTarget, _ string) (model.Flow, diag.List, error) {
	f.record("ParseFlowSnippet " + string(t.Flow))
	if f.ParsedFlow != nil {
		return *f.ParsedFlow, f.SourceDiags, nil
	}
	return model.Flow{}, f.SourceDiags, nil
}

// PreflightFlow answers with Needs.
func (f *Backend) PreflightFlow(flowi.FlowTarget, string, *model.Flow) ([]flowi.Need, error) {
	f.record("PreflightFlow")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.Needs, nil
}

// FlowWrites answers with FlowWritesOf.
func (f *Backend) FlowWrites(flowi.FlowTarget, *model.Flow) ([]flowi.FlowWrite, error) {
	f.record("FlowWrites")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.FlowWritesOf, nil
}

// DraftFlowWrites answers with FlowWritesOf, as FlowWrites does, and keeps the draft it was asked about.
func (f *Backend) DraftFlowWrites(_ model.ID, draft model.Flow) ([]flowi.FlowWrite, error) {
	f.record("DraftFlowWrites")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.LastTryDraft = draft
	return f.FlowWritesOf, nil
}

// FlowSum is DiskSum: set it to stand for the flow's file being changed by someone else.
func (f *Backend) FlowSum(flowi.FlowTarget) (string, error) {
	f.record("FlowSum")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.DiskSum, nil
}

// SaveFlow records the flow and replaces it in Cols.
func (f *Backend) SaveFlow(t flowi.FlowTarget, fl model.Flow, drop bool, expect string) error {
	f.record("SaveFlow")
	if f.SaveGate != nil {
		<-f.SaveGate
	}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.SaveErr != nil && !drop {
		return f.SaveErr
	}
	if f.SaveFlowErr != nil {
		return f.SaveFlowErr
	}
	if expect != "" && f.DiskSum != "" && expect != f.DiskSum {
		return diag.List{diag.New(diag.CodeWriteChangedOnDisk, diag.Location{File: "flow.arazzo.yaml"}, map[string]string{"file": "flow.arazzo.yaml"})}.Err()
	}
	f.SavedFlows = append(f.SavedFlows, fl)
	if f.DiskSum != "" {
		f.DiskSum = fmt.Sprintf("saved-%d", len(f.SavedFlows)) // the file now holds what this save wrote
	}
	for ci := range f.Cols {
		for fi := range f.Cols[ci].Flows {
			if f.Cols[ci].Flows[fi].ID == t.Flow {
				f.Cols[ci].Flows[fi] = fl
			}
		}
	}
	return nil
}

func (f *Backend) NewFlow(collection model.ID, path string) (flowi.FlowTarget, error) {
	f.record("NewFlow " + path)
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

// PreviewNewFlow shows the flow as a few lines of its own (id, request, with), not as the library writes it; Problems
// are PreviewDiags.
func (f *Backend) PreviewNewFlow(_ model.ID, path string, fl model.Flow) (flowi.FlowPreview, error) {
	f.record("PreviewNewFlow " + path)
	f.PreviewedFlow = fl
	if f.PreviewFailure != nil {
		return flowi.FlowPreview{}, f.PreviewFailure
	}
	var text strings.Builder
	text.WriteString("nodes:\n")
	for _, n := range fl.Nodes {
		text.WriteString("  - id: " + n.ID + "\n")
		if n.Request != nil {
			text.WriteString("    request: " + n.Request.Request.Path + "\n")
			for _, kv := range n.Request.With {
				text.WriteString("    with " + kv.Key + ": " + kv.Value + "\n")
			}
		}
	}
	return flowi.FlowPreview{Path: path, Name: path, File: "flows/" + path + ".arazzo.yaml", Text: flowi.FlowText{Flow: text.String(), File: "arazzo: 1.1.0\n" + text.String()}, Problems: f.PreviewDiags}, nil
}

func (f *Backend) NewUntitledFlow(collection model.ID) (flowi.FlowTarget, error) {
	f.record("NewUntitledFlow " + string(collection))
	if f.NewErr != nil {
		return flowi.FlowTarget{}, f.NewErr
	}
	return flowi.FlowTarget{Collection: collection, Flow: "new"}, nil
}

// FlowActivity returns ActivityResult.
func (f *Backend) FlowActivity(_ flowi.FlowTarget) (flowi.Activity, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return f.ActivityResult, nil
}

func (f *Backend) FlowLayout(t flowi.FlowTarget) (model.Layout, diag.List, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Layout.Nodes == nil {
		return model.Layout{Flow: t.Flow, Nodes: map[string]model.Point{}}, nil, nil
	}
	return f.Layout, nil, nil
}

func (f *Backend) SaveFlowLayout(_ flowi.FlowTarget, l model.Layout) error {
	f.record("SaveFlowLayout")
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Layout = l
	return nil
}

func (f *Backend) Completions(model.ID, model.Flow, string) ([]flowi.Completion, error) {
	f.Mu.Lock()
	defer f.Mu.Unlock()
	return slices.Clone(f.CompletionList), nil
}

// KeepFlowEdits remembers the flow in Kept; KeptFlowEdits returns it as "nodes: <count>" and forgets it.
func (f *Backend) KeepFlowEdits(t flowi.FlowTarget, fl model.Flow) error {
	f.record("KeepFlowEdits " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.Kept == nil {
		f.Kept = map[model.ID]model.Flow{}
	}
	f.Kept[t.Flow] = fl
	return nil
}

func (f *Backend) KeptFlowEdits(t flowi.FlowTarget) (string, bool, error) {
	f.record("KeptFlowEdits " + string(t.Flow))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	fl, ok := f.Kept[t.Flow]
	delete(f.Kept, t.Flow)
	return fmt.Sprintf("nodes: %d\n", len(fl.Nodes)), ok, nil
}
