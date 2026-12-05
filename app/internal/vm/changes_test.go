// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/changes"

	"github.com/githugt/flowi/app/internal/vm"
)

func reviewOf(items ...changes.Item) changes.Report {
	return changes.Report{Collection: "Shop", Items: items}
}

func TestReviewModel_Given_the_nothing_to_review_errors_When_worded_Then_each_is_a_state_with_a_plain_message(t *testing.T) {
	cases := []struct {
		name  string
		err   error
		state string
		said  string
	}{
		{"no repository", changes.ErrNotRepository, vm.ChangesNotRepository, "not in a git repository"},
		{"no git", fmt.Errorf("status: %w", changes.ErrGitUnavailable), vm.ChangesNoGit, "could not run git"},
		{"other failure", errors.New("disk on fire"), vm.ChangesFailed, "disk on fire"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := vm.ReviewModel(changes.Report{}, tc.err)

			if m.State != tc.state || !strings.Contains(m.Message, tc.said) {
				t.Fatalf("got %+v", m)
			}
			if len(m.Items) != 0 || len(m.Gates) != 0 {
				t.Errorf("a state with a message offers no items or checks: %+v", m)
			}
		})
	}
}

func TestReviewModel_Given_no_changes_When_worded_Then_the_headline_says_so_and_there_are_no_gates(t *testing.T) {
	m := vm.ReviewModel(reviewOf(), nil)

	if m.State != vm.ChangesOK || m.Headline != "Nothing has changed since the last commit." || len(m.Gates) != 0 || m.Items == nil {
		t.Fatalf("got %+v", m)
	}
}

func TestReviewModel_Given_a_secret_and_a_break_When_worded_Then_both_gates_fail_and_name_the_places(t *testing.T) {
	r := reviewOf(
		changes.Item{Kind: changes.KindEnvironment, Name: "staging", File: "environments/staging.yaml", Secrets: []changes.Finding{{Level: changes.LevelHigh, Where: "variable api_key"}}},
		changes.Item{Kind: changes.KindRequest, Name: "orders/create", Impact: []changes.Impact{{Level: changes.LevelBreaks, Text: "Breaks flow checkout."}, {Level: changes.LevelInfo, Text: "Used by checkout."}}},
	)

	m := vm.ReviewModel(r, nil)

	if m.Headline != "2 changes since the last commit." {
		t.Errorf("headline %q", m.Headline)
	}
	if len(m.Gates) != 2 || m.Gates[0].Level != vm.GateFail || m.Gates[1].Level != vm.GateFail {
		t.Fatalf("gates %+v", m.Gates)
	}
	if !strings.Contains(m.Gates[0].Detail, "environments/staging.yaml: variable api_key") || !strings.Contains(m.Gates[1].Detail, "orders/create: Breaks flow checkout.") {
		t.Errorf("each gate names where: %+v", m.Gates)
	}
	if strings.Contains(m.Gates[1].Detail, "Used by") {
		t.Errorf("only what breaks is a break: %q", m.Gates[1].Detail)
	}
}

func TestReviewModel_Given_changes_that_are_safe_When_worded_Then_the_gates_pass(t *testing.T) {
	m := vm.ReviewModel(reviewOf(changes.Item{Kind: changes.KindRequest, Name: "a"}), nil)

	if len(m.Gates) != 2 || m.Gates[0].Level != vm.GateOK || m.Gates[1].Level != vm.GateOK {
		t.Fatalf("gates %+v", m.Gates)
	}
}

func TestReviewModel_Given_many_findings_When_worded_Then_a_gate_lists_three_and_counts_the_rest(t *testing.T) {
	var fs []changes.Finding
	for i := range 5 {
		fs = append(fs, changes.Finding{Where: fmt.Sprintf("header H%d", i)})
	}

	m := vm.ReviewModel(reviewOf(changes.Item{File: "r.yaml", Secrets: fs}), nil)

	if !strings.Contains(m.Gates[0].Detail, "and 2 more") || strings.Contains(m.Gates[0].Detail, "H4") {
		t.Errorf("detail %q", m.Gates[0].Detail)
	}
}

func TestReviewModel_Given_a_repository_with_no_commit_When_worded_Then_it_says_nothing_is_committed(t *testing.T) {
	r := reviewOf(changes.Item{Kind: changes.KindRequest, Name: "a"})
	r.Unborn = true

	m := vm.ReviewModel(r, nil)

	if !strings.Contains(m.Headline, "none committed yet") || m.Gates[len(m.Gates)-1].Level != vm.GateInfo {
		t.Fatalf("got %+v", m)
	}
}

func TestBriefOf_counts_what_the_footer_shows(t *testing.T) {
	r := reviewOf(
		changes.Item{Secrets: []changes.Finding{{}, {}}},
		changes.Item{Impact: []changes.Impact{{Level: changes.LevelBreaks}}},
	)

	got := vm.BriefOf(r, nil)

	if got.Changed != 2 || got.Secrets != 2 || got.Breaks != 1 || got.State != vm.ChangesOK {
		t.Fatalf("got %+v", got)
	}
	if b := vm.BriefOf(changes.Report{}, changes.ErrNotRepository); b.State != vm.ChangesNotRepository || b.Changed != 0 {
		t.Errorf("not a repository: %+v", b)
	}
}
