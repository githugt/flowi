// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
)

// authorHarness is the author tools over the example collection, called the way the server calls them.
type authorHarness struct {
	t     *testing.T
	w     *Workspace
	tools map[string]mcp.Tool
	root  string
	last  string // the text of the last answer, as the model reads it
}

func newAuthorHarness(t *testing.T, o MCPOptions) *authorHarness {
	t.Helper()
	w := demoWorkspace(t)
	o.Collection = "User creation"
	o.Toolsets = []string{ToolsetAuthor}
	m, err := newMCPTools(w, o)
	if err != nil {
		t.Fatal(err)
	}
	h := &authorHarness{t: t, w: w, tools: map[string]mcp.Tool{}, root: w.Collections().List()[0].Root}
	for _, tool := range m.tools() {
		h.tools[tool.Name] = tool
	}
	return h
}

func (h *authorHarness) call(tool string, args map[string]any) (map[string]any, *mcp.Failure) {
	h.t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.tools[tool].Handler(h.t.Context(), raw)
	if err != nil {
		var f *mcp.Failure
		if !errors.As(err, &f) {
			h.t.Fatalf("%s: not a failure: %v", tool, err)
		}
		return nil, f
	}
	h.last = res.Text
	var out map[string]any
	if err := json.Unmarshal([]byte(res.Text), &out); err != nil {
		h.t.Fatalf("%s: %v: %s", tool, err, res.Text)
	}
	return out, nil
}

func (h *authorHarness) mustCall(tool string, args map[string]any) map[string]any {
	h.t.Helper()
	out, f := h.call(tool, args)
	if f != nil {
		h.t.Fatalf("%s failed: %s", tool, f.Text())
	}
	return out
}

func (h *authorHarness) file(rel string) string {
	h.t.Helper()
	data, err := os.ReadFile(filepath.Join(h.root, filepath.FromSlash(rel)))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(data)
}

func (h *authorHarness) exists(rel string) bool {
	_, err := os.Stat(filepath.Join(h.root, filepath.FromSlash(rel)))
	return err == nil
}

func pingSpec() map[string]any {
	return map[string]any{"kind": "request", "path": "system/ping", "method": "get", "url": "{{env.base_url}}/v1/ping",
		"headers": map[string]string{"Accept": "application/json", "Authorization": "Bearer {{secret.password}}"},
		"checks":  []string{"status == 200"}, "extract": []map[string]any{{"name": "pong", "from": "body", "path": "$.pong"}}}
}

func with(m map[string]any, kv ...any) map[string]any {
	out := map[string]any{}
	for k, v := range m {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func TestAuthorCreate_Given_a_request_spec_Then_the_preview_writes_nothing_and_apply_lands_the_same_bytes(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})

	preview := h.mustCall("flowi_create", pingSpec())
	written := h.exists("requests/system/ping.req.yaml")
	applied := h.mustCall("flowi_create", with(pingSpec(), "apply", true))

	if written {
		t.Fatal("the preview wrote the file")
	}
	content, _ := preview["content"].(string)
	if !strings.Contains(content, "{{env.base_url}}/v1/ping") || !strings.Contains(content, "method: GET") || !strings.Contains(content, "id: ") {
		t.Fatalf("the preview does not show the file:\n%s", content)
	}
	// Before: a created request got its id when it was written, so a preview could not be the file.
	if got := h.file("requests/system/ping.req.yaml"); got != content {
		t.Fatalf("the file is not what the preview showed.\npreview:\n%s\nfile:\n%s", content, got)
	}
	if applied["applied"] != true || applied["revision"] != preview["revision"] || applied["path"] != "system/ping" {
		t.Errorf("apply: %v", applied)
	}
	if _, f := h.call("flowi_create", with(pingSpec(), "apply", true)); f == nil || f.Code != mcp.CodeConflict {
		t.Errorf("creating the same path again: %+v", f)
	}
}

func TestAuthorCreate_Given_a_flow_spec_Then_the_flow_is_written_with_references_by_id_and_validates(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	spec := map[string]any{"kind": "flow", "path": "smoke/login-check", "description": "Log in and verify.",
		"inputs": []map[string]any{{"name": "email", "default": "ada@example.com"}},
		"nodes": []map[string]any{
			{"request": "auth/login", "with": map[string]string{"email": "{{inputs.email}}"}},
			{"request": "auth/verify", "id": "verify", "with": map[string]string{"token": "{{nodes.login.token}}", "subject": "{{nodes.login.subject}}", "code": "123456"}},
		}}

	preview := h.mustCall("flowi_create", spec)
	applied := h.mustCall("flowi_create", with(spec, "apply", true))

	file := h.file("flows/smoke/login-check.arazzo.yaml")
	if file != preview["content"] {
		t.Errorf("the flow file differs from the preview:\n%s", file)
	}
	for _, want := range []string{"01JA0000000000000000000010", "path: auth/login", "id: login", "id: verify"} {
		if !strings.Contains(file, want) {
			t.Errorf("the flow file lacks %q:\n%s", want, file)
		}
	}
	if applied["applied"] != true || applied["problems"] != nil {
		t.Errorf("a valid flow was reported with problems: %v", applied)
	}
}

func TestAuthorCreate_Given_a_step_with_a_request_that_does_not_exist_Then_not_found_with_the_nearest_path(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})

	_, f := h.call("flowi_create", map[string]any{"kind": "flow", "path": "x/y", "nodes": []map[string]any{{"request": "auth/logn"}}})

	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) == 0 || f.Suggest[0] != "auth/login" {
		t.Errorf("%+v", f)
	}
	if h.exists("flows/x/y.arazzo.yaml") {
		t.Error("a flow with a missing request was written")
	}
}

func TestAuthorCreate_Given_a_field_the_spec_does_not_have_Then_invalid_arguments_names_the_nearest(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})

	_, f := h.call("flowi_create", map[string]any{"kind": "request", "path": "a/b", "url": "x", "extract": []map[string]any{{"name": "t", "pth": "$.x"}}})

	if f == nil || f.Code != mcp.CodeInvalidArguments || len(f.Suggest) == 0 || f.Suggest[0] != "path" {
		t.Errorf("%+v", f)
	}
}

func TestAuthorCreate_Given_a_named_authentication_that_does_not_exist_Then_not_found_and_no_credential_is_taken(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})

	_, f := h.call("flowi_create", with(pingSpec(), "auth", "partner-api"))

	if f == nil || f.Code != mcp.CodeNotFound || !strings.Contains(f.Message, "never holds a credential") {
		t.Errorf("%+v", f)
	}
}

func TestAuthorCreate_Given_an_unknown_environment_variable_style_error_in_the_spec_Then_the_preview_reports_the_problem_and_apply_is_refused(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	spec := with(pingSpec(), "path", "system/bad", "status", "no-such-status")

	preview := h.mustCall("flowi_create", spec)
	_, f := h.call("flowi_create", with(spec, "apply", true))

	problems, _ := preview["problems"].([]any)
	if len(problems) == 0 {
		t.Fatalf("the preview did not report what the file would cause: %v", preview)
	}
	if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Message, "nothing was written") {
		t.Errorf("apply: %+v", f)
	}
	if h.exists("requests/system/bad.req.yaml") {
		t.Error("a request that would break the collection was written")
	}
}

func TestAuthorPaths_Given_a_name_that_could_leave_the_collection_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	outside := filepath.Join(filepath.Dir(h.root), "escaped.req.yaml")
	for _, bad := range []string{"../escaped", "../../escaped", "a/../../escaped", "/etc/escaped", "/tmp/escaped", "~/escaped", ".hidden/x", "a/.hidden", "a//b", "a\\..\\b", "C:\\escaped", "C:/escaped", "", ".", "..", "a/./b"} {
		for _, kind := range []string{"request", "flow"} {
			_, f := h.call("flowi_create", map[string]any{"kind": kind, "path": bad, "url": "{{env.base_url}}/x", "apply": true})

			// Before: a path was only checked by the writers; this tool says why and lists what is allowed.
			if f == nil || (f.Code != mcp.CodeInvalidArguments && f.Code != mcp.CodeOutOfScope) {
				t.Errorf("%s %q: %+v", kind, bad, f)
			}
		}
		_, f := h.call("flowi_edit", map[string]any{"request": bad, "ops": []map[string]any{{"op": "set_name", "value": "x"}}})
		if f == nil {
			t.Errorf("edit of %q was accepted", bad)
		}
		_, f = h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": []map[string]any{{"op": "rename", "value": bad}}})
		if f == nil || (f.Code != mcp.CodeInvalidArguments && f.Code != mcp.CodeOutOfScope) {
			t.Errorf("rename to %q: %+v", bad, f)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Fatal("a file was written outside the collection")
	}
}

func TestAuthorPaths_Given_a_folder_that_is_a_symbolic_link_Then_nothing_is_written_through_it(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("links need privileges on Windows")
	}
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(h.root, "requests", "linked")); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}

	_, f := h.call("flowi_create", map[string]any{"kind": "request", "path": "linked/x", "url": "{{env.base_url}}/x", "apply": true})

	entries, _ := os.ReadDir(elsewhere)
	if f == nil || f.Code != mcp.CodeOutOfScope || len(entries) != 0 {
		t.Errorf("%+v, %d files went through the link", f, len(entries))
	}
}

func TestAuthorCredentials_Given_a_literal_credential_in_any_field_Then_it_is_refused_with_the_secret_reference_and_never_echoed(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	jwt := "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiJhZGEifQ.c2lnbmF0dXJl"
	cases := map[string]map[string]any{
		"authorization header": with(pingSpec(), "headers", map[string]string{"Authorization": "Bearer " + jwt}),
		"api key header":       with(pingSpec(), "headers", map[string]string{"X-Api-Key": "plainly-not-a-reference"}),
		"token pattern":        with(pingSpec(), "headers", map[string]string{"X-Note": "ghp_abcdefghijklmnopqrstuvwxyz0123456789"}),
		"query parameter":      with(pingSpec(), "query", map[string]string{"access_token": "abc123def456"}),
		"url parameter":        with(pingSpec(), "url", "{{env.base_url}}/v1/ping?api_key=abc123def456"),
		"url userinfo":         with(pingSpec(), "url", "https://ada:hunter2hunter2@example.com/x"),
		"json body key":        with(pingSpec(), "body", `{"user":"ada","password":"hunter2hunter2"}`),
		"form body":            with(pingSpec(), "body", "client_secret=hunter2hunter2&x=1"),
		"description":          with(pingSpec(), "description", "use "+jwt),
		"flow input default":   {"kind": "flow", "path": "f/c", "inputs": []map[string]any{{"name": "api_key", "default": "abcdef123456"}}},
		"flow step with":       {"kind": "flow", "path": "f/d", "nodes": []map[string]any{{"request": "auth/login", "with": map[string]string{"password": "hunter2hunter2"}}}},
	}
	for name, spec := range cases {
		spec["apply"] = true

		_, f := h.call("flowi_create", spec)

		if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Text(), "{{secret.") || !strings.Contains(f.Text(), "flowi secret set") {
			t.Errorf("%s: %+v", name, f)
			continue
		}
		for _, leaked := range []string{jwt, "hunter2", "abc123def456", "plainly-not-a-reference", "abcdef123456", "ghp_abc"} {
			if strings.Contains(f.Text(), leaked) {
				t.Errorf("%s: the failure repeats the credential %q", name, leaked)
			}
		}
	}
	if h.exists("requests/system/ping.req.yaml") {
		t.Error("a request with a credential was written")
	}
}

func TestAuthorCredentials_Given_references_and_ordinary_values_Then_they_are_accepted(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	spec := with(pingSpec(), "headers", map[string]string{"Authorization": "Bearer {{secret.password}}", "X-Api-Key": "{{secret.api_key}}", "Accept": "application/json", "Cookie": "sid={{vars.sid}}"},
		"description", "Basic authentication check for the author toolset", "body", `{"token":"{{vars.token}}","note":"hello"}`)

	out, f := h.call("flowi_create", spec)

	if f != nil || out["content"] == nil {
		t.Fatalf("%+v %v", f, out)
	}
}

func TestAuthorEdit_Given_ops_Then_the_preview_is_a_diff_and_apply_needs_its_base_and_lands_the_same_bytes(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	ops := []map[string]any{
		{"op": "set_url", "value": "{{env.base_url}}/v1/signin"},
		{"op": "set_header", "key": "X-Trace", "value": "{{$uuid-v4}}"},
		{"op": "add_check", "value": "status == 200"},
		{"op": "set_description", "value": "Sign in."},
	}
	before := h.file("requests/auth/login.req.yaml")

	preview := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "version": "1", "ops": ops})
	unchanged := h.file("requests/auth/login.req.yaml")
	_, noBase := h.call("flowi_edit", map[string]any{"request": "auth/login", "version": "1", "ops": ops, "apply": true})
	applied := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "version": "1", "ops": ops, "apply": true, "base": preview["base"]})

	diff, _ := preview["diff"].(string)
	if unchanged != before {
		t.Fatal("the preview wrote the file")
	}
	if !strings.Contains(diff, "-    url: \"{{env.base_url}}/v1/login\"") || !strings.Contains(diff, "+    url: \"{{env.base_url}}/v1/signin\"") || !strings.HasPrefix(diff, "--- a/requests/auth/login.req.yaml") {
		t.Errorf("the diff:\n%s", diff)
	}
	if noBase == nil || noBase.Code != mcp.CodeInvalidArguments || !strings.Contains(noBase.Message, "base") {
		t.Errorf("apply without base: %+v", noBase)
	}
	after := h.file("requests/auth/login.req.yaml")
	if got := unifiedDiff("requests/auth/login.req.yaml", "requests/auth/login.req.yaml", before, after); got != diff {
		t.Errorf("the file on disk does not match the preview's diff.\npreview:\n%s\nreal:\n%s", diff, got)
	}
	if applied["applied"] != true || applied["revision"] != preview["revision"] || applied["note"] == nil {
		t.Errorf("apply: %v", applied)
	}
	if !strings.Contains(after, "id: 01JA0000000000000000000010") {
		t.Error("the request lost its id")
	}
}

func TestAuthorEdit_Given_a_file_that_changed_since_the_preview_Then_conflict_and_nothing_is_overwritten(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	ops := []map[string]any{{"op": "set_name", "value": "Login v2"}}
	preview := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "ops": ops})
	file := filepath.Join(h.root, "requests", "auth", "login.req.yaml")
	data, _ := os.ReadFile(file)
	changed := strings.Replace(string(data), "name: Login", "name: Changed by hand", 1)
	if err := os.WriteFile(file, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}

	// Before: the base revision did not exist, so the second step overwrote whatever had changed in between.
	_, f := h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": ops, "apply": true, "base": preview["base"]})

	now, _ := os.ReadFile(file)
	if f == nil || f.Code != mcp.CodeConflict || string(now) != changed {
		t.Errorf("%+v; file kept: %v", f, string(now) == changed)
	}
}

func TestAuthorEdit_Given_an_edit_that_breaks_a_flow_that_reads_it_Then_the_consumer_is_listed_first(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	ops := []map[string]any{{"op": "remove_extract", "key": "token"}}

	// The flows run version 2 of the login request: an edit of version 1 breaks none of them.
	preview := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "version": "2", "ops": ops})
	applied := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "version": "2", "ops": ops, "base": preview["base"], "apply": true})

	for name, out := range map[string]map[string]any{"preview": preview, "applied": applied} {
		broken, _ := out["broken_consumers"].([]any)
		if len(broken) == 0 {
			t.Errorf("%s did not list the consumers that read the removed value: %v", name, out)
			continue
		}
		first, _ := broken[0].(map[string]any)
		if first["flow"] == nil || first["new"] != true {
			t.Errorf("%s: %v", name, first)
		}
	}
	if i, j := strings.Index(h.last, "broken_consumers"), strings.Index(h.last, `"applied"`); i < 0 || j < 0 || i > j {
		t.Errorf("the broken consumers must come before the rest: %s", h.last)
	}
}

func TestAuthorEdit_Given_a_rename_Then_the_file_moves_and_flows_that_use_it_still_resolve_by_id(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	ops := []map[string]any{{"op": "rename", "value": "auth/signin"}}

	preview := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "ops": ops})
	applied := h.mustCall("flowi_edit", map[string]any{"request": "auth/login", "ops": ops, "base": preview["base"], "apply": true})

	if preview["renamed_from"] != "auth/login" || !strings.Contains(preview["diff"].(string), "+++ b/requests/auth/signin.req.yaml") {
		t.Errorf("preview: %v", preview)
	}
	if h.exists("requests/auth/login.req.yaml") || !h.exists("requests/auth/signin.req.yaml") {
		t.Error("the file did not move")
	}
	if applied["file"] != "requests/auth/signin.req.yaml" {
		t.Errorf("%v", applied)
	}
	if errs := h.w.Maintenance().Validate(); errs.HasErrors() {
		t.Errorf("the rename broke the collection: %v", errs)
	}
	if _, f := h.call("flowi_edit", map[string]any{"request": "auth/signin", "ops": []map[string]any{{"op": "rename", "value": "auth/verify"}}}); f == nil || f.Code != mcp.CodeConflict {
		t.Errorf("rename onto an existing path: %+v", f)
	}
}

func TestAuthorEdit_Given_a_flow_Then_nodes_are_added_and_removed_and_a_step_others_wait_for_stays(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	h.mustCall("flowi_create", map[string]any{"kind": "flow", "path": "smoke/two", "apply": true, "nodes": []map[string]any{
		{"id": "one", "request": "auth/login"}, {"id": "two", "request": "auth/verify", "needs": []string{"one"}}}})
	ops := []map[string]any{{"op": "add_node", "node": map[string]any{"id": "three", "request": "onboarding/form-page-1"}, "after": "two"}, {"op": "set_description", "value": "Three steps."}}

	preview := h.mustCall("flowi_edit", map[string]any{"flow": "smoke/two", "ops": ops})
	h.mustCall("flowi_edit", map[string]any{"flow": "smoke/two", "ops": ops, "base": preview["base"], "apply": true})
	file := h.file("flows/smoke/two.arazzo.yaml")
	_, waited := h.call("flowi_edit", map[string]any{"flow": "smoke/two", "ops": []map[string]any{{"op": "remove_node", "key": "one"}}})
	removed := h.mustCall("flowi_edit", map[string]any{"flow": "smoke/two", "ops": []map[string]any{{"op": "remove_node", "key": "three"}}})

	if !strings.Contains(file, "id: three") || !strings.Contains(file, "Three steps.") {
		t.Errorf("the flow after the edit:\n%s", file)
	}
	if waited == nil || !strings.Contains(waited.Message, "wait for it") {
		t.Errorf("removing a step another waits for: %+v", waited)
	}
	if removed["changed"] != true || removed["applied"] != false {
		t.Errorf("a preview of a removal: %v", removed)
	}
}

func TestAuthorEdit_Given_a_wrong_name_or_op_Then_the_failure_names_the_nearest(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	ok := []map[string]any{{"op": "set_name", "value": "x"}}

	_, request := h.call("flowi_edit", map[string]any{"request": "auth/logn", "ops": ok})
	_, op := h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": []map[string]any{{"op": "set_ulr", "value": "x"}}})
	_, header := h.call("flowi_edit", map[string]any{"request": "auth/login", "version": "1", "ops": []map[string]any{{"op": "remove_header", "key": "Content-Typ"}}})
	_, version := h.call("flowi_edit", map[string]any{"request": "auth/login", "version": "9", "ops": ok})
	_, both := h.call("flowi_edit", map[string]any{"ops": ok})

	if request == nil || request.Code != mcp.CodeNotFound || len(request.Suggest) == 0 || request.Suggest[0] != "auth/login" {
		t.Errorf("request: %+v", request)
	}
	if op == nil || op.Code != mcp.CodeInvalidArguments || len(op.Suggest) == 0 || op.Suggest[0] != "set_url" {
		t.Errorf("op: %+v", op)
	}
	if header == nil || header.Code != mcp.CodeNotFound || len(header.Suggest) == 0 || header.Suggest[0] != "Content-Type" {
		t.Errorf("header: %+v", header)
	}
	if version == nil || version.Code != mcp.CodeNotFound || len(version.Suggest) == 0 {
		t.Errorf("version: %+v", version)
	}
	if both == nil || both.Code != mcp.CodeInvalidArguments {
		t.Errorf("neither request nor flow: %+v", both)
	}
}

func TestAuthorEdit_Given_a_literal_credential_in_an_op_Then_it_is_refused(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	before := h.file("requests/auth/login.req.yaml")

	_, header := h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": []map[string]any{{"op": "set_header", "key": "Authorization", "value": "Bearer abcdefghijklmnop1234"}}})
	_, body := h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": []map[string]any{{"op": "set_body", "value": `{"password":"hunter2hunter2"}`}}})

	for name, f := range map[string]*mcp.Failure{"header": header, "body": body} {
		if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Text(), "{{secret.") {
			t.Errorf("%s: %+v", name, f)
		}
	}
	if h.file("requests/auth/login.req.yaml") != before {
		t.Error("the file changed")
	}
}

func TestAuthorEdit_Given_a_file_with_comments_Then_it_is_not_rewritten(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	file := filepath.Join(h.root, "requests", "config.req.yaml")
	data, _ := os.ReadFile(file)
	if err := os.WriteFile(file, append([]byte("# keep me\n"), data...), 0o644); err != nil {
		t.Fatal(err)
	}

	_, f := h.call("flowi_edit", map[string]any{"request": "config", "ops": []map[string]any{{"op": "set_name", "value": "x"}}})

	now, _ := os.ReadFile(file)
	if f == nil || f.Code != mcp.CodeNeedsConfirm || !strings.HasPrefix(string(now), "# keep me") {
		t.Errorf("%+v", f)
	}
}

func TestAuthorTools_Given_a_read_only_server_Then_they_are_listed_with_no_arguments_and_every_call_fails_with_read_only(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{})

	_, create := h.call("flowi_create", map[string]any{})
	_, edit := h.call("flowi_edit", map[string]any{"request": "auth/login", "ops": []map[string]any{{"op": "set_name", "value": "x"}}})

	for name, f := range map[string]*mcp.Failure{"create": create, "edit": edit} {
		if f == nil || f.Code != mcp.CodeReadOnly || !strings.Contains(f.Message, "--allow-writes") {
			t.Errorf("%s: %+v", name, f)
		}
	}
	for _, name := range []string{"flowi_create", "flowi_edit"} {
		tool := h.tools[name]
		props, _ := tool.InputSchema["properties"].(map[string]any)
		if len(props) != 0 || !strings.Contains(tool.Description, "--allow-writes") || len(tool.Gated) == 0 {
			t.Errorf("%s while read-only: %d properties, %q", name, len(props), tool.Description)
		}
	}
	if h.exists("requests/system/ping.req.yaml") {
		t.Error("a read-only server wrote a file")
	}
}

func TestAuthorTools_Then_no_tool_and_no_op_deletes_and_the_descriptions_stay_short(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})

	for name, tool := range h.tools {
		if strings.Contains(strings.ToLower(name), "delete") || strings.Contains(strings.ToLower(name), "remove") {
			t.Errorf("a tool that deletes: %s", name)
		}
		if len(tool.Description) >= 400 {
			t.Errorf("%s: description of %d characters", name, len(tool.Description))
		}
	}
	for _, ops := range []map[string]string{requestOps(), flowOps()} {
		for op := range ops {
			if strings.Contains(op, "delete") || op == "remove_request" || op == "remove_flow" {
				t.Errorf("an op that deletes a file: %s", op)
			}
		}
	}
}

func TestAuthorTools_Given_a_result_over_the_budget_Then_the_file_is_kept_under_a_handle_with_an_outline(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true, MaxOutput: 2048})
	lines := make([]string, 120)
	for i := range lines {
		lines[i] = `"field` + strings.Repeat("x", 10) + string(rune('a'+i%26)) + `": "value of the field number ` + string(rune('a'+i%26)) + `"`
	}
	body := "{" + strings.Join(lines, ",") + "}"

	preview := h.mustCall("flowi_create", with(pingSpec(), "body", body))

	handle, _ := preview["handle"].(string)
	if handle == "" || preview["content"] != nil || preview["outline"] == nil {
		t.Fatalf("a large file must be a handle and an outline, not inline text: %v", preview)
	}
	if n, _ := json.Marshal(preview); len(n) > 2048 {
		t.Errorf("the answer is %d bytes", len(n))
	}
}

func TestAuthorTools_Given_a_vault_value_in_the_spec_Then_it_never_appears_in_an_answer_or_a_failure(t *testing.T) {
	secret := "vault-value-0123456789"
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true, Environ: []string{"FLOWI_SECRET_LOCAL_PASSWORD=" + secret}})

	preview, f := h.call("flowi_create", with(pingSpec(), "description", "note: "+secret))
	_, missing := h.call("flowi_edit", map[string]any{"request": "no/such/" + secret, "ops": []map[string]any{{"op": "set_name", "value": "x"}}})

	text, _ := json.Marshal(preview)
	if f != nil || strings.Contains(string(text), secret) || !strings.Contains(string(text), "•") {
		t.Errorf("the preview: %v %s", f, text)
	}
	if missing == nil || strings.Contains(missing.Text(), secret) {
		t.Errorf("the failure repeats the secret: %+v", missing)
	}
}

func TestUnifiedDiff_Given_changes_far_apart_Then_two_hunks_with_three_lines_of_context(t *testing.T) {
	var a, b []string
	for i := range 30 {
		a = append(a, "line "+string(rune('A'+i%26))+string(rune('a'+i/26)))
	}
	b = append(b, a...)
	b[2] = "changed early"
	b[25] = "changed late"

	got := unifiedDiff("f", "f", strings.Join(a, "\n")+"\n", strings.Join(b, "\n")+"\n")

	if strings.Count(got, "@@ -") != 2 || !strings.Contains(got, "+changed early") || !strings.Contains(got, "+changed late") {
		t.Errorf("%s", got)
	}
	if unifiedDiff("f", "f", "same\n", "same\n") != "" {
		t.Error("equal texts have a diff")
	}
	if !strings.Contains(unifiedDiff("f", "f", "", "new\n"), "+new") {
		t.Error("a new file")
	}
}

func TestAuthorEdit_Given_flow_ops_for_with_when_inputs_outputs_and_rename_Then_the_flow_file_holds_each_change(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	h.mustCall("flowi_create", map[string]any{"kind": "flow", "path": "smoke/ops", "apply": true, "nodes": []map[string]any{
		{"id": "login", "request": "auth/login"}, {"id": "verify", "request": "auth/verify", "needs": []string{"login"}}}})
	ops := []map[string]any{
		{"op": "set_with", "key": "login", "with": map[string]any{"email": "{{inputs.email}}"}},
		{"op": "set_when", "key": "verify", "value": "login.response.status == 200"},
		{"op": "set_input", "input": map[string]any{"name": "email", "default": "ada@example.com"}},
		{"op": "set_output", "output": map[string]any{"name": "token", "value": "{{login.response.token}}"}},
		{"op": "set_tags", "values": []string{"smoke"}},
		{"op": "rename", "value": "smoke/renamed"},
	}

	preview := h.mustCall("flowi_edit", map[string]any{"flow": "smoke/ops", "ops": ops})
	h.mustCall("flowi_edit", map[string]any{"flow": "smoke/ops", "ops": ops, "base": preview["base"], "apply": true})

	file := h.file("flows/smoke/renamed.arazzo.yaml")
	for _, want := range []string{"{{inputs.email}}", "login.response.status == 200", "ada@example.com", "token", "smoke"} {
		if !strings.Contains(file, want) {
			t.Errorf("%q is not in the flow after the edit:\n%s", want, file)
		}
	}
	if _, err := os.Stat(filepath.Join(h.root, "flows", "smoke", "ops.arazzo.yaml")); err == nil {
		t.Error("the flow was renamed but the old file is still there")
	}

	removal := []map[string]any{{"op": "set_with", "key": "login", "with": map[string]any{}}, {"op": "remove_input", "key": "email"}, {"op": "remove_output", "key": "token"}}
	again := h.mustCall("flowi_edit", map[string]any{"flow": "smoke/renamed", "ops": removal})
	h.mustCall("flowi_edit", map[string]any{"flow": "smoke/renamed", "ops": removal, "base": again["base"], "apply": true})
	if after := h.file("flows/smoke/renamed.arazzo.yaml"); strings.Contains(after, "ada@example.com") {
		t.Errorf("the input is still there after remove_input:\n%s", after)
	}
}

func TestAuthorEdit_Given_a_flow_op_with_a_wrong_target_or_a_credential_Then_it_fails_with_the_nearest_and_writes_nothing(t *testing.T) {
	h := newAuthorHarness(t, MCPOptions{AllowWrites: true})
	h.mustCall("flowi_create", map[string]any{"kind": "flow", "path": "smoke/ops", "apply": true, "nodes": []map[string]any{{"id": "login", "request": "auth/login"}}})
	before := h.file("flows/smoke/ops.arazzo.yaml")
	edit := func(op map[string]any) *mcp.Failure {
		_, f := h.call("flowi_edit", map[string]any{"flow": "smoke/ops", "ops": []map[string]any{op}})
		return f
	}

	step := edit(map[string]any{"op": "set_with", "key": "logn", "with": map[string]any{"a": "b"}})
	secret := edit(map[string]any{"op": "set_with", "key": "login", "with": map[string]any{"password": "hunter2hunter2"}})
	noKey := edit(map[string]any{"op": "set_when", "value": "x"})
	input := edit(map[string]any{"op": "remove_input", "key": "nope"})
	output := edit(map[string]any{"op": "remove_output", "key": "nope"})
	escape := edit(map[string]any{"op": "rename", "value": "../../escape"})

	if step == nil || step.Code != mcp.CodeNotFound || len(step.Suggest) == 0 || step.Suggest[0] != "login" {
		t.Errorf("a misspelled step: %+v", step)
	}
	if secret == nil || !strings.Contains(secret.Text(), "{{secret.") || strings.Contains(secret.Text(), "hunter2hunter2") {
		t.Errorf("a literal credential: %+v", secret)
	}
	if noKey == nil || noKey.Code != mcp.CodeInvalidArguments {
		t.Errorf("a step op with no key: %+v", noKey)
	}
	if input == nil || input.Code != mcp.CodeNotFound || output == nil || output.Code != mcp.CodeNotFound {
		t.Errorf("an input or output that is not there: %+v %+v", input, output)
	}
	if escape == nil {
		t.Error("a rename that leaves the collection was accepted")
	}
	if h.file("flows/smoke/ops.arazzo.yaml") != before {
		t.Error("a refused edit changed the flow")
	}
}
