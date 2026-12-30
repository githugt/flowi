// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func answered(headers []engine.Header, body engine.Body) *vmtest.Sending {
	return &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Header: headers, Body: body}}}
}

func TestRequestService_PinWarning_Given_a_response_with_credential_headers_Then_it_names_them_once_before_the_pin(t *testing.T) {
	// Arrange
	reqs, v, _, b := openLogin(t)
	b.NextSend = answered([]engine.Header{
		{Name: "Content-Type", Value: "application/json"},
		{Name: "Set-Cookie", Value: "sid=abc"}, {Name: "set-cookie", Value: "other=1"},
		{Name: "X-Api-Token", Value: "t-123"},
	}, engine.Body{Text: `{"ok":true}`, Size: 11})
	reqs.Send(v.Node, "")

	// Act
	got := reqs.PinWarning(v.Node)

	// Assert
	if !strings.Contains(got, "Set-Cookie, X-Api-Token") || strings.Contains(got, "Content-Type") || strings.Count(got, "Set-Cookie") != 1 || !strings.Contains(got, "committed with the collection") {
		t.Fatalf("warning %q", got)
	}
}

func TestRequestService_PinWarning_Given_a_plain_response_or_nothing_sent_Then_there_is_nothing_to_warn_about(t *testing.T) {
	// Arrange
	reqs, v, _, b := openLogin(t)
	b.NextSend = answered([]engine.Header{{Name: "Content-Type", Value: "application/json"}}, engine.Body{Text: `{"ok":true}`, Size: 11})

	// Act
	before := reqs.PinWarning(v.Node)
	reqs.Send(v.Node, "")
	after := reqs.PinWarning(v.Node)

	// Assert
	if before != "" || after != "" {
		t.Fatalf("before %q, after %q", before, after)
	}
}

func TestRequestService_PinWarning_Given_a_body_that_cannot_be_kept_as_text_or_is_big_Then_it_says_what_the_pin_will_hold(t *testing.T) {
	tests := []struct {
		name string
		body engine.Body
		want string
	}{
		{name: "binary", body: engine.Body{Size: 4096, ContentType: "application/octet-stream"}, want: "only the headers are pinned"},
		{name: "a megabyte of JSON", body: engine.Body{Text: `{"a":1}`, Size: 3 << 20}, want: "3.1 MB"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			reqs, v, _, b := openLogin(t)
			b.NextSend = answered(nil, tt.body)
			reqs.Send(v.Node, "")

			// Act
			got := reqs.PinWarning(v.Node)

			// Assert
			if !strings.Contains(got, tt.want) {
				t.Fatalf("warning %q, want it to say %q", got, tt.want)
			}
		})
	}
}

func TestRequestService_PinStoredWarning_Given_a_saved_response_with_a_credential_header_Then_it_is_named_and_a_missing_one_says_nothing(t *testing.T) {
	// Arrange
	reqs, v, _, b := openLogin(t)
	saved := engine.Record{Status: 200, Header: []engine.Header{{Name: "Authorization", Value: "Bearer x"}}, Body: engine.Body{Text: "{}", Size: 2}}

	// Act
	missing := reqs.PinStoredWarning(v.Node, "1", "last")
	b.SavedRecord = &saved
	got := reqs.PinStoredWarning(v.Node, "1", "last")

	// Assert
	if missing != "" || !strings.Contains(got, "Authorization") {
		t.Fatalf("missing %q, got %q", missing, got)
	}
}

func TestRequestService_PinStored_Given_a_saved_response_Then_it_is_pinned_under_the_name_and_a_missing_one_is_an_error(t *testing.T) {
	// Arrange
	reqs, v, _, b := openLogin(t)

	// Act
	_, missingErr := reqs.PinStored(v.Node, "1", "last", "kept")
	b.SavedRecord = &engine.Record{Status: 200}
	file, err := reqs.PinStored(v.Node, "1", "last", "kept")

	// Assert
	if missingErr == nil || err != nil || file == "" || !b.Called("PinExample kept") {
		t.Fatalf("missing: %v; pinned %q, %v", missingErr, file, err)
	}
}
