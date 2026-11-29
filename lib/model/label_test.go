// SPDX-License-Identifier: Apache-2.0

package model

import "testing"

func TestLabel_Given_a_name_and_a_path_Then_a_message_names_both(t *testing.T) {
	tests := []struct {
		name, path, want string
	}{
		{"Consume ticks", "Messaging/kafkaReceiveTicks", "Consume ticks (Messaging/kafkaReceiveTicks)"},
		{"Login", "Login", "Login"},
		{"", "auth/login", "auth/login"},
		{"Login", "", "Login"},
	}
	for _, tc := range tests {
		if got := (Request{Meta: Meta{Name: tc.name}, Path: tc.path}).Label(); got != tc.want {
			t.Errorf("Request %q %q: %q, want %q", tc.name, tc.path, got, tc.want)
		}
		if got := (Flow{Meta: Meta{Name: tc.name}, Path: tc.path}).Label(); got != tc.want {
			t.Errorf("Flow %q %q: %q, want %q", tc.name, tc.path, got, tc.want)
		}
	}
}

func TestNodeLabel_Given_a_name_Then_a_message_names_the_step_and_its_id(t *testing.T) {
	tests := []struct{ name, id, want string }{
		{"Log in", "login", "Log in (login)"},
		{"", "login", "login"},
		{"login", "login", "login"},
	}
	for _, tc := range tests {
		if got := (Node{ID: tc.id, Name: tc.name}).Label(); got != tc.want {
			t.Errorf("%q %q: %q, want %q", tc.name, tc.id, got, tc.want)
		}
	}
}

func TestNodeLabel_Given_a_step_in_a_nested_list_Then_it_is_found_and_an_unknown_id_stays_as_it_is(t *testing.T) {
	list := []Node{
		{ID: "a", Name: "First"},
		{ID: "loop", Body: []Node{{ID: "inner", Name: "Inner step"}}},
	}

	if got := NodeLabel(list, "inner"); got != "Inner step (inner)" {
		t.Errorf("nested: %q", got)
	}
	if got := NodeLabel(list, "loop"); got != "loop" {
		t.Errorf("unnamed: %q", got)
	}
	if got := NodeLabel(list, "ghost"); got != "ghost" {
		t.Errorf("unknown: %q", got)
	}
}
