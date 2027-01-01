// SPDX-License-Identifier: Apache-2.0

package model

import (
	"strings"
	"testing"
)

func TestDestination_Problem_Given_a_destination_When_checked_Then_says_what_is_missing(t *testing.T) {
	tests := []struct {
		name string
		d    Destination
		want string // a part of the problem; "" for usable
	}{
		{"slack from a secret", Destination{Name: "team", Kind: DestSlack, URL: "{{secret.slack_hook}}"}, ""},
		{"slack with a literal address", Destination{Name: "team", Kind: DestSlack, URL: "https://hooks.example/abc"}, ""},
		{"a name with a space", Destination{Name: "my team", Kind: DestSlack, URL: "{{secret.h}}"}, "name is letters"},
		{"an unknown kind", Destination{Name: "team", Kind: "fax", URL: "{{secret.h}}"}, "kind is one of"},
		{"slack without an address", Destination{Name: "team", Kind: DestSlack}, "needs an address"},
		// Before: nothing checked an address, so a hook pasted without its scheme failed only when a run reached it.
		{"an address without a scheme", Destination{Name: "team", Kind: DestTeams, URL: "hooks.example/abc"}, "starts with https://"},
		{"pagerduty without a key", Destination{Name: "oncall", Kind: DestPagerDuty}, "needs a key"},
		{"pagerduty with a key and a regional endpoint", Destination{Name: "oncall", Kind: DestPagerDuty, Key: "{{secret.k}}", URL: "https://events.eu.example/v2/enqueue"}, ""},
		{"opsgenie without a key", Destination{Name: "alerts", Kind: DestOpsgenie}, "needs a key"},
		{"a request kind without a request", Destination{Name: "log", Kind: DestRequest}, "needs the request"},
		{"a request kind with one", Destination{Name: "log", Kind: DestRequest, Request: "reports/log-run"}, ""},
		{"an unknown severity", Destination{Name: "oncall", Kind: DestPagerDuty, Key: "k", Severity: "dire"}, "severity is one of"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := tc.d.Problem()

			// Assert
			if tc.want == "" && got != "" || tc.want != "" && !contains(got, tc.want) {
				t.Errorf("Problem() = %q, want one with %q", got, tc.want)
			}
		})
	}
}

func contains(s, part string) bool { return strings.Contains(s, part) }

func TestDestination_FailureSeverity_Given_none_When_asked_Then_error(t *testing.T) {
	if got := (Destination{}).FailureSeverity(); got != SeverityError {
		t.Errorf("severity = %q", got)
	}
}

func TestManifest_Destination_Given_a_name_When_looked_up_Then_found_or_not(t *testing.T) {
	m := Manifest{Destinations: []Destination{{Name: "team"}}}

	if _, ok := m.Destination("team"); !ok {
		t.Error("team must be found")
	}
	if _, ok := m.Destination("pagers"); ok {
		t.Error("pagers is not a destination")
	}
}

func TestDestinationProblem_Given_headers_Then_only_a_webhook_takes_well_formed_ones(t *testing.T) {
	hook := func(h ...KeyValue) Destination {
		return Destination{Name: "own", Kind: DestWebhook, URL: "https://hooks.example/a", Headers: h}
	}
	slack := hook(KeyValue{Key: "X-Key", Value: "v"})
	slack.Kind = DestSlack
	bad := map[string]Destination{
		"another kind":    slack,
		"a colon":         hook(KeyValue{Key: "X-Key:", Value: "v"}),
		"no name":         hook(KeyValue{Value: "v"}),
		"no value":        hook(KeyValue{Key: "X-Key", Value: " "}),
		"two lines":       hook(KeyValue{Key: "X-Key", Value: "a\r\nX-Other: b"}),
		"twice, any case": hook(KeyValue{Key: "X-Key", Value: "a"}, KeyValue{Key: "x-key", Value: "b"}),
	}

	for name, d := range bad {
		if d.Problem() == "" {
			t.Errorf("%s was accepted", name)
		}
	}
	if p := hook(KeyValue{Key: "Authorization", Value: "Bearer {{secret.hook}}"}).Problem(); p != "" {
		t.Errorf("a good header was refused: %s", p)
	}
}
