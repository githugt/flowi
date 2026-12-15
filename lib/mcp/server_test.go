// SPDX-License-Identifier: Apache-2.0

package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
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

func echoTool() Tool {
	return Tool{Name: "echo", Description: "d", InputSchema: map[string]any{"type": "object"}, ReadOnly: true,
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
	if v := r[0]["result"].(map[string]any)["protocolVersion"]; v != "2025-03-26" {
		t.Errorf("negotiated %v", v)
	}
	tools := r[2]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 1 || tools[0].(map[string]any)["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Errorf("tools %v", tools)
	}
	ok := r[3]["result"].(map[string]any)
	if r[3]["id"] != "x" || ok["content"].([]any)[0].(map[string]any)["text"] != "hi" || ok["structuredContent"] == nil {
		t.Errorf("call %v", r[3])
	}
	if bad := r[4]["result"].(map[string]any); bad["isError"] != true {
		t.Errorf("a failing tool must be isError, got %v", r[4])
	}
}

func TestServe_Given_bad_input_Then_JSON_RPC_errors_and_the_session_goes_on(t *testing.T) {
	in := "not json\n" +
		`{"jsonrpc":"1.0","id":1,"method":"ping"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"nope"}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"missing"}}` + "\n" +
		`{"jsonrpc":"2.0","id":4,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}` + "\n"

	r := serve(t, in, echoTool())

	codes := []float64{-32700, -32600, -32601, -32602}
	for n, want := range codes {
		if got := r[n]["error"].(map[string]any)["code"]; got != want {
			t.Errorf("reply %d: code %v want %v", n, got, want)
		}
	}
	if v := r[4]["result"].(map[string]any)["protocolVersion"]; v != "2025-06-18" {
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
