// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func mcpDebugArgs() []string {
	return []string{"--collection", "User creation", "--allow-env", "local"}
}

func TestMCPDebug_Given_a_send_with_an_undefined_variable_Then_the_failure_names_it_and_explain_says_where_it_comes_from(t *testing.T) {
	e := newSendEnv(t)

	replies, raw := mcpSession(t, e, mcpDebugArgs(), mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","env":"local"}`),
		call(3, "flowi_explain", `{"request":"auth/login","env":"local","run":true}`),
	)

	// The calls of a scripted session are not ordered, so the explanation sends for itself.
	// Before: the send came back as a result whose problems held the diagnostic's own text.
	text, isErr := textOf(t, reply(replies, 2))
	if !isErr || !strings.Contains(text, "invalid_arguments") || !strings.Contains(text, "`email`") || !strings.Contains(text, "was not sent") || !strings.Contains(text, "next: flowi_explain") {
		t.Errorf("send: %v %s", isErr, text)
	}
	text, isErr = textOf(t, reply(replies, 3))
	if isErr || !strings.Contains(text, `"source":"sent now"`) || !strings.Contains(text, `"kind":"variable"`) || !strings.Contains(text, "with.email") {
		t.Errorf("explain: %v %s", isErr, text)
	}
	if strings.Contains(raw, demoPassword) {
		t.Errorf("the password is in the output:\n%s", raw)
	}
}

func TestMCPDebug_Given_a_saved_response_Then_diff_against_the_example_lists_what_differs_and_never_a_credential(t *testing.T) {
	e := newSendEnv(t)
	args := append(mcpDebugArgs(), "--allow-writes")
	mcpSession(t, e, args, mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","env":"local","with":{"email":"ada@example.com"},"save":"last"}`))

	// The saved response outlives the session that made it: this one reads it back.
	replies, raw := mcpSession(t, e, args, mcpInit,
		call(2, "flowi_diff", `{"request":"auth/login","against":"example"}`),
		call(3, "flowi_diff", `{"request":"auth/login","a":9,"against":"example"}`),
		call(4, "flowi_diff", `{"request":"auth/login"}`),
	)

	text, isErr := textOf(t, reply(replies, 2))
	var out struct {
		Compared map[string]any `json:"compared"`
		Total    *int           `json:"total"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil || isErr || out.Total == nil || out.Compared["example"] != "200" {
		t.Errorf("diff: %v %v %s", err, isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "flowi_send") {
		t.Errorf("a record that is not there: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); !isErr || !strings.Contains(text, "a diff needs two") {
		t.Errorf("one record is not enough: %v %s", isErr, text)
	}
	if strings.Contains(raw, demoPassword) {
		t.Errorf("the password is in the output:\n%s", raw)
	}
}

func TestMCPDebug_Given_a_flow_with_more_steps_than_the_limit_Then_it_pages_and_keeps_the_report_under_a_handle(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, mcpDebugArgs(), mcpInit,
		call(2, "flowi_run_flow", `{"flow":"user-creation","env":"local","detail":"full","limit":2}`),
	)

	text, isErr := textOf(t, reply(replies, 2))
	var first struct {
		Steps        []map[string]any `json:"steps"`
		TotalSteps   int              `json:"total_steps"`
		NextCursor   string           `json:"next_cursor"`
		ReportHandle string           `json:"report_handle"`
	}
	if err := json.Unmarshal([]byte(text), &first); err != nil || isErr || len(first.Steps) != 2 || first.TotalSteps < 6 || first.NextCursor == "" || first.ReportHandle == "" {
		t.Fatalf("first page: %v %v %s", err, isErr, text)
	}
	replies, _ = mcpSession(t, e, mcpDebugArgs(), mcpInit,
		call(2, "flowi_run_flow", `{"flow":"user-creation","env":"local","cursor":"`+first.NextCursor+`"}`))
	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "expired_handle") {
		t.Errorf("a cursor of another session: %v %s", isErr, text)
	}
}

func TestMCPDebug_Given_a_passing_flow_Then_explain_reads_the_saved_run_and_says_it_passed(t *testing.T) {
	e := newSendEnv(t)
	mcpSession(t, e, mcpDebugArgs(), mcpInit, call(2, "flowi_run_flow", `{"flow":"user-creation","env":"local"}`))

	// Runs are saved in the data folder, so another session can explain the last one without running anything.
	replies, _ := mcpSession(t, e, mcpDebugArgs(), mcpInit,
		call(2, "flowi_explain", `{"flow":"user-creation"}`),
		call(3, "flowi_explain", `{"flow":"user-creation","env":"staging"}`),
	)

	if text, isErr := textOf(t, reply(replies, 2)); isErr || !strings.Contains(text, `"source":"last recorded run"`) || !strings.Contains(text, `"verdict":"passed`) {
		t.Errorf("explain: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "out_of_scope") {
		t.Errorf("an environment that was not allowed: %v %s", isErr, text)
	}
}

func TestMCPDebug_Given_the_default_toolsets_Then_explain_and_diff_are_listed_with_short_descriptions(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	list := mustJSON(reply(replies, 2))
	for _, name := range []string{"flowi_explain", "flowi_diff"} {
		if !strings.Contains(list, `"name":"`+name+`"`) {
			t.Errorf("%s is not offered", name)
		}
	}
	if len(list) > 24<<10 {
		t.Errorf("the tool list is %d bytes", len(list))
	}
}
