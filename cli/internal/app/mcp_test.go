// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"bytes"
	"encoding/json"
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

func call(id int, tool, args string) string {
	return `{"jsonrpc":"2.0","id":` + string(rune('0'+id)) + `,"method":"tools/call","params":{"name":"` + tool + `","arguments":` + args + `}}`
}

func textOf(t *testing.T, reply map[string]any) (string, bool) {
	t.Helper()
	res := reply["result"].(map[string]any)
	isErr, _ := res["isError"].(bool)
	return res["content"].([]any)[0].(map[string]any)["text"].(string), isErr
}

func TestMCP_Given_scripted_stdin_Then_the_tools_work_and_no_secret_is_in_the_output(t *testing.T) {
	e := newSendEnv(t)
	replies, raw := mcpSession(t, e, nil,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		call(3, "flowi_validate", `{}`),
		call(4, "flowi_send", `{"request":"auth/login","collection":"User creation","env":"local","with":{"email":"ada@example.com"}}`),
		call(5, "flowi_impact", `{"request":"auth/login","collection":"User creation"}`),
		call(6, "flowi_run_flow", `{"flow":"user-creation","collection":"User creation","env":"local"}`),
		call(7, "flowi_send", `{"request":"auth/login","save":"last"}`),
		call(8, "flowi_send", `{"request":"nope"}`),
	)

	if len(replies) != 8 {
		t.Fatalf("%d replies", len(replies))
	}
	if strings.Contains(raw, demoPassword) {
		t.Fatalf("the password is in the output:\n%s", raw)
	}
	if n := len(replies[1]["result"].(map[string]any)["tools"].([]any)); n != 5 {
		t.Errorf("%d tools", n)
	}
	if text, isErr := textOf(t, replies[3]); isErr || !strings.Contains(text, `"http_status": 200`) || !strings.Contains(text, "token") {
		t.Errorf("send: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, replies[4]); isErr || !strings.Contains(text, "report") {
		t.Errorf("impact: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, replies[5]); isErr || !strings.Contains(text, `"status": "passed"`) {
		t.Errorf("run: %v %s", isErr, text)
	}
	// Before --allow-writes the tool had no way to refuse writing: a save was always possible.
	if text, isErr := textOf(t, replies[6]); !isErr || !strings.Contains(text, "--allow-writes") {
		t.Errorf("save without the flag: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, replies[7]); !isErr || !strings.Contains(text, "nope") {
		t.Errorf("unknown request: %v %s", isErr, text)
	}
}

func TestMCP_Given_allow_writes_Then_save_is_offered_in_the_schema(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--allow-writes"}, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)

	if !strings.Contains(mustJSON(replies[0]), `"save"`) {
		t.Error("send does not offer save with --allow-writes")
	}
	replies, _ = mcpSession(t, e, nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	if strings.Contains(mustJSON(replies[0]), `"save"`) || strings.Contains(mustJSON(replies[0]), `"update"`) {
		t.Error("a write option is offered without --allow-writes")
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
