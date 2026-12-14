// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// FlowSelection says which flows a CI run takes. Every filter narrows the others: a flow must be in the folder, carry
// one of the tags (when any are given) and carry none of the skipped tags.
type FlowSelection struct {
	Collection string   // name or id; "" is every collection
	Folder     string   // only the flows under this folder of flows/ ("billing"); "" is all of them
	Tags       []string // a flow carries at least one of these, its own `tags:` or its folder's; none: no filter
	SkipTags   []string // a flow that carries any of these is left out
}

// SelectFlows lists the flows the selection names, in collection and file order. It fails when none is left, so a
// misspelt tag or folder in CI is an error and not a green run of nothing: FLW-FLOW-004 for a tag nothing carries,
// FLW-FLOW-005 for no flow at all.
func (w *Workspace) SelectFlows(sel FlowSelection) ([]FlowTarget, error) {
	w.mu.RLock()
	defer w.mu.RUnlock()
	candidates, err := w.collectionsNamed(sel.Collection)
	if err != nil {
		return nil, err
	}
	folder := strings.Trim(sel.Folder, "/")
	var found []FlowTarget
	for _, c := range candidates {
		for _, f := range c.Flows {
			if inFolder(f.Path, folder) && selectedByTags(c, f, sel) {
				found = append(found, FlowTarget{Collection: c.Manifest.ID, Flow: f.ID})
			}
		}
	}
	if len(found) > 0 {
		return found, nil
	}
	if len(sel.Tags) > 0 && !anyFlowCarries(candidates, sel.Tags) {
		return nil, diagErr(diag.CodeFlowTagEmpty, map[string]string{"tag": strings.Join(sel.Tags, `", "`)})
	}
	return nil, diagErr(diag.CodeFlowNone, nil)
}

// IsFlowFolder says whether ref names a folder of flows (billing, or billing/): some flow lies under it and none is
// called exactly that, so a flow of the same name as a folder still runs as the flow.
func (w *Workspace) IsFlowFolder(ref, collection string) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()
	candidates, err := w.collectionsNamed(collection)
	if err != nil {
		return false
	}
	folder := strings.Trim(ref, "/")
	if folder == "" {
		return false
	}
	slash := strings.HasSuffix(ref, "/")
	for _, c := range candidates {
		if !slash && slices.ContainsFunc(c.Flows, func(f model.Flow) bool { return f.Path == folder || string(f.ID) == ref }) {
			return false
		}
		if slices.ContainsFunc(c.Flows, func(f model.Flow) bool { return inFolder(f.Path, folder) && f.Path != folder }) {
			return true
		}
	}
	return false
}

// inFolder says whether the flow at path lies under folder ("" is every flow).
func inFolder(path, folder string) bool {
	return folder == "" || strings.HasPrefix(path, folder+"/")
}

func selectedByTags(c model.Collection, f model.Flow, sel FlowSelection) bool {
	tags := c.FlowTags(f)
	if len(sel.Tags) > 0 && !slices.ContainsFunc(sel.Tags, func(t string) bool { return slices.Contains(tags, t) }) {
		return false
	}
	return !slices.ContainsFunc(sel.SkipTags, func(t string) bool { return slices.Contains(tags, t) })
}

func anyFlowCarries(cs []model.Collection, tags []string) bool {
	return slices.ContainsFunc(cs, func(c model.Collection) bool {
		return slices.ContainsFunc(tags, func(t string) bool { return len(c.FlowsTagged(t)) > 0 })
	})
}
