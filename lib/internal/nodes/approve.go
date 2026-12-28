// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

func approveSpec() Spec {
	return Spec{
		Type: "approve", Group: "Control", Summary: "Hold the run until a person says go. Use it before a step that changes data on a server that matters.",
		Params: []Param{
			{Name: "message", Kind: ParamText, Doc: "What the person is asked: what will happen next, and where. May be a template."},
			{Name: "timeout", Kind: ParamDuration, Doc: "How long to wait for an answer (2m, 1h); with none, as long as the run lasts. No answer in time is a no."},
		},
		Run: runApprove,
	}
}

// runApprove asks the runtime for an answer and waits. A no, a timeout, or nobody to ask (a run with no approver, such
// as one in CI that was not told to carry on) fails the step, so the steps after it do not run.
func runApprove(ctx context.Context, n model.Node, s *State) Outcome {
	message := "Continue the run?"
	if raw, ok := param(n, "message"); ok {
		v, err := eval(raw, s)
		if err != nil {
			return Outcome{Diags: templateDiags(n, "message", err)}
		}
		if text := template.String(v); text != "" {
			message = text
		}
	}
	ok, reason := s.Runtime.Approve(ctx, Approval{Step: n.ID, Message: message, Timeout: durationParam(n, "timeout")})
	if ctx.Err() != nil {
		return Outcome{Status: StatusCancelled}
	}
	if !ok {
		return failed(n, diag.CodeRunNotApproved, map[string]string{"reason": reason})
	}
	return Outcome{Outputs: map[string]any{"approved": true, "message": message}}
}

// Approval is what a person is asked: the step, in the words of the flow, and for how long.
type Approval struct {
	Step    string
	Message string
	Timeout time.Duration
}
