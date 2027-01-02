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
	var facts *deleteFacts
	s.app.actor.Do(func() {
		ws, names := s.app.workspace, actionNames()
		for _, item := range ws.MenuFor(ids) {
			if _, ported := names[item.Action]; ported {
				e, f := s.entry(item, ids)
				out = append(out, e)
				if f != nil {
					facts = f
				}
			}
		}
		out = withMove(out, ws, ids)
		out = withLabelsEntry(out, ws, ids)
	})
	// What deleting would leave broken is asked of the library, which is not done on the UI goroutine: the entry was built
	// there from the tree, and its question is filled in here.
	// Before: the menu asked it on the UI goroutine (a library call that reads every flow) and the app logged a violation.
	if facts != nil {
		q := s.ask(*facts)
		for i := range out {
			if out[i].Action == "delete" {
				out[i].Confirm, out[i].ConfirmTitle, out[i].ConfirmAction = q.Text, q.Title, q.Action
			}
		}
	}
	return out
}

// entry is the menu entry for item. For Delete it also returns what the question needs (see ask), read from the tree here.
func (s *WorkspaceService) entry(item vm.MenuItem, ids []string) (MenuEntry, *deleteFacts) {
	ws := s.app.workspace
	n := ws.Node(ids[0])
	e := MenuEntry{Action: actionNames()[item.Action], Label: menuLabel(item)}
	_, where := folderPrefix(n)
	var facts *deleteFacts
	switch item.Action {
	case vm.ActDuplicate:
		e.Prompt = &Prompt{Title: "Duplicate", Label: "Path", Initial: n.Path + "-copy"}
		if n.Kind == vm.NodeEnvironment {
			e.Prompt = &Prompt{Title: "Duplicate " + n.Label, Label: "Name", Initial: n.Label + "-copy"}
		}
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
		f := s.deleteFactsOf(n, ids)
		e.Guard = "dirty"
		facts = &f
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
	return e, facts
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

// deleteFacts is what the delete question needs, read from the tree on the UI goroutine (deleteFactsOf); ask then puts it to the
// library, which must not be done there.
type deleteFacts struct {
	folder bool
	envs   []deleteEnv
	others int
	uses   callerQuery
}

// deleteEnv is an environment among the rows being deleted.
type deleteEnv struct{ name, file string }

// callerQuery is a question for the library, "what runs these requests and flows", with what to leave out of the answer.
type callerQuery struct {
	targets     []flowi.RequestTarget
	names       map[flowi.RequestTarget]string
	flowTargets []flowi.FlowTarget
	flowNames   map[flowi.FlowTarget]string
	skip        func(analysis.Caller) bool
}

// run puts the query to the library. Not on the UI goroutine.
func (q callerQuery) run(b vm.ChangesBackend) []deleteUse {
	return placesRunning(b, q.targets, q.names, q.flowTargets, q.flowNames, q.skip)
}

// deleteFactsOf reads what the delete question is about: the requests and flows among the rows (the places that run them
// are asked later), and the environments. It reads the tree only, so it runs on the UI goroutine.
func (s *WorkspaceService) deleteFactsOf(n vm.TreeNode, ids []string) deleteFacts {
	ws := s.app.workspace
	f := deleteFacts{folder: n.Kind == vm.NodeFolder, uses: s.usesOfDeleted(ids)}
	for _, id := range ids {
		if node := ws.Node(id); node.Kind == vm.NodeEnvironment {
			f.envs = append(f.envs, deleteEnv{name: ws.Display(id), file: node.File})
		} else {
			f.others++
		}
	}
	return f
}

// ask says what deleting the rows takes with it, and what it leaves broken: the flow steps that run a request that goes.
// It asks the library, so it must not run on the UI goroutine.
func (s *WorkspaceService) ask(f deleteFacts) DeleteQuestion {
	uses := f.uses.run(s.app.backend)
	if f.folder {
		// A folder goes to the Trash as one item and a toast offers Undo, so it is not asked about as well: a question and
		// an Undo for the same delete was both. It asks only when the delete would leave flow steps pointing at nothing.
		// Before: "Delete the folder X and everything in it (3 requests)? ... Undo brings it back."
		return withUses(DeleteQuestion{}, uses, " Undo brings the folder back.")
	}
	var envs, effects []string
	for _, e := range f.envs {
		envs = append(envs, e.name)
		if impact, err := s.app.backend.EnvironmentImpact(e.file); err == nil {
			if text := envEffects(e.name, impact); text != "" {
				effects = append(effects, text)
			}
		}
	}
	return withUses(DeleteQuestion{Text: leafDeleteQuestion(envs, f.others, effects)}, uses, " Undo brings the request back.")
}

// usesOfDeleted is the question "what, outside everything being deleted, runs a request or a flow among rows ids (or inside a
// folder among them)": flow steps, hook steps and subflow steps. Steps in a flow that goes with them are not a problem: they
// go too. It only reads the tree; the answer is the library's (callerQuery.run).
func (s *WorkspaceService) usesOfDeleted(ids []string) callerQuery {
	ws := s.app.workspace
	q := callerQuery{names: map[flowi.RequestTarget]string{}, flowNames: map[flowi.FlowTarget]string{}}
	going := map[string]bool{}
	var visit func(id string)
	visit = func(id string) {
		switch n := ws.Node(id); n.Kind {
		case vm.NodeRequest:
			t := flowi.RequestTarget{Collection: n.Collection, Request: n.Request}
			q.names[t] = cmp.Or(n.Label, n.Path)
			q.targets = append(q.targets, t)
			going[n.File] = true
		case vm.NodeFlow:
			t := flowi.FlowTarget{Collection: n.Collection, Flow: n.Flow}
			q.flowNames[t] = cmp.Or(n.Label, n.Path)
			q.flowTargets = append(q.flowTargets, t)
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
	q.skip = func(c analysis.Caller) bool { return going[c.File] }
	return q
}

// placesRunning is what runs the requests and flows named, except the places skip says go too.
func placesRunning(b vm.ChangesBackend, targets []flowi.RequestTarget, names map[flowi.RequestTarget]string, flowTargets []flowi.FlowTarget, flowNames map[flowi.FlowTarget]string, skip func(analysis.Caller) bool) []deleteUse {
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
	var facts deleteFacts
	var ok bool
	s.app.actor.Do(func() {
		if len(ids) > 0 {
			facts, ok = s.deleteFactsOf(s.app.workspace.Node(ids[0]), ids), true
		}
	})
	if !ok {
		return DeleteQuestion{}
	}
	return s.ask(facts)
}

// MoveQuestion is what the window asks before moving request rows into row (a collection or a request folder): a
// request that leaves its collection is left unfound by the flow steps that run it, so they are named and the button says
// "Move anyway". Text is empty when nothing is left pointing at nothing, which is every move inside one collection.
//
// Before: MoveInto asked nothing, and the flows then showed "unknown request".
func (s *WorkspaceService) MoveQuestion(ids []string, row string) DeleteQuestion {
	var q callerQuery
	var asked bool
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
		q, asked = callerQuery{targets: targets, names: names, skip: func(analysis.Caller) bool { return false }}, true
	})
	if !asked {
		return DeleteQuestion{}
	}
	return withMoveUses(q.run(s.app.backend)) // the library is asked off the UI goroutine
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
	switch {
	case a.n.Kind == vm.NodeEnvironment && a.text == "":
	case a.n.Kind == vm.NodeEnvironment:
		a.ws.DuplicateEnvironment(a.n.File, a.text, a.open, a.fail)
	case a.n.Kind == vm.NodeFlow:
		a.ws.DuplicateFlow(a.flowTarget(), a.text, a.open, a.fail)
	default:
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
