// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"errors"
	"slices"

	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// Verdicts of EvalOutcomes (and of the rule of one named outcome).
const (
	RuleMatches = "matches" // the response has this outcome
	RuleMisses  = "misses"  // it does not
	RuleOff     = "off"     // the outcome is switched off: it never matches
	RuleUnknown = "unknown" // the rule reads something only a send has (a variable, the environment)
	RuleError   = "error"   // the rule is not an expression the engine can read: it never matches
)

// OutcomeEval is what one outcome of a request says about a response: whether the response would have it.
type OutcomeEval struct {
	Name    string
	Rule    string // the rule as tried; "" for success and failure, whose rule the engine knows
	Verdict string
	Note    string // why it could not be told (unknown, error); for a rule that misses, what it saw
}

// ExtractEval is what one extraction of a request takes from a response.
type ExtractEval struct {
	Name  string
	Found bool
	Value any    // what was taken; nil when nothing was
	Note  string // why nothing was taken
}

// ResultTry is what a request's checks, extractions and outcomes say about one response already received.
type ResultTry struct {
	// Status is the status the outcomes were judged with: the send's, except that a send that passed is failed when a
	// check of the request fails on this response now (a check written after the send).
	Status   Status
	Checks   []CheckEval
	Extracts []ExtractEval
	Outcomes []OutcomeEval
	// Reads are the values of a JSON body that the extractions, checks and outcome rules read (see BodyReads).
	Reads []BodyRead
}

// TryResult tries everything a request does with a response (its checks, its extract: block and its outcomes) on the
// response already in rec, without sending anything: what a rule would do is seen while it is written, and a POST
// that creates data does not create another record to try it. sent is the status the send ended with; success and
// failure follow it, as the engine's own rules for them cannot be run again without the hooks. judged is what the send
// said about each check it ran: a check that is still written the same keeps that verdict, since the send had the
// variables it may read.
//
// Like EvalChecks, what only a send has (variables, the environment, the cookie jar) cannot be judged: such a rule, or
// such a check the send did not run, is unknown, and an extraction that needs the jar finds nothing.
func TryResult(rec Record, sent Status, judged []CheckEval, v model.RequestVersion) ResultTry {
	out := ResultTry{Status: sent, Checks: asSent(EvalChecks(rec, v.Assert), judged)}
	if sent == StatusPassed && slices.ContainsFunc(out.Checks, func(c CheckEval) bool { return c.Verdict == CheckFailed }) {
		out.Status = StatusFailed
	}
	out.Extracts = EvalExtracts(rec, v.Extract)
	out.Outcomes = EvalOutcomes(rec, out.Status, v.EffectiveOutcomes())
	out.Reads = BodyReads(rec, v)
	return out
}

// asSent replaces the verdict of each tried check that the send itself ran.
// Before: a check that reads what the request extracted (token != empty) passed in the send and was then counted as
// "0 of 1", since a try without a send cannot read the variable.
func asSent(tried, judged []CheckEval) []CheckEval {
	for i, c := range tried {
		if at := slices.IndexFunc(judged, func(j CheckEval) bool { return j.Line == c.Line }); at >= 0 {
			tried[i] = judged[at]
		}
	}
	return tried
}

// EvalExtracts runs each extraction on the response in rec, in order.
func EvalExtracts(rec Record, rows []model.Extraction) []ExtractEval {
	resp := responseOf(rec)
	out := make([]ExtractEval, 0, len(rows))
	for _, row := range rows {
		v, err := nodes.Extract(row, &resp, nil)
		if err != nil {
			out = append(out, ExtractEval{Name: row.Name, Note: err.Error()})
			continue
		}
		out = append(out, ExtractEval{Name: row.Name, Found: true, Value: v})
	}
	return out
}

// EvalOutcomes says for each outcome of list whether the response in rec has it, as a send would have judged it:
// success and failure by status (the send's status), a named outcome by its rule over the response. A rule that
// reads a body field the response lacks does not match, as in a send; one that reads a variable or the environment is
// unknown. The result has one entry per outcome of list, in its order.
func EvalOutcomes(rec Record, status Status, list []model.Outcome) []OutcomeEval {
	strict := responseScope(rec)
	lenient := strict
	lenient.Lenient = true
	out := make([]OutcomeEval, 0, len(list))
	for _, o := range list {
		e := OutcomeEval{Name: o.Name, Verdict: RuleMisses}
		switch {
		case o.Disabled:
			e.Rule, e.Verdict = o.When, RuleOff
		case o.Name == model.OutcomeSuccess:
			e.Verdict = verdictOf(status == StatusPassed)
		case o.Name == model.OutcomeFailure:
			e.Verdict = verdictOf(status == StatusFailed || status == StatusError)
		default:
			e.Rule = o.When
			e.Verdict, e.Note = tryRule(o.When, strict, lenient)
		}
		out = append(out, e)
	}
	return out
}

func verdictOf(holds bool) string {
	if holds {
		return RuleMatches
	}
	return RuleMisses
}

// tryRule judges one named outcome's rule: strictly first, so a name only a send has is told apart, then as the
// send reads it (a missing body field is empty, not an error).
func tryRule(rule string, strict, lenient template.Scope) (verdict, note string) {
	ok, _, err := template.Check(rule, strict)
	if err == nil {
		if ok {
			return RuleMatches, ""
		}
		return RuleMisses, nodes.Saw(rule, strict)
	}
	var syntax *template.SyntaxError
	if errors.As(err, &syntax) {
		return RuleError, err.Error()
	}
	if refs, rerr := template.References(rule, true); rerr == nil && readsMore(refs, strict) {
		return RuleUnknown, err.Error()
	}
	if ok, _, err := template.Check(rule, lenient); err == nil && ok {
		return RuleMatches, ""
	} else if err != nil {
		return RuleError, err.Error()
	}
	return RuleMisses, nodes.Saw(rule, lenient)
}

// readsMore says whether refs name something the scope does not have at its top (a variable, the environment): what
// a send would add. A path into the response that is missing is not that.
func readsMore(refs []template.Reference, s template.Scope) bool {
	for _, r := range refs {
		if len(r.Path) == 0 {
			continue
		}
		if _, ok := s.Values[r.Path[0]]; !ok {
			return true
		}
	}
	return false
}
