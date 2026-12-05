// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
)

func TestClose_should_close_the_names_it_is_given_in_any_of_the_spellings(t *testing.T) {
	tests := []struct {
		name  string
		value any
		want  []string
	}{
		{name: "one name", value: "events", want: []string{"events"}},
		{name: "names separated by commas", value: "events, chat", want: []string{"events", "chat"}},
		{name: "a list", value: []any{"events", "chat"}, want: []string{"events", "chat"}},
		{name: "a template", value: "{{ 'events' }}, chat", want: []string{"events", "chat"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, rec, rt := flowState()
			rt.openConns = []string{"events", "chat"}

			out := runOutcome(t, node("close", "connections", tt.value, "message", "done"), s)

			if len(out.Diags) != 0 || len(rec.warns) != 0 {
				t.Fatalf("outcome %+v warnings %v", out, rec.warns)
			}
			if !slices.Equal(rt.closedConns, tt.want) {
				t.Fatalf("closed %v, want %v", rt.closedConns, tt.want)
			}
			if len(rec.logs) != 1 || !strings.HasPrefix(rec.logs[0], "n1: closed ") || !strings.HasSuffix(rec.logs[0], " — done") {
				t.Fatalf("logs %v", rec.logs)
			}
		})
	}
}

func TestClose_Given_all_Then_every_connection_closes_and_nothing_fails(t *testing.T) {
	s, rec, rt := flowState()

	out := runOutcome(t, node("close", "connections", "all"), s) // nothing is open at all

	if len(out.Diags) != 0 || len(rec.warns) != 0 || rt.closedAll != 1 || len(rt.closedConns) != 0 {
		t.Fatalf("outcome %+v warnings %v closed all %d by name %v", out, rec.warns, rt.closedAll, rt.closedConns)
	}
}

func TestClose_Given_a_name_that_is_not_open_Then_it_is_a_warning_and_the_step_passes(t *testing.T) {
	// Before: there was no close step; a name nobody had opened would have been an error to a person who only wanted
	// the connection gone, whatever the reason it was not there.
	s, rec, rt := flowState()
	rt.openConns = []string{"chat"}

	out := runOutcome(t, node("close", "connections", []any{"events", "chat"}), s)

	if len(out.Diags) != 0 {
		t.Fatalf("a name that is not open must not fail the step: %v", out.Diags)
	}
	if len(rec.warns) != 1 || rec.warns[0].Code != diag.CodeAsyncNotOpen || rec.warns[0].Severity != diag.SeverityWarning {
		t.Fatalf("warnings %v", rec.warns)
	}
	if !slices.Equal(rt.closedConns, []string{"chat"}) {
		t.Fatalf("closed %v: the name that was open still closes", rt.closedConns)
	}
}

func TestClose_Given_no_connections_Then_FLW_NODE_field_missing(t *testing.T) {
	for _, value := range []any{"", " , ", []any{}} {
		s, _, rt := flowState()

		out := runOutcome(t, node("close", "connections", value), s)

		if len(out.Diags) != 1 || out.Diags[0].Code != diag.CodeNodeMissingField || len(rt.closedConns) != 0 {
			t.Fatalf("%v: outcome %+v", value, out)
		}
	}
}

func TestClose_Given_bad_message_template_Then_nothing_closes(t *testing.T) {
	s, _, rt := flowState()
	rt.openConns = []string{"events"}

	out := runOutcome(t, node("close", "connections", "events", "message", "{{ nope }}"), s)

	if !out.Diags.HasErrors() || len(rt.closedConns) != 0 {
		t.Fatalf("outcome %+v closed %v", out, rt.closedConns)
	}
}
