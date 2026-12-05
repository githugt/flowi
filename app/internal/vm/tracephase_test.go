// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestTrace_Given_phase_events_When_applied_Then_it_says_where_the_request_is(t *testing.T) {
	// Before: the window knew only that a send was running; where its time went was in the finished response.
	trace := vm.NewTrace()
	trace.Apply(engine.RequestSent{Method: "GET", URL: "https://x.test"})

	trace.Apply(engine.RequestPhase{Phase: "connect"})
	connecting := trace.Phase()
	trace.Apply(engine.RequestPhase{Phase: "waiting"})
	waiting := trace.Phase()

	if connecting != "connect" || waiting != "waiting" {
		t.Fatalf("phases %q then %q", connecting, waiting)
	}
}

func TestTrace_Given_the_answer_or_the_end_of_the_send_When_asked_Then_there_is_no_phase(t *testing.T) {
	trace := vm.NewTrace()
	trace.Apply(engine.RequestSent{Method: "GET", URL: "https://x.test"})
	trace.Apply(engine.RequestPhase{Phase: "receiving"})
	trace.Apply(engine.ResponseReceived{Status: 200})
	afterAnswer := trace.Phase()
	trace.Apply(engine.RequestPhase{Phase: "dns", Depth: 1}) // a request inside a hook is not this send's stage
	trace.Finish()

	if afterAnswer != "" || trace.Phase() != "" {
		t.Fatalf("after the answer %q, after the end %q", afterAnswer, trace.Phase())
	}
}

func TestTrace_Given_a_nil_trace_When_asked_for_the_phase_Then_it_is_empty(t *testing.T) {
	var trace *vm.Trace

	if trace.Phase() != "" {
		t.Fatal("a request with no trace has no phase")
	}
}

func TestEventLine_Given_a_phase_event_Then_the_run_log_gets_no_line(t *testing.T) {
	if line := vm.EventLine(engine.RequestPhase{Phase: "tls"}); line != "" {
		t.Fatalf("line %q", line)
	}
}
