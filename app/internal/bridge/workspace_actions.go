// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"path"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// Prompt describes the question an action asks before it runs.
type Prompt struct {
	Title     string   `json:"title"`
	Label     string   `json:"label"`
	Initial   string   `json:"initial"`
	Protocols []Choice `json:"protocols,omitempty"` // a protocol is asked too
}

// MenuEntry is one line of the tree's context menu.
type MenuEntry struct {
	Action  string  `json:"action"`
	Label   string  `json:"label"`
	Prompt  *Prompt `json:"prompt,omitempty"`  // ask this first
	Confirm string  `json:"confirm,omitempty"` // ask yes or no first
	// ConfirmTitle and ConfirmAction name the question and its yes button when the plain "Delete" would hide something:
	// a delete that leaves flow steps pointing at nothing says so on both.
	ConfirmTitle  string `json:"confirmTitle,omitempty"`
	ConfirmAction string `json:"confirmAction,omitempty"`
	Guard         string `json:"guard,omitempty"`  // "dirty": a tab of these rows may have unsaved edits; the window warns that they are lost before it goes on
	Dialog        string `json:"dialog,omitempty"` // "move": the window asks where with its own dialog
}

// Notice is published as the "notice" event: something the user should see.
type Notice struct {
	Level string `json:"level"` // error or info
	Text  string `json:"text"`
}

// actionNames names the actions this window can run (see do). The view-model
// offers more (move a draft to a folder, discard a draft, manage a missing
// collection); until they are ported they have no name here and stay out of
// the menu, rather than showing an entry that does nothing.
func actionNames() map[vm.Action]string {
	return map[vm.Action]string{
		vm.ActOpen: "open", vm.ActDuplicate: "duplicate", vm.ActRename: "rename", vm.ActDelete: "delete", vm.ActCopyMermaid: "mermaid",
		vm.ActNewRequest: "newRequest", vm.ActNewEnvironment: "newEnvironment", vm.ActNewFlow: "newFlow", vm.ActFlowFromRequests: "flowFromRequests",
		vm.ActNewFolder: "newFolder", vm.ActNewAsyncRequest: "newAsync", vm.ActNewGRPCRequest: "newGRPC", vm.ActNewGraphQLRequest: "newGraphQL", vm.ActNewDatasetRequest: "newDataset", vm.ActNewDataFileRequest: "newDataFile",
	}
}

// Menu is the context menu for the given rows (one row, or the marked rows).
func (s *WorkspaceService) Menu(ids []string) []MenuEntry {
	var out []MenuEntry
	s.app.actor.Do(func() {
		ws, names := s.app.workspace, actionNames()
		for _, item := range ws.MenuFor(ids) {
			if _, ported := names[item.Action]; ported {
				out = append(out, s.entry(item, ids))
			}
		}
		out = withMove(out, ws, ids)
		out = withLabelsEntry(out, ws, ids)
	})
	return out
}

func (s *WorkspaceService) entry(item vm.MenuItem, ids []string) MenuEntry {
	ws := s.app.workspace
	n := ws.Node(ids[0])
	e := MenuEntry{Action: actionNames()[item.Action], Label: menuLabel(item)}
	_, where := folderPrefix(n)
	switch item.Action {
	case vm.ActDuplicate:
		e.Prompt = &Prompt{Title: "Duplicate", Label: "Path", Initial: n.Path + "-copy"}
	case vm.ActRename:
		// Rename asks for a name only; Move to… changes the folder or collection.
		title := "Rename request"
		switch n.Kind {
		case vm.NodeFolder:
			title = "Rename folder"
		case vm.NodeFlow:
			title = "Rename flow"
		}
		e.Prompt = &Prompt{Title: title, Label: "Name", Initial: path.Base(n.Path)}
		e.Guard = "dirty"
	case vm.ActDelete:
		q := s.deleteQuestion(n, ids)
		e.Confirm, e.ConfirmTitle, e.ConfirmAction, e.Guard = q.Text, q.Title, q.Action, "dirty"
	case vm.ActNewRequest, vm.ActNewGraphQLRequest, vm.ActNewGRPCRequest:
		e.Prompt = &Prompt{Title: strings.TrimSuffix(e.Label, "…"), Label: nameLabel(where)}
	case vm.ActNewAsyncRequest:
		e.Prompt = &Prompt{Title: strings.TrimSuffix(e.Label, "…"), Label: nameLabel(where), Protocols: protocolChoices()}
	case vm.ActNewDatasetRequest:
		e.Prompt = &Prompt{Title: strings.TrimSuffix(e.Label, "…"), Label: nameLabel(where), Protocols: databasePromptChoices()}
	case vm.ActNewDataFileRequest:
		e.Prompt = &Prompt{Title: strings.TrimSuffix(e.Label, "…"), Label: nameLabel(where), Protocols: dataFilePromptChoices()}
	case vm.ActNewFolder:
		// The same name can exist among the requests and among the flows, so the prompt and the entry say which.
		kind := folderKind(n)
		e.Label = "New " + kind + " folder…"
		e.Prompt = &Prompt{Title: "New " + kind + " folder", Label: nameLabel(where)}
	case vm.ActNewEnvironment:
		e.Prompt = &Prompt{Title: "New environment", Label: "Name"}
	}
	return e
}

func menuLabel(item vm.MenuItem) string {
	switch item.Action {
	case vm.ActOpen:
		return "Open"
	case vm.ActDuplicate:
		return "Duplicate…"
	case vm.ActRename:
		return "Rename…"
	case vm.ActDelete:
		if item.Count > 1 {
			return fmt.Sprintf("Delete %d…", item.Count)
		}
		return "Delete…"
	case vm.ActCopyMermaid:
		return "Copy as Mermaid"
	case vm.ActNewRequest:
		return "New request…"
	case vm.ActNewAsyncRequest:
		return "New async request…"
	case vm.ActNewGraphQLRequest:
		return "New GraphQL request…"
	case vm.ActNewGRPCRequest:
		return "New gRPC request…"
	case vm.ActNewDatasetRequest:
		return "New database query…"
	case vm.ActNewDataFileRequest:
		return "New data file query…"
	case vm.ActNewEnvironment:
		return "New environment…"
	case vm.ActNewFolder:
		return "New folder…"
	case vm.ActNewFlow:
		return "New flow"
	case vm.ActFlowFromRequests:
		return fmt.Sprintf("New flow from %d requests", item.Count)
	}
	return ""
}

func protocolLabels() map[string]string {
	return map[string]string{
		model.ProtocolWS: "WebSocket", model.ProtocolSSE: "Server-Sent Event", model.ProtocolMQTT: "MQTT", model.ProtocolKafka: "Kafka",
		model.ProtocolAMQP: "AMQP (RabbitMQ)", model.ProtocolAMQP10: "AMQP 1.0 (Artemis, Qpid…)", model.ProtocolNATS: "NATS", model.ProtocolRedis: "Redis", model.ProtocolSQS: "AWS SQS",
		model.ProtocolSNS: "AWS SNS", model.ProtocolServiceBus: "Azure Service Bus", model.ProtocolPubSub: "Google Pub/Sub",
	}
}

func protocolChoices() []Choice {
	var out []Choice
	for _, p := range model.AsyncProtocols() {
		label := protocolLabels()[p]
		if label == "" {
			label = p
		}
		out = append(out, Choice{ID: p, Path: p, Label: label})
	}
	return out
}

// folderPrefix is where an item made from row n goes: inside the folder
// clicked ("auth/"), else at the top of its tree.
func folderPrefix(n vm.TreeNode) (prefix, where string) {
	if n.Kind == vm.NodeFolder {
		return n.Path + "/", n.Path + "/"
	}
	return "", ""
}

// folderKind is "request" or "flow": which tree a New folder on row n makes its folder in (the requests, unless the row
// is in the flows).
func folderKind(n vm.TreeNode) string {
	if n.Tree == "flows" {
		return "flow"
	}
	return "request"
}

func nameLabel(where string) string {
	if where == "" {
		return "Name"
	}
	return fmt.Sprintf("Name (in %s)", where)
}

// deleteQuestion says what deleting the rows takes with it, and what it leaves broken: the flow steps that run a
// request that goes.
func (s *WorkspaceService) deleteQuestion(n vm.TreeNode, ids []string) DeleteQuestion {
	ws := s.app.workspace
	uses := s.usesOfDeleted(ids)
	if n.Kind == vm.NodeFolder {
		requests, flows := ws.ContentsOf(n.ID)
		var what []string
		if requests > 0 {
			what = append(what, fmt.Sprintf("%d requests", requests))
		}
		if flows > 0 {
			what = append(what, fmt.Sprintf("%d flows", flows))
		}
		if len(what) == 0 {
			return DeleteQuestion{} // an empty folder just goes
		}
		text := fmt.Sprintf("Delete the folder %s and everything in it (%s)? It goes to the Trash as one item, and Undo brings it back.", ws.Display(n.ID), strings.Join(what, ", "))
		return withUses(DeleteQuestion{Text: text}, uses, "")
	}
	var envs, effects []string
	others := 0
	for _, id := range ids {
		if ws.Node(id).Kind == vm.NodeEnvironment {
			envs = append(envs, ws.Display(id))
			if impact, err := s.app.backend.EnvironmentImpact(ws.Node(id).File); err == nil {
				if text := envEffects(ws.Display(id), impact); text != "" {
					effects = append(effects, text)
				}
			}
		} else {
			others++
		}
	}
	return withUses(DeleteQuestion{Text: leafDeleteQuestion(envs, others, effects)}, uses, " Undo brings the request back.")
}

// usesOfDeleted lists the places, outside everything being deleted, that run a request or a flow among rows ids (or
// inside a folder among them): flow steps, hook steps and subflow steps. Steps in a flow that goes with them are not a
// problem: they go too.
func (s *WorkspaceService) usesOfDeleted(ids []string) []deleteUse {
	ws := s.app.workspace
	names := map[flowi.RequestTarget]string{}
	flowNames := map[flowi.FlowTarget]string{}
	var targets []flowi.RequestTarget
	var flowTargets []flowi.FlowTarget
	going := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		switch n := ws.Node(id); n.Kind {
		case vm.NodeRequest:
			t := flowi.RequestTarget{Collection: n.Collection, Request: n.Request}
			names[t] = cmp.Or(n.Label, n.Path)
			targets = append(targets, t)
			going[n.File] = true
		case vm.NodeFlow:
			t := flowi.FlowTarget{Collection: n.Collection, Flow: n.Flow}
			flowNames[t] = cmp.Or(n.Label, n.Path)
			flowTargets = append(flowTargets, t)
			going[n.File] = true
		default:
			for _, child := range ws.Children(id) {
				visit(child)
			}
		}
	}
	for _, id := range ids {
		visit(id)
	}
	return placesRunning(s.app.backend, targets, names, flowTargets, flowNames, func(c analysis.Caller) bool { return going[c.File] })
}

// placesRunning is what runs the requests and flows named, except the places skip says go too.
func placesRunning(b vm.Backend, targets []flowi.RequestTarget, names map[flowi.RequestTarget]string, flowTargets []flowi.FlowTarget, flowNames map[flowi.FlowTarget]string, skip func(analysis.Caller) bool) []deleteUse {
	var out []deleteUse
	if len(targets) > 0 {
		callers := b.Callers(targets)
		for _, t := range targets {
			for _, c := range callers[t] {
				if !skip(c) {
					out = append(out, deleteUse{Request: names[t], Where: callerPlace(c)})
				}
			}
		}
	}
	if len(flowTargets) > 0 {
		callers := b.FlowCallers(flowTargets)
		for _, t := range flowTargets {
			for _, c := range callers[t] {
				if !skip(c) {
					out = append(out, deleteUse{Request: flowNames[t], Where: callerPlace(c), Flow: true})
				}
			}
		}
	}
	return out
}

// DeleteQuestion is what the window asks before deleting rows from somewhere other than the tree's menu, such as the
// request editor: the same question, with the same warning about what runs them. Text is empty when the delete just
// goes (it can be undone), though an editor may still want to say what it is about to do.
func (s *WorkspaceService) DeleteQuestion(ids []string) DeleteQuestion {
	var q DeleteQuestion
	s.app.actor.Do(func() {
		if len(ids) > 0 {
			q = s.deleteQuestion(s.app.workspace.Node(ids[0]), ids)
		}
	})
	return q
}

// MoveQuestion is what the window asks before moving request rows into row (a collection or a request folder): a
// request that leaves its collection is left unfound by the flow steps that run it, so they are named and the button says
// "Move anyway". Text is empty when nothing is left pointing at nothing, which is every move inside one collection.
//
// Before: MoveInto asked nothing, and the flows then showed "unknown request".
func (s *WorkspaceService) MoveQuestion(ids []string, row string) DeleteQuestion {
	var q DeleteQuestion
	s.app.actor.Do(func() {
		ws := s.app.workspace
		collection, _, ok := moveDestination(ws, row)
		if !ok {
			return
		}
		names := map[flowi.RequestTarget]string{}
		var targets []flowi.RequestTarget
		for _, id := range ids {
			n := ws.Node(id)
			if n.Kind != vm.NodeRequest || n.Collection == collection {
				continue
			}
			t := flowi.RequestTarget{Collection: n.Collection, Request: n.Request}
			names[t] = cmp.Or(n.Label, n.Path)
			targets = append(targets, t)
		}
		q = withMoveUses(placesRunning(s.app.backend, targets, names, nil, nil, func(analysis.Caller) bool { return false }))
	})
	return q
}

// Inside lists the request rows at or below a row: the tabs an action on it
// affects.
func (s *WorkspaceService) Inside(id string) []string {
	var out []string
	s.app.actor.Do(func() { out = append([]string{}, s.app.workspace.RequestsUnder(id)...) })
	return out
}

// Do runs a menu action on rows. text is what its prompt asked (a path or
// name) and protocol the async protocol. Results come back as events:
// "open" with a row to open, "notice" with a problem, "clipboard" with text
// to copy.
func (s *WorkspaceService) Do(action string, ids []string, text, protocol string) {
	s.app.actor.Do(func() { s.do(action, ids, strings.TrimSpace(text), protocol) })
}

// rowAction is what a menu action works with: the rows it was asked on and the ways to report back.
type rowAction struct {
	ws       *vm.Workspace
	emit     Emit
	n        vm.TreeNode // the first row
	ids      []string
	text     string
	protocol string
	prefix   string // the folder the new item goes in, with its trailing slash
	open     func(node string)
	fail     func(err error)
}

func (a rowAction) flowTarget() flowi.FlowTarget {
	return flowi.FlowTarget{Collection: a.n.Collection, Flow: a.n.Flow}
}

func (a rowAction) requestTarget() flowi.RequestTarget {
	return flowi.RequestTarget{Collection: a.n.Collection, Request: a.n.Request}
}

// rowActions looks up the handler of each menu action by its name.
func (s *WorkspaceService) rowActions() map[string]func(a rowAction) {
	return map[string]func(a rowAction){
		"open":      func(a rowAction) { a.open(a.n.ID) },
		"duplicate": duplicateRow,
		"rename":    renameRow,
		"delete":    deleteRows,
		"mermaid": func(a rowAction) {
			a.ws.FlowMermaid(a.flowTarget(), func(chart string) { a.emit("clipboard", chart) }, a.fail)
		},
		"newRequest": func(a rowAction) { a.ws.CreateRequest(a.n.Collection, a.prefix+a.text, a.open, a.fail) },
		"newAsync": func(a rowAction) {
			a.ws.CreateAsyncRequest(a.n.Collection, a.prefix+a.text, a.protocol, a.open, a.fail)
		},
		"newGraphQL":     func(a rowAction) { a.ws.CreateGraphQLRequest(a.n.Collection, a.prefix+a.text, a.open, a.fail) },
		"newGRPC":        func(a rowAction) { a.ws.CreateGRPCRequest(a.n.Collection, a.prefix+a.text, a.open, a.fail) },
		"newDataset":     newDatasetRow,
		"newDataFile":    newDatasetRow,
		"newFolder":      newFolderRow,
		"newEnvironment": newEnvironmentRow,
		"newFlow": func(a rowAction) {
			a.ws.CreateUntitledFlowIn(a.n.Collection, strings.TrimSuffix(a.prefix, "/"), a.open, a.fail)
		},
		"flowFromRequests": flowFromRows,
	}
}

func (s *WorkspaceService) do(action string, ids []string, text, protocol string) {
	ws, emit := s.app.workspace, s.app.emit
	if len(ids) == 0 {
		return
	}
	n := ws.Node(ids[0])
	prefix, _ := folderPrefix(n)
	a := rowAction{ws: ws, emit: emit, n: n, ids: ids, text: text, protocol: protocol, prefix: prefix,
		open: func(node string) { emit("open", node) },
		fail: func(err error) { emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) },
	}
	handle, ok := s.rowActions()[action]
	if !ok {
		emit("notice", Notice{Level: "info", Text: fmt.Sprintf("%s is not available in the new window yet.", action)})
		return
	}
	handle(a)
}

func duplicateRow(a rowAction) {
	if a.n.Kind == vm.NodeFlow {
		a.ws.DuplicateFlow(a.flowTarget(), a.text, a.open, a.fail)
	} else {
		a.ws.DuplicateRequest(a.requestTarget(), a.text, a.open, a.fail)
	}
}

func renameRow(a rowAction) {
	n := a.n
	if a.text == "" || a.text == n.Path {
		return
	}
	to := renamedPath(n.Path, a.text)
	if to == n.Path {
		return
	}
	switch n.Kind {
	case vm.NodeFolder:
		a.ws.RenameFolder(n, to, a.fail)
	case vm.NodeFlow:
		a.ws.MoveFlow(a.flowTarget(), to, a.open, a.fail)
	default:
		a.ws.MoveRequest(a.requestTarget(), n.Collection, to, a.open, a.fail)
	}
}

func deleteRows(a rowAction) {
	kept := func(items []flowi.TrashedItem) {
		if d := deletedNotice(items); len(d.IDs) > 0 {
			a.emit("deleted", d)
		}
	}
	if a.n.Kind == vm.NodeFolder {
		a.ws.DeleteFolder(a.n, kept, a.fail)
	} else {
		a.ws.Delete(a.ids, func([]string) {}, kept, a.fail)
	}
}

func newDatasetRow(a rowAction) {
	a.ws.CreateDatasetRequest(a.n.Collection, a.prefix+a.text, a.protocol, a.open, a.fail)
}

func newFolderRow(a rowAction) {
	tree := a.n.Tree
	if tree == "" {
		tree = "requests"
	}
	a.ws.CreateFolder(a.n.Collection, tree, a.prefix+a.text, a.fail)
}

func newEnvironmentRow(a rowAction) {
	if a.text != "" {
		a.ws.CreateEnvironment(a.text, a.open, a.fail)
	}
}

func flowFromRows(a rowAction) {
	requests := a.ids
	if len(a.ids) == 1 {
		requests = a.ws.RequestsUnder(a.n.ID)
	}
	a.ws.FlowFromRequests(a.n.Collection, "", requests, a.open, a.fail)
}

// NewScratchRequest creates an "untitled" request in the Scratch draft and
// asks the window to open it: the quickest way to try an API.
func (s *WorkspaceService) NewScratchRequest() {
	s.app.actor.Do(func() {
		s.app.workspace.NewScratchRequest(
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
}

// NewScratchFlow creates an "untitled" flow in the Scratch draft and asks the
// window to open it.
func (s *WorkspaceService) NewScratchFlow() {
	s.app.actor.Do(func() {
		s.app.workspace.CreateUntitledFlow("",
			func(node string) { s.app.emit("open", node) },
			func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) })
	})
}

// NewIn creates a request, async request, GraphQL request, gRPC request, dataset query or flow at path in a
// collection (by its tree row), then asks the window to open it. kind is
// request, async, graphql, grpc, dataset or flow; protocol is for async, and the database for a dataset query.
func (s *WorkspaceService) NewIn(kind, collectionRow, path, protocol string) {
	s.app.actor.Do(func() {
		n := s.app.workspace.Node(collectionRow)
		open := func(node string) { s.app.emit("open", node) }
		fail := func(err error) { s.app.emit("notice", Notice{Level: "error", Text: vm.ErrorText(err)}) }
		ws := s.app.workspace
		switch kind {
		case "request":
			ws.CreateRequest(n.Collection, path, open, fail)
		case "async":
			ws.CreateAsyncRequest(n.Collection, path, protocol, open, fail)
		case "graphql":
			ws.CreateGraphQLRequest(n.Collection, path, open, fail)
		case "grpc":
			ws.CreateGRPCRequest(n.Collection, path, open, fail)
		case "dataset":
			ws.CreateDatasetRequest(n.Collection, path, protocol, open, fail)
		case "flow":
			ws.CreateFlow(n.Collection, path, open, fail)
		default:
			fail(fmt.Errorf("unknown kind %q", kind))
		}
	})
}
