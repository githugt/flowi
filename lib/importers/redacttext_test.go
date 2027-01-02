// SPDX-License-Identifier: Apache-2.0

package importers_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/importers"
)

func TestRedactText_Given_a_body_as_text_When_redacted_Then_only_the_credential_values_change(t *testing.T) {
	// Before: a body that was never parsed could only be masked by writing it out again, or not at all.
	tests := []struct {
		name, in, want string
		names          []string
	}{
		{"spacing and order are kept", `{ "z": 1, "password": "fake-pass-123" }`, `{ "z": 1, "password": "<secret>" }`, []string{"password"}},
		{"nested and in a list", `[{"account":{"api_key":"k","user":"ann"}}]`, `[{"account":{"api_key":"<secret>","user":"ann"}}]`, []string{"api_key"}},
		{"a number is a value too", `{"token":123456}`, `{"token":"<secret>"}`, []string{"token"}},
		{"a reference stays", `{"password":"{{secret.password}}"}`, `{"password":"{{secret.password}}"}`, nil},
		{"form text", "user=ann&password=fake-pass-123", "user=ann&password=<secret>", []string{"password"}},
		{"json that is cut off", `{"password": "fake-pass-123", "note": "to`, `{"password": "<secret>", "note": "to`, []string{"password"}},
		{"other text", "password is fake", "password is fake", nil},
		{"nothing to hide", `{"email":"a@example.com"}`, `{"email":"a@example.com"}`, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, names := importers.RedactText(tc.in, "<secret>")

			if got != tc.want || !slices.Equal(names, tc.names) {
				t.Errorf("RedactText(%q) = %q %v, want %q %v", tc.in, got, names, tc.want, tc.names)
			}
		})
	}
}
