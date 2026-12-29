// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const docsNotebook = "# Sign in\n\nLog in, then check it:\n\n```flowi\nname: login\nrequest: auth/login\nwith:\n  email: ada@example.com\n```\n\nThat is all.\n"

func docsArgs(extra ...string) []string {
	return append([]string{"--collection", "User creation", "--allow-env", "local", "--toolsets", "docs"}, extra...)
}

// docsEnv is the demo workspace with a notebook of its own in the collection.
func docsEnv(t *testing.T, text string) (*sendEnv, string) {
	t.Helper()
	e := newSendEnv(t)
	file := filepath.Join(e.dir, "example", "notebooks", "sign-in.md")
	writeFile(t, file, text)
	return e, file
}

func jsonOf(t *testing.T, text string) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatalf("not JSON: %v: %s", err, text)
	}
	return out
}

func toolNames(t *testing.T, replies []map[string]any, id int) map[string]string {
	t.Helper()
	names := map[string]string{}
	for _, tl := range reply(replies, id)["result"].(map[string]any)["tools"].([]any) {
		m := tl.(map[string]any)
		names[m["name"].(string)] = m["description"].(string)
	}
	return names
}

func TestMCPDocs_Given_the_docs_toolset_Then_the_edit_tool_is_only_listed_with_allow_writes_and_the_list_is_lean(t *testing.T) {
	e := newSendEnv(t)
	list := `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`

	readOnly, _ := mcpSession(t, e, docsArgs(), mcpInit, list)
	writing, _ := mcpSession(t, e, docsArgs("--allow-writes"), mcpInit, list)

	ro, rw := toolNames(t, readOnly, 2), toolNames(t, writing, 2)
	for _, name := range []string{"flowi_notebook", "flowi_notebook_run", "flowi_docs_preview", "flowi_read"} {
		if ro[name] == "" || rw[name] == "" {
			t.Errorf("%s is not offered", name)
		}
	}
	if ro["flowi_notebook_edit"] != "" || rw["flowi_notebook_edit"] == "" {
		t.Errorf("edit: read-only %q, writing %q", ro["flowi_notebook_edit"], rw["flowi_notebook_edit"])
	}
	for name, d := range rw {
		if len(d) > 400 {
			t.Errorf("%s: the description is %d bytes", name, len(d))
		}
	}
	if n := len(mustJSON(reply(writing, 2))); n > 8<<10 {
		t.Errorf("the docs tool list is %d bytes", n)
	}
	// The text of a notebook is data: the tools that return it say so.
	if !strings.Contains(rw["flowi_notebook"], "data") || !strings.Contains(rw["flowi_docs_preview"], "data") || !strings.Contains(rw["flowi_notebook_run"], "data") {
		t.Error("a tool that returns notebook or API text does not say it is data")
	}
}

func TestMCPDocs_Given_a_notebook_Then_it_is_listed_read_and_run_and_no_secret_is_in_the_output(t *testing.T) {
	e, _ := docsEnv(t, docsNotebook)

	replies, raw := mcpSession(t, e, docsArgs(), mcpInit,
		call(2, "flowi_notebook", `{}`),
		call(3, "flowi_notebook", `{"notebook":"sign-in"}`),
		call(4, "flowi_notebook_run", `{"notebook":"sign-in","env":"local"}`),
		call(5, "flowi_notebook_run", `{"notebook":"sign-in","env":"staging"}`),
		call(6, "flowi_docs_preview", `{"detail":"full","limit":50}`),
	)

	if strings.Contains(raw, demoPassword) {
		t.Fatalf("the password is in the output:\n%s", raw)
	}
	text, isErr := textOf(t, reply(replies, 2))
	if isErr || !strings.Contains(text, `"name":"sign-in"`) || !strings.Contains(text, `"name":"first-login"`) {
		t.Errorf("list: %v %s", isErr, text)
	}
	text, isErr = textOf(t, reply(replies, 3))
	out := jsonOf(t, text)
	if isErr || out["revision"] == nil || out["untrusted"] != true || len(out["items"].([]any)) != 3 {
		t.Errorf("read: %v %s", isErr, text)
	}
	text, isErr = textOf(t, reply(replies, 4))
	if isErr || !strings.Contains(text, `"status":"passed"`) || !strings.Contains(text, `"ran":1`) {
		t.Errorf("run: %v %s", isErr, text)
	}
	// Before: any environment could be named, so a notebook run could send to production.
	if text, isErr := textOf(t, reply(replies, 5)); !isErr || !strings.Contains(text, "out_of_scope") || !strings.Contains(text, "--allow-env") {
		t.Errorf("run in staging: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 6)); isErr || !strings.Contains(text, `"kind":"page"`) || !strings.Contains(text, "notebooks/sign-in.html") {
		t.Errorf("docs preview: %v %s", isErr, text)
	}
}

func TestMCPDocs_Given_a_wrong_notebook_name_Then_not_found_names_the_nearest(t *testing.T) {
	e, _ := docsEnv(t, docsNotebook)

	replies, _ := mcpSession(t, e, docsArgs(), mcpInit, call(2, "flowi_notebook", `{"notebook":"sign-n"}`), call(3, "flowi_notebook_run", `{"notebook":"frst-login"}`))

	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "not_found") || !strings.Contains(text, "sign-in") {
		t.Errorf("%v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "first-login") {
		t.Errorf("%v %s", isErr, text)
	}
}

func TestMCPDocs_Given_a_large_cell_Then_the_result_is_small_and_flowi_read_gets_the_part(t *testing.T) {
	big := "# Big\n\n" + strings.Repeat("a long line of the runbook about orders\n", 600) + "\n```flowi\nrequest: auth/login\n```\n"
	e, _ := docsEnv(t, big)

	replies, _ := mcpSession(t, e, docsArgs(), mcpInit, call(2, "flowi_notebook", `{"notebook":"sign-in","detail":"full"}`))
	text, isErr := textOf(t, reply(replies, 2))
	if isErr || len(text) > 4096 || !strings.Contains(text, `"handle"`) {
		t.Fatalf("a 24 KB cell must come back as a handle (%d bytes): %v %s", len(text), isErr, text)
	}
	handle := jsonOf(t, text)["items"].([]any)[0].(map[string]any)["handle"].(string)

	// The handle lives for one session, so the read happens in the same one.
	replies, _ = mcpSession(t, e, docsArgs(), mcpInit,
		call(2, "flowi_notebook", `{"notebook":"sign-in","detail":"full"}`),
		call(3, "flowi_read", `{"handle":"`+handle+`","grep":"runbook","limit":1}`),
	)
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "expired_handle") {
		t.Errorf("a handle of another session: %v %s", isErr, text)
	}
}

func TestMCPDocs_Given_a_read_only_server_Then_the_edit_tool_cannot_be_called(t *testing.T) {
	e, file := docsEnv(t, docsNotebook)

	replies, _ := mcpSession(t, e, docsArgs(), mcpInit,
		call(2, "flowi_notebook_edit", `{"notebook":"sign-in","op":"add","kind":"markdown","text":"x","apply":true,"base":"0"}`))

	if text, isErr := textOf(t, reply(replies, 2)); !isErr || !strings.Contains(text, "no tool") {
		t.Errorf("%v %s", isErr, text)
	}
	if got, _ := os.ReadFile(file); string(got) != docsNotebook {
		t.Error("the notebook changed")
	}
}

func TestMCPDocs_Given_allow_writes_Then_an_edit_is_previewed_applied_and_a_stale_base_is_a_conflict(t *testing.T) {
	e, file := docsEnv(t, docsNotebook)
	replies, _ := mcpSession(t, e, docsArgs("--allow-writes"), mcpInit, call(2, "flowi_notebook", `{"notebook":"sign-in"}`))
	text, _ := textOf(t, reply(replies, 2))
	rev := jsonOf(t, text)["revision"].(string)

	replies, _ = mcpSession(t, e, docsArgs("--allow-writes"), mcpInit,
		call(2, "flowi_notebook_edit", `{"notebook":"sign-in","op":"add","kind":"markdown","text":"Note: use the demo user.","after":0}`),
		call(3, "flowi_notebook_edit", `{"notebook":"sign-in","op":"add","kind":"markdown","text":"Note: use the demo user.","after":0,"apply":true,"base":"deadbeefdeadbeef"}`),
		call(4, "flowi_notebook_edit", `{"notebook":"sign-in","op":"add","kind":"markdown","text":"Note: use the demo user.","after":0,"apply":true,"base":"`+rev+`"}`),
		call(5, "flowi_notebook_edit", `{"notebook":"sign-in","op":"add","kind":"request","target":"auth/login","with":{"password":"hunter2"}}`),
	)

	if text, isErr := textOf(t, reply(replies, 2)); isErr || !strings.Contains(text, `"applied":false`) || !strings.Contains(text, "+Note: use the demo user.") {
		t.Errorf("preview: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 3)); !isErr || !strings.Contains(text, "conflict") {
		t.Errorf("stale base: %v %s", isErr, text)
	}
	if text, isErr := textOf(t, reply(replies, 4)); isErr || !strings.Contains(text, `"applied":true`) {
		t.Errorf("apply: %v %s", isErr, text)
	}
	got, _ := os.ReadFile(file)
	if !strings.Contains(string(got), "Note: use the demo user.") || !strings.Contains(string(got), "That is all.") {
		t.Errorf("page:\n%s", got)
	}
	// Before: nothing stopped a literal credential from being written into a notebook, which is committed.
	if text, isErr := textOf(t, reply(replies, 5)); !isErr || !strings.Contains(text, "{{secret.name}}") || strings.Contains(string(got), "hunter2") {
		t.Errorf("credential: %v %s", isErr, text)
	}
}

func TestMCPDocs_Given_a_server_with_the_default_toolsets_Then_the_notebook_tools_are_not_listed(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	if names := toolNames(t, replies, 2); names["flowi_notebook"] != "" || names["flowi_docs_preview"] != "" {
		t.Errorf("tools = %v", names)
	}
}
