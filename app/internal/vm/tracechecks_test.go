// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: `trace:` entries could only be written in the YAML file; the app had no editor for them.
func TestTraceChecksOf_Given_rows_When_converted_Then_every_condition_reaches_the_check_and_back(t *testing.T) {
	rows := []vm.TraceRow{
		{Span: "POST /orders", Count: "1", MaxDuration: "300ms", Attributes: []vm.TraceAttr{{Name: "http.status_code", Value: "201"}, {}}},
		{Span: "cache.*", Exists: "no"},
		{NoErrors: true},
	}

	checks, problems := vm.TraceChecksOf(rows)

	if len(checks) != 3 || *checks[0].Count != 1 || len(checks[0].Attributes) != 1 || *checks[1].Exists || !checks[2].NoErrors {
		t.Fatalf("checks = %+v", checks)
	}
	for i, p := range problems {
		if p != "" {
			t.Fatalf("row %d problem = %q", i, p)
		}
	}
	back := vm.TraceRowsOf(checks)
	if back[0].Count != "1" || back[1].Exists != "no" || back[0].Attributes[0].Name != "http.status_code" {
		t.Fatalf("back = %+v", back)
	}
}

func TestTraceChecksOf_Given_contradictions_When_converted_Then_the_row_says_what_is_wrong(t *testing.T) {
	rows := []vm.TraceRow{{Span: "x", Exists: "no", MaxDuration: "1s"}, {Span: "y", Count: "many"}, {Span: "z", MaxDuration: "soon"}}

	_, problems := vm.TraceChecksOf(rows)

	for i, p := range problems {
		if p == "" {
			t.Fatalf("row %d has no problem", i)
		}
	}
}

func TestTraceSetupNote_Given_no_trace_url_When_asked_Then_it_points_to_Settings(t *testing.T) {
	b := &vmtest.Backend{}
	if note := vm.TraceSetupNote(b); note == "" {
		t.Fatal("want a note")
	}

	b.Values = map[string]any{"trace.url": "http://localhost:3200"}

	if note := vm.TraceSetupNote(b); note != "" {
		t.Fatalf("note = %q", note)
	}
}

func TestIsTraceCheckLine_Given_lines_When_asked_Then_only_trace_lines_match(t *testing.T) {
	if !vm.IsTraceCheckLine(`trace: span "a" duration <= 1s`) || vm.IsTraceCheckLine("status == 200") {
		t.Fatal("wrong")
	}
}
