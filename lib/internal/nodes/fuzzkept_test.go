// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func brokenFuzzState(answer any) (*State, *fakeRuntime) {
	s, _, rt := flowState()
	rt.fuzz = FuzzSubject{Body: map[string]any{"email": "a@x.test", "password": "pw", "age": json.Number("3")}}
	rt.requestOut = Outcome{Outputs: map[string]any{"status": 500, "body": answer}, Status: StatusPassed}
	return s, rt
}

func TestFuzz_Given_a_failing_case_Then_what_was_sent_and_answered_is_kept(t *testing.T) {
	// Before: a failure was a name, a status and a reason, with nothing to show what broke the server.
	s, _ := brokenFuzzState(map[string]any{"error": "nil pointer", "token": "fake-token"})

	out := runOutcome(t, fuzzNode(model.Field{Key: "count", Value: int64(1)}), s)

	failures, _ := out.Outputs["failures"].([]any)
	if len(failures) != 1 {
		t.Fatalf("failures %v", failures)
	}
	f, _ := failures[0].(map[string]any)
	body, _ := f["body"].(string)
	answer, _ := f["response"].(string)
	if !strings.HasPrefix(body, "{") || !strings.Contains(answer, "nil pointer") {
		t.Fatalf("body %q, response %q", body, answer)
	}
	if strings.Contains(answer, "fake-token") || strings.Contains(body, `"pw"`) {
		t.Fatalf("a credential-named field was kept: body %q, response %q", body, answer)
	}
}

func TestFuzz_Given_a_long_answer_Then_it_is_kept_cut_short(t *testing.T) {
	s, _ := brokenFuzzState(strings.Repeat("x", 3*maxKeptBytes))

	out := runOutcome(t, fuzzNode(model.Field{Key: "count", Value: int64(1)}), s)

	f, _ := out.Outputs["failures"].([]any)[0].(map[string]any)
	if got, _ := f["response"].(string); len(got) > maxKeptBytes+len("… (cut)") || !strings.HasSuffix(got, "(cut)") {
		t.Fatalf("kept %d bytes", len(got))
	}
}

func TestFuzz_Given_a_case_name_Then_only_that_bad_body_is_sent(t *testing.T) {
	// Before: trying one failure again meant sending the whole set.
	s, rt := brokenFuzzState("boom")
	first := runOutcome(t, fuzzNode(model.Field{Key: "count", Value: int64(5)}), s)
	want, _ := first.Outputs["failures"].([]any)[3].(map[string]any)
	rt.requests = nil

	out := runOutcome(t, fuzzNode(model.Field{Key: "case", Value: want["case"]}), s)

	failures, _ := out.Outputs["failures"].([]any)
	if len(rt.requests) != 1 || out.Outputs["cases"] != 1 || len(failures) != 1 {
		t.Fatalf("sent %d, outputs %v", len(rt.requests), out.Outputs)
	}
	if got, _ := failures[0].(map[string]any); got["case"] != want["case"] || got["body"] != want["body"] {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFuzz_Given_a_case_that_is_no_longer_planned_Then_it_says_so_and_sends_nothing(t *testing.T) {
	s, rt := brokenFuzzState("boom")

	out := runOutcome(t, fuzzNode(model.Field{Key: "case", Value: "gone: null"}), s)

	if out.Status != StatusError || len(rt.requests) != 0 || !strings.Contains(fmt.Sprint(out.Diags[0]), "no bad body named") {
		t.Fatalf("outcome %+v", out)
	}
}
