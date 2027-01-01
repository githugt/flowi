// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

func TestNotebookRun_Given_a_read_only_server_When_it_runs_a_notebook_Then_no_file_of_the_collection_changes(t *testing.T) {
	// Before: a notebook run learned schemas and kept responses through the sends of its blocks, so a server that was
	// not started with --allow-writes still wrote remote text into the collection's files.
	tools, _, c, _ := docsToolsOver(t, signInNotebook, MCPOptions{})
	before := listFiles(t, c.Root)

	mustCall(t, tools, "flowi_notebook_run", `{"notebook":"sign-in","env":"local"}`)

	if after := listFiles(t, c.Root); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("a read-only run changed the collection:\nbefore %v\nafter  %v", before, after)
	}
}

func TestNotebookRun_Given_a_negative_limit_Then_the_call_answers_and_the_server_goes_on(t *testing.T) {
	// Before: a negative limit sliced a list with a negative bound and panicked, which ended the whole process.
	tools, _, _, _ := docsToolsOver(t, signInNotebook, MCPOptions{})

	out := mustCall(t, tools, "flowi_notebook_run", `{"notebook":"sign-in","env":"local","limit":-1,"detail":"full"}`)

	if out["status"] != "passed" {
		t.Errorf("out = %v", out)
	}
}

func TestMCPLimit_should_turn_a_missing_zero_or_negative_limit_into_the_default(t *testing.T) {
	for _, n := range []int{0, -1, -1 << 40} {
		if got := mcpLimit(n); got != mcpDefaultLimit {
			t.Errorf("mcpLimit(%d) = %d", n, got)
		}
	}
	if mcpLimit(7) != 7 {
		t.Error("a limit that was given was changed")
	}
}

func TestSend_Given_with_that_names_a_variable_of_the_environment_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Before: `with` won over an environment variable of the same name, so a model could point a request whose URL is
	// {{base_url}} at any address and the allowed environments meant nothing.
	m, c := withFixture(t)
	r := c.Requests[0]

	f := m.checkWith(c, r, "", "local", map[string]string{"base_url": "http://169.254.169.254/latest"})

	if f == nil || f.Code != mcp.CodeOutOfScope || !strings.Contains(f.Message, "base_url") {
		t.Errorf("f = %+v", f)
	}
}

func TestSend_Given_with_that_the_request_does_not_read_Then_it_is_refused_with_the_names_it_does_read(t *testing.T) {
	m, c := withFixture(t)
	r := c.Requests[0]

	f := m.checkWith(c, r, "", "local", map[string]string{"emial": "a@example.com"})
	ok := m.checkWith(c, r, "", "local", map[string]string{"email": "a@example.com"})

	if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Message, "email") {
		t.Errorf("f = %+v", f)
	}
	if len(f.Suggest) == 0 || f.Suggest[0] != "email" {
		t.Errorf("no nearest name: %+v", f)
	}
	if ok != nil {
		t.Errorf("a value the request reads was refused: %+v", ok)
	}
}

func TestServer_Given_a_handler_that_panics_Then_the_call_fails_and_the_session_goes_on(t *testing.T) {
	// Before: a panic in one tool ended the process and with it every handle the model was still reading.
	boom := mcp.Tool{Name: "boom", Description: "d", InputSchema: map[string]any{"type": "object", "additionalProperties": false, "properties": map[string]any{}, "required": []string{}},
		Handler: func(context.Context, json.RawMessage) (mcp.Result, error) { panic("a tool bug") }}
	srv, err := mcp.New(mcp.Info{Name: "t"}, []mcp.Tool{boom})
	if err != nil {
		t.Fatal(err)
	}
	in := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"boom","arguments":{}}}` + "\n" + `{"jsonrpc":"2.0","id":2,"method":"ping"}` + "\n"
	var out strings.Builder

	if err := srv.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(out.String(), `"id":2`) || !strings.Contains(out.String(), "internal") || strings.Contains(out.String(), "a tool bug") {
		t.Errorf("out = %s", out.String())
	}
}

// withFixture is the example collection and the tools over it; the request is auth/login, which reads {{with.email}}.
func withFixture(t *testing.T) (*mcpTools, model.Collection) {
	t.Helper()
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	i := slices.IndexFunc(x.c.Requests, func(r model.Request) bool { return r.Path == "auth/login" })
	if i < 0 {
		t.Fatal("the example has no auth/login")
	}
	x.c.Requests = []model.Request{x.c.Requests[i]}
	return x.m, x.c
}

func TestHistory_Given_a_run_of_an_environment_that_was_not_allowed_Then_it_is_neither_listed_nor_opened(t *testing.T) {
	// Before: with --allow-env local, the saved runs of staging or production could be listed and opened, with their
	// steps, bodies and values.
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	i := slices.IndexFunc(x.c.Flows, func(f model.Flow) bool { return f.Path == "user-creation" })
	writeRun(t, x, x.c.Flows[i], "01JB00000000000000000000B1", "passed", "2026-12-01T10:00:00Z", "verify", "passed")
	other := filepath.Join(x.w.Collections().DataDir(x.c.Manifest.ID), "runs", string(x.c.Flows[i].ID), "01JB00000000000000000000B1.json")
	data, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte(strings.Replace(string(data), `"env":"local"`, `"env":"production"`, 1)), 0o600); err != nil {
		t.Fatal(err)
	}

	listed := x.decode("flowi_history", `{"ref":"user-creation"}`)
	_, opened := x.call("flowi_history", `{"ref":"user-creation","run":"01JB00000000000000000000B1"}`)

	if items, _ := listed["items"].([]any); len(items) != 0 {
		t.Errorf("a run of production was listed: %v", listed)
	}
	if opened == nil || opened.Code != mcp.CodeNotFound {
		t.Errorf("a run of production was opened: %+v", opened)
	}
}
