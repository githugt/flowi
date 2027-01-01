// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/examples"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
)

// A fake credential: obviously not a real one, and never to appear in a tool's output.
const exploreFakeToken = "fake-token-do-not-show-123"

type exploreFixture struct {
	t     *testing.T
	m     *mcpTools
	tools map[string]mcp.Tool
	w     *Workspace
	c     model.Collection
	dir   string
}

// newExploreFixture opens a workspace with the user-creation example mounted, plus the extra files (path to content,
// relative to the collection), and the explore tools over it.
func newExploreFixture(t *testing.T, o MCPOptions, extra map[string]string, environ ...string) *exploreFixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "shop")
	err := fs.WalkDir(examples.UserCreation(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(examples.UserCreation(), p)
		if err != nil {
			return err
		}
		return writeExploreFile(filepath.Join(dir, filepath.FromSlash(p)), string(data))
	})
	if err != nil {
		t.Fatal(err)
	}
	for p, content := range extra {
		if err := writeExploreFile(filepath.Join(dir, filepath.FromSlash(p)), content); err != nil {
			t.Fatal(err)
		}
	}
	w := newEnv(t, environ...).open(t)
	mustMount(t, w, dir)
	o.Environ = environ
	m, err := newMCPTools(w, o)
	if err != nil {
		t.Fatal(err)
	}
	x := &exploreFixture{t: t, m: m, tools: map[string]mcp.Tool{}, w: w, dir: dir}
	for _, tool := range m.tools() {
		x.tools[tool.Name] = tool
	}
	c, f := m.scope.pinned()
	if f != nil {
		t.Fatal(f)
	}
	x.c = c
	return x
}

func writeExploreFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// call runs a tool with JSON arguments and returns its text, or the failure it gave.
func (x *exploreFixture) call(tool, args string) (string, *mcp.Failure) {
	x.t.Helper()
	tl, ok := x.tools[tool]
	if !ok {
		x.t.Fatalf("tool %s is not offered", tool)
	}
	res, err := tl.Handler(context.Background(), json.RawMessage(args))
	if err != nil {
		return "", mcp.AsFailure(err)
	}
	return res.Text, nil
}

func (x *exploreFixture) ok(tool, args string) string {
	x.t.Helper()
	text, f := x.call(tool, args)
	if f != nil {
		x.t.Fatalf("%s %s: %s", tool, args, f.Text())
	}
	return text
}

func (x *exploreFixture) decode(tool, args string) map[string]any {
	x.t.Helper()
	var out map[string]any
	if err := json.Unmarshal([]byte(x.ok(tool, args)), &out); err != nil {
		x.t.Fatal(err)
	}
	return out
}

func exploreExtraRequests() map[string]string {
	return map[string]string{
		"requests/misc/zzz.req.yaml":       "id: 01JA00000000000000000000E1\nname: Login helper\ntags: [smoke]\nstatus: review\nversions:\n  \"1\":\n    method: GET\n    url: \"{{env.base_url}}/helper\"\n",
		"requests/reports/export.req.yaml": "id: 01JA00000000000000000000E2\nname: Export\ntags: [report]\nversions:\n  \"1\":\n    method: DELETE\n    url: \"{{env.base_url}}/login/export\"\n",
	}
}

func TestExploreTools_Given_the_explore_toolset_Then_every_tool_is_read_only_idempotent_and_has_no_gated_argument(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{Toolsets: []string{ToolsetExplore}}, nil)

	for _, name := range []string{"flowi_overview", "flowi_find", "flowi_get", "flowi_history"} {
		tl, ok := x.tools[name]
		if !ok {
			t.Fatalf("%s is not offered", name)
		}
		if !tl.ReadOnly || !tl.Idempotent || tl.OpenWorld || len(tl.Gated) > 0 {
			t.Errorf("%s: read-only %v, idempotent %v, open world %v, gated %v", name, tl.ReadOnly, tl.Idempotent, tl.OpenWorld, tl.Gated)
		}
		if len(tl.Description) > 400 {
			t.Errorf("%s: the description is %d bytes", name, len(tl.Description))
		}
		for _, banned := range []string{"apply", "save", "update", "base", "path", "collection"} {
			if _, has := tl.InputSchema["properties"].(map[string]any)[banned]; has {
				t.Errorf("%s offers the argument %q", name, banned)
			}
		}
	}
	for _, name := range callsAPI() {
		if strings.HasPrefix(name, "flowi_overview") || name == "flowi_find" || name == "flowi_get" || name == "flowi_history" {
			t.Errorf("%s sends and must not be an explore tool", name)
		}
	}
}

func TestOverview_Given_a_typical_collection_Then_it_is_under_1500_bytes_and_names_the_next_tools(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, exploreExtraRequests())

	text := x.ok("flowi_overview", `{}`)

	if len(text) > 1500 {
		t.Errorf("the overview is %d bytes:\n%s", len(text), text)
	}
	var out struct {
		Collection  string
		Counts      map[string]int
		AllowedEnvs []string `json:"allowed_envs"`
		Folders     []map[string]any
		Tags        []string
		Next        []string
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if out.Collection != "User creation" || out.Counts["requests"] != 19 || out.Counts["flows"] != 4 || out.Counts["notebooks"] != 4 {
		t.Errorf("counts: %+v", out)
	}
	if len(out.AllowedEnvs) != 1 || out.AllowedEnvs[0] != "local" {
		t.Errorf("allowed environments: %v", out.AllowedEnvs)
	}
	if len(out.Folders) == 0 || len(out.Tags) == 0 {
		t.Errorf("folders %v, tags %v", out.Folders, out.Tags)
	}
	joined := strings.Join(out.Next, "|")
	for _, tool := range []string{"flowi_find", "flowi_get", "flowi_history", "flowi_send"} {
		if !strings.Contains(joined, tool) {
			t.Errorf("next lacks %s: %v", tool, out.Next)
		}
	}
}

func TestOverview_Given_only_the_explore_toolset_Then_next_names_no_tool_that_is_off(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{Toolsets: []string{ToolsetExplore}}, nil)

	text := x.ok("flowi_overview", `{}`)

	// Before: a hint to a tool that is not listed makes a model call something that does not exist.
	if strings.Contains(text, "flowi_send") || strings.Contains(text, "flowi_run_flow") || strings.Contains(text, "flowi_validate") {
		t.Errorf("a hint names a tool that is off: %s", text)
	}
}

func TestOverview_Given_a_collection_with_many_folders_Then_the_tree_is_capped_and_says_so(t *testing.T) {
	extra := map[string]string{}
	for i := range 40 {
		for j := range 3 {
			extra[fmt.Sprintf("requests/area%02d/sub%d/r.req.yaml", i, j)] = fmt.Sprintf("id: 01JA0000000000000000A%02d%d\nversions:\n  \"1\":\n    method: GET\n    url: http://x.test/%d\n", i, j, i)
		}
	}
	x := newExploreFixture(t, MCPOptions{}, extra)

	text := x.ok("flowi_overview", `{}`)

	if len(text) > 3500 {
		t.Errorf("a large collection gives a %d byte overview", len(text))
	}
	if !strings.Contains(text, `"folders_omitted"`) {
		t.Errorf("the cap is not announced: %s", text)
	}
}

func TestFind_Given_text_Then_a_path_match_comes_before_a_name_match_before_a_url_match(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, exploreExtraRequests())

	out := x.decode("flowi_find", `{"text":"login","kind":"request"}`)

	var paths []string
	for _, it := range out["items"].([]any) {
		paths = append(paths, it.(map[string]any)["path"].(string))
	}
	want := []string{"auth/login", "misc/zzz", "reports/export"}
	if strings.Join(paths, ",") != strings.Join(want, ",") {
		t.Errorf("order %v, want %v", paths, want)
	}
}

func TestFind_Given_more_hits_than_the_limit_Then_it_pages_with_a_cursor_and_says_what_is_omitted(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, exploreExtraRequests())

	first := x.decode("flowi_find", `{"kind":"request","limit":3}`)
	second := x.decode("flowi_find", `{"kind":"request","limit":3,"cursor":"`+first["next_cursor"].(string)+`"}`)

	if first["total"] != float64(19) || len(first["items"].([]any)) != 3 || first["omitted"].(map[string]any)["items"] != float64(16) {
		t.Errorf("first page: %v", first)
	}
	if first["items"].([]any)[0].(map[string]any)["path"] == second["items"].([]any)[0].(map[string]any)["path"] {
		t.Error("the second page repeats the first")
	}
}

func TestFind_Given_tag_status_and_method_filters_Then_only_matching_requests_come_back(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, exploreExtraRequests())

	byTag := x.decode("flowi_find", `{"tag":"smoke"}`)
	byStatus := x.decode("flowi_find", `{"status":"review"}`)
	byMethod := x.decode("flowi_find", `{"method":"delete"}`)

	for name, out := range map[string]map[string]any{"tag": byTag, "status": byStatus, "method": byMethod} {
		if out["total"] != float64(1) {
			t.Errorf("%s: %v", name, out)
		}
	}
	if byMethod["items"].([]any)[0].(map[string]any)["path"] != "reports/export" {
		t.Errorf("method: %v", byMethod)
	}
}

func TestFind_Given_environments_Then_the_ones_not_allowed_say_so_and_no_value_is_shown(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)

	text := x.ok("flowi_find", `{"kind":"environment"}`)

	if !strings.Contains(text, `"name":"local"`) || !strings.Contains(text, `"name":"staging"`) || !strings.Contains(text, `"allowed":false`) {
		t.Errorf("%s", text)
	}
	if strings.Contains(text, "localhost") || strings.Contains(text, "10ms") {
		t.Errorf("an environment value is shown: %s", text)
	}
}

func TestFind_Given_a_misspelled_name_Then_not_found_names_the_closest_and_what_exists(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, exploreExtraRequests())

	_, f := x.call("flowi_find", `{"text":"auth/logn"}`)

	// Before: an empty list said nothing about what to ask for instead.
	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) == 0 || f.Suggest[0] != "auth/login" {
		t.Fatalf("%+v", f)
	}
	if !strings.Contains(f.Message, "tags") || !strings.Contains(f.Message, "methods") || len(f.Next) == 0 {
		t.Errorf("no facets or next call: %s", f.Text())
	}
}

func TestGet_Given_a_request_Then_the_summary_has_the_outline_and_the_flows_that_use_it(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	text := x.ok("flowi_get", `{"ref":"auth/login"}`)

	for _, want := range []string{`"method":"POST"`, `{{env.base_url}}/v1/login`, `"keys":["email","password"]`, `"logged-in (assert)"`, `"token"`, "user-creation", `"versions"`, `"default_version":"1"`} {
		if !strings.Contains(text, want) {
			t.Errorf("the summary lacks %s:\n%s", want, text)
		}
	}
	if len(text) > 2500 {
		t.Errorf("a summary of %d bytes", len(text))
	}
}

func TestGet_Given_a_version_Then_that_version_is_shown_and_an_unknown_one_names_the_real_ones(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	text := x.ok("flowi_get", `{"ref":"auth/login","version":"2"}`)
	_, f := x.call("flowi_get", `{"ref":"auth/login","version":"9"}`)

	if !strings.Contains(text, "/v2/login") || !strings.Contains(text, `"version":"2"`) {
		t.Errorf("%s", text)
	}
	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) != 2 {
		t.Errorf("%+v", f)
	}
}

func TestGet_Given_credentials_in_a_request_Then_neither_summary_nor_full_shows_them_but_references_stay(t *testing.T) {
	extra := map[string]string{"requests/vault/leaky.req.yaml": `id: 01JA00000000000000000000E3
name: Leaky
versions:
  "1":
    method: POST
    url: "https://user:` + exploreFakeToken + `@api.test/v1?api_key=` + exploreFakeToken + `&page=2"
    headers:
      Authorization: Bearer ` + exploreFakeToken + `
      X-Api-Key: "{{secret.api_key}}"
      Content-Type: application/json
    body:
      json: |
        { "user": "ada", "password": "` + exploreFakeToken + `", "note": "hello" }
    auth:
      type: bearer
      token: ` + exploreFakeToken + `
`}
	x := newExploreFixture(t, MCPOptions{}, extra)

	summary := x.ok("flowi_get", `{"ref":"vault/leaky"}`)
	full := x.ok("flowi_get", `{"ref":"vault/leaky","detail":"full"}`)

	// Before: a read of a request showed what the file said, credentials included.
	for name, text := range map[string]string{"summary": summary, "full": full} {
		if strings.Contains(text, exploreFakeToken) {
			t.Errorf("%s shows the credential:\n%s", name, text)
		}
	}
	if !strings.Contains(summary, `"Authorization":"(redacted)"`) || !strings.Contains(summary, "{{secret.api_key}}") || !strings.Contains(summary, "page=2") {
		t.Errorf("summary: %s", summary)
	}
	if !strings.Contains(full, "(redacted)") || !strings.Contains(full, "{{secret.api_key}}") || !strings.Contains(full, "hello") {
		t.Errorf("full: %s", full)
	}
}

func TestGet_Given_a_flow_Then_the_summary_lists_steps_requests_and_callers(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	out := x.decode("flowi_get", `{"ref":"user-creation"}`)

	if out["kind"] != "flow" || out["step_count"] != nil && len(out["steps"].([]any)) == 0 {
		t.Fatalf("%v", out)
	}
	text := x.ok("flowi_get", `{"ref":"shared/login"}`)
	if !strings.Contains(text, "auth/login") {
		t.Errorf("the requests a flow runs: %s", text)
	}
	if !strings.Contains(x.ok("flowi_get", `{"ref":"user-creation"}`), "auth/login") {
		t.Error("the steps do not name the request they run")
	}
}

func TestGet_Given_a_huge_definition_Then_full_comes_back_as_a_handle_and_flowi_read_slices_it(t *testing.T) {
	huge := strings.Repeat("lorem ipsum dolor sit amet ", 2000)
	extra := map[string]string{"requests/big/doc.req.yaml": "id: 01JA00000000000000000000E4\nname: Big\ndescription: " + huge + "\nversions:\n  \"1\":\n    method: GET\n    url: http://x.test/big\n"}
	x := newExploreFixture(t, MCPOptions{}, extra)

	out := x.decode("flowi_get", `{"ref":"big/doc","detail":"full"}`)

	if out["truncated"] != true || out["handle"] == nil || len(x.ok("flowi_get", `{"ref":"big/doc","detail":"full"}`)) > 4096 {
		t.Fatalf("a %d byte definition is not under a handle: %v", len(huge), out)
	}
	slice := x.ok("flowi_read", `{"handle":"`+out["handle"].(string)+`","path":"/definition/id"}`)
	if !strings.Contains(slice, "01JA00000000000000000000E4") {
		t.Errorf("flowi_read: %s", slice)
	}
}

func TestGet_Given_a_misspelled_ref_Then_not_found_suggests_the_nearest_and_the_search(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	_, f := x.call("flowi_get", `{"ref":"auth/logn"}`)

	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) == 0 || f.Suggest[0] != "auth/login" {
		t.Fatalf("%+v", f)
	}
	if len(f.Next) != 1 || f.Next[0].Tool != "flowi_find" {
		t.Errorf("next: %+v", f.Next)
	}
}

func TestGet_Given_a_path_that_is_a_request_and_a_flow_Then_it_is_ambiguous_with_a_call_for_each(t *testing.T) {
	extra := map[string]string{"requests/user-creation.req.yaml": "id: 01JA00000000000000000000E5\nversions:\n  \"1\":\n    method: GET\n    url: http://x.test/\n"}
	x := newExploreFixture(t, MCPOptions{}, extra)

	_, f := x.call("flowi_get", `{"ref":"user-creation"}`)
	text := x.ok("flowi_get", `{"ref":"user-creation","kind":"flow"}`)

	if f == nil || f.Code != mcp.CodeAmbiguous || len(f.Next) != 2 {
		t.Fatalf("%+v", f)
	}
	if !strings.Contains(text, `"kind":"flow"`) {
		t.Errorf("%s", text)
	}
}

func TestExploreTools_Given_several_collections_and_none_pinned_Then_every_tool_refuses_and_names_them(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)
	mustMount(t, x.w, copyCollection(t, "identity"))

	for _, tool := range []string{"flowi_overview", "flowi_find", "flowi_get", "flowi_history"} {
		_, f := x.call(tool, exploreArgsFor(tool))
		if f == nil || f.Code != mcp.CodeOutOfScope || len(f.Suggest) != 2 {
			t.Errorf("%s: %+v", tool, f)
		}
	}
}

func exploreArgsFor(tool string) string {
	if tool == "flowi_get" {
		return `{"ref":"auth/login"}`
	}
	return `{}`
}

func TestHistory_Given_saved_runs_Then_failing_ones_come_first_with_the_failed_step_names(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	flow := x.c.Flows[0]
	for _, f := range x.c.Flows {
		if f.Path == "user-creation" {
			flow = f
		}
	}
	writeRun(t, x, flow, "01JB00000000000000000000A1", "passed", "2026-12-01T10:00:00Z", "verify", "passed")
	writeRun(t, x, flow, "01JB00000000000000000000A2", "failed", "2026-12-01T09:00:00Z", "verify", "failed")
	writeRun(t, x, flow, "01JB00000000000000000000A3", "passed", "2026-12-01T11:00:00Z", "verify", "passed")

	out := x.decode("flowi_history", `{"ref":"user-creation"}`)

	items := out["items"].([]any)
	if len(items) != 3 {
		t.Fatalf("%v", out)
	}
	first := items[0].(map[string]any)
	if first["id"] != "01JB00000000000000000000A2" || first["status"] != "failed" || fmt.Sprint(first["failed_steps"]) != "[verify]" {
		t.Errorf("the failing run is not first: %v", first)
	}
	if items[1].(map[string]any)["id"] != "01JB00000000000000000000A3" {
		t.Errorf("then the newest: %v", items[1])
	}
}

func TestHistory_Given_a_run_id_Then_the_failed_steps_come_with_checks_and_a_handle_for_the_rest(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	flow := exploreFlowNamed(x, "user-creation")
	writeRun(t, x, flow, "01JB00000000000000000000A2", "failed", "2026-12-01T09:00:00Z", "verify", "failed")

	out := x.decode("flowi_history", `{"ref":"user-creation","run":"01JB00000000000000000000A2"}`)
	steps := out["steps"].([]any)
	slice := x.ok("flowi_read", `{"handle":"`+out["ref"].(string)+`","path":"/Steps/verify/Status"}`)

	if len(steps) != 1 || !strings.Contains(fmt.Sprint(steps[0]), "status == 204") || !strings.Contains(fmt.Sprint(steps[0]), "401") {
		t.Errorf("steps: %v", steps)
	}
	if !strings.Contains(slice, "failed") {
		t.Errorf("flowi_read: %s", slice)
	}
}

func TestHistory_Given_a_run_id_that_does_not_exist_Then_not_found_lists_the_ids_there_are(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	writeRun(t, x, exploreFlowNamed(x, "user-creation"), "01JB00000000000000000000A2", "failed", "2026-12-01T09:00:00Z", "verify", "failed")

	_, f := x.call("flowi_history", `{"ref":"user-creation","run":"../../etc"}`)

	if f == nil || f.Code != mcp.CodeNotFound || len(f.Suggest) != 1 || f.Suggest[0] != "01JB00000000000000000000A2" {
		t.Errorf("%+v", f)
	}
}

func TestHistory_Given_saved_responses_Then_error_responses_come_first_with_a_handle_to_the_body_and_no_secret(t *testing.T) {
	secret := "fake-secret-value-9f3"
	x := newExploreFixture(t, MCPOptions{}, nil, "FLOWI_SECRET_LOCAL_PASSWORD="+secret)
	req := x.c.Requests[0]
	for _, r := range x.c.Requests {
		if r.Path == "auth/login" {
			req = r
		}
	}
	data := x.w.Collections().DataDir(x.c.Manifest.ID)
	saveResponse(t, data, req.ID, "1", "last", 200, "2026-12-01T10:00:00Z", `{"ok":true}`)
	saveResponse(t, data, req.ID, "1", "401", 401, "2026-12-01T09:00:00Z", `{"error":"bad credentials for `+secret+`"}`)

	out := x.decode("flowi_history", `{"ref":"auth/login"}`)
	items := out["items"].([]any)
	body := x.ok("flowi_read", `{"handle":"`+items[0].(map[string]any)["ref"].(string)+`"}`)

	if len(items) != 2 || items[0].(map[string]any)["http_status"] != float64(401) {
		t.Fatalf("%v", out)
	}
	if !strings.Contains(body, "bad credentials") {
		t.Errorf("the body is not readable through the handle: %s", body)
	}
	if strings.Contains(body, secret) || strings.Contains(x.ok("flowi_history", `{"ref":"auth/login"}`), secret) {
		t.Errorf("the secret is in the output: %s", body)
	}
}

func TestHistory_Given_a_request_that_saved_nothing_Then_it_says_only_the_counts_are_known(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	out := x.decode("flowi_history", `{"ref":"auth/login"}`)

	if !strings.Contains(fmt.Sprint(out["note"]), "responses.save") {
		t.Errorf("%v", out)
	}
}

func TestHistory_Given_no_ref_Then_what_ran_lately_comes_failing_first(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	writeActivity(t, x, "requests", "auth/login", 4, "passed", "2026-12-01T10:00:00Z")
	writeActivity(t, x, "flows", "user-creation", 2, "failed", "2026-12-01T08:00:00Z")

	out := x.decode("flowi_history", `{}`)

	items := out["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["path"] != "user-creation" || items[0].(map[string]any)["last_status"] != "failed" {
		t.Errorf("%v", out)
	}
	if out["never_run"] == nil {
		t.Errorf("the entities that never ran are not counted: %v", out)
	}
}

func TestHistory_Given_a_run_for_a_request_Then_it_is_refused_with_how_to_list(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)

	_, f := x.call("flowi_history", `{"ref":"auth/login","run":"x"}`)

	if f == nil || f.Code != mcp.CodeInvalidArguments {
		t.Errorf("%+v", f)
	}
}

func TestOverview_Given_a_default_environment_Then_it_is_reported_with_the_allowed_ones(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{}, nil)
	if err := x.w.Settings().Set(settings.LayerWorkspace, "defaults.environment", "local"); err != nil {
		t.Fatal(err)
	}

	out := x.decode("flowi_overview", `{}`)

	if out["default_env"] != "local" || fmt.Sprint(out["allowed_envs"]) != "[local]" {
		t.Errorf("%v", out)
	}
}

func TestRedactText_Given_credentials_in_free_text_Then_only_their_values_are_hidden(t *testing.T) {
	for in, want := range map[string]string{
		"password=" + exploreFakeToken + "&page=2":     "password=(redacted)&page=2",
		`{"token": "` + exploreFakeToken + `", "a":1}`: `{"token": "(redacted)", "a":1}`,
		"Authorization: Bearer " + exploreFakeToken:    "Authorization: (redacted)",
		"token={{secret.t}}&x=1":                       "token={{secret.t}}&x=1",
		"author: Ada":                                  "author: Ada",
	} {
		if got := redactText(in); got != want {
			t.Errorf("redactText(%q) = %q, want %q", in, got, want)
		}
	}
}

func exploreFlowNamed(x *exploreFixture, path string) model.Flow {
	for _, f := range x.c.Flows {
		if f.Path == path {
			return f
		}
	}
	x.t.Fatalf("no flow %s", path)
	return model.Flow{}
}

// writeRun stores a run report the way the engine does, with one step.
func writeRun(t *testing.T, x *exploreFixture, f model.Flow, id, status, started, step, stepStatus string) {
	t.Helper()
	checks := `[]`
	attempts := `[{"n":1,"method":"POST","url":"http://x.test/v1/verify","status":204}]`
	if stepStatus == "failed" {
		checks = `[{"line":"status == 204","verdict":"failed","note":"got 401"}]`
		attempts = `[{"n":1,"method":"POST","url":"http://x.test/v1/verify","status":401}]`
	}
	report := fmt.Sprintf(`{"id":%q,"kind":"flow","flow_id":%q,"flow_path":%q,"env":"local","trigger":"cli","status":%q,"started":%q,"duration_ms":120,
"nodes":[{"path":%q,"id":%q,"type":"request","status":%q,"checks":%s,"attempts":%s}]}`,
		id, f.ID, f.Path, status, started, step, step, stepStatus, checks, attempts)
	file := filepath.Join(x.w.Collections().DataDir(x.c.Manifest.ID), "runs", string(f.ID), id+".json")
	if err := writeExploreFile(file, report); err != nil {
		t.Fatal(err)
	}
}

// saveResponse stores a response record as a send with responses.save does.
func saveResponse(t *testing.T, dataDir string, id model.ID, version, name string, status int, at, body string) {
	t.Helper()
	rec := fmt.Sprintf(`{"id":"r1","request_id":%q,"version":%q,"at":%q,"status":%d,"body":{"text":%q,"content_type":"application/json","size":%d},"timings":{"total":5000000}}`,
		id, version, at, status, body, len(body))
	if err := writeExploreFile(filepath.Join(dataDir, "responses", string(id), version, name+".json"), rec); err != nil {
		t.Fatal(err)
	}
}

// writeActivity stores what the workspace keeps of how a request or flow has gone.
func writeActivity(t *testing.T, x *exploreFixture, kind, path string, runs int, last, at string) {
	t.Helper()
	var id model.ID
	for _, r := range x.c.Requests {
		if kind == "requests" && r.Path == path {
			id = r.ID
		}
	}
	for _, f := range x.c.Flows {
		if kind == "flows" && f.Path == path {
			id = f.ID
		}
	}
	rec := fmt.Sprintf(`{"Kind":%q,"ID":%q,"Runs":%d,"LastStatus":%q,"LastRun":%q}`, strings.TrimSuffix(kind, "s"), id, runs, last, at)
	if err := writeExploreFile(filepath.Join(x.w.Collections().DataDir(x.c.Manifest.ID), "activity", kind, string(id)+".json"), rec); err != nil {
		t.Fatal(err)
	}
}
