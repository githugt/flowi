// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/yamldoc"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// LinkDecisionsFile is the file at the root of a collection that records what its people decided about where a
// request's inputs come from. It is a plain file in the collection, so a team shares the decisions and a change to
// one shows in a commit:
//
//	links:
//	  - request: orders/get       # this request …
//	    input: orderId            # … reads this input …
//	    from: orders/create       # … and it comes from this request's response
//	    field: $.id               # at this body field
//	    decision: confirmed       # or rejected: do not suggest it again
//
// A decision is a person's word and never changes how anything runs: a confirmed link is not a flow step, and a
// rejected one only stops a suggestion from coming back.
const LinkDecisionsFile = "link-decisions.yaml"

// LinkDecision is one decision about one candidate source of one input.
type LinkDecision struct {
	Request  string // the request that reads the input, by path
	Input    string // the input's name
	From     string // the request whose response would fill it, by path
	Field    string // the body field of that response, as $.a.b
	Rejected bool   // false: confirmed
}

// ErrLinkDecisionIncomplete is returned for a decision that does not name its request, input, source and field.
var ErrLinkDecisionIncomplete = errors.New("a link decision needs the request, the input, the request it comes from and the field")

func (d LinkDecision) key() [4]string { return [4]string{d.Request, d.Input, d.From, d.Field} }

// LinkDecisions lists the decisions a collection has recorded, in the order of its file.
func (fa Analysis) LinkDecisions(collection model.ID) ([]LinkDecision, error) {
	w := fa.w

	root, err := w.collectionRoot(collection)
	if err != nil {
		return nil, err
	}
	decisions, _ := readLinkDecisions(filepath.Join(root, LinkDecisionsFile))
	return decisions, nil
}

// DecideLink records a decision. A decision about the same candidate replaces the one before it, so confirming what
// was rejected (or the other way) is one change.
func (fa Analysis) DecideLink(collection model.ID, d LinkDecision) error {
	w := fa.w

	if d.Request == "" || d.Input == "" || d.From == "" || d.Field == "" {
		return ErrLinkDecisionIncomplete
	}
	return w.changeLinkDecisions(collection, func(list []LinkDecision) []LinkDecision {
		list = slices.DeleteFunc(list, func(x LinkDecision) bool { return x.key() == d.key() })
		return append(list, d)
	})
}

// ForgetLinkDecision takes a decision back: the candidate is suggested again, if it still fits.
func (fa Analysis) ForgetLinkDecision(collection model.ID, d LinkDecision) error {
	w := fa.w

	return w.changeLinkDecisions(collection, func(list []LinkDecision) []LinkDecision {
		return slices.DeleteFunc(list, func(x LinkDecision) bool { return x.key() == d.key() })
	})
}

func (w *Workspace) changeLinkDecisions(collection model.ID, change func([]LinkDecision) []LinkDecision) error {
	root, err := w.collectionRoot(collection)
	if err != nil {
		return err
	}
	file := filepath.Join(root, LinkDecisionsFile)
	list, old := readLinkDecisions(file)
	next := change(slices.Clone(list))
	if slices.Equal(next, list) {
		return nil
	}
	if len(next) == 0 {
		if old == nil {
			return nil
		}
		if err := os.Remove(file); err != nil {
			return fmt.Errorf("removing %s: %w", LinkDecisionsFile, err)
		}
		return nil
	}
	return store.Apply([]store.FileChange{{File: file, Old: old, New: renderLinkDecisions(next)}})
}

// readLinkDecisions reads the file; a missing or unreadable one holds none. The text comes back for the change record.
// An entry that does not name all four parts is left out.
func readLinkDecisions(file string) ([]LinkDecision, []byte) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, nil
	}
	root, err := yamldoc.Decode(data)
	if err != nil {
		return nil, data
	}
	list, _ := root["links"].([]any)
	var out []LinkDecision
	for _, item := range list {
		m, _ := item.(map[string]any)
		str := func(k string) string { s, _ := m[k].(string); return strings.TrimSpace(s) }
		d := LinkDecision{Request: str("request"), Input: str("input"), From: str("from"), Field: str("field"), Rejected: str("decision") == "rejected"}
		if d.Request == "" || d.Input == "" || d.From == "" || d.Field == "" {
			continue
		}
		out = append(out, d)
	}
	return out, data
}

func renderLinkDecisions(list []LinkDecision) []byte {
	var b strings.Builder
	b.WriteString("# What this collection's people decided about where a request's inputs come from. A confirmed link is a note,\n")
	b.WriteString("# not a flow step; a rejected one stops the suggestion from coming back. Delete a line to take it back.\n")
	b.WriteString("links:\n")
	for _, d := range list {
		decision := "confirmed"
		if d.Rejected {
			decision = "rejected"
		}
		fmt.Fprintf(&b, "  - request: %s\n    input: %s\n    from: %s\n    field: %s\n    decision: %s\n", yamlScalar(d.Request), yamlScalar(d.Input), yamlScalar(d.From), yamlScalar(d.Field), decision)
	}
	return []byte(b.String())
}
