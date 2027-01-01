// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// A request that takes longer than its timeout setting is an error that says how long it waited, not a hang and not a
// generic "request failed".
func TestSend_Given_the_server_answers_slower_than_the_timeout_setting_Then_FLW_HTTP_002_names_the_timeout_and_no_response_is_kept(t *testing.T) {
	// Arrange
	f := newFixture(t)
	v := get("/slow")
	v.Settings = model.Settings{"timeout": "50ms"}
	r := f.addRequest("slow", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusError || !hasCode(res.Diags, diag.CodeHTTPTimeout) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
	if got := res.Diags.Err().Error(); !strings.Contains(got, "50ms") {
		t.Errorf("the message does not say how long it waited: %s", got)
	}
	if res.Record != nil && res.Record.Status != 0 {
		t.Errorf("a status %d was recorded for a call that never answered", res.Record.Status)
	}
}

func TestSend_Given_a_url_the_template_leaves_empty_or_that_is_not_http_Then_it_fails_before_any_connection_is_made(t *testing.T) {
	tests := []struct {
		name string
		url  string
	}{
		{name: "an empty address", url: ""},
		{name: "no scheme or host", url: "/just/a/path"},
		{name: "a scheme that is not http", url: "ftp://example.test/file"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			f := newFixture(t)
			r := f.addRequest("x", model.RequestVersion{Method: "GET", URL: tt.url})

			// Act
			res, _ := f.send(f.input(r))

			// Assert
			if res.Status == StatusPassed || f.hits.Load() != 0 || res.Diags.Err() == nil {
				t.Fatalf("status %s hits %d diags %v", res.Status, f.hits.Load(), res.Diags)
			}
		})
	}
}
