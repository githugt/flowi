// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// authorCall is a tools/call message; unlike call it takes any id.
func authorCall(id int, tool string, args map[string]any) string {
	raw, _ := json.Marshal(args)
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, tool, raw)
}

func authorArgs(extra ...string) []string {
	return append([]string{"--collection", "Tools", "--toolsets", "author"}, extra...)
}

func decodeText(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("not JSON: %v: %s", err, text)
	}
	return out
}

func TestMCPAuthor_Given_a_read_only_server_Then_the_tools_are_listed_and_the_first_call_explains_how_to_enable_writes(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, authorArgs(), mcpInit,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		authorCall(3, "flowi_create", map[string]any{"kind": "request", "path": "made/by-model", "url": "{{env.base_url}}/x", "apply": true}),
		authorCall(4, "flowi_edit", map[string]any{"request": "slow", "ops": []map[string]any{{"op": "set_name", "value": "x"}}}),
		authorCall(5, "flowi_create", map[string]any{}),
	)

	list := mustJSON(reply(replies, 2))
	if !strings.Contains(list, "flowi_create") || !strings.Contains(list, "flowi_edit") || !strings.Contains(list, "--allow-writes") {
		t.Errorf("the tools or the reason they cannot be used are not listed: %s", list)
	}
	// Before: nothing said the toolset was on and could not be used; a model would have tried and been told "no argument".
	for _, id := range []int{3, 4, 5} {
		if text, isErr := textOf(t, reply(replies, id)); !isErr || !strings.Contains(text, "read_only") || !strings.Contains(text, "--allow-writes") {
			t.Errorf("call %d: %v %s", id, isErr, text)
		}
	}
	if _, err := os.Stat(filepath.Join(e.dir, "tools", "requests", "made", "by-model.req.yaml")); err == nil {
		t.Error("a read-only server wrote a file")
	}
}

// idLine is the file without its id line: two server runs give a new request two different ids.
func withoutID(text string) string {
	var out []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(l, "id: ") {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n")
}

func TestMCPAuthor_Given_writes_allowed_Then_preview_then_apply_lands_the_bytes_the_preview_showed(t *testing.T) {
	e := newSendEnv(t)
	spec := map[string]any{"kind": "request", "path": "ops/ping", "url": "{{env.base_url}}/ping", "headers": map[string]string{"Accept": "application/json"}, "checks": []string{"status == 200"}}
	args := authorArgs("--allow-writes")
	file := filepath.Join(e.dir, "tools", "requests", "ops", "ping.req.yaml")

	// Each step is its own session: the scripted input of one session does not wait for an answer before the next call.
	replies, _ := mcpSession(t, e, args, mcpInit, authorCall(2, "flowi_create", spec))
	preview, isErr := textOf(t, reply(replies, 2))
	_, notWritten := os.Stat(file)
	spec["apply"] = true
	replies, _ = mcpSession(t, e, args, mcpInit, authorCall(2, "flowi_create", spec))
	applied, _ := textOf(t, reply(replies, 2))
	replies, _ = mcpSession(t, e, args, mcpInit, authorCall(2, "flowi_create", spec))
	again, againErr := textOf(t, reply(replies, 2))

	if isErr || notWritten == nil {
		t.Fatalf("the preview: %v %s (file exists: %v)", isErr, preview, notWritten == nil)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	got := decodeText(t, applied)
	if got["applied"] != true || got["file"] != "requests/ops/ping.req.yaml" || got["revision"] != hex.EncodeToString(sum[:])[:16] {
		t.Errorf("apply: %s", applied)
	}
	if content := decodeText(t, preview)["content"].(string); withoutID(content) != withoutID(string(data)) {
		t.Errorf("the file is not the preview.\npreview:\n%s\nfile:\n%s", content, data)
	}
	if !againErr || !strings.Contains(again, "conflict") || !strings.Contains(again, "flowi_edit") {
		t.Errorf("creating over an existing request: %v %s", againErr, again)
	}
}

func TestMCPAuthor_Given_a_path_that_leaves_the_collection_Then_nothing_is_written_anywhere(t *testing.T) {
	e := newSendEnv(t)
	calls := []string{mcpInit}
	for i, p := range []string{"../escaped", "../../escaped", "/tmp/escaped", ".hidden/x", "a/../../escaped"} {
		calls = append(calls, authorCall(i+2, "flowi_create", map[string]any{"kind": "request", "path": p, "url": "{{env.base_url}}/x", "apply": true}))
	}

	replies, _ := mcpSession(t, e, authorArgs("--allow-writes"), calls...)

	for id := 2; id < 7; id++ {
		if text, isErr := textOf(t, reply(replies, id)); !isErr || !strings.Contains(text, "invalid_arguments") {
			t.Errorf("call %d: %v %s", id, isErr, text)
		}
	}
	for _, p := range []string{filepath.Join(e.dir, "escaped.req.yaml"), filepath.Join(e.dir, "tools", "escaped.req.yaml"), filepath.Join(e.dir, "tools", "requests", ".hidden")} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("%s was written", p)
		}
	}
}

func TestMCPAuthor_Given_a_literal_credential_Then_it_is_refused_and_the_value_is_nowhere_in_the_output_or_the_audit_log(t *testing.T) {
	e := newSendEnv(t)
	token := "ghp_abcdefghijklmnopqrstuvwxyz0123456789"

	replies, raw := mcpSession(t, e, authorArgs("--allow-writes"), mcpInit,
		authorCall(2, "flowi_create", map[string]any{"kind": "request", "path": "ops/leak", "url": "{{env.base_url}}/x", "headers": map[string]string{"Authorization": "Bearer " + token}, "apply": true}),
		authorCall(3, "flowi_create", map[string]any{"kind": "request", "path": "ops/leak2", "url": "{{env.base_url}}/x", "headers": map[string]string{"Authorization": "Bearer {{secret.service_token}}"}, "apply": true}),
	)

	text, isErr := textOf(t, reply(replies, 2))
	if !isErr || !strings.Contains(text, "{{secret.") || !strings.Contains(text, "flowi secret set") {
		t.Errorf("the refusal must say how to use a secret: %v %s", isErr, text)
	}
	if strings.Contains(raw, token) {
		t.Errorf("the credential is in the output: %s", raw)
	}
	if text, isErr := textOf(t, reply(replies, 3)); isErr {
		t.Errorf("a secret reference was refused: %s", text)
	}
	if _, err := os.Stat(filepath.Join(e.dir, "tools", "requests", "ops", "leak.req.yaml")); err == nil {
		t.Error("the request with the credential was written")
	}
	if data, _ := os.ReadFile(filepath.Join(e.dir, "tools", "requests", "ops", "leak2.req.yaml")); strings.Contains(string(data), token) {
		t.Error("the credential is in a file")
	}
	logs, _ := filepath.Glob(filepath.Join(e.dir, "config", "workspaces", "*", "mcp-audit.jsonl"))
	for _, l := range logs {
		if data, _ := os.ReadFile(l); strings.Contains(string(data), token) {
			t.Errorf("the audit log holds the credential: %s", data)
		}
	}
}

func TestMCPAuthor_Given_an_edit_Then_the_diff_names_a_base_and_a_changed_file_is_a_conflict(t *testing.T) {
	e := newSendEnv(t)
	ops := []map[string]any{{"op": "set_url", "value": "{{env.base_url}}/slower"}}
	args := authorArgs("--allow-writes")

	replies, _ := mcpSession(t, e, args, mcpInit, authorCall(2, "flowi_edit", map[string]any{"request": "slow", "ops": ops}))
	preview := decodeText(t, mustText(t, replies, 2))
	file := filepath.Join(e.dir, "tools", "requests", "slow.req.yaml")
	if err := os.WriteFile(file, []byte("id: 01JA00000000000000000000T3\nname: Slow, edited by hand\nversions:\n  \"1\":\n    method: GET\n    url: \"{{env.base_url}}/slow\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	replies, _ = mcpSession(t, e, args, mcpInit, authorCall(2, "flowi_edit", map[string]any{"request": "slow", "ops": ops, "base": preview["base"], "apply": true}))

	if diff, _ := preview["diff"].(string); !strings.Contains(diff, "+    url: \"{{env.base_url}}/slower\"") {
		t.Errorf("the diff: %v", preview)
	}
	text, isErr := textOf(t, reply(replies, 2))
	if !isErr || !strings.Contains(text, "conflict") {
		t.Errorf("%v %s", isErr, text)
	}
	if data, _ := os.ReadFile(file); !strings.Contains(string(data), "edited by hand") || strings.Contains(string(data), "slower") {
		t.Errorf("the hand edit was overwritten:\n%s", data)
	}
}

func TestMCPAuthor_Given_a_misspelled_request_Then_the_failure_names_the_nearest(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, authorArgs("--allow-writes"), mcpInit,
		authorCall(2, "flowi_edit", map[string]any{"request": "slw", "ops": []map[string]any{{"op": "set_name", "value": "x"}}}))

	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "slow") {
		t.Errorf("%v %s", isErr, text)
	}
}

func TestMCPAuthor_Given_a_large_file_Then_the_preview_is_a_handle_and_flowi_read_gets_the_lines(t *testing.T) {
	e := newSendEnv(t)
	fields := make([]string, 200)
	for i := range fields {
		fields[i] = fmt.Sprintf(`"field_%03d":"a value that is long enough to count %03d"`, i, i)
	}
	spec := map[string]any{"kind": "request", "path": "ops/big", "method": "POST", "url": "{{env.base_url}}/big", "body": "{" + strings.Join(fields, ",") + "}"}

	replies, _ := mcpSession(t, e, authorArgs("--allow-writes"), mcpInit, authorCall(2, "flowi_create", spec))

	text, isErr := textOf(t, reply(replies, 2))
	got := decodeText(t, text)
	if isErr || len(text) > 4096 || got["handle"] == nil || got["content"] != nil {
		t.Fatalf("a large file must be a handle and an outline (%d bytes): %v %s", len(text), isErr, text)
	}
	if got["outline"] == nil || !strings.Contains(text, "flowi_read") {
		t.Errorf("the answer must say how to read the rest: %s", text)
	}
}

func mustText(t *testing.T, replies []map[string]any, id int) string {
	t.Helper()
	text, isErr := textOf(t, reply(replies, id))
	if isErr {
		t.Fatalf("call %d failed: %s", id, text)
	}
	return text
}

func TestMCPAuthor_Given_the_default_toolsets_Then_the_author_tools_are_not_listed(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "Tools", "--allow-writes"}, mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	if list := mustJSON(reply(replies, 2)); strings.Contains(list, "flowi_create") || strings.Contains(list, "flowi_edit") {
		t.Error("the author tools are on without being asked for")
	}
}
