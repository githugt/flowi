// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/importers/har"
)

// Before: a HAR could only be imported; its order, times and statuses could not be read.

const harSample = `{"log":{"entries":[
 {"startedDateTime":"2027-01-02T09:00:00.000Z","time":1000,"request":{"method":"GET","url":"https://shop.example.com/api/orders"},"response":{"status":200,"content":{"mimeType":"application/json","text":"[{\"id\":\"A-1041\"}]"}}},
 {"startedDateTime":"2027-01-02T09:00:01.000Z","time":2000,"timings":{"send":1,"wait":1900,"receive":99},"request":{"method":"POST","url":"https://shop.example.com/api/refund"},"response":{"status":500,"content":{"mimeType":"application/json","text":"{\"error\":\"down\"}"}}},
 {"startedDateTime":"2027-01-02T09:00:04.000Z","time":0,"request":{"method":"POST","url":"https://shop.example.com/api/refund"},"response":{"status":409,"content":{}}}
]}}`

func TestHARFile_Given_a_file_When_viewed_Then_calls_are_placed_in_time_and_counted(t *testing.T) {
	// Arrange
	f, err := OpenHAR("checkout.har", []byte(harSample))
	if err != nil {
		t.Fatal(err)
	}

	// Act
	v := f.View("all", "")

	// Assert
	if v.Summary != "checkout.har · 3 calls · 4.0 s · 1 failed" {
		t.Errorf("summary = %q", v.Summary)
	}
	if len(v.Rows) != 3 || v.Rows[1].Left != 25 || v.Rows[1].Width != 50 || !v.Rows[1].Failed || v.Rows[2].Failed || !v.Rows[2].Error {
		t.Errorf("rows = %+v", v.Rows)
	}
}

func TestHARFile_Given_a_filter_or_a_search_When_viewed_Then_only_matching_calls_are_listed(t *testing.T) {
	// Arrange
	f, _ := OpenHAR("checkout.har", []byte(harSample))
	tests := []struct {
		filter, query string
		want          int
	}{{"errors", "", 2}, {"slow", "", 2}, {"api", "", 3}, {"all", "a-1041", 1}, {"errors", "a-1041", 0}}

	for _, tt := range tests {
		// Act
		got := len(f.View(tt.filter, tt.query).Rows)

		// Assert
		if got != tt.want {
			t.Errorf("%s %q: %d rows, want %d", tt.filter, tt.query, got, tt.want)
		}
	}
}

func TestHARFile_Given_a_failed_call_When_picked_Then_the_wait_and_the_next_answer_are_said(t *testing.T) {
	// Arrange
	f, _ := OpenHAR("checkout.har", []byte(harSample))
	f.SetAgain([]har.ReplayResult{{Index: 1, Error: "could not connect"}})

	// Act
	d, ok := f.Detail(1)

	// Assert
	if !ok || d.Note != "Waited 1.9 s for the first byte. The same call 1.0 s later answered 409 Conflict." {
		t.Errorf("note = %q", d.Note)
	}
	if !strings.Contains(d.ResponseBody, `{ "error": "down" }`) || d.Again != "could not connect" || len(d.Timing) != 3 {
		t.Errorf("detail = %+v", d)
	}
	if got := f.View("all", "").Again; got != "Sent 1 again: 0 answered as recorded, 1 differently" {
		t.Errorf("again = %q", got)
	}
	if plan := f.Plan(false); plan.Send != 1 || plan.Writes != 2 {
		t.Errorf("plan = %+v", plan)
	}
	if _, ok := f.Detail(9); ok {
		t.Error("a call that is not there was shown")
	}
}

func TestOpenHAR_Given_a_file_that_is_no_HAR_When_opened_Then_it_says_so(t *testing.T) {
	// Act
	_, err := OpenHAR("notes.txt", []byte(`{"a":1}`))

	// Assert
	if err == nil {
		t.Error("opened")
	}
}
