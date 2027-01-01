// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"github.com/githugt/flowi/lib/engine"
)

// ApprovalView is a question a running flow is waiting on: an approve step, asking whether the run goes on.
type ApprovalView struct {
	ID             string `json:"id"`
	Run            string `json:"run"`
	Step           string `json:"step"`
	StepName       string `json:"stepName"`
	Message        string `json:"message"`
	Env            string `json:"env"`
	TimeoutSeconds int64  `json:"timeoutSeconds"` // 0: waits as long as the run lasts
}

// approvals are the questions waiting for an answer. A run asks from its own goroutine and waits; the window answers
// by id. The whole list goes to the window each time it changes, so a window opened late still has it.
type approvals struct {
	mu      sync.Mutex
	seq     int
	pending map[string]chan bool
	views   []ApprovalView
}

// ask puts the question to the window and waits for the answer, for the step's timeout, or until the run is over.
func (a *App) ask(ctx context.Context, q engine.Approval) (bool, string) {
	list := a.approvals
	list.mu.Lock()
	list.seq++
	id := fmt.Sprintf("approval-%d", list.seq)
	answer := make(chan bool, 1)
	if list.pending == nil {
		list.pending = map[string]chan bool{}
	}
	list.pending[id] = answer
	list.views = append(list.views, ApprovalView{ID: id, Run: q.RunID, Step: q.Step, StepName: q.StepName, Message: q.Message, Env: q.Env, TimeoutSeconds: int64(q.Timeout.Seconds())})
	a.publishApprovals(list)
	list.mu.Unlock()

	defer func() {
		list.mu.Lock()
		delete(list.pending, id)
		list.views = slices.DeleteFunc(list.views, func(v ApprovalView) bool { return v.ID == id })
		a.publishApprovals(list)
		list.mu.Unlock()
	}()
	select {
	case yes := <-answer:
		if !yes {
			return false, "stopped by the person who was asked"
		}
		return true, ""
	case <-ctx.Done():
		return false, ""
	}
}

// publishApprovals sends the questions that are waiting. The caller holds the lock.
func (a *App) publishApprovals(list *approvals) {
	a.emit("approvals", slices.Clone(list.views))
}

// Approvals are the questions waiting for an answer now.
func (s *FlowService) Approvals() []ApprovalView {
	l := s.app.approvals
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]ApprovalView{}, l.views...)
}

// AnswerApproval answers a question: yes goes on with the run, no stops it at that step. A question that was already
// answered, or whose run ended, is not an error.
func (s *FlowService) AnswerApproval(id string, yes bool) {
	l := s.app.approvals
	l.mu.Lock()
	answer := l.pending[id]
	l.mu.Unlock()
	if answer != nil {
		select {
		case answer <- yes:
		default:
		}
	}
}
