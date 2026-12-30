// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
)

func serve(t *testing.T, input string, tools ...Tool) []map[string]any {
	t.Helper()
	srv, err := New(Info{Name: "t", Version: "1"}, tools)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(input), &out); err != nil {
		t.Fatal(err)
	}
	var replies []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("not one JSON message per line: %q", line)
		}
		replies = append(replies, m)
	}
	return replies
}

// byID finds the reply to request id; replies to tool calls may come after those of the messages behind them.
func byID(t *testing.T, replies []map[string]any, id any) map[string]any {
	t.Helper()
	for _, r := range replies {
		if r["id"] == id {
			return r
		}
	}
	t.Fatalf("no reply to %v in %v", id, replies)
	return nil
}

func echoTool() Tool {
	return Tool{Name: "echo", Description: "d", ReadOnly: true,
		InputSchema: map[string]any{"type": "object", "additionalProperties": false, "required": []string{},
			"properties": map[string]any{"text": map[string]any{"type": "string", "description": "what to say"}, "mode": map[string]any{"type": "string", "enum": []string{"plain", "loud"}}}},
		Handler: func(_ context.Context, args json.RawMessage) (Result, error) {
			var a struct{ Text string }
			if err := json.Unmarshal(args, &a); err != nil || a.Text == "boom" {
				return Result{}, errors.New("boom")
			}
			return Result{Text: a.Text, Structured: map[string]any{"text": a.Text}}, nil
		}}
}

func TestServe_Given_a_session_Then_initialize_list_and_call_work_and_notifications_get_no_reply(t *testing.T) {
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"ping"}
{"jsonrpc":"2.0","id":3,"method":"tools/list"}
{"jsonrpc":"2.0","id":"x","method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"text":"boom"}}}
`

	r := serve(t, in, echoTool())

	if len(r) != 5 {
		t.Fatalf("%d replies for 5 requests and 1 notification: %v", len(r), r)
	}
	if v := byID(t, r, float64(1))["result"].(map[string]any)["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("negotiated %v", v)
	}
	tools := byID(t, r, float64(3))["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Errorf("tools %v", tools)
	}
	ok := byID(t, r, "x")["result"].(map[string]any)
	if ok["content"].([]any)[0].(map[string]any)["text"] != "hi" || ok["structuredContent"] == nil {
		t.Errorf("call %v", ok)
	}
	if bad := byID(t, r, float64(5))["result"].(map[string]any); bad["isError"] != true {
		t.Errorf("a failing tool must be isError, got %v", bad)
	}
}

func TestServe_Given_bad_input_Then_JSON_RPC_errors_and_the_session_goes_on(t *testing.T) {
	in := "not json\n" +
		`{"jsonrpc":"1.0","id":1,"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"nope"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"missing"}}` + "\n" +
		`{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}` + "\n"

	r := serve(t, in, echoTool())

	codes := []float64{-32700, -32600, -32601}
	for n, want := range codes {
		if got := r[n]["error"].(map[string]any)["code"]; got != want {
			t.Errorf("reply %d: code %v want %v", n, got, want)
		}
	}
	// Before: an unknown tool was a JSON-RPC error with no help. Now it is a failed call that names the nearest tools.
	missing := byID(t, r, float64(3))["result"].(map[string]any)
	if missing["isError"] != true || !strings.Contains(missing["content"].([]any)[0].(map[string]any)["text"].(string), "echo") {
		t.Errorf("an unknown tool must be a failed call that lists the tools, got %v", missing)
	}
	if v := byID(t, r, float64(4))["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
		t.Errorf("an unknown version must get the newest, got %v", v)
	}
}

func TestNew_should_refuse_repeated_or_handlerless_tools(t *testing.T) {
	if _, err := New(Info{}, []Tool{echoTool(), echoTool()}); err == nil {
		t.Error("a repeated name was accepted")
	}
	if _, err := New(Info{}, []Tool{{Name: "x"}}); err == nil {
		t.Error("a tool with no handler was accepted")
	}
}

func callText(t *testing.T, replies []map[string]any, id any) (text string, isError bool, structured map[string]any) {
	t.Helper()
	res := byID(t, replies, id)["result"].(map[string]any)
	text = res["content"].([]any)[0].(map[string]any)["text"].(string)
	isError, _ = res["isError"].(bool)
	structured, _ = res["structuredContent"].(map[string]any)
	return text, isError, structured
}

func TestServe_Given_a_wrong_argument_Then_the_failure_names_the_nearest_valid_one_and_the_allowed_values(t *testing.T) {
	// Before: an unknown field was a decoder message ("unknown field") that told the model nothing to fix.
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"txt":"hi"}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"mode":"lod"}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":5}}}
`

	r := serve(t, in, echoTool())

	text, bad, st := callText(t, r, float64(1))
	if !bad || !strings.Contains(text, "invalid_arguments") || !strings.Contains(text, "text") || st["error"] == nil {
		t.Errorf("unknown field: %q", text)
	}
	text, _, _ = callText(t, r, float64(2))
	if !strings.Contains(text, "loud") {
		t.Errorf("a bad enum value must offer the allowed ones: %q", text)
	}
	text, _, _ = callText(t, r, float64(3))
	if !strings.Contains(text, "must be a string, not a number") {
		t.Errorf("a wrong type must say both types: %q", text)
	}
}

func TestServe_Given_a_tool_that_returns_a_Failure_Then_code_suggestions_and_next_steps_reach_the_model(t *testing.T) {
	tool := echoTool()
	tool.Handler = func(context.Context, json.RawMessage) (Result, error) {
		return Result{}, Fail(CodeNotFound, "no request called auth/logn").Suggesting("auth/login").Then("flowi_find", map[string]any{"text": "login"}, "list requests by name")
	}

	r := serve(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{}}}`+"\n", tool)

	text, bad, st := callText(t, r, float64(1))
	if !bad || !strings.Contains(text, "not_found") || !strings.Contains(text, "auth/login") || !strings.Contains(text, "flowi_find") {
		t.Errorf("text %q", text)
	}
	if st["error"].(map[string]any)["code"] != "not_found" {
		t.Errorf("structured %v", st)
	}
}

func TestServe_Given_a_tool_that_returns_a_plain_error_Then_its_text_is_not_repeated(t *testing.T) {
	// A plain error may carry a path or a value the tool did not mean to show; only a Failure is the tool's own words.
	tool := echoTool()
	tool.Handler = func(context.Context, json.RawMessage) (Result, error) {
		return Result{}, errors.New("open /home/someone/secret.txt: denied")
	}

	r := serve(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{}}}`+"\n", tool)

	text, bad, _ := callText(t, r, float64(1))
	if !bad || strings.Contains(text, "secret.txt") || !strings.Contains(text, "internal") {
		t.Errorf("text %q", text)
	}
}

func TestServe_Given_a_running_call_When_the_client_cancels_it_Then_its_context_ends_and_the_session_goes_on(t *testing.T) {
	started := make(chan struct{})
	tool := echoTool()
	tool.Handler = func(ctx context.Context, _ json.RawMessage) (Result, error) {
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}
	srv, err := New(Info{Name: "t"}, []Tool{tool})
	if err != nil {
		t.Fatal(err)
	}
	pr, pw := io.Pipe()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background(), pr, &syncWriter{w: &out}) }()

	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"echo","arguments":{}}}`+"\n")
	<-started
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":7}}`+"\n")
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","id":8,"method":"ping"}`+"\n")
	_ = pw.Close()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":8`) || !strings.Contains(out.String(), "cancelled") {
		t.Errorf("replies %s", out.String())
	}
}

type syncWriter struct {
	mu sync.Mutex
	w  io.Writer
}

func (s *syncWriter) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.w.Write(p)
}

func TestServe_Given_resources_and_prompts_Then_they_are_advertised_listed_and_read(t *testing.T) {
	srv, err := New(Info{Name: "t"}, []Tool{echoTool()},
		WithResources(Resource{URI: "flowi://skills/a", Name: "a", MIMEType: "text/markdown", Text: "# A"}),
		WithPrompts(Prompt{Name: "flowi-a", Description: "d", Text: "do A"}))
	if err != nil {
		t.Fatal(err)
	}
	in := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","id":2,"method":"resources/read","params":{"uri":"flowi://skills/a"}}
{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"flowi-a"}}
{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"flowi://nope"}}
`
	var out bytes.Buffer
	if err := srv.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	for _, want := range []string{`"resources":{`, `"prompts":{`, `"text":"# A"`, `"text":"do A"`, "resources/list names them"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
}

func TestServe_Given_a_gated_argument_Then_the_failure_says_the_server_is_read_only_not_that_the_argument_does_not_exist(t *testing.T) {
	// Before: save was missing from the schema of a read-only server, so using it said "no argument save", which sent
	// the model looking for a spelling mistake instead of telling it the server may not write.
	tool := echoTool()
	tool.Gated = map[string]string{"apply": "applying changes files, and this server is read-only"}

	r := serve(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"apply":true}}}`+"\n", tool)

	text, bad, _ := callText(t, r, float64(1))
	if !bad || !strings.Contains(text, "read_only") || !strings.Contains(text, "read-only") {
		t.Errorf("text %q", text)
	}
}

func TestServe_Given_ping_and_the_id_types_JSON_allows_Then_each_reply_carries_the_id_it_came_with(t *testing.T) {
	in := `{"jsonrpc":"2.0","id":"abc","method":"ping"}
{"jsonrpc":"2.0","id":42,"method":"ping"}
{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}
{"jsonrpc":"2.0","id":1.5,"method":"ping"}
{"jsonrpc":"2.0","id":0,"method":"ping"}
`

	r := serve(t, in)

	if len(r) != 5 {
		t.Fatalf("%d replies for 5 pings: %v", len(r), r)
	}
	for _, id := range []any{"abc", float64(42), float64(9007199254740993), 1.5, float64(0)} {
		if res, ok := byID(t, r, id)["result"].(map[string]any); !ok || len(res) != 0 {
			t.Errorf("ping %v: result %v, want {}", id, byID(t, r, id))
		}
	}
}

func TestServe_Given_a_ping_with_a_big_integer_id_Then_the_reply_echoes_the_digits_as_they_came(t *testing.T) {
	var out bytes.Buffer
	srv, _ := New(Info{Name: "t"}, nil)

	err := srv.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":9007199254740993,"method":"ping"}`+"\n"), &out)

	if err != nil || !strings.Contains(out.String(), `"id":9007199254740993`) {
		t.Fatalf("err %v, the id was changed on the way back: %s", err, out.String())
	}
}

func TestServe_Given_a_line_over_the_limit_Then_it_is_refused_and_skipped_and_the_next_message_is_answered(t *testing.T) {
	huge := `{"jsonrpc":"2.0","id":1,"method":"ping","params":{"pad":"` + strings.Repeat("x", maxLine) + `"}}`
	in := huge + "\n" + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n"

	r := serve(t, in)

	if len(r) != 2 {
		t.Fatalf("%d replies: a too long line is one error, the next ping one answer", len(r))
	}
	if code := r[0]["error"].(map[string]any)["code"]; code != float64(-32600) || r[0]["id"] != nil {
		t.Errorf("the long line: %v", r[0])
	}
	if _, ok := byID(t, r, float64(2))["result"]; !ok {
		t.Errorf("the ping after it: %v", r[1])
	}
}

func TestServe_Given_a_line_just_under_the_limit_Then_it_is_served(t *testing.T) {
	big := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"` + strings.Repeat("y", maxLine-200) + `"}}}`

	r := serve(t, big+"\n", echoTool())

	text, bad, _ := callText(t, r, float64(1))
	if bad || len(text) != maxLine-200 {
		t.Errorf("a message of %d bytes must go through: isError %v, text %d bytes", len(big), bad, len(text))
	}
}

func TestServe_Given_malformed_tool_calls_Then_each_is_an_error_that_says_what_the_call_wants(t *testing.T) {
	tests := []struct {
		name, line, want string
		rpcError         bool
	}{
		{"no params", `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`, "tools/call wants a tool name", true},
		{"no name", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"arguments":{}}}`, "tools/call wants a tool name", true},
		{"params that are an array", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":[1]}`, "tools/call wants a tool name", true},
		{"arguments that are an array", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":[1]}}`, "must be a JSON object", false},
		{"arguments that are a string", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":"text=hi"}}`, "must be a JSON object", false},
		{"initialize without params", `{"jsonrpc":"2.0","id":1,"method":"initialize"}`, "protocolVersion", true},
		{"a request that is a list", `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, "not valid JSON", true},
		{"a result sent as a request", `{"jsonrpc":"2.0","id":1,"result":{}}`, "not a JSON-RPC 2.0 request", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := serve(t, tc.line+"\n"+`{"jsonrpc":"2.0","id":2,"method":"ping"}`+"\n", echoTool())

			if len(r) != 2 {
				t.Fatalf("%d replies", len(r))
			}
			var got string
			if tc.rpcError {
				for _, reply := range r {
					if e, ok := reply["error"].(map[string]any); ok {
						got, _ = e["message"].(string)
					}
				}
			} else {
				got, _, _ = callText(t, r, float64(1))
			}
			if !strings.Contains(got, tc.want) {
				t.Errorf("%q does not say %q", got, tc.want)
			}
		})
	}
}

func TestServe_Given_a_required_argument_that_is_missing_or_null_Then_the_failure_names_it_and_what_it_takes(t *testing.T) {
	tool := echoTool()
	tool.InputSchema = map[string]any{"type": "object", "additionalProperties": false, "required": []string{"text"},
		"properties": map[string]any{"text": map[string]any{"type": "string", "description": "what to say"}}}
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{}}}
{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":null}}}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo"}}
`

	r := serve(t, in, tool)

	for _, id := range []float64{1, 2, 3} {
		text, bad, st := callText(t, r, id)
		if !bad || !strings.Contains(text, `needs the argument "text"`) || !strings.Contains(mustJSON(st), "what to say") {
			t.Errorf("call %v: %q %v", id, text, st)
		}
	}
}

func TestServe_Given_a_cancellation_of_a_call_that_is_not_running_Then_it_is_ignored_and_a_string_id_matches(t *testing.T) {
	started := make(chan struct{})
	tool := echoTool()
	tool.Handler = func(ctx context.Context, _ json.RawMessage) (Result, error) {
		close(started)
		<-ctx.Done()
		return Result{}, ctx.Err()
	}
	srv, _ := New(Info{Name: "t"}, []Tool{tool})
	pr, pw := io.Pipe()
	var out bytes.Buffer
	done := make(chan error, 1)
	go func() { done <- srv.Serve(context.Background(), pr, &syncWriter{w: &out}) }()

	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"nobody"}}`+"\n")
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":"not an object"}`+"\n")
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"echo","arguments":{}}}`+"\n")
	<-started
	_, _ = io.WriteString(pw, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"call-1"}}`+"\n")
	_ = pw.Close()

	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"id":"call-1"`) || !strings.Contains(out.String(), "cancelled") {
		t.Errorf("the call with a string id was not cancelled: %s", out.String())
	}
}

func TestServe_Given_the_context_is_cancelled_Then_Serve_returns_its_error(t *testing.T) {
	srv, _ := New(Info{Name: "t"}, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := srv.Serve(ctx, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), io.Discard)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("the pipe is closed") }

func TestServe_Given_the_reply_cannot_be_written_Then_Serve_returns_the_error_instead_of_looping(t *testing.T) {
	srv, _ := New(Info{Name: "t"}, nil)

	err := srv.Serve(context.Background(), strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`+"\n"), failingWriter{})

	if err == nil || !strings.Contains(err.Error(), "writing a reply") {
		t.Fatalf("got %v", err)
	}
}

func TestServe_Given_calls_queued_behind_each_other_Then_they_run_one_at_a_time_in_order_and_all_are_answered_at_the_end_of_input(t *testing.T) {
	var mu sync.Mutex
	var order []string
	running := 0
	overlapped := false
	tool := echoTool()
	tool.Handler = func(_ context.Context, args json.RawMessage) (Result, error) {
		var a struct{ Text string }
		_ = json.Unmarshal(args, &a)
		mu.Lock()
		running++
		overlapped = overlapped || running > 1
		order = append(order, a.Text)
		mu.Unlock()
		mu.Lock()
		running--
		mu.Unlock()
		return Result{Text: a.Text}, nil
	}
	in := ""
	for _, n := range []string{"a", "b", "c", "d"} {
		in += `{"jsonrpc":"2.0","id":"` + n + `","method":"tools/call","params":{"name":"echo","arguments":{"text":"` + n + `"}}}` + "\n"
	}

	r := serve(t, in, tool)

	if len(r) != 4 || overlapped || strings.Join(order, "") != "abcd" {
		t.Fatalf("replies %d, overlapped %v, order %v", len(r), overlapped, order)
	}
}

func TestServe_Given_resources_and_prompts_that_do_not_exist_Then_the_error_names_how_to_list_them(t *testing.T) {
	srv, _ := New(Info{Name: "t"}, []Tool{echoTool()},
		WithResources(Resource{URI: "flowi://skills/a", Name: "a", MIMEType: "text/markdown", Text: "# A"}),
		WithPrompts(Prompt{Name: "flowi-a", Description: "d", Text: "do A"}))
	in := `{"jsonrpc":"2.0","id":1,"method":"resources/list"}
{"jsonrpc":"2.0","id":2,"method":"prompts/list"}
{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"flowi-b"}}
{"jsonrpc":"2.0","id":4,"method":"resources/read"}
{"jsonrpc":"2.0","id":5,"method":"prompts/get"}
{"jsonrpc":"2.0","id":6,"method":"resources/templates/list"}
`
	var out bytes.Buffer

	err := srv.Serve(context.Background(), strings.NewReader(in), &out)

	got := out.String()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"uri":"flowi://skills/a"`, `"name":"flowi-a"`, "prompts/list names them", `"resourceTemplates":[]`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if n := strings.Count(got, `"error"`); n != 3 {
		t.Errorf("%d errors, want 3 (an unknown prompt, a read with no uri, a get with no name): %s", n, got)
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
