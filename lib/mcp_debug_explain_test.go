// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

func TestMCPExplain_Given_a_failed_check_When_explained_from_history_Then_expected_and_actual_are_named_without_calling_the_API(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.ok("flowi_send", `{"request":"probe/missing","env":"local"}`)
	target, _ := fx.w.Requests().Find("probe/missing", "")

	out := fx.ok("flowi_explain", `{"request":"probe/missing"}`)

	fail := out["failing"].(map[string]any)
	if out["source"] != "last recorded send" || fail["kind"] != "check" || fail["expected"] != "status == 200" || !strings.Contains(fail["actual"].(string), "404") {
		t.Fatalf("%v", out)
	}
	h := out["http"].(map[string]any)
	if h["status"] != float64(404) || !strings.Contains(h["class"].(string), "client error") || !strings.Contains(h["means"].(string), "not found") {
		t.Errorf("http: %v", h)
	}
	// The explanation read the history: only the one send was made.
	if act, err := fx.w.Requests().Activity(target); err != nil || act.Runs != 1 {
		t.Errorf("runs %d %v", act.Runs, err)
	}
}

func TestMCPExplain_Given_run_true_Then_the_request_is_sent_now_and_counted_against_the_rate_limit(t *testing.T) {
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	fx := dbgFixture(t, MCPOptions{Now: func() time.Time { return clock }})

	out := fx.ok("flowi_explain", `{"request":"probe/missing","env":"local","run":true}`)
	var last *mcp.Failure
	for range mcpCallsPerMinute {
		_, last = fx.call("flowi_explain", `{"request":"probe/missing","env":"local","run":true}`)
	}

	// Before: a debugging tool that could send was outside the limit a loop of sends is held to.
	if out["source"] != "sent now" || out["status"] != "failed" {
		t.Errorf("%v", out)
	}
	if last == nil || last.Code != mcp.CodeRateLimited {
		t.Errorf("after %d sends in a minute: %+v", mcpCallsPerMinute+1, last)
	}
}

func TestMCPExplain_Given_run_false_Then_a_disallowed_environment_is_still_refused(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowEnvs: []string{"local"}})

	_, f := fx.call("flowi_explain", `{"request":"probe/missing","env":"staging"}`)

	if f == nil || f.Code != mcp.CodeOutOfScope {
		t.Errorf("%+v", f)
	}
}

func TestMCPExplain_Given_a_server_error_Then_the_class_is_named_and_the_body_is_marked_untrusted(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	col := fx.w.Collections().List()[0].Manifest.ID
	target, _ := fx.w.Requests().New(col, "probe/boom")
	r := requestOf(t, fx.w, target)
	r.Versions[0] = model.RequestVersion{Label: r.Versions[0].Label, Method: "GET", URL: "{{env.base_url}}/status/503"}
	r.Default = ""
	if err := fx.w.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	out := fx.ok("flowi_explain", `{"request":"probe/boom","env":"local","run":true}`)

	h := out["http"].(map[string]any)
	if !strings.Contains(h["class"].(string), "server error") || !strings.Contains(h["means"].(string), "unavailable") {
		t.Errorf("%v", h)
	}
	if _, ok := out["untrusted"].(map[string]any); !ok {
		t.Errorf("the API's text is under untrusted: %v", out)
	}
	if next := dbgNextTools(out); next[len(next)-1] != "flowi_impact" || len(next) > 3 {
		t.Errorf("next: %v", next)
	}
}

func TestMCPExplain_Given_a_secret_in_the_request_Then_its_value_is_in_no_output(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{Environ: []string{"FLOWI_SECRET_OTHER=" + dbgSecretSentinel}})

	send, _ := fx.call("flowi_send", `{"request":"probe/secret","env":"local","detail":"full"}`)
	explain, _ := fx.call("flowi_explain", `{"request":"probe/secret","env":"local"}`)
	diff, _ := fx.call("flowi_diff", `{"request":"probe/secret","a":0,"b":0}`)

	for name, text := range map[string]string{"send": send, "explain": explain, "diff": diff} {
		if strings.Contains(text, dbgSecretSentinel) {
			t.Errorf("%s holds the secret:\n%s", name, text)
		}
	}
	if !strings.Contains(explain, "check failed") {
		t.Errorf("the explanation was expected to be about the failed check: %s", explain)
	}
}

func TestMCPExplain_Given_both_or_neither_of_request_and_flow_Then_invalid_arguments_names_the_fields(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	_, both := fx.call("flowi_explain", `{"request":"probe/echo","flow":"x"}`)
	_, none := fx.call("flowi_explain", `{}`)

	for _, f := range []*mcp.Failure{both, none} {
		if f == nil || f.Code != mcp.CodeInvalidArguments || len(f.Suggest) != 2 {
			t.Errorf("%+v", f)
		}
	}
}

func TestMCPExplain_Given_a_misspelled_request_Then_the_nearest_name_is_suggested(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	_, f := fx.call("flowi_explain", `{"request":"probe/mising"}`)

	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) == 0 || f.Suggest[0] != "probe/missing" {
		t.Errorf("%+v", f)
	}
}

func TestMCPExplain_Given_only_the_run_toolset_Then_next_never_names_a_tool_that_is_off(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{Toolsets: []string{ToolsetRun}})

	fx.ok("flowi_explain", `{"request":"probe/missing","env":"local","run":true}`)
	out := fx.ok("flowi_explain", `{"request":"probe/missing","env":"local","run":true}`)

	if len(dbgNextTools(out)) == 0 {
		t.Error("with two sends recorded, flowi_diff is on and suggested")
	}
	for _, tool := range dbgNextTools(out) {
		if tool != "flowi_explain" && tool != "flowi_diff" && tool != "flowi_send" && tool != "flowi_run_flow" {
			t.Errorf("next suggests %s, which is not on", tool)
		}
	}
}

func TestMCPExplain_Given_a_flow_that_fails_Then_the_first_failing_step_and_its_request_are_named(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("probe-flow", []model.Node{fx.requestNode("bad", "probe/missing")})
	fx.ok("flowi_run_flow", `{"flow":"probe-flow","env":"local"}`)

	out := fx.ok("flowi_explain", `{"flow":"probe-flow"}`)

	fail := out["failing"].(map[string]any)
	if out["source"] != "last recorded run" || out["status"] != "failed" || fail["step"] != "bad" || fail["request"] != "probe/missing" || fail["kind"] != "check" || fail["expected"] != "status == 200" {
		t.Fatalf("%v", out)
	}
	if h := out["http"].(map[string]any); h["status"] != float64(404) {
		t.Errorf("http: %v", h)
	}
	next := dbgNextTools(out)
	if next[0] != "flowi_impact" || next[len(next)-1] != "flowi_run_flow" {
		t.Errorf("next: %v", next)
	}
}

func TestMCPExplain_Given_a_flow_never_run_Then_no_record_and_run_true_is_suggested(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("fresh-flow", []model.Node{fx.requestNode("bad", "probe/missing")})

	out := fx.ok("flowi_explain", `{"flow":"fresh-flow"}`)

	if out["status"] != "no_record" || dbgNextTools(out)[0] != "flowi_explain" {
		t.Errorf("%v", out)
	}
}

func TestMCPExplain_Given_a_flow_step_with_an_undefined_value_Then_where_it_would_come_from_is_listed(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("needs-n", []model.Node{fx.requestNode("echo", "probe/echo")})

	text, f := fx.call("flowi_explain", `{"flow":"needs-n","env":"local","run":true}`)

	// The collection validates, so the run starts and the step reports the undefined value.
	if f != nil {
		t.Fatalf("%s", text)
	}
	if !strings.Contains(text, `"kind":"variable"`) || !strings.Contains(text, "with.n") {
		t.Errorf("%s", text)
	}
}

func TestMCPRunFlow_Given_more_steps_than_the_limit_Then_it_pages_by_cursor_without_running_again(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	var nodes []model.Node
	for i := range 25 {
		nodes = append(nodes, model.Node{ID: fmt.Sprintf("s%02d", i), Type: "set", Values: []model.SetValue{{Name: "v", Value: "1"}}})
	}
	ft := fx.addFlow("many", nodes)

	first := fx.ok("flowi_run_flow", `{"flow":"many","env":"local","detail":"full"}`)
	cursor, _ := first["next_cursor"].(string)
	second := fx.ok("flowi_run_flow", `{"flow":"many","env":"local","cursor":"`+cursor+`"}`)

	// Before: a run result listed every step, however many, and the budget turned a big one into a handle for all of it.
	if len(first["steps"].([]any)) != 20 || first["total_steps"] != float64(25) || cursor == "" {
		t.Fatalf("first page: %v", first)
	}
	if len(second["steps"].([]any)) != 5 || second["next_cursor"] != nil {
		t.Errorf("second page: %v", second)
	}
	if runs := fx.w.Runs().List(ft, 0); len(runs) != 1 {
		t.Errorf("the cursor ran the flow again: %d runs", len(runs))
	}
	if first["report_handle"] == nil {
		t.Errorf("detail=full keeps the report under a handle: %v", first)
	}
	text, f := fx.call("flowi_read", `{"handle":"`+first["report_handle"].(string)+`","path":"/status"}`)
	if f != nil || !strings.Contains(text, "passed") {
		t.Errorf("reading the report: %s", text)
	}
}

func TestMCPRunFlow_Given_a_cursor_of_another_session_Then_the_handle_is_expired_with_how_to_run_again(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("one", []model.Node{fx.requestNode("bad", "probe/missing")})

	_, f := fx.call("flowi_run_flow", `{"flow":"one","cursor":"b_000000:20"}`)
	_, bad := fx.call("flowi_run_flow", `{"flow":"one","cursor":"nonsense"}`)

	if f == nil || f.Code != mcp.CodeExpiredHandle || bad == nil || bad.Code != mcp.CodeInvalidArguments {
		t.Errorf("%+v %+v", f, bad)
	}
}

func TestMCPRunFlow_Given_a_failed_and_a_passed_step_Then_the_failed_one_is_first_and_the_rest_is_counted(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	fx.addFlow("mixed", []model.Node{
		{ID: "ok", Type: "set", Values: []model.SetValue{{Name: "v", Value: "1"}}},
		func() model.Node { n := fx.requestNode("bad", "probe/missing"); return n }(),
	})

	out := fx.ok("flowi_run_flow", `{"flow":"mixed","env":"local"}`)

	steps := out["steps"].([]any)
	if out["status"] != "failed" || steps[0].(map[string]any)["path"] != "bad" || out["passed_steps"] != float64(1) {
		t.Errorf("%v", out)
	}
	if steps[0].(map[string]any)["http_status"] != float64(404) {
		t.Errorf("the step names the HTTP status: %v", steps[0])
	}
	if dbgNextTools(out)[0] != "flowi_explain" {
		t.Errorf("a failed run points at flowi_explain: %v", out["next"])
	}
}

func TestMCPSend_Given_a_read_only_server_Then_save_is_still_refused_and_the_new_tools_change_nothing(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})

	_, f := fx.call("flowi_send", `{"request":"probe/missing","env":"local","save":"last"}`)

	if f == nil || f.Code != mcp.CodeReadOnly {
		t.Errorf("%+v", f)
	}
	for _, tl := range fx.m.tools() {
		if (tl.Name == "flowi_explain" || tl.Name == "flowi_diff") && len(tl.Description) >= 400 {
			t.Errorf("%s: description of %d bytes", tl.Name, len(tl.Description))
		}
	}
}
