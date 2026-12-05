// SPDX-License-Identifier: Apache-2.0

package bugreport_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/bugreport"
	"github.com/githugt/flowi/lib/report"
	"github.com/githugt/flowi/lib/vault"
)

func sampleRun() bugreport.RunInput {
	return bugreport.RunInput{
		Flow: "checkout", RunID: "01X", Env: "staging", Status: "failed",
		Failure:    "pay failed: check status == 200 (was 402)",
		First:      "The first difference from the last green run is in create: it asked for something else.",
		FirstLines: []string{"- POST https://x.test/orders", "+ POST https://x.test/orders?coupon=none"},
		Steps: []bugreport.RunStep{
			{ID: "login", Status: "passed"},
			{ID: "pay", Status: "failed", Detailed: true, Sent: "POST https://x.test/pay?api_key=abc123",
				Request: &report.SentRequest{
					Headers: []report.Header{{Name: "Authorization", Value: "Bearer typed-in"}, {Name: "X-Trace", Value: "Bearer " + vault.Mask}, {Name: "Accept", Value: "*/*"}},
					Body:    `{"amount": 5, "password": "hunter2"}`},
				Outputs: map[string]any{"status": 402, "time": 12, "body": map[string]any{"error": "card_declined", "access_token": "tok-9"}},
				Checks:  []report.Check{{Line: "status == 200", Verdict: "failed", Note: "was 402"}}, Problems: []string{"pay: the server answered 402"}},
		},
	}
}

func TestBuildRun_should_list_the_steps_detail_the_failing_one_and_mask_credentials(t *testing.T) {
	// Arrange
	in := sampleRun()

	// Act
	rep := bugreport.BuildRun(in, bugreport.Options{})

	// Assert
	for _, leaked := range []string{"abc123", "typed-in", "hunter2", "tok-9", vault.Mask} {
		if strings.Contains(rep.Markdown, leaked) {
			t.Errorf("%q leaked:\n%s", leaked, rep.Markdown)
		}
	}
	for _, kept := range []string{"### checkout run 01X: failed", "- login: passed", "#### pay (failed)", "api_key=(redacted)", "Accept: */*", `"amount": 5`, `"error": "card_declined"`, "check status == 200: failed (was 402)", "+ POST https://x.test/orders?coupon=none", "Bearer <secret>"} {
		if !strings.Contains(rep.Markdown, kept) {
			t.Errorf("missing %q:\n%s", kept, rep.Markdown)
		}
	}
	if strings.Contains(rep.Markdown, `"time"`) {
		t.Error("the time a step took is not part of what it received")
	}
	if len(rep.Masked) == 0 {
		t.Error("it did not list what it masked")
	}
}

func TestBuildBundle_should_hold_the_steps_and_diffs_as_json_without_any_credential(t *testing.T) {
	// Arrange
	in := sampleRun()
	in.Baseline = "last green run 14:03"
	in.Vars = map[string]any{"order_id": "o-3", "api_token": "tok-777", "profile": map[string]any{"password": "pw1", "name": "ann"}}
	in.Steps[1].Changed = true
	in.Steps[1].ReceivedDiff = []string{
		`  {`,
		`-   "access_token": "tok-old",`,
		`+   "access_token": "tok-9",`,
		`  "session": {`,
		`+   "id": "s-1"`,
		`  },`,
		`+   "error": "card_declined"`,
		`  }`,
	}
	in.Steps[1].SentDiff = []string{"- POST https://x.test/pay?api_key=old", "+ POST https://x.test/pay?api_key=abc123", "  Authorization: Bearer typed-in"}

	// Act
	data, masked, err := bugreport.BuildBundle(in)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, leaked := range []string{"tok-777", "pw1", "tok-9", "tok-old", "s-1", "abc123", "api_key=old", "typed-in", "hunter2", vault.Mask} {
		if strings.Contains(text, leaked) {
			t.Errorf("%q leaked:\n%s", leaked, text)
		}
	}
	for _, kept := range []string{`"format": "flowi-run-bundle/1"`, `"differs_from_baseline": true`, `"order_id": "o-3"`, `"name": "ann"`, "card_declined", `"compared_with": "last green run 14:03"`} {
		if !strings.Contains(text, kept) {
			t.Errorf("missing %q:\n%s", kept, text)
		}
	}
	if len(masked) == 0 {
		t.Error("it did not list what it masked")
	}
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) != nil {
		t.Error("the bundle is not valid JSON")
	}
}
