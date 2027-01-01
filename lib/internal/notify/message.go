// SPDX-License-Identifier: Apache-2.0

// Package notify turns the report of a run into what a destination receives: a chat message, an incident, an alert, or
// the JSON of a webhook. It builds the call and sends nothing; the engine sends it, under the run's settings.
package notify

import (
	"fmt"
	"strings"

	"github.com/githugt/flowi/lib/report"
)

// The kinds of failure a report can be limited to (Message.HasKind).
const (
	// KindAssertion is a request whose assert lines failed.
	KindAssertion = "assertion"
	// KindServer is an answer in the 500s.
	KindServer = "server"
	// KindClient is an answer in the 400s.
	KindClient = "client"
	// KindNetwork is a request that got no answer: refused, reset, or no such host.
	KindNetwork = "network"
	// KindTimeout is a request that took longer than it may.
	KindTimeout = "timeout"
	// KindOther is a step that failed without any of the above (a condition, a delay, a subflow).
	KindOther = "other"
)

// Kinds lists the failure kinds, for a form and for validation.
func Kinds() []string {
	return []string{KindAssertion, KindServer, KindClient, KindNetwork, KindTimeout, KindOther}
}

// maxListed is how many failed steps a message names; the rest are counted.
const maxListed = 5

// Failure is one step that failed.
type Failure struct {
	Step   string
	Reason string
	Kind   string
}

// Message is a run as a person who was not watching needs it told.
type Message struct {
	// Title is the one line a notification shows.
	Title string
	// Status is how the run ended (passed, failed, error, cancelled).
	Status     string
	Flow       string
	Collection string
	Env        string
	RunID      string
	Trigger    string
	// Failures are the steps that failed, in the order they ran, without the ones the flow went on from.
	Failures []Failure
	// Text is Title and what failed, as plain lines.
	Text string
}

// Failed says the run ended failed or in error. A cancelled run is neither: somebody stopped it.
func (m Message) Failed() bool { return m.Status == "failed" || m.Status == "error" }

// HasKind says one of the failures is of one of kinds; with no kinds asked for, any failure counts.
func (m Message) HasKind(kinds []string) bool {
	if len(kinds) == 0 {
		return m.Failed()
	}
	for _, f := range m.Failures {
		for _, k := range kinds {
			if f.Kind == k {
				return true
			}
		}
	}
	return false
}

// Key identifies the flow a message is about, so an incident opened by one failure is closed by the next pass of the
// same flow, and a second failure does not open a second incident.
func (m Message) Key() string {
	parts := []string{"flowi", m.Collection, m.Flow, m.Env}
	return strings.Join(parts, ":")
}

// FromRun tells the run r.
func FromRun(r report.Run) Message {
	m := Message{
		Status: statusOf(r), Flow: flowName(r), Collection: r.Collection, Env: r.Env, RunID: r.ID, Trigger: r.Trigger,
		Failures: failures(r),
	}
	m.Title = title(m)
	m.Text = text(m)
	return m
}

// statusOf is how the run ended, or how it stands when a step of the run is telling it: a report taken while the run
// goes on says "running", which is no news. It then reads as failed when a step failed and nothing went on from it, and
// as passed when none did, which is how a flow that reports in its last step ends.
func statusOf(r report.Run) string {
	if r.Status != "running" && r.Status != "" {
		return r.Status
	}
	if len(failures(r)) > 0 {
		return "failed"
	}
	return "passed"
}

func flowName(r report.Run) string {
	switch {
	case r.FlowName != "":
		return r.FlowName
	case r.FlowPath != "":
		return r.FlowPath
	}
	return r.Kind
}

func title(m Message) string {
	t := fmt.Sprintf("Flowi: %s %s", m.Flow, m.Status)
	if m.Env != "" {
		t += " in " + m.Env
	}
	return t
}

func text(m Message) string {
	if d := m.Details(); d != "" {
		return m.Title + "\n" + d
	}
	return m.Title
}

// Details are the lines under the title: the failed steps, and the run's id.
func (m Message) Details() string {
	var lines []string
	for i, f := range m.Failures {
		if i == maxListed {
			lines = append(lines, fmt.Sprintf("… and %d more", len(m.Failures)-maxListed))
			break
		}
		lines = append(lines, fmt.Sprintf("• %s: %s", f.Step, f.Reason))
	}
	if m.RunID != "" {
		lines = append(lines, "run "+m.RunID)
	}
	return strings.Join(lines, "\n")
}

// failures lists the leaf steps that failed. A step the flow went on from (Handled) is not a failure of the run.
func failures(r report.Run) []Failure {
	var out []Failure
	for _, n := range r.Leaves() {
		if n.Handled || (n.Status != "failed" && n.Status != "error") {
			continue
		}
		step := n.Name
		if step == "" {
			step = n.ID
		}
		out = append(out, Failure{Step: step, Reason: reason(n), Kind: kindOf(n)})
	}
	return out
}

// reason says why a step failed in one line: the first thing it reported, else its first failed check.
func reason(n report.Node) string {
	if len(n.Diagnostics) > 0 {
		return oneLine(n.Diagnostics[0].Message)
	}
	for _, c := range n.Checks {
		if c.Verdict == "failed" || c.Verdict == "error" {
			if c.Note != "" {
				return oneLine(c.Line + ": " + c.Note)
			}
			return oneLine(c.Line)
		}
	}
	return n.Status
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	const limit = 200
	if r := []rune(s); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return s
}

// kindOf classifies a failed step from what it did. The last attempt of a request says most: a server that answered
// 500 is the cause even when an assert line then failed on it, so the answer is looked at before the checks.
func kindOf(n report.Node) string {
	var last report.Attempt
	if len(n.Attempts) > 0 {
		last = n.Attempts[len(n.Attempts)-1]
	}
	switch {
	case last.Error != "" && isTimeout(last.Error):
		return KindTimeout
	case last.Error != "":
		return KindNetwork
	case last.Status >= 500:
		return KindServer
	case hasFailedCheck(n):
		return KindAssertion
	case last.Status >= 400:
		return KindClient
	}
	return KindOther
}

func hasFailedCheck(n report.Node) bool {
	for _, c := range n.Checks {
		if c.Verdict == "failed" {
			return true
		}
	}
	return false
}

func isTimeout(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "timeout") || strings.Contains(s, "timed out") || strings.Contains(s, "deadline")
}
