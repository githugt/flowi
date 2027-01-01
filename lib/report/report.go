// SPDX-License-Identifier: Apache-2.0

package report

import "time"

// Run is the report of one run (a flow run or a standalone send).
type Run struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"` // "flow" or "send"
	FlowID     string `json:"flow_id,omitempty"`
	FlowPath   string `json:"flow_path,omitempty"`
	FlowName   string `json:"flow_name,omitempty"`
	Collection string `json:"collection,omitempty"`
	Env        string `json:"env,omitempty"`
	// Overlay is the run-level flowi overlay the run was started with, if any.
	Overlay string `json:"overlay,omitempty"`
	// Trigger is what started the run: "app", "cli", "trigger" or "trigger:<token name>" (the HTTP trigger server),
	// or "schedule:<name>" (a schedule of `flowi serve`); empty when not said.
	Trigger string `json:"trigger,omitempty"`
	// Partial says only some of the flow's steps ran, or some were left out for this run. A partial run is not the flow
	// passing or failing, so it stays out of trends, "last passed" and run counts.
	Partial bool `json:"partial,omitempty"`
	// Purpose says why a run was made when it was not to run the flow: "step" (a part of the flow), "debug", "matrix",
	// "access", "drift", "auth", "load", "test" or "cleanup". "" is a run of the flow itself.
	Purpose  string        `json:"purpose,omitempty"`
	Status   string        `json:"status"`
	Seed     uint64        `json:"seed"`
	Started  time.Time     `json:"started,omitzero"`
	Duration time.Duration `json:"-"`
	Nodes    []Node        `json:"nodes"`
	// Vars are the flow's variables when the run ended, masked: what a later
	// partial run needs to carry on from here.
	Vars map[string]any `json:"vars,omitempty"`
	// Outputs are the flow's declared outputs as the run ended, in declared
	// order and masked. One that could not be worked out (the run failed
	// before it had its value) is left out, never filled with a wrong value.
	Outputs  []OutputValue `json:"outputs,omitempty"`
	Warnings []Diagnostic  `json:"warnings,omitempty"`
	Notes    []Note        `json:"notes,omitempty"`
	Versions []VersionUse  `json:"versions,omitempty"`
	Aborted  *Abort        `json:"aborted,omitempty"`
	// Resources are what the run created and asked to have removed (cleanup steps), in the order they were made.
	Resources []Resource `json:"resources,omitempty"`
}

// Resource states.
const (
	ResourcePending = "pending" // still there: its cleanup has not run, or is kept for later
	ResourceCleaned = "cleaned"
	ResourceFailed  = "failed" // the cleanup ran and did not work
)

// Resource is one thing a run created in a system under test, with the call that removes it.
type Resource struct {
	Step  string `json:"step"`            // the cleanup step that registered it
	Label string `json:"label,omitempty"` // what it is, for a person
	// Request is the path of the request that removes it, and With the values it is sent with (masked: see Secret).
	Request string            `json:"request"`
	With    map[string]string `json:"with,omitempty"`
	// When is when the run removes it: always, failed or never.
	When   string `json:"when"`
	State  string `json:"state"`
	Detail string `json:"detail,omitempty"` // why the cleanup failed
	// Secret says a value in With is a secret. A saved report keeps it masked, so the cleanup can only run while the
	// run is going; a later cleanup cannot send it.
	Secret bool `json:"secret,omitempty"`
}

// OutputValue is one declared output of a finished run.
type OutputValue struct {
	Name  string `json:"name"`
	Type  string `json:"type,omitempty"`
	Value any    `json:"value"`
}

// Node is one node instance. Containers group their children in Lanes
// (batch iterations, parallel branches, the chosen condition branch).
type Node struct {
	Path        string         `json:"path"`
	ID          string         `json:"id"`
	Type        string         `json:"type"`
	Name        string         `json:"name,omitempty"`
	Status      string         `json:"status"`
	Handled     bool           `json:"handled,omitempty"` // failed, but on_error let the run continue
	Reason      string         `json:"reason,omitempty"`  // why a skipped node was skipped, when the person chose it
	Tries       int            `json:"tries,omitempty"`   // how many times it ran, when it ran more than once (it has retries)
	Flaky       bool           `json:"flaky,omitempty"`   // it passed, but only after a retry
	Started     time.Time      `json:"started,omitzero"`
	Duration    time.Duration  `json:"-"`
	Outputs     map[string]any `json:"outputs,omitempty"`
	Diagnostics []Diagnostic   `json:"diagnostics,omitempty"`
	Checks      []Check        `json:"checks,omitempty"` // what each assert line of a request said, in order
	Attempts    []Attempt      `json:"attempts,omitempty"`
	// Request is the request the node's last attempt sent as rendered: its headers and body, masked and with
	// credential-named values replaced (see SentRequest). Nil for a node that sent nothing.
	Request *SentRequest `json:"request,omitempty"`
	// Vars are the flow's top-level variables when this node finished, masked: what the next step would read. Only
	// top-level nodes carry them (a step inside a batch or branch has its own scope).
	Vars map[string]any `json:"vars,omitempty"`
	// Outcomes are the names of the outcomes the node ended with, in list order.
	Outcomes []string `json:"outcomes,omitempty"`
	Hooks    []Hook   `json:"hooks,omitempty"`
	Lanes    []Lane   `json:"lanes,omitempty"`
}

// SentRequest is a request as a node's last attempt sent it. It is kept so a saved run can say what was sent, not only
// where: the run inspector lays it against the same request of another run. Everything in it is masked, and a header or
// JSON field named like a credential holds Redacted instead of its value, since a report stays on disk.
type SentRequest struct {
	Headers []Header `json:"headers,omitempty"`
	Body    string   `json:"body,omitempty"`
	// BodyNote says what the report does not hold of the body: "binary, 2048 bytes" or "cut at 64 KiB of 90 KiB".
	BodyNote string `json:"body_note,omitempty"`
}

// Header is one header line of a SentRequest.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Redacted stands for the value of a credential-named header or field in a saved request.
const Redacted = "(redacted)"

// Check is what one assert line of a request said about its response.
type Check struct {
	Line    string `json:"line"`
	Verdict string `json:"verdict"`        // passed, failed or error
	Note    string `json:"note,omitempty"` // what a failed check saw, or why an errored one could not be evaluated
}

// ChecksPassed counts the checks of a node that passed and all it ran.
func (n Node) ChecksPassed() (passed, total int) {
	for _, c := range n.Checks {
		if c.Verdict == "passed" {
			passed++
		}
	}
	return passed, len(n.Checks)
}

// Hook is one API hook step of a request node.
type Hook struct {
	Phase       string        `json:"phase"`
	Level       string        `json:"level"`
	Step        string        `json:"step"`
	Index       int           `json:"index"`
	Status      string        `json:"status"`
	Duration    time.Duration `json:"-"`
	Diagnostics []Diagnostic  `json:"diagnostics,omitempty"`
	Nodes       []Node        `json:"nodes,omitempty"`
}

// Lane is one group of a container's children.
type Lane struct {
	Label string `json:"label"`
	Nodes []Node `json:"nodes"`
}

// Attempt is one HTTP attempt of a request.
type Attempt struct {
	N        int           `json:"n"`
	Method   string        `json:"method"`
	URL      string        `json:"url"`
	Status   int           `json:"status,omitempty"`
	Error    string        `json:"error,omitempty"`
	Duration time.Duration `json:"-"`
}

// Diagnostic is a diagnostic with its message already rendered.
type Diagnostic struct {
	Code     string `json:"code"`
	Severity string `json:"severity,omitempty"`
	Message  string `json:"message"`
	File     string `json:"file,omitempty"`
	Line     int    `json:"line,omitempty"`
	Column   int    `json:"column,omitempty"`
}

// Note is the text of a note node.
type Note struct {
	Path string `json:"path"`
	Text string `json:"text"`
}

// VersionUse records which version of a request a node ran.
type VersionUse struct {
	Path        string `json:"path"`
	RequestID   string `json:"request_id"`
	RequestPath string `json:"request_path"`
	Version     string `json:"version"`
	Source      string `json:"source"`
}

// Abort says why a cancelled run was forced to stop.
type Abort struct {
	Reason   string        `json:"reason"`
	Grace    time.Duration `json:"-"`
	Inflight []string      `json:"inflight"`
}

// Leaves returns every non-container node, depth-first in list order.
// Nodes inside hooks belong to their request node and are not included.
func (r Run) Leaves() []Node {
	var out []Node
	var walk func([]Node)
	walk = func(nodes []Node) {
		for _, n := range nodes {
			if len(n.Lanes) == 0 {
				out = append(out, n)
				continue
			}
			for _, l := range n.Lanes {
				walk(l.Nodes)
			}
		}
	}
	walk(r.Nodes)
	return out
}

// Find returns the node with path, searching lanes and hooks.
func (r Run) Find(path string) (Node, bool) {
	return findIn(r.Nodes, path)
}

func findIn(nodes []Node, path string) (Node, bool) {
	for _, n := range nodes {
		if n.Path == path {
			return n, true
		}
		for _, l := range n.Lanes {
			if found, ok := findIn(l.Nodes, path); ok {
				return found, true
			}
		}
		for _, h := range n.Hooks {
			if found, ok := findIn(h.Nodes, path); ok {
				return found, true
			}
		}
	}
	return Node{}, false
}
