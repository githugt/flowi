// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"fmt"
	"path"

	"github.com/githugt/flowi/app/internal/vm"
)

// TreeNode is one row of the workspace tree.
type TreeNode struct {
	ID       string      `json:"id"`
	Label    string      `json:"label"`
	Kind     string      `json:"kind"` // collection, missing, requests, folder, request, environments, environment, flows, flow, broken
	Method   string      `json:"method,omitempty"`
	Type     string      `json:"type,omitempty"`     // a request: http, grpc, message, db or file; a flow: flow
	TypeName string      `json:"typeName,omitempty"` // that in words: HTTP, gRPC, Async, Database, Data file, Flow
	Where    string      `json:"where,omitempty"`    // "Collection / folder / subfolder": where a request, flow or folder lives
	Name     string      `json:"name,omitempty"`     // what a folder's order calls it: the file or folder name
	Draft    bool        `json:"draft,omitempty"`
	Scratch  bool        `json:"scratch,omitempty"` // the Drafts try-out space
	Tree     string      `json:"tree,omitempty"`    // folders and groups: requests or flows; requests can be dropped only on the first
	Detail   string      `json:"detail,omitempty"`  // a broken file: why it could not be read, with the line
	Status   *StatusMark `json:"status,omitempty"`  // a request, flow or folder: its development status as it resolves
	Tags     []string    `json:"tags,omitempty"`    // a request, flow or folder: the tags that apply to it
	Children []TreeNode  `json:"children,omitempty"`
}

// Tree is the workspace as the sidebar shows it.
type Tree struct {
	Name         string            `json:"name"`
	Folder       string            `json:"folder"` // where workspace.yaml lives; "" when unknown
	Roots        []TreeNode        `json:"roots"`
	Environments []string          `json:"environments"`
	EnvColours   map[string]string `json:"envColours"` // by environment name; absent: the default colour
	Protected    []string          `json:"protected"`  // the environments that ask before a request that changes data is sent
	Selected     string            `json:"selected"`
}

// kindName is the name the window knows a tree node kind by. A switch, not a map built per tree node.
func kindName(k vm.NodeKind) string {
	switch k {
	case vm.NodeCollection:
		return "collection"
	case vm.NodeMissing:
		return "missing"
	case vm.NodeRequestsGroup:
		return "requests"
	case vm.NodeFolder:
		return "folder"
	case vm.NodeRequest:
		return "request"
	case vm.NodeEnvironmentsGroup:
		return "environments"
	case vm.NodeEnvironment:
		return "environment"
	case vm.NodeFlowsGroup:
		return "flows"
	case vm.NodeFlow:
		return "flow"
	case vm.NodeBroken:
		return "broken"
	}
	return ""
}

// WorkspaceService is the workspace tree and the selected environment.
type WorkspaceService struct {
	app    *App
	memory sidebarMemory
}

// Tree is the workspace now.
func (s *WorkspaceService) Tree() Tree {
	s.app.treeReady.wait() // an event sent before the window listens would be lost
	var t Tree
	s.app.actor.Do(func() { t = s.tree() })
	return t
}

// LocationView says where the collection of a tree node lives: the footer
// shows it for the tab in front.
type LocationView struct {
	Name string `json:"name"`
	// Collection is the collection's id, for what the footer opens about it (its changes since the last commit).
	Collection string `json:"collection"`
	Path       string `json:"path"`   // the collection's folder; shown on hover
	Branch     string `json:"branch"` // the git branch checked out there, "" when the folder is in no repository
	Scratch    bool   `json:"scratch"`
}

// Location is where the collection holding tree node `node` lives; the zero
// value when the node belongs to no collection.
func (s *WorkspaceService) Location(node string) LocationView {
	var loc LocationView
	s.app.actor.Do(func() {
		ws := s.app.workspace
		c, ok := ws.Collection(ws.Node(node).Collection)
		if !ok {
			return
		}
		loc = LocationView{Name: c.Manifest.Name, Collection: string(c.Manifest.ID), Path: c.Root, Scratch: ws.InScratch(node)}
		if !loc.Scratch {
			loc.Branch = vm.GitBranch(c.Root) // reads two small files; the tab changes seldom
		}
	})
	return loc
}

// RevealLocation shows the folder of the collection that holds tree node `node` in the system's file manager (Finder,
// Explorer, or the file manager the desktop has chosen). A draft in Scratch has no folder to show.
func (s *WorkspaceService) RevealLocation(node string) error {
	loc := s.Location(node)
	if loc.Path == "" || loc.Scratch {
		return errNoFolderToShow
	}
	if s.app.pickers.Reveal == nil {
		return errNoReveal
	}
	if err := s.app.pickers.Reveal(loc.Path); err != nil {
		return fmt.Errorf("showing the folder: %w", err)
	}
	return nil
}

// entryName is what a folder's order calls a row: the last part of its path. Only
// requests, flows and folders can be ordered.
func entryName(n vm.TreeNode) string {
	switch n.Kind {
	case vm.NodeRequest, vm.NodeFlow, vm.NodeFolder:
		return path.Base(n.Path)
	}
	return ""
}

// ReorderAsk is sent as the "reorder-needs-confirm" event when putting entries in
// another order would rewrite a folder file that has comments: the window asks,
// then calls Reorder again with dropComments.
type ReorderAsk struct {
	Parent string   `json:"parent"`
	Names  []string `json:"names"`
}

// Reorder sets the order of the entries inside tree row `parent` (a collection's
// Requests or Flows row, or a folder) to names, the entries' names top to bottom.
// The tree changes when it is done; a problem is shown as a notice.
func (s *WorkspaceService) Reorder(parent string, names []string, dropComments bool) {
	s.app.actor.Do(func() {
		ws := s.app.workspace
		n := ws.Node(parent)
		dir := ""
		switch n.Kind {
		case vm.NodeRequestsGroup, vm.NodeFlowsGroup:
		case vm.NodeFolder:
			dir = n.Path
		default:
			s.app.emit("notice", Notice{Level: "error", Text: "only the entries of a folder can be put in another order"})
			return
		}
		ws.SetFolderOrder(n.Collection, n.Tree, dir, names, dropComments, func(err error) {
			if vm.IsDropsComments(err) {
				s.app.emit("reorder-needs-confirm", ReorderAsk{Parent: parent, Names: names})
				return
			}
			s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)})
		})
	})
}

// SelectEnvironment chooses the environment requests and flows run with.
func (s *WorkspaceService) SelectEnvironment(name string) {
	s.app.actor.Do(func() { s.app.workspace.SelectEnv(name) })
}

// tree builds the Tree; call it on the actor.
func (s *WorkspaceService) tree() Tree {
	ws := s.app.workspace
	return Tree{
		Name:         ws.WorkspaceName(),
		Folder:       s.app.workspaceFolder(),
		Roots:        s.nodes(ws.Children("")),
		Environments: append([]string{}, ws.Environments()...),
		EnvColours:   ws.EnvColours(),
		Protected:    ws.ProtectedEnvs(),
		Selected:     ws.SelectedEnv(),
	}
}

func (s *WorkspaceService) nodes(ids []string) []TreeNode {
	out := make([]TreeNode, 0, len(ids))
	for _, id := range ids {
		n := s.app.workspace.Node(id)
		out = append(out, TreeNode{
			ID: id, Label: s.app.workspace.Display(id), Kind: kindName(n.Kind),
			Method: n.Method, Type: n.Type, TypeName: n.TypeName, Where: n.Where, Name: entryName(n), Draft: n.Draft, Scratch: n.Scratch, Tree: n.Tree, Detail: n.Detail, Status: markOf(n), Tags: n.Tags, Children: s.nodes(s.app.workspace.Children(id)),
		})
	}
	return out
}
