// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

func TestReportReplay_Given_a_message_not_valid_for_the_destination_When_reported_Then_it_is_listed_with_why_and_the_exit_is_a_failure(t *testing.T) {
	// Before: a message the destination could not take was not told apart, so it was sent and the destination rejected it.
	var out bytes.Buffer

	err := reportReplay(&out, flowi.Replay{Sent: 1, Invalid: []flowi.ReplayFailure{{Seq: 2, Reason: "not valid JSON, which this destination sends"}}}, true)

	var exit *ExitError
	if !errors.As(err, &exit) || exit.Code != ExitFailed {
		t.Fatalf("err %v", err)
	}
	if !strings.Contains(out.String(), "Would send 1 messages.") || !strings.Contains(out.String(), "Message 2 not sent, not valid for the destination: not valid JSON") {
		t.Fatalf("output:\n%s", out.String())
	}
}

func TestReportReplay_Given_headers_left_out_When_reported_Then_they_are_named(t *testing.T) {
	// Before: n/a. Forward copied no headers.
	var out bytes.Buffer

	err := reportReplay(&out, flowi.Replay{Sent: 1, LeftOut: []string{"Authorization"}}, false)

	if err != nil || !strings.Contains(out.String(), "Headers not copied, they are named like a credential: Authorization") {
		t.Fatalf("err %v, output:\n%s", err, out.String())
	}
}
