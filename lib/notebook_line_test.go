// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

// Before: a query or a message read "0 SQL in 4ms", as if it had answered with a status of 0.
func TestRequestLine_Given_a_request_with_no_status_code_Then_none_is_shown(t *testing.T) {
	for want, rec := range map[string]engine.Record{
		"SQL in 4ms":      {Request: engine.SentRequest{Method: "SQL"}},
		"200 POST in 4ms": {Status: 200, Request: engine.SentRequest{Method: "POST"}},
	} {
		if got := requestLine(rec, 4*time.Millisecond); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
