// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"encoding/json"
	"strings"
	"testing"
)

func exploreArgs() []string { return []string{"--collection", "User creation", "--allow-env", "local"} }

func TestMCPExplore_Given_the_default_toolsets_Then_the_explore_tools_are_listed_read_only(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, exploreArgs(), mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	found := map[string]map[string]any{}
	for _, tl := range reply(replies, 2)["result"].(map[string]any)["tools"].([]any) {
		found[tl.(map[string]any)["name"].(string)] = tl.(map[string]any)
	}
	for _, name := range []string{"flowi_overview", "flowi_find", "flowi_get", "flowi_history"} {
		tl, ok := found[name]
		if !ok {
			t.Fatalf("%s is not listed", name)
		}
		if hints, _ := tl["annotations"].(map[string]any); hints["readOnlyHint"] != true || hints["openWorldHint"] != false {
			t.Errorf("%s: annotations %v", name, hints)
		}
	}
}

func TestMCPExplore_Given_a_session_Then_overview_find_get_and_history_answer_within_budget_and_no_secret_is_shown(t *testing.T) {
	e := newSendEnv(t)

	replies, raw := mcpSession(t, e, exploreArgs(), mcpInit,
		call(2, "flowi_overview", `{}`),
		call(3, "flowi_find", `{"text":"login"}`),
		call(4, "flowi_get", `{"ref":"auth/login"}`),
		call(5, "flowi_history", `{"ref":"user-creation"}`),
		call(6, "flowi_get", `{"ref":"auth/login","detail":"full"}`),
	)

	if strings.Contains(raw, demoPassword) {
		t.Fatalf("the password is in the output:\n%s", raw)
	}
	overview, isErr := textOf(t, reply(replies, 2))
	if isErr || len(overview) > 1500 || !strings.Contains(overview, `"collection":"User creation"`) || !strings.Contains(overview, `"allowed_envs":["local"]`) {
		t.Errorf("overview (%d bytes): %v %s", len(overview), isErr, overview)
	}
	if text, isErr := textOf(t, reply(replies, 3)); isErr || !strings.Contains(text, `"path":"auth/login"`) {
		t.Errorf("find: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); isErr || !strings.Contains(text, `"method":"POST"`) || !strings.Contains(text, "user-creation") {
		t.Errorf("get: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 5)); isErr || !strings.Contains(text, `"flow":"user-creation"`) {
		t.Errorf("history: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 6)); isErr || !strings.Contains(text, "{{secret.password}}") {
		t.Errorf("full: %v %s", isErr, text)
	}
}

func TestMCPExplore_Given_wrong_names_Then_the_failures_suggest_the_nearest_and_the_next_call(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, exploreArgs(), mcpInit,
		call(2, "flowi_get", `{"ref":"auth/logn"}`),
		call(3, "flowi_find", `{"text":"zzzzzz"}`),
		call(4, "flowi_history", `{"ref":"user-creation","run":"nope"}`),
	)

	// Before: a model that misspelled a path was told only that nothing matched.
	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "auth/login") || !strings.Contains(text, "next: flowi_find") {
		t.Errorf("get: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "methods") || !strings.Contains(text, "next: flowi_overview") {
		t.Errorf("find: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); !isErr || !strings.Contains(text, "not_found") {
		t.Errorf("history: %v %s", isErr, text)
	}
}

func TestMCPExplore_Given_an_argument_that_writes_Then_the_explore_tools_refuse_it_as_unknown(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, exploreArgs(), mcpInit,
		call(2, "flowi_get", `{"ref":"auth/login","apply":true}`),
		call(3, "flowi_find", `{"text":"x","collection":"Tools"}`),
	)

	// The explore tools have no write argument and take no collection: neither can be passed.
	for id := 2; id <= 3; id++ {
		if text, isErr := textOf(t, reply(replies, id)); !isErr || !strings.Contains(text, "invalid_arguments") {
			t.Errorf("call %d: %v %s", id, isErr, text)
		}
	}
}

func TestMCPExplore_Given_a_send_then_history_Then_the_request_shows_how_it_went(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, exploreArgs(), mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","env":"local","with":{"email":"ada@example.com"}}`),
		call(3, "flowi_history", `{}`),
		call(4, "flowi_history", `{"ref":"auth/login"}`),
	)

	var recent struct {
		Items []struct{ Path, LastStatus string } `json:"items"`
	}
	text, _ := textOf(t, reply(replies, 3))
	if err := json.Unmarshal([]byte(text), &recent); err != nil || len(recent.Items) == 0 || recent.Items[0].Path != "auth/login" {
		t.Errorf("recent: %v %s", err, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); isErr || !strings.Contains(text, `"runs":1`) {
		t.Errorf("request history: %v %s", isErr, text)
	}
}
