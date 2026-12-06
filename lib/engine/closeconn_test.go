// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/transport"
)

// closeNode is a close step for these connections (a name, a comma list or "all").
func closeNode(id string, connections any, needs ...string) model.Node {
	n := flowNode(id, "close", "connections", connections)
	n.Needs = needs
	return n
}

func listenNode(id, req, open string, needs ...string) model.Node {
	n := sessionNode(id, req, open, "", false, needs...)
	n.Request.Listen = true
	return n
}

func messageOf(d diag.Diagnostic) string {
	msg, _ := diag.English().Message(d)
	return msg
}

func codeWarnings(res RunResult, code diag.Code) diag.List {
	var out diag.List
	for _, d := range res.Diags {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func TestClose_Given_names_Then_those_connections_close_at_that_step_and_the_others_stay_open(t *testing.T) {
	// Before: a connection stayed open until the run ended or a step with over and close ran.
	// Arrange
	f, k, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		return []model.Node{
			sessionNode("a", string(join.ID), "one", "", false),
			sessionNode("b", string(join.ID), "two", "", false, "a"),
			closeNode("bye", "one", "b"),
			probeNode("later", "bye"),
		}
	})
	p := newProbe()
	var closedAtLater, closedOtherAtLater int
	p.behave["later"] = func(_ context.Context, _ *nodes.State) nodes.Outcome {
		closedAtLater, closedOtherAtLater = k.sessions[0].closes(), k.sessions[1].closes()
		return nodes.Outcome{}
	}

	// Act
	_, res := runFlow(t.Context(), t, p.deps(f.deps()), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if closedAtLater != 1 || closedOtherAtLater != 0 {
		t.Errorf("when the next step ran: one closed %d times, two closed %d times; want 1 and 0", closedAtLater, closedOtherAtLater)
	}
	if k.sessions[0].closes() != 1 || k.sessions[1].closes() != 1 {
		t.Errorf("by the end of the run each closes once, got %d and %d", k.sessions[0].closes(), k.sessions[1].closes())
	}
}

func TestClose_Given_all_Then_every_connection_closes_and_a_run_with_none_open_passes(t *testing.T) {
	// Arrange
	f, k, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		return []model.Node{
			sessionNode("a", string(join.ID), "one", "", false),
			sessionNode("b", string(join.ID), "two", "", false, "a"),
			closeNode("all", "all", "b"),
			closeNode("again", "all", "all"),
		}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed || len(codeWarnings(res, diag.CodeAsyncNotOpen)) != 0 {
		t.Fatalf("status %s diags %v: all must never complain", res.Status, res.Diags)
	}
	if k.sessions[0].closes() != 1 || k.sessions[1].closes() != 1 {
		t.Errorf("closed %d and %d times, want once each", k.sessions[0].closes(), k.sessions[1].closes())
	}
}

func TestClose_Given_a_name_that_is_not_open_Then_it_is_a_warning_and_the_run_passes(t *testing.T) {
	// Arrange
	f, k, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		return []model.Node{
			sessionNode("a", string(join.ID), "one", "", false),
			closeNode("bye", "one, nobody", "a"),
		}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	warns := codeWarnings(res, diag.CodeAsyncNotOpen)
	if res.Status != StatusPassed || len(warns) != 1 || warns[0].Severity != diag.SeverityWarning || !strings.Contains(messageOf(warns[0]), `"nobody"`) {
		t.Fatalf("status %s warnings %v diags %v", res.Status, warns, res.Diags)
	}
	if k.sessions[0].closes() != 1 {
		t.Errorf("the name that was open closes anyway, closed %d times", k.sessions[0].closes())
	}
}

func TestClose_Given_a_step_failed_Then_a_close_after_its_failure_still_releases_the_connection(t *testing.T) {
	// Before: after a failed step the only cleanup was the end of the run, with the connection held all the while.
	// Arrange
	f, k, fl := chatFixture(t, func(join, say model.Request) []model.Node {
		closing := closeNode("cleanup", "room")
		closing.AfterFailureOf = []string{"say"}
		return []model.Node{
			sessionNode("join", string(join.ID), "room", "", false),
			sessionNode("say", string(say.ID), "", "nobody", false, "join"), // fails: no such connection
			closing,
		}
	})

	// Act
	events, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert: the arrow handles the failure, so the run goes on to the close step.
	if failedStep, _ := finishedNode(events, "say"); failedStep.Status != StatusFailed && failedStep.Status != StatusError {
		t.Fatalf("the step should have failed: %+v (run %s, diags %v)", failedStep, res.Status, res.Diags)
	}
	if cleanup, ok := finishedNode(events, "cleanup"); !ok || cleanup.Status != StatusPassed {
		t.Fatalf("the close step should have run and passed: %+v", cleanup)
	}
	if k.sessions[0].closes() != 1 {
		t.Errorf("closed %d times, want once", k.sessions[0].closes())
	}
}

func TestOpen_Given_listen_Then_the_step_returns_once_subscribed_and_a_later_step_collects(t *testing.T) {
	// Before: the opening step waited for what its request receives, so a step that only wanted to start listening
	// had to be run alongside the steps that make something happen.
	// Arrange
	f, k, fl := chatFixture(t, func(_, say model.Request) []model.Node {
		return []model.Node{
			listenNode("watch", string(say.ID), "room"),
			sessionNode("collect", string(say.ID), "", "room", true, "watch"),
		}
	})

	// Act
	events, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if got := receivedBodies(events, "watch"); len(got) != 0 {
		t.Errorf("the opening step should not collect, got %v", got)
	}
	s := k.sessions[0]
	if len(s.sent) != 2 { // "say" sends hi when it opens and again when it collects
		t.Errorf("sent %d messages, want 2", len(s.sent))
	}
	if got := receivedBodies(events, "collect"); len(got) != 1 || got[0] != "welcome" {
		t.Errorf("the collecting step should get what arrived first, got %v", got)
	}
}

func TestIteration_Given_a_connection_opened_in_each_item_of_a_batch_Then_each_closes_when_its_item_ends(t *testing.T) {
	// Before: the second item failed with "a connection named room is already open", and the first connection stayed
	// open until the run ended.
	// Arrange
	f, k, fl := chatFixture(t, func(join, say model.Request) []model.Node {
		return []model.Node{
			batchOf("items", timesParams(3, 1),
				sessionNode("join", string(join.ID), "room", "", false),
				sessionNode("say", string(say.ID), "", "room", false, "join"),
			),
		}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if len(k.sessions) != 3 {
		t.Fatalf("connected %d times, want once per item", len(k.sessions))
	}
	for i, s := range k.sessions {
		if s.closes() != 1 {
			t.Errorf("item %d's connection closed %d times, want once", i, s.closes())
		}
	}
}

func TestIteration_Given_loop_control_next_Then_the_connection_of_that_item_still_closes(t *testing.T) {
	// Before: loop_control next (and leave) ended the item and left what it opened open.
	// Arrange
	f, k, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		return []model.Node{
			batchOf("items", timesParams(2, 1),
				sessionNode("join", string(join.ID), "room", "", false),
				loopControl("next", "next"),
			),
			probeNode("after"),
		}
	})
	p := newProbe()
	var closedWhenAfterRan int
	p.behave["after"] = func(_ context.Context, _ *nodes.State) nodes.Outcome {
		for _, s := range k.sessions {
			closedWhenAfterRan += s.closes()
		}
		return nodes.Outcome{}
	}

	// Act
	_, res := runFlow(t.Context(), t, p.deps(f.deps()), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed || len(k.sessions) != 2 || closedWhenAfterRan != 2 {
		t.Fatalf("status %s diags %v sessions %d closed before the step after the loop %d, want 2", res.Status, res.Diags, len(k.sessions), closedWhenAfterRan)
	}
}

func TestIteration_Given_a_run_till_round_opens_a_connection_Then_the_next_round_can_open_it_again(t *testing.T) {
	// Arrange
	f, k, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		rounds := model.Node{ID: "rounds", Type: "run_till", Params: []model.Field{{Key: "until", Value: "false"}, {Key: "max", Value: int64(2)}},
			Body: []model.Node{sessionNode("join", string(join.ID), "room", "", false)}}
		return []model.Node{rounds}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert: reaching max is the loop's own diagnostic; what matters is that both rounds could connect and release.
	if len(k.sessions) != 2 || hasCode(res.Diags, diag.CodeAsyncConn) {
		t.Fatalf("connected %d times, diags %v", len(k.sessions), res.Diags)
	}
	for i, s := range k.sessions {
		if s.closes() != 1 {
			t.Errorf("round %d's connection closed %d times, want once", i, s.closes())
		}
	}
}

func TestIteration_Given_a_subflow_opens_a_connection_Then_it_is_open_for_the_caller_and_closes_with_the_run(t *testing.T) {
	// A subflow's end does not close what it opened: the calling flow may use it.
	// Arrange
	k := &keepable{}
	f := newFixture(t)
	f.transports = transport.Registry{"ws": k}
	join := f.addRequest("chat/join", asyncVersion(model.Async{Protocol: "ws", Server: "ws://chat", Receive: &model.AsyncReceive{Count: 1}}))
	say := f.addRequest("chat/say", asyncVersion(model.Async{Protocol: "ws", Server: "ws://chat", Send: &model.AsyncSend{Body: model.Body{Text: "hi"}}, Receive: &model.AsyncReceive{Count: 1}}))
	sub := f.addFlow("opens", sessionNode("join", string(join.ID), "room", "", false))
	fl := f.addFlow("caller",
		model.Node{ID: "call", Type: "subflow", Subflow: &model.SubflowCall{Flow: model.Ref{ID: sub.ID}}},
		sessionNode("say", string(say.ID), "", "room", false, "call"),
	)

	// Act
	events, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if got := receivedBodies(events, "say"); len(got) != 1 {
		t.Errorf("the caller should be able to use the connection the subflow opened, got %v", got)
	}
	if k.sessions[0].closes() != 1 {
		t.Errorf("closed %d times, want once at the end of the run", k.sessions[0].closes())
	}
}

func TestConnections_Given_messages_no_step_collected_Then_closing_reports_how_many(t *testing.T) {
	// Before: they were thrown away with the connection, and nothing said so.
	// Arrange
	f, _, fl := chatFixture(t, func(_, say model.Request) []model.Node {
		return []model.Node{
			listenNode("watch", string(say.ID), "events"),                        // "welcome" and "re:hi" arrive
			sessionNode("collect", string(say.ID), "", "events", false, "watch"), // takes "welcome"
			closeNode("bye", "events", "collect"),
		}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	warns := codeWarnings(res, diag.CodeAsyncUncollected)
	if res.Status != StatusPassed || len(warns) != 1 {
		t.Fatalf("status %s uncollected warnings %v diags %v", res.Status, warns, res.Diags)
	}
	if want := `connection "events" received 2 messages that no step collected`; !strings.Contains(messageOf(warns[0]), want) {
		t.Errorf("message %q, want it to say %q", messageOf(warns[0]), want)
	}
}

func TestConnections_Given_everything_was_collected_Then_closing_says_nothing(t *testing.T) {
	// Arrange
	f, _, fl := chatFixture(t, func(join, _ model.Request) []model.Node {
		return []model.Node{
			sessionNode("join", string(join.ID), "room", "", false), // collects the greeting
			closeNode("bye", "room", "join"),
		}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed || len(codeWarnings(res, diag.CodeAsyncUncollected)) != 0 {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}

func TestConnections_Given_a_connection_closed_by_the_end_of_the_run_Then_what_it_held_is_reported_too(t *testing.T) {
	// Arrange
	f, _, fl := chatFixture(t, func(_, say model.Request) []model.Node {
		return []model.Node{listenNode("watch", string(say.ID), "events")}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	warns := codeWarnings(res, diag.CodeAsyncUncollected)
	if len(warns) != 1 || !strings.Contains(messageOf(warns[0]), fmt.Sprintf("received %d messages", 2)) {
		t.Fatalf("warnings %v", warns)
	}
}

func TestConnections_Given_an_item_ends_with_messages_held_Then_the_item_reports_them(t *testing.T) {
	// Arrange
	f, _, fl := chatFixture(t, func(_, say model.Request) []model.Node {
		return []model.Node{batchOf("items", timesParams(2, 1), listenNode("watch", string(say.ID), "events"))}
	})

	// Act
	_, res := runFlow(t.Context(), t, f.deps(), f.runInput(fl))

	// Assert
	if res.Status != StatusPassed || len(codeWarnings(res, diag.CodeAsyncUncollected)) != 2 {
		t.Fatalf("status %s diags %v, want one report per item", res.Status, res.Diags)
	}
}
