// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// specsMCPEnv is the pets description imported into the Tools collection, with a newer description that drops the pet's name
// recorded as its source, as a file inside the collection.
func specsMCPEnv(t *testing.T) *sendEnv {
	t.Helper()
	e, newer := syncEnv(t)
	data, err := os.ReadFile(newer)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(e.dir, "tools")
	writeFile(t, filepath.Join(root, "newer", "pets-next.yaml"), string(data))
	writeFile(t, filepath.Join(root, "descriptions", "pets.source"), "newer/pets-next.yaml\n")
	return e
}

func specsJSONOf(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("not a JSON object: %s", text)
	}
	return out
}

func TestMCPSpecs_Given_a_read_only_server_Then_check_and_plan_work_and_the_apply_tools_are_not_there(t *testing.T) {
	e := specsMCPEnv(t)

	replies, raw := mcpSession(t, e, []string{"--collection", "Tools", "--toolsets", "specs"},
		mcpInit,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call(3, "flowi_spec_check", `{}`),
		call(4, "flowi_mock_plan", `{}`),
		call(5, "flowi_spec_apply", `{"apply":true,"base":"x"}`),
		call(6, "flowi_spec_check", `{"url":"https://example.com/pets.yaml"}`),
		call(7, "flowi_spec_check", `{"spec":"pet"}`),
	)

	names := ""
	for _, tl := range reply(replies, 2)["result"].(map[string]any)["tools"].([]any) {
		names += tl.(map[string]any)["name"].(string) + " "
	}
	if !strings.Contains(names, "flowi_spec_check") || !strings.Contains(names, "flowi_mock_plan") || strings.Contains(names, "_apply") {
		t.Errorf("tools: %s", names)
	}
	text, isErr := textOf(t, reply(replies, 3))
	out := specsJSONOf(t, text)
	if isErr || out["summary"].(map[string]any)["breaking"] != float64(1) || !strings.Contains(text, "arazzo/fetchName") {
		t.Errorf("check: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); isErr || !strings.Contains(text, `"gap"`) || !strings.Contains(text, "would_create") {
		t.Errorf("plan: %v %s", isErr, text)
	}
	// Before --allow-writes an apply tool did not exist: the call must say so and name what does.
	if text, isErr := textOf(t, reply(replies, 5)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "flowi_spec_check") {
		t.Errorf("apply on a read-only server: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 6)); !isErr || !strings.Contains(text, `no argument "url"`) {
		t.Errorf("an address argument: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 7)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "pets") {
		t.Errorf("a misspelled description: %v %s", isErr, text)
	}
	if strings.Contains(raw, demoPassword) {
		t.Errorf("the password is in the output:\n%s", raw)
	}
}

func TestMCPSpecs_Given_allow_writes_Then_a_preview_writes_nothing_and_apply_needs_its_base(t *testing.T) {
	e := specsMCPEnv(t)
	kept := keptPets(t, e.dir)
	args := []string{"--collection", "Tools", "--toolsets", "specs", "--allow-writes"}

	replies, _ := mcpSession(t, e, args, mcpInit,
		call(2, "flowi_spec_apply", `{}`),
		call(3, "flowi_spec_apply", `{"apply":true}`),
		call(4, "flowi_spec_apply", `{"apply":true,"base":"0000"}`),
	)

	text, isErr := textOf(t, reply(replies, 2))
	preview := specsJSONOf(t, text)
	if isErr || preview["preview"] != true || preview["base"] == "" {
		t.Fatalf("preview: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "invalid_arguments") || !strings.Contains(text, "base") {
		t.Errorf("no base: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); !isErr || !strings.Contains(text, "conflict") {
		t.Errorf("a wrong base: %v %s", isErr, text)
	}
	if keptPets(t, e.dir) != kept {
		t.Error("a preview or a refused apply changed the kept description")
	}

	// The base of the preview is good in the next session: it is a hash of the state, not a token of the session.
	base := preview["base"].(string)
	// Calls of one session may run in either order, so a call that depends on another gets a session of its own.
	replies, _ = mcpSession(t, e, args, mcpInit, call(2, "flowi_spec_apply", `{"apply":true,"base":"`+base+`"}`))
	text, isErr = textOf(t, reply(replies, 2))
	if isErr || !strings.Contains(text, `"written":true`) || !strings.Contains(text, `"validation"`) {
		t.Fatalf("apply: %v %s", isErr, text)
	}
	if keptPets(t, e.dir) == kept {
		t.Error("the apply did not keep the newer description")
	}
	replies, _ = mcpSession(t, e, args, mcpInit, call(2, "flowi_spec_check", `{}`))
	if text, _ := textOf(t, reply(replies, 2)); !strings.Contains(text, `"total":0`) {
		t.Errorf("after the apply the check still lists changes: %s", text)
	}
}

func TestMCPSpecs_Given_allow_writes_Then_mock_apply_pins_the_examples_and_the_gap_of_the_described_operation_closes(t *testing.T) {
	e := specsMCPEnv(t)
	args := []string{"--collection", "Tools", "--toolsets", "specs", "--allow-writes"}
	replies, _ := mcpSession(t, e, args, mcpInit, call(2, "flowi_mock_apply", `{}`))
	preview := specsJSONOf(t, firstText(t, replies, 2))
	if len(pinnedExamples(t, filepath.Join(e.dir, "tools"))) != 0 {
		t.Fatal("a preview wrote examples")
	}

	replies, _ = mcpSession(t, e, args, mcpInit, call(2, "flowi_mock_apply", `{"apply":true,"base":"`+preview["base"].(string)+`"}`))

	if text, isErr := textOf(t, reply(replies, 2)); isErr || !strings.Contains(text, `"written":1`) {
		t.Errorf("apply: %v %s", isErr, text)
	}
	if len(pinnedExamples(t, filepath.Join(e.dir, "tools"))) != 1 {
		t.Errorf("examples: %v", pinnedExamples(t, filepath.Join(e.dir, "tools")))
	}
	replies, _ = mcpSession(t, e, args, mcpInit, call(2, "flowi_mock_plan", `{}`))
	if text, _ := textOf(t, reply(replies, 2)); !strings.Contains(text, `"examples":["200(200)"]`) || !strings.Contains(text, `"gaps":{"no_answer":1}`) || !strings.Contains(text, `"would_create":0`) {
		t.Errorf("the plan after: %s", text)
	}
}

func firstText(t *testing.T, replies []map[string]any, id int) string {
	t.Helper()
	text, isErr := textOf(t, reply(replies, id))
	if isErr {
		t.Fatalf("failed: %s", text)
	}
	return text
}

func TestMCPSpecs_Given_no_source_is_recorded_Then_check_says_how_the_person_records_one(t *testing.T) {
	e, _ := syncEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "Tools", "--toolsets", "specs"}, mcpInit, call(2, "flowi_spec_check", `{}`))

	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "descriptions/pets.source") {
		t.Errorf("%v %s", isErr, text)
	}
}
