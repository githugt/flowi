// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"context"
	"strings"
	"testing"
)

// sendEventNames sends a request with the fixture's collaborators, changed by tweak, and returns the names of what it emitted.
func sendEventNames(t *testing.T, f *fixture, tweak func(*Deps)) (names []string, phases []string) {
	t.Helper()
	deps := f.deps()
	tweak(&deps)
	s := StartSend(context.Background(), deps, f.input(f.addRequest("x", get("/echo/"))))
	for ev := range s.Events() {
		names = append(names, ev.EventName())
		if p, ok := ev.(RequestPhase); ok {
			phases = append(phases, p.Phase)
		}
	}
	s.Wait()
	return names, phases
}

func TestSend_Given_phases_asked_for_When_sent_Then_phase_events_come_between_request_and_response(t *testing.T) {
	// Before: the connect, wait and receive stages were only known once the response was in (the Timing tab), so a send
	// in flight could not say where its time was going.
	f := newFixture(t)

	names, phases := sendEventNames(t, f, func(d *Deps) { d.Phases = true })

	if got := strings.Join(phases, ","); got != "connect,waiting,receiving" {
		t.Fatalf("phases %q", got)
	}
	want := "RunStarted,RequestSent,RequestPhase,RequestPhase,RequestPhase,ResponseReceived,RunFinished"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("events %s", got)
	}
}

func TestSend_Given_phases_not_asked_for_When_sent_Then_the_stream_has_none(t *testing.T) {
	// The command line's output and its reports are as they were: phases are opt-in.
	f := newFixture(t)

	_, phases := sendEventNames(t, f, func(*Deps) {})

	if len(phases) != 0 {
		t.Fatalf("phases %v", phases)
	}
}
