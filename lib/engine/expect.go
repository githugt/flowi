// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/blueprint"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// expectation is the version's expect:, parsed; ok is false when it is malformed (validate reports that; a run
// refuses it rather than guess).
func (x *execution) expectation() (e model.Expectation, ok bool) {
	e, err := model.ParseExpect(x.version.Expect)
	if err != nil {
		x.fail(StatusError, diag.List{diag.New(diag.CodeExpectInvalid, diag.Location{File: x.c.request.File}, map[string]string{"detail": err.Error()})})
		return e, false
	}
	return e, true
}

// checkExpect judges the response's status against the version's expect:. It is a check like the assert lines,
// so it shows with them: `expect: 401` and "got 200".
func (x *execution) checkExpect() {
	if x.version.Expect == "" || x.record == nil {
		return
	}
	e, ok := x.expectation()
	if !ok {
		return
	}
	line := "expect: " + e.String()
	if e.Matches(x.record.Status) {
		x.recordCheck(CheckEval{Line: line, Verdict: CheckPassed})
		return
	}
	got := itoa(x.record.Status)
	x.recordCheck(CheckEval{Line: line, Verdict: CheckFailed, Note: "got " + got})
	x.fail(StatusFailed, diag.List{diag.New(diag.CodeRunExpectFailed, diag.Location{File: x.c.request.File},
		map[string]string{"request": x.c.request.Label(), "expected": e.String(), "status": got})})
}

// checkRemoved fails a removal the server did not answer with success, when the request does not say what it expects.
// Before: without a "fail unless 2xx" hook, a 404 or a 500 counted as removed, and the ledger forgot the thing.
func (x *execution) checkRemoved() {
	if !x.c.removal || x.version.Expect != "" || x.record == nil || x.record.Status < 300 {
		return
	}
	got := itoa(x.record.Status)
	x.fail(StatusFailed, diag.List{diag.New(diag.CodeRunExpectFailed, diag.Location{File: x.c.request.File},
		map[string]string{"request": x.c.request.Label(), "expected": "2xx", "status": got})})
}

// withoutStatusHook drops the seeded "fail unless 2xx" node from the post hooks of a request that says what it
// expects: the two would contradict each other on a 401 that was meant. The rest of the seeded hook (the log line)
// stays. A hook step that is not exactly the seeded one is the user's own and is left alone.
func (c HookChain) withoutStatusHook() HookChain {
	out := c
	out.Post = nil
	for _, ref := range c.Post {
		if ref.Step.Flow != nil || !slices.ContainsFunc(ref.Step.Inline, blueprint.ExpectsSuccess) {
			out.Post = append(out.Post, ref)
			continue
		}
		rest := slices.DeleteFunc(slices.Clone(ref.Step.Inline), blueprint.ExpectsSuccess)
		if len(rest) > 0 {
			ref.Step = model.HookStep{Inline: rest}
			out.Post = append(out.Post, ref)
		}
	}
	return out
}

// checksGraphQLErrors reports whether a post hook asserts on the answer's errors list, as the assert lines of a request
// may: the request then judges them itself.
func (c HookChain) checksGraphQLErrors() bool {
	return slices.ContainsFunc(c.Post, func(ref HookRef) bool {
		return slices.ContainsFunc(ref.Step.Inline, func(n model.Node) bool {
			return n.Type == "assert" && slices.ContainsFunc(n.Params, func(f model.Field) bool {
				check, ok := f.Value.(string)
				return f.Key == "check" && ok && strings.Contains(check, "body.errors")
			})
		})
	})
}

// suited gives the seeded post hook nodes the form of the variant v is. Hooks are copied into a request when it is made,
// so one whose kind changed since (or whose unsaved edit changes it) still carries another's: a gRPC call or a
// subscription would fail on an HTTP status it never has. A seeded node the variant has no counterpart for is left out;
// a node the user wrote or edited is left as it is.
func (c HookChain) suited(v model.RequestVersion) HookChain {
	own := blueprint.DefaultPost(v).Body.Nodes
	out := c
	out.Post = nil
	for _, ref := range c.Post {
		if ref.Step.Flow != nil || !slices.ContainsFunc(ref.Step.Inline, blueprint.Seeded) {
			out.Post = append(out.Post, ref)
			continue
		}
		var nodes []model.Node
		for _, n := range ref.Step.Inline {
			if !blueprint.Seeded(n) {
				nodes = append(nodes, n)
			} else if j := slices.IndexFunc(own, func(o model.Node) bool { return o.ID == n.ID }); j >= 0 {
				nodes = append(nodes, own[j])
			}
		}
		if len(nodes) > 0 {
			ref.Step = model.HookStep{Inline: nodes}
			out.Post = append(out.Post, ref)
		}
	}
	return out
}
