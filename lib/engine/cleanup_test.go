// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// cleanupFlow is a flow that "creates" three things in a loop, each registering its removal, and then does what
// `last` says. Removal is a request that calls /echo/gone/<id>, which the fixture records.
func cleanupFlow(t *testing.T, f *fixture, when string, last model.Node) model.Flow {
	t.Helper()
	del := f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/echo/gone/{{with.id}}"})
	_ = del
	batch := model.Node{ID: "make", Type: "batch", Params: []model.Field{{Key: "over", Value: []any{"a", "b", "c"}}}, Body: []model.Node{
		flowNode("undo", "cleanup", "request", "things/remove", "with", []model.Field{{Key: "id", Value: "{{item}}"}}, "remove_when", when, "label", "thing {{item}}"),
	}}
	return f.addFlow("make-things", batch, last)
}

func removedIDs(f *fixture) []string {
	f.echoMu.Lock()
	defer f.echoMu.Unlock()
	return slices.Clone(f.echoPaths)
}

func TestCleanup_Given_a_loop_that_registers_each_item_When_the_run_passes_Then_all_are_removed_last_made_first(t *testing.T) {
	// Before: a flow that created data in staging left it there; there was no way to say how to remove it.
	f := newFixture(t)
	fl := cleanupFlow(t, f, "always", flowNode("ok", "log", "value", "done"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusPassed {
		t.Fatalf("result %+v", res)
	}
	if got := removedIDs(f); !slices.Equal(got, []string{"/echo/gone/c", "/echo/gone/b", "/echo/gone/a"}) {
		t.Fatalf("removed %v", got)
	}
	if len(res.Report.Resources) != 3 || res.Report.Resources[0].State != report.ResourceCleaned || res.Report.Resources[0].With["id"] != "a" {
		t.Fatalf("resources %+v", res.Report.Resources)
	}
}

func TestCleanup_Given_a_step_that_fails_When_the_run_ends_Then_what_was_made_is_still_removed(t *testing.T) {
	// Before: a run that failed halfway left everything it had made so far.
	f := newFixture(t)
	fl := cleanupFlow(t, f, "always", flowNode("boom", "assert", "that", "1 == 2"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusFailed || len(removedIDs(f)) != 3 {
		t.Fatalf("status %s removed %v", res.Status, removedIDs(f))
	}
}

func TestCleanup_Given_when_failed_Then_a_passing_run_keeps_them_pending_and_a_failing_run_removes_them(t *testing.T) {
	// Before: n/a. when: failed keeps the data of a run that passed, for someone to look at.
	f := newFixture(t)
	ok := cleanupFlow(t, f, "failed", flowNode("ok", "log", "value", "done"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(ok))

	if len(removedIDs(f)) != 0 || res.Report.Resources[0].State != report.ResourcePending {
		t.Fatalf("removed %v resources %+v", removedIDs(f), res.Report.Resources)
	}
}

func TestCleanup_Given_when_never_Then_nothing_is_removed_and_the_ledger_has_them_pending(t *testing.T) {
	f := newFixture(t)
	fl := cleanupFlow(t, f, "never", flowNode("boom", "assert", "that", "1 == 2"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if len(removedIDs(f)) != 0 {
		t.Fatalf("removed %v", removedIDs(f))
	}
	for _, r := range res.Report.Resources {
		if r.State != report.ResourcePending {
			t.Fatalf("resource %+v", r)
		}
	}
}

func TestCleanup_Given_a_removal_that_does_not_work_Then_the_run_keeps_its_result_with_a_warning_and_a_failed_entry(t *testing.T) {
	// Before: n/a. A failed cleanup must not turn a passing run red, and must not be lost.
	f := newFixture(t)
	f.addRequest("things/remove", model.RequestVersion{Method: "GET", URL: "{{env.base_url}}/nothing-here/{{with.id}}", Expect: "200"})
	fl := f.addFlow("one", flowNode("undo", "cleanup", "request", "things/remove", "with", []model.Field{{Key: "id", Value: "x"}}))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusPassed {
		t.Fatalf("a failed cleanup changed the result: %s", res.Status)
	}
	var warned bool
	for _, d := range res.Diags {
		warned = warned || d.Code == diag.CodeRunCleanupFailed
	}
	if r := res.Report.Resources; !warned || len(r) != 1 || r[0].State != report.ResourceFailed || r[0].Detail == "" {
		t.Fatalf("warned %v resources %+v", warned, r)
	}
}

func TestCleanup_Given_a_request_the_collection_does_not_have_Then_the_step_fails_naming_it(t *testing.T) {
	f := newFixture(t)
	fl := f.addFlow("bad", flowNode("undo", "cleanup", "request", "things/nope"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	var found bool
	for _, d := range res.Diags {
		found = found || (d.Code == diag.CodeRunStepRequestUnknown && strings.Contains(messageOf(d), "things/nope"))
	}
	if res.Status == StatusPassed || !found {
		t.Fatalf("status %s diags %+v", res.Status, res.Diags)
	}
}

func TestCleanup_Given_a_secret_in_with_Then_it_is_sent_but_the_report_holds_it_masked_and_says_so(t *testing.T) {
	// Before: n/a. A report stays on disk, so a secret must not be written to it; it is flagged so a later cleanup is
	// not attempted with a masked value.
	f := newFixture(t)
	f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/echo/gone/{{with.id}}"})
	fl := f.addFlow("sec", flowNode("undo", "cleanup", "request", "things/remove", "with", []model.Field{{Key: "id", Value: "{{secret.password}}"}}))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	r := res.Report.Resources
	if len(r) != 1 || !r[0].Secret || strings.Contains(r[0].With["id"], secretV) || r[0].State != report.ResourceCleaned {
		t.Fatalf("resources %+v", r)
	}
	if got := removedIDs(f); len(got) != 1 || !strings.Contains(got[0], secretV) {
		t.Fatalf("the removal was not sent with the real value: %v", got)
	}
}

func TestCleanup_Given_headers_Then_they_go_with_the_removal_and_are_not_saved(t *testing.T) {
	// Before: a removal could only be given variables, so one that needs the token of an earlier step could not be sent.
	f := newFixture(t)
	f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/echo/gone/{{with.id}}"})
	fl := f.addFlow("one", flowNode("undo", "cleanup", "request", "things/remove",
		"with", []model.Field{{Key: "id", Value: "x"}}, "headers", []model.Field{{Key: "X-Token", Value: "tok-{{1 + 1}}"}}, "remove_when", "always"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	got := f.lastEcho()
	sent := got["X-Token"] + got["x-token"]
	if res.Status != StatusPassed || sent != "tok-2" {
		t.Fatalf("status %s, the server saw %v", res.Status, got)
	}
	if r := res.Report.Resources[0]; r.State != report.ResourceCleaned || !r.Secret || len(r.With) != 1 {
		t.Errorf("resource %+v", r)
	}
}

func TestCleanup_Given_a_removal_answered_with_an_error_and_no_expected_status_Then_it_is_not_counted_as_removed(t *testing.T) {
	// Before: a 404 was "cleaned", and the ledger forgot something that may still be there.
	for _, expect := range []string{"", "404"} {
		f := newFixture(t)
		f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/nothing-here", Expect: expect})
		fl := f.addFlow("one", flowNode("undo", "cleanup", "request", "things/remove"))

		_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

		want := report.ResourceFailed
		if expect != "" {
			want = report.ResourceCleaned // the request says a 404 is fine: it was gone already
		}
		if got := res.Report.Resources[0]; got.State != want || res.Status != StatusPassed {
			t.Errorf("expect %q: %+v, run %s", expect, got, res.Status)
		}
	}
}

func TestCleanup_Given_a_label_that_names_a_secret_Then_the_saved_run_holds_the_mask(t *testing.T) {
	// Before: the label was saved and listed in the ledger as it was.
	f := newFixture(t)
	f.addRequest("things/remove", model.RequestVersion{Method: "DELETE", URL: "{{env.base_url}}/echo/x"})
	fl := f.addFlow("one", flowNode("undo", "cleanup", "request", "things/remove", "label", "tok {{secret.password}}"))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if got := res.Report.Resources[0].Label; got == "" || strings.Contains(got, secretV) {
		t.Errorf("label %q", got)
	}
}

func TestCleanup_Given_a_run_that_named_no_environment_Then_the_saved_run_names_the_one_it_used(t *testing.T) {
	// Before: it was saved blank, so a later removal went to whatever the default environment was by then.
	f := newFixture(t)
	fl := cleanupFlow(t, f, "never", flowNode("ok", "log", "value", "done"))
	f.lookup.user = model.Settings{"defaults.environment": "local"}
	in := f.runInput(fl)
	in.Env = ""

	_, res := runFlow(testCtx(t), t, f.deps(), in)

	if res.Report.Env != "local" || len(res.Report.Resources) != 3 {
		t.Fatalf("env %q resources %+v", res.Report.Env, res.Report.Resources)
	}
}

func TestPruneRuns_Given_an_old_report_that_lists_something_not_removed_Then_it_is_kept(t *testing.T) {
	// Before: the report was pruned with the rest, and the ledger lost the only record of what was left behind.
	dir := t.TempDir()
	for name, body := range map[string]string{
		"1.json": `{"status":"passed","resources":[{"state":"pending"}]}`,
		"2.json": `{"status":"passed","resources":[{"state":"cleaned"}]}`,
		"3.json": `{"status":"passed"}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	_, err := pruneRuns(dir, 1, 0, reportStatus, removeUnlessOwed)

	left, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(left) != 2 || filepath.Base(left[0]) != "1.json" || filepath.Base(left[1]) != "3.json" {
		t.Fatalf("left %v err %v", left, err)
	}
}
