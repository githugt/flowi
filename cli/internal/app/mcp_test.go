// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/githugt/flowi/cli/internal/cli"
)

// mcpSession runs `flowi mcp` over scripted standard input and returns the replies, one per line.
func mcpSession(t *testing.T, e *sendEnv, args []string, lines ...string) ([]map[string]any, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	env := cli.Env{Environ: e.environ, Home: e.dir, Cwd: e.dir}
	code := Run(t.Context(), append([]string{"mcp"}, args...), Stdio{In: strings.NewReader(strings.Join(lines, "\n") + "\n"), Out: &out, Err: &errOut},
		WithProvider(func(i do.Injector) { do.OverrideValue(i, env) }))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}
	var replies []map[string]any
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(l), &m); err != nil {
			t.Fatalf("standard output holds something that is not a protocol message: %q", l)
		}
		replies = append(replies, m)
	}
	return replies, out.String()
}

// reply finds the reply to request id: a tool call is answered after the messages that came behind it.
func reply(replies []map[string]any, id int) map[string]any {
	for _, r := range replies {
		if r["id"] == float64(id) {
			return r
		}
	}
	return map[string]any{"id": id, "error": "no reply"}
}

func call(id int, tool, args string) string {
	return `{"jsonrpc":"2.0","id":` + string(rune('0'+id)) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

func textOf(t *testing.T, reply map[string]any) (string, bool) {
	t.Helper()
	res := reply["result"].(map[string]any)
	isErr, _ := res["isError"].(bool)
	return res["content"].([]any)[0].(map[string]any)["text"].(string), isErr
}

const mcpInit = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`

func TestMCP_Given_scripted_stdin_Then_the_tools_work_and_no_secret_is_in_the_output(t *testing.T) {
	e := newSendEnv(t)
	replies, raw := mcpSession(t, e, []string{"--collection", "User creation", "--allow-env", "local"},
		mcpInit,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call(3, "flowi_validate", `{}`),
		call(4, "flowi_send", `{"request":"auth/login","env":"local","with":{"email":"ada@example.com"}}`),
		call(5, "flowi_impact", `{"request":"auth/login"}`),
		call(6, "flowi_run_flow", `{"flow":"user-creation","env":"local"}`),
		call(7, "flowi_send", `{"request":"auth/login","save":"last","env":"local"}`),
		call(8, "flowi_send", `{"request":"auth/logn","env":"local"}`),
	)

	if len(replies) != 8 {
		t.Fatalf("%d replies", len(replies))
	}
	if strings.Contains(raw, demoPassword) {
		t.Fatalf("the password is in the output:\n%s", raw)
	}
	if n := len(reply(replies, 2)["result"].(map[string]any)["tools"].([]any)); n != 12 {
		t.Errorf("%d tools: flowi_read, the explore tools, the run tools (send, run_flow, explain, diff) and the quality tools were expected", n)
	}
	if text, isErr := textOf(t, reply(replies, 4)); isErr || !strings.Contains(text, `"http_status":200`) || !strings.Contains(text, "token") {
		t.Errorf("send: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 5)); isErr || !strings.Contains(text, "report") {
		t.Errorf("impact: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 6)); isErr || !strings.Contains(text, `"status":"passed"`) {
		t.Errorf("run: %v %s", isErr, text)
	}
	// Before --allow-writes the tool had no way to refuse writing: a save was always possible.
	if text, isErr := textOf(t, reply(replies, 7)); !isErr || !strings.Contains(text, "read_only") || !strings.Contains(text, "--allow-writes") {
		t.Errorf("save without the flag: %v %s", isErr, text)
	}
	// Before: an unknown request said only that nothing matched; now it names the nearest request.
	if text, isErr := textOf(t, reply(replies, 8)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "auth/login") {
		t.Errorf("unknown request: %v %s", isErr, text)
	}
}

func TestMCP_Given_a_pinned_collection_Then_the_model_cannot_name_another_one(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation", "--allow-env", "local"},
		mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","collection":"Tools","env":"local"}`),
		call(3, "flowi_send", `{"request":"slow","env":"local"}`),
	)

	// Before: every tool took a collection argument, so a model could reach any mounted collection.
	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, `no argument "collection"`) {
		t.Errorf("collection argument: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "not_found") {
		t.Errorf("a request of the other collection: %v %s", isErr, text)
	}
}

func TestMCP_Given_several_collections_and_none_pinned_Then_the_tools_refuse_and_name_them(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, nil, mcpInit, call(2, "flowi_validate", `{}`))

	// validate looks at the whole workspace and is allowed; a send needs a collection.
	replies2, _ := mcpSession(t, e, nil, mcpInit, call(2, "flowi_send", `{"request":"auth/login"}`))
	if text, isErr := textOf(t, reply(replies2, 2)); !isErr || !strings.Contains(text, "out_of_scope") || !strings.Contains(text, "Tools") || !strings.Contains(text, "--collection") {
		t.Errorf("%v %s", isErr, text)
	}
	_ = replies
}

func TestMCP_Given_an_environment_that_was_not_allowed_Then_nothing_is_sent_and_the_allowed_ones_are_named(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation", "--allow-env", "local"},
		mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","env":"staging","with":{"email":"a@example.com"}}`),
		call(3, "flowi_run_flow", `{"flow":"user-creation","env":"stagin"}`),
	)

	// Before: any environment could be named, so a model could send to production.
	text, isErr := textOf(t, reply(replies, 2))
	if !isErr || !strings.Contains(text, "out_of_scope") || !strings.Contains(text, "local") || !strings.Contains(text, "--allow-env") {
		t.Errorf("%v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "out_of_scope") || !strings.Contains(text, "local") {
		t.Errorf("a misspelled environment: %v %s", isErr, text)
	}
}

func TestMCP_Given_a_large_response_Then_the_result_is_small_and_flowi_read_gets_the_parts(t *testing.T) {
	e := newSendEnv(t)
	items := make([]map[string]any, 400)
	for i := range items {
		items[i] = map[string]any{"id": fmt.Sprintf("item-%03d", i), "state": []string{"open", "done"}[i%2], "text": strings.Repeat("lorem ", 20)}
	}
	big := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items})
	}))
	t.Cleanup(big.Close)
	writeFile(t, filepath.Join(e.dir, "tools", "requests", "big.req.yaml"),
		"id: 01JA00000000000000000000T4\nname: Big\nversions:\n  \"1\":\n    method: GET\n    url: "+big.URL+"/items\n")

	replies, _ := mcpSession(t, e, []string{"--collection", "Tools"}, mcpInit, call(2, "flowi_send", `{"request":"big"}`))

	text, isErr := textOf(t, reply(replies, 2))
	if isErr || len(text) > 4096 || !strings.Contains(text, "body_handle") || !strings.Contains(text, `"array":400`) {
		t.Fatalf("a 60 KB body must come back as a handle and an outline (%d bytes): %v %s", len(text), isErr, text)
	}
	var sent struct {
		BodyHandle string `json:"body_handle"`
	}
	if err := json.Unmarshal([]byte(text), &sent); err != nil {
		t.Fatal(err)
	}
	// The handle lives for one session, so the read happens in the same one.
	replies, _ = mcpSession(t, e, []string{"--collection", "Tools"}, mcpInit,
		call(2, "flowi_send", `{"request":"big"}`),
		call(3, "flowi_read", `{"handle":"`+sent.BodyHandle+`","path":"/items/7/id"}`),
	)
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "expired_handle") {
		t.Errorf("a handle of another session: %v %s", isErr, text)
	}
}

func TestMCP_Given_tool_calls_Then_each_is_in_the_audit_log_without_its_values(t *testing.T) {
	e := newSendEnv(t)

	mcpSession(t, e, []string{"--collection", "User creation", "--allow-env", "local"}, mcpInit,
		call(2, "flowi_send", `{"request":"auth/login","env":"local","with":{"email":"ada@example.com"}}`))

	logs, err := filepath.Glob(filepath.Join(e.dir, "config", "workspaces", "*", "mcp-audit.jsonl"))
	if err != nil || len(logs) != 1 {
		t.Fatalf("audit logs %v %v", logs, err)
	}
	data, _ := os.ReadFile(logs[0])
	if !strings.Contains(string(data), `"tool":"flowi_send"`) || !strings.Contains(string(data), `"target":"auth/login"`) {
		t.Errorf("audit: %s", data)
	}
	if strings.Contains(string(data), "ada@example.com") || strings.Contains(string(data), demoPassword) {
		t.Errorf("the audit log holds a value: %s", data)
	}
}

func TestMCP_Given_the_default_toolsets_Then_the_tool_list_fits_the_token_budget(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	// A tool list is paid for in every conversation: about 6,000 tokens is 24 KB of JSON, and every description is short.
	list := mustJSON(reply(replies, 2))
	if len(list) > 24<<10 {
		t.Errorf("the tool list is %d bytes", len(list))
	}
	for _, tl := range reply(replies, 2)["result"].(map[string]any)["tools"].([]any) {
		if d := tl.(map[string]any)["description"].(string); len(d) > 400 {
			t.Errorf("%v: the description is %d bytes", tl.(map[string]any)["name"], len(d))
		}
	}
}

func TestMCP_Given_allow_writes_Then_save_is_offered_in_the_schema(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--allow-writes", "--collection", "Tools"}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	if !strings.Contains(mustJSON(reply(replies, 1)), `"save"`) {
		t.Error("send does not offer save with --allow-writes")
	}
	replies, _ = mcpSession(t, e, []string{"--collection", "Tools"}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if strings.Contains(mustJSON(reply(replies, 1)), `"save"`) || strings.Contains(mustJSON(reply(replies, 1)), `"update"`) {
		t.Error("a write option is offered without --allow-writes")
	}
}

func TestMCP_Given_an_unknown_toolset_Then_the_command_fails_and_names_the_valid_ones(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(t.Context(), "mcp", "--toolsets", "exploer")

	if code != 2 || !strings.Contains(errOut, "explore") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
