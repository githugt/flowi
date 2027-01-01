// SPDX-License-Identifier: Apache-2.0

package model

import "time"

// NodeType names a kind of flow node.
type NodeType string

// NodeTypes returns every node type in catalogue order.
func NodeTypes() []NodeType {
	return []NodeType{
		"request", "fetch", "webhook", "paginate", "subflow",
		"set",
		"assert", "compare", "probe", "fuzz", "condition",
		"delay", "batch", "run_till", "parallel", "try", "approve", "stop", "loop_control", "close",
		"log", "note", "digest", "report", "cleanup", "save",
	}
}

// CanRetry says whether a step of this type can have retries: the ones that send something and may fail for a
// reason that a moment later has gone. A container or a check has no such reason, and running it again changes nothing.
func (t NodeType) CanRetry() bool {
	switch t {
	case "request", "fetch", "webhook", "subflow":
		return true
	}
	return false
}

// NodeColors are the colours a person may give a step on the canvas. A step
// with no colour is drawn in its category's colour.
func NodeColors() []string {
	return []string{"blue", "green", "amber", "pink", "purple", "teal", "black", "red", "sky"}
}

// NodeArrowStyles are the ways the canvas may draw the arrows that leave a step: "square" (the default, drawn when none
// is set) runs them with square, rounded corners; "curved" draws them as curves.
func NodeArrowStyles() []string {
	return []string{"square", "curved"}
}

// HookControl decides which API hooks a request node runs. Mode is "all"
// (default) or "none"; Skip lists "pre", "post" and/or "message".
type HookControl struct {
	Mode string
	Skip []string
}

// RequestCall is the configuration of a request node.
type RequestCall struct {
	Request Ref
	Version string
	// Overlay names a flowi overlay of the request's collection laid over the
	// version, "" for none.
	Overlay string
	// Open names a connection this step opens and leaves open for later steps
	// (an async request that can be kept open: WebSocket, SSE, MQTT 5, NATS); ""
	// for none. The step's own send and receive run on it.
	Open string
	// Listen, with Open, makes the step only subscribe (and send, when the request sends): it returns once the
	// connection is up instead of waiting for messages, and what arrives is held for the steps that run Over the
	// connection, which collect it with their own count, match and timeout. Without it the opening step waits for
	// what its request receives, as it always did.
	Listen bool
	// Over names a connection an earlier step opened: this step sends and
	// receives over it instead of connecting.
	Over string
	// Close ends the connection Over names once this step has run. A
	// connection still open when the run ends is closed then.
	Close bool
	Hooks HookControl
	// Removal marks the request that removes what an earlier run created: With holds saved values, sent as they are and
	// never read as templates, and an error status fails the step unless the request says what it expects. Flowi sets
	// it; no file can.
	Removal bool `yaml:"-" json:"-"`
	With    []KeyValue
	Headers []KeyValue
	// Outcomes, when set, are this step's outcomes in place of the request version's own: the same request
	// can end in different ways in different flows. See Outcome.
	Outcomes []Outcome
}

// SubflowCall is the configuration of a subflow node.
type SubflowCall struct {
	Flow Ref
	With []KeyValue
}

// Branch is one lane of a parallel node.
type Branch struct {
	ID    string
	Nodes []Node
}

// Case is one arm of a condition node's switch.
type Case struct {
	When  string
	Nodes []Node
}

// SetValue is one value a set node writes into the variable Name.
//
// From says where the value comes from: "expr" (the default; Value is a
// template or expression), "literal" (Value as written, never evaluated),
// "response" (a part of the last response, named by Where) or "generate"
// (Value is a template using generators such as {{$uuid-v4}}; Seed makes it
// repeatable on its own).
type SetValue struct {
	Name  string
	From  string
	Value any
	// Where, for From "response", is "body", "header", "cookie" or "status";
	// Path, Header, Cookie and Regex then say which part (a body regex wins
	// over the path).
	Where  string
	Path   string
	Header string
	Cookie string
	Regex  string
	Seed   int64
	// Keep remembers the value beyond this run: "collection" or "global" (see Extraction.Keep). "" keeps it in the
	// run only.
	Keep string
}

// RemovedNodeTypes maps a node type that no longer exists to what replaces
// it, so a file that still uses one fails with a message that says what to
// write instead.
func RemovedNodeTypes() map[NodeType]string {
	return map[NodeType]string{
		"extract":   "set with a value that has from: response",
		"generate":  "set with a value that has from: generate",
		"transform": "set with a value that has from: expr",
		"calc":      "set with a value that has from: expr",
	}
}

// Node is one step of a flow. Only the fields relevant to its Type are set.
// Type-specific options without a typed field are kept, in file order, in
// Params until the engine milestone types them.
type Node struct {
	ID          string
	Type        NodeType
	Name        string
	Description string
	Needs       []string
	// AfterFailureOf lists the steps of the same list whose failure starts this one. Needs and
	// AfterFailureOf are the arrows into a step: a name in Needs is an arrow taken when that step
	// succeeds, one in AfterFailureOf when it fails, one in both whichever way it ends. With neither,
	// the step follows the step before it, on success.
	AfterFailureOf []string
	// AfterOutcome lists "step:outcome" entries: the step starts this one when its request ends with that
	// outcome (one of the outcomes the request names, or success or failure).
	AfterOutcome []string
	// Unlinked says the step has no arrow into it: it does not follow the step before it. The arrow from that step
	// was taken away on purpose. It is ignored when the step has arrows of its own.
	Unlinked   bool
	When       string
	Concurrent bool
	OnError    string
	Timeout    time.Duration
	// Retries is how many more times a failed request, fetch, webhook or subflow step runs again before the step
	// is taken as failed (0: it runs once). RetryWait is the pause before each new try. A step that passes only
	// after a retry passes, and is reported as flaky. Timeout applies to each try.
	Retries   int
	RetryWait time.Duration
	// Attach names a request or subflow node of the same list that this node is shown
	// with: the canvas draws them as one block. It is a view only; the run order is
	// the list order, as always.
	Attach string
	// AttachAt says where, around that request, the canvas draws the node: "above" or
	// "below" it in a stack, or "" beside it (before it in the list is drawn left of it,
	// after it right of it). Like Attach it is a view only.
	AttachAt string
	// Color is a colour from NodeColors the canvas draws the step in; "" for
	// the category's own. It is cosmetic: a run never reads it.
	Color string
	// ArrowStyle is how the canvas draws the arrows that leave this step, one of NodeArrowStyles; "" is square. Like
	// Color it is cosmetic: a run never reads it.
	ArrowStyle string
	// Note is a line of text the canvas shows above the step. It is not a step: no arrow reaches it, a run never reads
	// it, and the flow's logic does not depend on it. Like Color it is a view only.
	Note string
	// Group names the group of steps this step is drawn in, "" for none: neighbouring steps of one list with the same
	// Group are drawn in one named box that can be folded and shows how its steps went. A group is for the people
	// reading the flow: it changes nothing about the run. GroupColor and GroupNote belong to the group; the first
	// step of the group says what they are, and the canvas keeps them the same on every step of it.
	Group      string
	GroupColor string
	GroupNote  string
	// Skipped says the step does not run, in any run of the flow, until the mark is taken off: the step and
	// everything inside it are reported as skipped, and the steps that read what it would have made get no value.
	// (A run can also skip steps for that run only: see RunOptions.Skip.)
	Skipped bool

	Request  *RequestCall
	Subflow  *SubflowCall
	Body     []Node
	Branches []Branch
	Then     []Node
	Else     []Node
	Cases    []Case
	// Values are what a set node writes, in order; a later one may read an
	// earlier one. A set node with a target (and no values) writes one
	// variable or request field instead.
	Values []SetValue
	Params []Field
}

// SkippedSteps counts the steps of the list, at any depth, that carry the skip mark: the ones every run of the flow
// leaves out (see Node.Skipped), a step inside a skipped container not counted twice.
func SkippedSteps(list []Node) int {
	n := 0
	for _, node := range list {
		if node.Skipped {
			n++
			continue
		}
		for _, child := range node.Children() {
			n += SkippedSteps(child)
		}
	}
	return n
}

// Children returns the node's non-empty nested node lists in a fixed
// order: body, branches, then, else, cases.
func (n Node) Children() [][]Node {
	lists := [][]Node{n.Body}
	for _, b := range n.Branches {
		lists = append(lists, b.Nodes)
	}
	lists = append(lists, n.Then, n.Else)
	for _, c := range n.Cases {
		lists = append(lists, c.Nodes)
	}
	nonEmpty := lists[:0]
	for _, l := range lists {
		if len(l) > 0 {
			nonEmpty = append(nonEmpty, l)
		}
	}
	return nonEmpty
}
