// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"path"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Requests could only be renamed by typing a new path, inside their own
// collection, one at a time, and the entry was called "Rename / move" though
// the dialog asked for nothing but the path. Moving is now its own action:
// any number of requests, to any collection or request folder, chosen in a
// list or by dropping them on a row of the tree.

// MoveTargetView is a place requests can be moved to: a collection's
// requests, or a folder among them.
type MoveTargetView struct {
	Row   string `json:"row"`   // the tree row: a collection or a request folder
	Label string `json:"label"` // "Payments / auth / tokens"
	Depth int    `json:"depth"` // 0 for a collection
	Draft bool   `json:"draft,omitempty"`
}

// renamedPath is where a renamed row goes: name in the same folder. A name
// with a slash is a path from the top, as the old Rename / move took.
func renamedPath(old, name string) string {
	if name == "" || strings.Contains(name, "/") {
		return strings.Trim(name, "/")
	}
	if dir := path.Dir(old); dir != "." {
		return dir + "/" + name
	}
	return name
}

// withMove adds Move to… to the menu of one or more requests: after Rename
// for one, before Delete for several.
func withMove(entries []MenuEntry, ws *vm.Workspace, ids []string) []MenuEntry {
	if len(ids) == 0 || slices.ContainsFunc(ids, func(id string) bool { return ws.Node(id).Kind != vm.NodeRequest }) {
		return entries
	}
	// No "dirty" guard: a move takes the edit slot along, and the window stores open edits first (Keep).
	move := MenuEntry{Action: "move", Label: "Move to…", Dialog: "move"}
	at := slices.IndexFunc(entries, func(e MenuEntry) bool { return e.Action == "rename" }) + 1
	if at == 0 {
		at = slices.IndexFunc(entries, func(e MenuEntry) bool { return e.Action == "delete" })
	}
	if at < 0 {
		at = len(entries)
	}
	return slices.Insert(entries, at, move)
}

// withLabelsEntry adds Tags and status… to the menu of one request, flow or folder, after Rename (or Move to…).
func withLabelsEntry(entries []MenuEntry, ws *vm.Workspace, ids []string) []MenuEntry {
	if len(ids) != 1 {
		return entries
	}
	if k := ws.Node(ids[0]).Kind; k != vm.NodeRequest && k != vm.NodeFlow && k != vm.NodeFolder {
		return entries
	}
	entry := MenuEntry{Action: "labels", Label: "Tags and status…", Dialog: "labels"}
	at := slices.IndexFunc(entries, func(e MenuEntry) bool { return e.Action == "move" }) + 1
	if at == 0 {
		at = slices.IndexFunc(entries, func(e MenuEntry) bool { return e.Action == "rename" }) + 1
	}
	if at == 0 {
		at = slices.IndexFunc(entries, func(e MenuEntry) bool { return e.Action == "delete" })
	}
	if at < 0 {
		at = len(entries)
	}
	return slices.Insert(entries, at, entry)
}

// MoveTargets lists where requests can go: every collection, its request
// folders under it, in tree order.
func (s *WorkspaceService) MoveTargets() []MoveTargetView { return s.PlaceTargets("requests") }

// treeFolders are the folders of tree ("requests" or "flows") below row, depth first.
func treeFolders(ws *vm.Workspace, row, label string, depth int, tree string) []MoveTargetView {
	var out []MoveTargetView
	for _, id := range ws.Children(row) {
		n := ws.Node(id)
		switch {
		case isGroupOf(n, tree):
			out = append(out, treeFolders(ws, id, label, depth, tree)...)
		case n.Kind == vm.NodeFolder && n.Tree == tree:
			name := label + " / " + path.Base(n.Path)
			out = append(out, MoveTargetView{Row: id, Label: name, Depth: depth})
			out = append(out, treeFolders(ws, id, name, depth+1, tree)...)
		}
	}
	return out
}

// isGroupOf says whether n is the "Requests" or "Flows" group of tree.
func isGroupOf(n vm.TreeNode, tree string) bool {
	return (n.Kind == vm.NodeRequestsGroup || n.Kind == vm.NodeFlowsGroup) && n.Tree == tree
}

// moveDestination is the collection and folder a row stands for: a
// collection or its requests group is the top of its requests, a request
// folder is itself. ok is false for any other row.
func moveDestination(ws *vm.Workspace, row string) (collection model.ID, folder string, ok bool) {
	return placeDestination(ws, row, "requests")
}

// placeDestination is moveDestination for tree: a collection or the group of
// tree is its top, a folder of tree is itself.
func placeDestination(ws *vm.Workspace, row, tree string) (collection model.ID, folder string, ok bool) {
	n := ws.Node(row)
	switch {
	case n.Kind == vm.NodeCollection, isGroupOf(n, tree):
		return n.Collection, "", true
	case n.Kind == vm.NodeFolder && n.Tree == tree:
		return n.Collection, n.Path, true
	}
	return "", "", false
}

// MoveInto moves requests into a collection or request folder, and flows into a folder of the flows of their own
// collection (a row of the tree), each keeping its name. A request or flow already there stays; one whose name is taken
// there is reported and stays. A single moved row opens again at its new place.
// Before: a flow could not be moved at all.
func (s *WorkspaceService) MoveInto(ids []string, row string) {
	s.app.actor.Do(func() {
		ws, emit := s.app.workspace, s.app.emit
		fail := func(err error) { emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) }
		var open func(string)
		if len(ids) == 1 {
			open = func(node string) { emit("open", node) }
		}
		collection, folder, reqOK := moveDestination(ws, row)
		flowCollection, flowFolder, flowOK := placeDestination(ws, row, "flows")
		for _, id := range ids {
			n := ws.Node(id)
			switch n.Kind {
			case vm.NodeRequest:
				if !reqOK {
					emit("notice", Notice{Level: "error", Text: "Requests can be moved into a collection or a request folder."})
					return
				}
				to := path.Join(folder, path.Base(n.Path))
				if n.Collection == collection && to == n.Path {
					continue
				}
				ws.MoveRequest(flowi.RequestTarget{Collection: n.Collection, Request: n.Request}, collection, to, open, fail)
			case vm.NodeFlow:
				switch {
				case !flowOK:
					emit("notice", Notice{Level: "error", Text: "Flows can be moved into a folder of the flows."})
					return
				case flowCollection != n.Collection:
					emit("notice", Notice{Level: "error", Text: "A flow stays in its collection: its steps refer to requests there."})
					return
				}
				to := path.Join(flowFolder, path.Base(n.Path))
				if to == n.Path {
					continue
				}
				ws.MoveFlow(flowi.FlowTarget{Collection: n.Collection, Flow: n.Flow}, to, open, fail)
			}
		}
	})
}
