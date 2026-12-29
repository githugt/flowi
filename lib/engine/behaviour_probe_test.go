// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// behaviourFlow is a flow with one probe step over a request that sends the given URL.
func behaviourFlow(f *fixture, method, url string, params ...any) model.Flow {
	f.addRequest("things/get", model.RequestVersion{Method: method, URL: "{{env.base_url}}" + url})
	probe := flowNode("check", "probe", append([]any{"request", "things/get"}, params...)...)
	return f.addFlow("probe-things", probe)
}

func probeOutputs(t *testing.T, f *fixture, fl model.Flow) (report.Node, RunResult) {
	t.Helper()
	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))
	for _, n := range res.Report.Nodes {
		if n.ID == "check" {
			return n, res
		}
	}
	t.Fatalf("no probe step in %+v", res.Report.Nodes)
	return report.Node{}, res
}

func TestProbe_Given_a_server_that_honours_ETag_When_probed_Then_it_passes_with_a_304(t *testing.T) {
	// Before: n/a. A conditional-request check was two requests and a header copied by hand.
	f := newFixture(t)
	n, res := probeOutputs(t, f, behaviourFlow(f, "GET", "/etag", "kind", "conditional"))

	if res.Status != StatusPassed || n.Outputs["verdict"] != "pass" {
		t.Fatalf("status %s outputs %+v diags %+v", res.Status, n.Outputs, res.Diags)
	}
}

func TestProbe_Given_an_endpoint_that_ignores_If_None_Match_When_probed_Then_the_run_fails_with_the_evidence(t *testing.T) {
	f := newFixture(t)
	n, res := probeOutputs(t, f, behaviourFlow(f, "GET", "/legacy", "kind", "conditional")) // /legacy sends no ETag

	if res.Status != StatusFailed || n.Outputs["verdict"] != "fail" || len(res.Diags) == 0 || res.Diags[0].Code != "FLW-RUN-037" {
		t.Fatalf("status %s outputs %+v diags %+v", res.Status, n.Outputs, res.Diags)
	}
}

func TestProbe_Given_a_redeem_endpoint_with_one_winner_When_raced_by_six_calls_Then_it_passes_with_one_win_and_five_conflicts(t *testing.T) {
	// Before: n/a. A double-redeem race was invisible to a flow, which sends one call at a time.
	f := newFixture(t)
	n, res := probeOutputs(t, f, behaviourFlow(f, "POST", "/redeem/c1", "kind", "race", "times", int64(6)))

	st, _ := n.Outputs["statuses"].(map[string]any)
	if res.Status != StatusPassed || n.Outputs["wins"] != float64(1) && n.Outputs["wins"] != int64(1) || st["409"] == nil {
		t.Fatalf("status %s outputs %+v", res.Status, n.Outputs)
	}
}

func TestProbe_Given_an_endpoint_that_lets_every_race_call_win_When_probed_Then_the_run_fails(t *testing.T) {
	f := newFixture(t)
	_, res := probeOutputs(t, f, behaviourFlow(f, "POST", "/echo/x", "kind", "race", "times", int64(4)))

	if res.Status != StatusFailed {
		t.Fatalf("status %s diags %+v", res.Status, res.Diags)
	}
}

func TestProbe_Given_a_server_that_limits_and_says_to_retry_at_once_When_probed_Then_it_finds_the_limit_waits_and_passes(t *testing.T) {
	// Before: n/a. A rate-limit check was a loop, a stop condition and a delay written by hand.
	f := newFixture(t)
	n, res := probeOutputs(t, f, behaviourFlow(f, "GET", "/throttled", "kind", "rate_limit", "max_calls", int64(10)))

	if res.Status != StatusPassed || n.Outputs["verdict"] != "pass" || (n.Outputs["limited_after"] != float64(3) && n.Outputs["limited_after"] != int64(3)) {
		t.Fatalf("status %s outputs %+v", res.Status, n.Outputs)
	}
}

func TestProbe_Given_an_idempotent_endpoint_When_sent_twice_Then_it_passes_and_a_non_idempotent_one_fails(t *testing.T) {
	f := newFixture(t)
	same, resSame := probeOutputs(t, f, behaviourFlow(f, "GET", "/paged?limit=2", "kind", "idempotent"))
	f2 := newFixture(t)
	_, resDifferent := probeOutputs(t, f2, behaviourFlow(f2, "GET", "/throttled", "kind", "idempotent")) // its n counts calls

	if resSame.Status != StatusPassed || same.Outputs["verdict"] != "pass" {
		t.Errorf("same: status %s outputs %+v", resSame.Status, same.Outputs)
	}
	if resDifferent.Status != StatusFailed {
		t.Errorf("different: status %s diags %+v", resDifferent.Status, resDifferent.Diags)
	}
}
