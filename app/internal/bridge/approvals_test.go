// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

type approvalFeed struct {
	mu    sync.Mutex
	lists [][]ApprovalView
	seen  chan struct{}
}

func (f *approvalFeed) emit(name string, data any) {
	if name != "approvals" {
		return
	}
	f.mu.Lock()
	f.lists = append(f.lists, data.([]ApprovalView))
	f.mu.Unlock()
	select {
	case f.seen <- struct{}{}:
	default:
	}
}

func askInBackground(ctx context.Context, a *App, q engine.Approval) <-chan [2]any {
	out := make(chan [2]any, 1)
	go func() {
		ok, reason := a.ask(ctx, q)
		out <- [2]any{ok, reason}
	}()
	return out
}

func TestApprovals_Given_a_question_Then_the_window_is_told_and_a_yes_lets_the_run_go_on(t *testing.T) {
	feed := &approvalFeed{seen: make(chan struct{}, 8)}
	a := &App{approvals: &approvals{}, emit: feed.emit}
	s := &FlowService{app: a}

	got := askInBackground(t.Context(), a, engine.Approval{RunID: "r1", Step: "pay", StepName: "Pay for an order", Message: "Charge a card on production?", Env: "production"})
	<-feed.seen
	waiting := s.Approvals()
	if len(waiting) != 1 || waiting[0].StepName != "Pay for an order" || waiting[0].Env != "production" {
		t.Fatalf("waiting %+v", waiting)
	}
	s.AnswerApproval(waiting[0].ID, true)

	if r := <-got; r[0] != true {
		t.Fatalf("answer %v", r)
	}
	if len(s.Approvals()) != 0 {
		t.Fatal("an answered question must be gone from the list")
	}
}

func TestApprovals_Given_a_no_Then_the_run_is_told_why(t *testing.T) {
	feed := &approvalFeed{seen: make(chan struct{}, 8)}
	a := &App{approvals: &approvals{}, emit: feed.emit}
	s := &FlowService{app: a}

	got := askInBackground(t.Context(), a, engine.Approval{Step: "pay"})
	<-feed.seen
	s.AnswerApproval(s.Approvals()[0].ID, false)

	if r := <-got; r[0] != false || r[1] == "" {
		t.Fatalf("answer %v", r)
	}
	s.AnswerApproval("approval-404", true) // an answer to nothing is not an error
}

func TestApprovals_Given_the_run_ends_Then_the_question_goes_away(t *testing.T) {
	feed := &approvalFeed{seen: make(chan struct{}, 8)}
	a := &App{approvals: &approvals{}, emit: feed.emit}
	ctx, cancel := context.WithCancel(t.Context())

	got := askInBackground(ctx, a, engine.Approval{Step: "pay"})
	<-feed.seen
	cancel()

	select {
	case r := <-got:
		if r[0] != false {
			t.Fatalf("answer %v", r)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the question stayed after its run ended")
	}
	if n := len((&FlowService{app: a}).Approvals()); n != 0 {
		t.Fatalf("%d questions left", n)
	}
}
