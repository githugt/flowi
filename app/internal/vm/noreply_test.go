// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

func TestNoReply_Given_a_record_with_nothing_of_an_answer_When_it_did_not_pass_Then_it_is_no_reply(t *testing.T) {
	t.Parallel()

	// Before: this record drew a result card "error · 134 µs", an empty timings block and an empty body toolbar.
	refused := &engine.Record{Kind: engine.KindDataset, Outcome: engine.OutcomeError, Timings: engine.Timings{Total: 134 * time.Microsecond}}

	got := NoReply(refused, engine.StatusError)

	if !got {
		t.Fatal("a failed query that never answered should be no reply")
	}
}

func TestNoReply_Given_a_record_with_something_to_show_Then_it_is_not_no_reply(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		rec    *engine.Record
		status engine.Status
	}{
		{"it passed", &engine.Record{}, engine.StatusPassed},
		{"there is no record", nil, engine.StatusError},
		{"an HTTP status came back", &engine.Record{Status: 500}, engine.StatusFailed},
		{"a body came back", &engine.Record{Body: engine.Body{Text: "boom", Size: 4}}, engine.StatusError},
		{"headers came back", &engine.Record{Header: []engine.Header{{Name: "Server", Value: "x"}}}, engine.StatusError},
		{"a gRPC code came back", &engine.Record{Kind: engine.KindGRPC, GRPCCode: "UNAVAILABLE"}, engine.StatusError},
		{"messages came back", &engine.Record{Kind: engine.KindAsync, Messages: []engine.RecordMessage{{Direction: "received"}}}, engine.StatusError},
		{"the connect took real time", &engine.Record{Timings: engine.Timings{DNS: time.Millisecond, Total: 3 * time.Millisecond}}, engine.StatusError},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := NoReply(tc.rec, tc.status)

			if got {
				t.Errorf("NoReply = true, want false")
			}
		})
	}
}
