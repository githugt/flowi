// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"time"

	"github.com/githugt/flowi/lib/internal/nodes"
)

// Approval is a question an approve step puts to a person: may the run go on.
type Approval struct {
	RunID    string
	Step     string // the step's id in the flow
	StepName string // its name as a message names it
	Message  string
	Timeout  time.Duration // 0: wait as long as the run lasts
	Env      string        // the environment the run is for, so the question can say where
}

// Approve asks Deps.Approve, within the step's timeout. A timeout is a no.
func (rt *nodeRuntime) Approve(ctx context.Context, a nodes.Approval) (bool, string) {
	ask := rt.r.deps.Approve
	if ask == nil {
		return false, "nobody was there to ask (pass --approve on the command line to go on)"
	}
	if a.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, a.Timeout)
		defer cancel()
	}
	ok, reason := ask(ctx, Approval{RunID: rt.r.runID, Step: a.Step, StepName: rt.StepLabel(a.Step), Message: a.Message, Timeout: a.Timeout, Env: rt.r.env})
	if !ok && reason == "" {
		reason = "declined"
		if ctx.Err() != nil && a.Timeout > 0 {
			reason = "no answer within " + a.Timeout.String()
		}
	}
	return ok, reason
}
