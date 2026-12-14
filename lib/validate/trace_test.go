// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func TestTrace_should_report_entries_that_contradict_themselves_or_have_no_trace_to_read(t *testing.T) {
	no, two, zero := false, 2, 0
	http := func(checks ...model.TraceCheck) model.RequestVersion {
		return model.RequestVersion{Method: "GET", URL: "https://example.test", Trace: checks}
	}
	tests := []struct {
		name string
		v    model.RequestVersion
		want bool
	}{
		{name: "a_span_that_exists", v: http(model.TraceCheck{Span: "POST /orders"})},
		{name: "every_condition", v: http(model.TraceCheck{Span: "db.*", Count: &two, MaxDuration: "50ms", NoErrors: true, Attributes: []model.KeyValue{{Key: "db.system", Value: "postgresql"}}})},
		{name: "no_errors_alone", v: http(model.TraceCheck{NoErrors: true})},
		{name: "absent", v: http(model.TraceCheck{Span: "cache.get", Exists: &no})},
		{name: "nothing_to_say_without_a_span", v: http(model.TraceCheck{MaxDuration: "1s"}), want: true},
		{name: "a_bad_duration", v: http(model.TraceCheck{Span: "x", MaxDuration: "soon"}), want: true},
		{name: "absent_and_present", v: http(model.TraceCheck{Span: "x", Exists: &no, Count: &two}), want: true},
		{name: "absent_with_a_duration", v: http(model.TraceCheck{Span: "x", Count: &zero, MaxDuration: "1s"}), want: true},
		{name: "a_message_request", v: model.RequestVersion{Async: &model.Async{Protocol: "mqtt", Server: "mqtt://x", Channel: "c", Send: &model.AsyncSend{}}, Trace: []model.TraceCheck{{Span: "x"}}}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			c := f.collection("c")
			tt.v.Label = "1"
			c.Requests = append(c.Requests, model.Request{Meta: model.Meta{ID: "01JA00000000000000000000E2", Name: "r"}, Path: "r", Versions: []model.RequestVersion{tt.v}})

			got := Validate(Target{Collections: []model.Collection{c}})

			var found []diag.Diagnostic
			for _, d := range got {
				if d.Code == diag.CodeTraceInvalid {
					found = append(found, d)
				}
			}
			if tt.want != (len(found) == 1) {
				t.Fatalf("want a problem: %v, got %+v", tt.want, found)
			}
			if tt.want && found[0].Path != "$.versions.1.trace[0]" {
				t.Fatalf("path %s", found[0].Path)
			}
		})
	}
}
