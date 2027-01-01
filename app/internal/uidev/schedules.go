// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"fmt"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Schedule names of the fixture, for the tests and for anyone looking for what Home and Schedules report.
const (
	ScheduleNightlySoak = "nightly-soak" // its last run failed: Home's "Needs you" leads with it
	ScheduleMorningSoak = "morning-soak" // its last run passed, in another environment than the failed one
	ScheduleCheckout    = "checkout-smoke"
	SchedulePayments    = "payments-sweep" // its environment lacks the value of a secret
	ScheduleSignInCheck = "sign-in-check"  // runs a notebook, whose last run failed
)

// madeUpSchedules gives the fixture four schedules in four states, so Home's "Needs you" and the Schedules rows have
// something to say: a failed run, a passing one, a schedule that never ran in its environment, and one whose
// environment lacks a secret. Nothing is saved.
func madeUpSchedules(b *vmtest.Backend) {
	b.ScheduleList = []model.Schedule{
		{Name: ScheduleNightlySoak, Flow: "soak", Collection: "Demo shop", Cron: "0 3 * * *", Env: "staging", OnFailure: "team-chat"},
		{Name: ScheduleMorningSoak, Flow: "soak", Collection: "Demo shop", Cron: "0 8 * * *", Env: "local"},
		{Name: ScheduleCheckout, Flow: "checkout", Collection: "Demo shop", Cron: "@hourly", Env: "local"},
		{Name: SchedulePayments, Flow: "checkout", Collection: "Demo shop", Cron: "0 6 * * 1", Env: "payments-staging"},
		{Name: ScheduleSignInCheck, Notebook: "sign-in", Collection: "Demo shop", Cron: "0 9 * * *", Env: "local", OnFailure: "team-chat"},
	}
	// A schedule of a notebook: its runs are recorded apart from the flows', with what did not pass.
	b.NotebookRunList = map[string][]flowi.RunSummary{"sign-in": {
		{ID: "NB3", Status: "failed", Note: "block 2: 401 Unauthorized", Trigger: "schedule:" + ScheduleSignInCheck, Env: "local", Started: time.Now().Add(-13 * time.Hour), Duration: 2 * time.Second},
		{ID: "NB2", Status: "passed", Trigger: "schedule:" + ScheduleSignInCheck, Env: "local", Started: time.Now().Add(-37 * time.Hour), Duration: time.Second},
	}}
	// Three callers of the HTTP trigger: one in use, one turned off that still calls, and a limited one that never has.
	b.TriggerTokenList = []flowi.TriggerTokenInfo{
		{Name: "ci"},
		{Name: "deploy-hook", Disabled: true},
		{Name: "monitoring-probe-eu-west-1", Flows: []string{"smoke/*", "health"}, Envs: []string{"staging"}, Expires: time.Now().Add(30 * 24 * time.Hour)},
	}
	called := func(token string, ago time.Duration, flow, notebook, refused string) flowi.TriggerCall {
		if flow != "" {
			flow = "F-" + flow // callers name a flow by its id
		}
		return flowi.TriggerCall{At: time.Now().Add(-ago), Token: token, Flow: flow, Notebook: notebook, Refused: refused}
	}
	b.TriggerCallList = []flowi.TriggerCall{
		called("ci", 4*time.Minute, "checkout", "", ""),
		called("deploy-hook", 41*time.Minute, "checkout", "", "this token is disabled"),
		called("ci", 2*time.Hour, "", "first-login", ""),
		called("ci", 26*time.Hour, "soak", "", ""),
		called("deploy-hook", 72*time.Hour, "soak", "", ""),
	}
	// What the soak runs recorded, so "Open the run" has a run to open: it read a 503 at the first request, where the run
	// before it had a 200.
	for id, status := range map[string]string{"SOAK3": "failed", "SOAK-L": "passed", "SOAK2": "passed", "SOAK1": "passed"} {
		code := 200
		if status == "failed" {
			code = 503
		}
		b.RunStepList[id] = flowi.RunSteps{ID: id, Status: status, Steps: []flowi.RunStep{{ID: "step001", Status: status, Instances: 1, Code: code, Start: 0, End: 300 * time.Millisecond}}}
		b.RunDetails[id] = flowi.RunDetail{ID: id, Steps: map[string]flowi.RunStepDetail{"step001": {Status: status, Sent: "GET https://staging.shop.example/health", Outputs: map[string]any{"status": code}}}}
	}
	// The checkout-smoke runs recorded the checkout steps like the saved runs of the flow do, so the Runs tab's Inspect on
	// one of them opens the run inspector instead of failing with "no run". The one without an ending reads as passed.
	ms := time.Millisecond
	for id, status := range map[string]string{"CK4": "passed", "CK3": "passed", "CK2": "passed", "CK1": "failed"} {
		pay := 200
		if status == "failed" {
			pay = 500
		}
		b.RunStepList[id] = flowi.RunSteps{ID: id, Status: status, Steps: []flowi.RunStep{
			{ID: "login", Status: "passed", Instances: 1, Code: 200, Start: 0, End: 220 * ms},
			{ID: "create", Status: "passed", Instances: 1, Code: 201, Start: 230 * ms, End: 610 * ms},
			{ID: "wait", Status: "passed", Instances: 1, Start: 620 * ms, End: 1620 * ms},
			{ID: FailingStep, Status: status, Instances: 1, Code: pay, Start: 1630 * ms, End: 1900 * ms},
		}}
		b.RunDetails[id] = madeUpRunDetail(id, status)
	}
}

// soakRuns are the runs of the soak flow, newest first and counted from now so the rows read "9 hours ago": the nightly
// schedule failed, an earlier night passed, and the morning schedule passed in the local environment.
func soakRuns(now time.Time) []flowi.RunSummary {
	run := func(id, status, trigger, env string, ago, took time.Duration) flowi.RunSummary {
		return flowi.RunSummary{ID: id, Status: status, Trigger: trigger, Env: env, Started: now.Add(-ago), Duration: took}
	}
	return []flowi.RunSummary{
		run("SOAK3", "failed", "schedule:"+ScheduleNightlySoak, "staging", 9*time.Hour, 6*time.Minute+12*time.Second),
		run("SOAK-L", "passed", "schedule:"+ScheduleMorningSoak, "local", 2*time.Hour, 5*time.Minute+48*time.Second),
		run("SOAK2", "passed", "schedule:"+ScheduleNightlySoak, "staging", 33*time.Hour, 5*time.Minute+40*time.Second),
		run("SOAK1", "passed", "schedule:"+ScheduleNightlySoak, "staging", 57*time.Hour, 5*time.Minute+31*time.Second),
	}
}

// checkoutRuns are what the checkout-smoke schedule left in the local environment: it passed for three nights and the
// newest run has no ending in its report (the app was closed while it ran), which Home says honestly as "did not finish".
func checkoutRuns(now time.Time) []flowi.RunSummary {
	run := func(id, status string, ago time.Duration) flowi.RunSummary {
		s := flowi.RunSummary{ID: id, Status: status, Trigger: "schedule:" + ScheduleCheckout, Env: "local", Started: now.Add(-ago), Duration: 4 * time.Second}
		for _, step := range []string{"login", "create", "wait", FailingStep, "done"} {
			ended := "passed"
			if status == "failed" && step == FailingStep {
				ended = "failed"
			} else if status == "failed" && step == "done" {
				ended = "skipped"
			}
			s.Nodes = append(s.Nodes, flowi.RunNodeSummary{ID: step, Status: ended})
		}
		return s
	}
	return []flowi.RunSummary{run("CK4", "", 11*time.Hour), run("CK3", "passed", 35*time.Hour), run("CK2", "passed", 59*time.Hour), run("CK1", "failed", 83*time.Hour)}
}

// soakHistory pads the soak flow's runs with the nights before them, so the strip of the row has its fourteen: mostly
// green, with a failed night and one that was cut off.
func soakHistory(now time.Time) []flowi.RunSummary {
	var out []flowi.RunSummary
	for i := 0; i < 12; i++ {
		status := "passed"
		switch i {
		case 4:
			status = "failed"
		case 7:
			status = ""
		}
		out = append(out, flowi.RunSummary{ID: fmt.Sprintf("SOAK-H%02d", i), Status: status, Trigger: "schedule:" + ScheduleNightlySoak, Env: "staging", Started: now.Add(-time.Duration(81+24*i) * time.Hour), Duration: 5 * time.Minute})
	}
	return out
}

// FlowRuns answers the soak and checkout flows with their own runs; the fake gives every flow the same list.
func (b *Backend) FlowRuns(t flowi.FlowTarget, limit int) []flowi.RunSummary {
	switch t.Flow {
	case FlowSoak:
		now := time.Now()
		return append(soakRuns(now), soakHistory(now)...)
	case FlowCheckout:
		return append(checkoutRuns(time.Now()), b.Backend.FlowRuns(t, limit)...)
	}
	return b.Backend.FlowRuns(t, limit)
}

// PreflightFlow says the payments environment has no value for its api_key secret, and that the others lack nothing: the
// fake answers every flow and environment alike, and a run in staging would then ask before it started.
func (b *Backend) PreflightFlow(t flowi.FlowTarget, env string, draft *model.Flow) ([]flowi.Need, error) {
	if env == "payments-staging" {
		return []flowi.Need{{Kind: flowi.NeedSecretValue, Name: "api_key"}}, nil
	}
	return b.Backend.PreflightFlow(t, env, draft)
}
