// SPDX-License-Identifier: Apache-2.0

package notify

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/report"
)

func failedRequest(id string, attempts []report.Attempt, checks []report.Check, diags ...report.Diagnostic) report.Node {
	return report.Node{ID: id, Type: "request", Status: "failed", Attempts: attempts, Checks: checks, Diagnostics: diags}
}

func TestFromRun_Given_a_failed_run_When_told_Then_names_the_failed_steps(t *testing.T) {
	// Arrange
	r := report.Run{
		ID: "r-1", FlowName: "checkout", Env: "staging", Status: "failed",
		Nodes: []report.Node{
			{ID: "login", Type: "request", Status: "passed"},
			failedRequest("pay", []report.Attempt{{Status: 502}}, nil, report.Diagnostic{Message: "the server answered 502"}),
		},
	}

	// Act
	m := FromRun(r)

	// Assert
	if m.Title != "Flowi: checkout failed in staging" {
		t.Errorf("title = %q", m.Title)
	}
	want := "Flowi: checkout failed in staging\n• pay: the server answered 502\nrun r-1"
	if m.Text != want {
		t.Errorf("text = %q, want %q", m.Text, want)
	}
	if !m.Failed() {
		t.Error("a failed run is Failed")
	}
}

func TestFromRun_Given_a_step_the_flow_went_on_from_When_told_Then_it_is_not_a_failure(t *testing.T) {
	// Arrange
	handled := failedRequest("probe", nil, nil)
	handled.Handled = true
	r := report.Run{Status: "passed", Nodes: []report.Node{handled}}

	// Act
	m := FromRun(r)

	// Assert
	// Before: a step that failed and was handled by on_error was listed, so a passing run read as a failing one.
	if len(m.Failures) != 0 {
		t.Errorf("failures = %v, want none", m.Failures)
	}
}

func TestFromRun_Given_failures_inside_a_loop_When_told_Then_they_are_found(t *testing.T) {
	// Arrange
	inner := failedRequest("poll", nil, []report.Check{{Line: "status == 200", Verdict: "failed", Note: "got 404"}})
	r := report.Run{Status: "failed", Nodes: []report.Node{{ID: "loop", Type: "batch", Status: "failed", Lanes: []report.Lane{{Label: "[0]", Nodes: []report.Node{inner}}}}}}

	// Act
	m := FromRun(r)

	// Assert
	if len(m.Failures) != 1 || m.Failures[0].Step != "poll" || m.Failures[0].Reason != "status == 200: got 404" {
		t.Errorf("failures = %+v", m.Failures)
	}
}

func TestFromRun_Given_more_failures_than_listed_When_told_Then_the_rest_are_counted(t *testing.T) {
	// Arrange
	var nodes []report.Node
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g"} {
		nodes = append(nodes, failedRequest(id, nil, nil))
	}

	// Act
	m := FromRun(report.Run{Status: "failed", Nodes: nodes})

	// Assert
	if !strings.Contains(m.Text, "… and 2 more") || strings.Contains(m.Text, "• g:") {
		t.Errorf("text = %q", m.Text)
	}
}

func TestKindOf_Given_how_a_step_failed_When_classified_Then_names_the_cause(t *testing.T) {
	failedCheck := []report.Check{{Line: "x", Verdict: "failed"}}
	tests := []struct {
		name string
		node report.Node
		want string
	}{
		{"timeout", failedRequest("a", []report.Attempt{{Error: "context deadline exceeded"}}, nil), KindTimeout},
		{"refused", failedRequest("a", []report.Attempt{{Error: "connection refused"}}, nil), KindNetwork},
		// Before: a 500 whose assert line then failed was called an assertion failure, which hid the real cause.
		{"server before assertion", failedRequest("a", []report.Attempt{{Status: 500}}, failedCheck), KindServer},
		{"assertion on a good answer", failedRequest("a", []report.Attempt{{Status: 200}}, failedCheck), KindAssertion},
		{"client", failedRequest("a", []report.Attempt{{Status: 404}}, nil), KindClient},
		{"not a request", failedRequest("a", nil, nil), KindOther},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := kindOf(tc.node)

			// Assert
			if got != tc.want {
				t.Errorf("kind = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHasKind_Given_a_filter_When_checked_Then_only_matching_failures_count(t *testing.T) {
	m := Message{Status: "failed", Failures: []Failure{{Kind: KindServer}, {Kind: KindAssertion}}}
	tests := []struct {
		name  string
		kinds []string
		want  bool
	}{
		{"no filter, a failure", nil, true},
		{"a kind it has", []string{KindServer}, true},
		{"one of several", []string{KindTimeout, KindAssertion}, true},
		{"a kind it lacks", []string{KindTimeout}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := m.HasKind(tc.kinds)

			// Assert
			if got != tc.want {
				t.Errorf("HasKind(%v) = %v, want %v", tc.kinds, got, tc.want)
			}
		})
	}
}

func TestHasKind_Given_a_passed_run_and_no_filter_When_checked_Then_false(t *testing.T) {
	if (Message{Status: "passed"}).HasKind(nil) {
		t.Error("a run that passed has no failure of any kind")
	}
}

func TestKey_Given_two_runs_of_one_flow_When_keyed_Then_they_share_an_incident(t *testing.T) {
	a := Message{Collection: "shop", Flow: "checkout", Env: "prod", Status: "failed"}
	b := Message{Collection: "shop", Flow: "checkout", Env: "prod", Status: "passed"}
	other := Message{Collection: "shop", Flow: "checkout", Env: "staging"}

	if a.Key() != b.Key() {
		t.Errorf("a failure and the pass after it must share a key: %q vs %q", a.Key(), b.Key())
	}
	if a.Key() == other.Key() {
		t.Error("another environment is another incident")
	}
}

func TestFromRun_Given_a_run_still_going_When_a_step_tells_it_Then_the_status_is_read_from_the_steps(t *testing.T) {
	tests := []struct {
		name  string
		nodes []report.Node
		want  string
	}{
		{"a failure", []report.Node{failedRequest("pay", nil, nil), {ID: "tell", Type: "report", Status: "running"}}, "failed"},
		{"all passed so far", []report.Node{{ID: "login", Type: "request", Status: "passed"}, {ID: "tell", Type: "report", Status: "running"}}, "passed"},
		{"a failure the flow went on from", []report.Node{func() report.Node { n := failedRequest("probe", nil, nil); n.Handled = true; return n }()}, "passed"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			m := FromRun(report.Run{Status: "running", Nodes: tc.nodes})

			// Assert
			// Before: a Report step inside the flow saw the status "running", which is neither failed nor passed, so it never
			// sent anything and a test of a destination always passed without sending.
			if m.Status != tc.want {
				t.Errorf("status = %q, want %q", m.Status, tc.want)
			}
		})
	}
}
