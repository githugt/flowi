// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// specsEnv is the pets collection with the petstore description kept and a newer one recorded as its source, as a file
// inside the collection.
type specsEnv struct {
	t     *testing.T
	w     *Workspace
	c     model.ID
	root  string
	m     *mcpTools
	tools map[string]mcp.Tool
}

const newerRel = "newer/petstore.openapi.yaml"

func newSpecsEnv(t *testing.T, opts MCPOptions) *specsEnv {
	t.Helper()
	w, c := syncedCollection(t)
	root := rootOf(t, w, c)
	writeSpecFile(t, filepath.Join(root, filepath.FromSlash(newerRel)), string(newerPetstore(t)))
	writeSpecFile(t, filepath.Join(root, "descriptions", keptName+specSourceSuffix), "# where the newer description is\n"+newerRel+"\n")
	return mountSpecs(t, w, c, root, opts)
}

func mountSpecs(t *testing.T, w *Workspace, c model.ID, root string, opts MCPOptions) *specsEnv {
	t.Helper()
	opts.Collection, opts.Toolsets = "pets", []string{ToolsetSpecs}
	m, err := newMCPTools(w, opts)
	if err != nil {
		t.Fatal(err)
	}
	e := &specsEnv{t: t, w: w, c: c, root: root, m: m, tools: map[string]mcp.Tool{}}
	for _, tool := range m.tools() {
		e.tools[tool.Name] = tool
	}
	return e
}

func writeSpecFile(t *testing.T, file, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// call runs a tool as the server would, through the guard, and returns the text or the failure.
func (e *specsEnv) call(name, args string) (map[string]any, *mcp.Failure) {
	e.t.Helper()
	tool, ok := e.tools[name]
	if !ok {
		e.t.Fatalf("%s is not offered; offered: %v", name, slices.Sorted(maps.Keys(e.tools)))
	}
	res, err := tool.Handler(context.Background(), json.RawMessage(args))
	if err != nil {
		f := mcp.AsFailure(err)
		return nil, f
	}
	var out map[string]any
	if json.Unmarshal([]byte(res.Text), &out) != nil {
		e.t.Fatalf("the result is not a JSON object: %s", res.Text)
	}
	return out, nil
}

func (e *specsEnv) ok(name, args string) map[string]any {
	e.t.Helper()
	out, f := e.call(name, args)
	if f != nil {
		e.t.Fatalf("%s %s: %s", name, args, f.Text())
	}
	return out
}

func changesOf(out map[string]any) []map[string]any {
	var list []map[string]any
	for _, c := range out["changes"].([]any) {
		list = append(list, c.(map[string]any))
	}
	return list
}

func idsOf(out map[string]any) []string {
	var ids []string
	for _, c := range changesOf(out) {
		ids = append(ids, c["id"].(string))
	}
	return ids
}

func TestSpecCheck_Given_a_recorded_source_When_checked_Then_the_changes_come_breaking_first_with_what_they_reach_and_nothing_is_written(t *testing.T) {
	// Before: n/a. There was no way for an assistant to ask whether the API moved on without being handed a file.
	e := newSpecsEnv(t, MCPOptions{})
	before := treeOf(t, e.root)

	out := e.ok("flowi_spec_check", `{}`)

	sum := out["summary"].(map[string]any)
	if sum["breaking"] != float64(6) || sum["changed"] != float64(4) || sum["added"] != float64(0) || sum["removed"] != float64(0) {
		t.Errorf("summary %v", sum)
	}
	if out["from_version"] == "" || out["to_version"] == "" || out["untrusted"] == nil {
		t.Errorf("versions or the untrusted note are missing: %v", out)
	}
	src := out["source"].(map[string]any)
	if src["kind"] != "file" || src["at"] != newerRel {
		t.Errorf("source %v", src)
	}
	impacts := ""
	for _, c := range changesOf(out) {
		if c["severity"] != "breaking" || !strings.HasPrefix(c["id"].(string), "c_") {
			t.Errorf("change %v", c)
		}
		impacts += c["impact"].(string) + "\n"
	}
	if !strings.Contains(impacts, "arazzo/fetchName") {
		t.Errorf("the flow that reads the removed field must be named:\n%s", impacts)
	}
	if !maps.Equal(before, treeOf(t, e.root)) {
		t.Error("a check wrote to the collection")
	}
}

func TestSpecCheck_Given_more_changes_than_a_page_Then_it_pages_with_a_cursor_and_says_what_was_left_out(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{})

	first := e.ok("flowi_spec_check", `{"limit":4}`)
	second := e.ok("flowi_spec_check", `{"limit":4,"cursor":"`+first["next_cursor"].(string)+`"}`)

	if len(changesOf(first)) != 4 || first["total"] != float64(6) || first["omitted"] == nil {
		t.Errorf("first page: %v", first)
	}
	if len(changesOf(second)) != 2 || second["next_cursor"] != nil {
		t.Errorf("last page: %v", second)
	}
	if slices.Contains(idsOf(first), idsOf(second)[0]) {
		t.Error("a change is on both pages")
	}
}

func TestSpecCheck_Given_detail_full_and_a_small_budget_Then_the_result_is_a_handle_and_an_outline_not_a_cut(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{MaxOutput: 700})

	out := e.ok("flowi_spec_check", `{"detail":"full"}`)

	if out["truncated"] != true || out["handle"] == nil || out["outline"] == nil {
		t.Errorf("a result over the budget must be kept under a handle: %v", out)
	}
}

func TestSpecCheck_Given_no_source_is_recorded_Then_it_says_so_and_how_the_person_records_one(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{})
	if err := os.Remove(filepath.Join(e.root, "descriptions", keptName+specSourceSuffix)); err != nil {
		t.Fatal(err)
	}

	_, f := e.call("flowi_spec_check", `{}`)

	if f == nil || f.Code != mcp.CodeNotFound || !strings.Contains(f.Message, "descriptions/imported.source") {
		t.Errorf("%+v", f)
	}
}

func TestSpecCheck_Given_an_address_or_a_path_as_an_argument_Then_it_is_refused_because_the_source_is_only_what_is_recorded(t *testing.T) {
	// Before: n/a. A tool that took a URL or a path would let a model make the server fetch or read anything.
	e := newSpecsEnv(t, MCPOptions{})

	for _, args := range []string{`{"url":"https://example.com/x.yaml"}`, `{"source":"/etc/passwd"}`, `{"path":"../x"}`} {
		props := e.tools["flowi_spec_check"].InputSchema["properties"].(map[string]any)
		for name := range props {
			if name == "url" || name == "source" || name == "path" || name == "file" {
				t.Errorf("the schema takes %q", name)
			}
		}
		if _, f := e.call("flowi_spec_check", args); f == nil {
			// The server rejects unknown arguments before the handler; the handler itself must refuse them too.
			t.Errorf("%s was accepted", args)
		}
	}
}

func TestSpecCheck_Given_a_source_that_leaves_the_collection_Then_it_is_not_read(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "secret.yaml")
	writeSpecFile(t, outside, "openapi: 3.0.3\n")
	for name, line := range map[string]string{
		"parent folder": "../../etc/passwd",
		"absolute":      outside,
		"other scheme":  "file:///etc/passwd",
		"credentials":   "https://user:pw@example.com/api.yaml",
		"plain http":    "http://example.com/api.yaml",
		"private net":   "https://10.0.0.5/api.yaml",
		"metadata":      "https://169.254.169.254/latest",
	} {
		t.Run(name, func(t *testing.T) {
			e := newSpecsEnv(t, MCPOptions{})
			writeSpecFile(t, filepath.Join(e.root, "descriptions", keptName+specSourceSuffix), line+"\n")

			_, f := e.call("flowi_spec_check", `{}`)

			if f == nil || f.Code != mcp.CodeOutOfScope {
				t.Errorf("%q: %+v", line, f)
			}
			if f != nil && strings.Contains(f.Text(), "pw@") {
				t.Errorf("a credential is in the failure: %s", f.Text())
			}
		})
	}
}

func TestSpecCheck_Given_a_link_that_leads_out_of_the_collection_Then_it_is_not_read(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{})
	outside := filepath.Join(t.TempDir(), "other.yaml")
	writeSpecFile(t, outside, string(newerPetstore(t)))
	link := filepath.Join(e.root, "newer", "link.yaml")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("no symbolic links here: %v", err)
	}
	writeSpecFile(t, filepath.Join(e.root, "descriptions", keptName+specSourceSuffix), "newer/link.yaml\n")

	_, f := e.call("flowi_spec_check", `{}`)

	if f == nil || f.Code != mcp.CodeUpstream || !strings.Contains(f.Message, "leads out of the collection") {
		t.Errorf("%+v", f)
	}
}

func TestSpecCheck_Given_a_recorded_address_Then_it_is_fetched_with_the_library_and_compared(t *testing.T) {
	served := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		served++
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write(newerPetstore(t))
	}))
	t.Cleanup(srv.Close)
	e := newSpecsEnv(t, MCPOptions{})
	writeSpecFile(t, filepath.Join(e.root, "descriptions", keptName+specSourceSuffix), srv.URL+"/petstore.yaml?token=fake-query-token\n")

	out := e.ok("flowi_spec_check", `{}`)

	src := out["source"].(map[string]any)
	if served != 1 || src["kind"] != "url" || strings.Contains(src["at"].(string), "fake-query-token") || !strings.HasSuffix(src["at"].(string), "?…") {
		t.Errorf("served %d times, source %v", served, src)
	}
	if out["summary"].(map[string]any)["breaking"] != float64(6) {
		t.Errorf("summary %v", out["summary"])
	}
}

func TestSpecCheck_Given_a_recorded_address_that_fails_Then_the_failure_is_upstream_without_the_query(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "down", http.StatusBadGateway) }))
	t.Cleanup(srv.Close)
	e := newSpecsEnv(t, MCPOptions{})
	writeSpecFile(t, filepath.Join(e.root, "descriptions", keptName+specSourceSuffix), srv.URL+"/x.yaml?token=fake-query-token\n")

	_, f := e.call("flowi_spec_check", `{}`)

	if f == nil || f.Code != mcp.CodeUpstream || strings.Contains(f.Text(), "fake-query-token") || !strings.Contains(f.Message, "502") {
		t.Errorf("%+v", f)
	}
}

func TestSpecCheck_Given_a_misspelled_description_name_Then_the_nearest_is_suggested(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{})

	_, f := e.call("flowi_spec_check", `{"spec":"imporetd"}`)

	if f == nil || f.Code != mcp.CodeNotFound || !slices.Contains(f.Suggest, "imported") || len(f.Next) == 0 || f.Next[0].Tool != "flowi_spec_check" {
		t.Errorf("%+v", f)
	}
}

func TestSpecCheck_Given_a_secret_in_the_newer_description_Then_it_is_not_in_the_output(t *testing.T) {
	// Before: n/a. A description is outside text: a value of a secret that got into it must not be repeated to the model.
	const fake = "fake-secret-value-9f3a"
	e := newSpecsEnv(t, MCPOptions{Environ: []string{"FLOWI_SECRET_TEST=" + fake}})
	text := strings.Replace(string(newerPetstore(t)), "        age:", "        "+fake+": { type: string }\n        age:", 1)
	writeSpecFile(t, filepath.Join(e.root, filepath.FromSlash(newerRel)), text)

	out := e.ok("flowi_spec_check", `{"detail":"full"}`)

	data, _ := json.Marshal(out)
	if strings.Contains(string(data), fake) {
		t.Errorf("the secret is in the output: %s", data)
	}
}

func TestSpecsTools_Given_a_read_only_server_Then_the_apply_tools_are_not_offered_and_a_direct_call_is_refused(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{})

	names := slices.Sorted(maps.Keys(e.tools))
	_, f := e.m.specApply(context.Background(), json.RawMessage(`{"apply":true,"base":"x"}`))
	_, g := e.m.mockApply(context.Background(), json.RawMessage(`{}`))

	if !slices.Equal(names, []string{"flowi_mock_plan", "flowi_read", "flowi_spec_check"}) {
		t.Errorf("tools %v", names)
	}
	for _, got := range []error{f, g} {
		var mf *mcp.Failure
		if !asFailure(got, &mf) || mf.Code != mcp.CodeReadOnly || !strings.Contains(mf.Message, "--allow-writes") {
			t.Errorf("%v", got)
		}
	}
}

func asFailure(err error, into **mcp.Failure) bool {
	f, ok := err.(*mcp.Failure) //nolint:errorlint // the handler returns the failure itself
	*into = f
	return ok
}

func TestSpecsTools_Given_writes_are_allowed_Then_all_four_tools_are_offered_and_the_descriptions_are_short(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})

	for name, tool := range e.tools {
		if len(tool.Description) > 400 {
			t.Errorf("%s: the description is %d bytes", name, len(tool.Description))
		}
	}
	for _, want := range []string{"flowi_spec_check", "flowi_spec_apply", "flowi_mock_plan", "flowi_mock_apply"} {
		if _, ok := e.tools[want]; !ok {
			t.Errorf("%s is missing", want)
		}
	}
	data, _ := json.Marshal(mapsValues(e.tools))
	if len(data) > 6<<10 {
		t.Errorf("the specs tools take %d bytes of the tool list", len(data))
	}
}

func mapsValues(m map[string]mcp.Tool) []map[string]any {
	var out []map[string]any
	for _, t := range m {
		out = append(out, map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.InputSchema})
	}
	return out
}

func TestSpecApply_Given_a_preview_Then_nothing_is_written_and_a_revision_hash_comes_back_that_is_the_same_twice(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	before := treeOf(t, e.root)

	first := e.ok("flowi_spec_apply", `{}`)
	second := e.ok("flowi_spec_apply", `{}`)

	if first["preview"] != true || first["written"] != false || first["base"] == "" {
		t.Errorf("preview %v", first)
	}
	if first["base"] != second["base"] {
		t.Errorf("the revision changed between two previews of the same state: %v %v", first["base"], second["base"])
	}
	files := first["files"].(map[string]any)
	if files["rewrite"].(float64)+files["add"].(float64) == 0 {
		t.Errorf("a preview that changes requests lists no files: %v", files)
	}
	if !maps.Equal(before, treeOf(t, e.root)) {
		t.Error("a preview wrote to the collection")
	}
}

func TestSpecApply_Given_apply_without_a_base_Then_it_asks_for_a_preview_first(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	before := treeOf(t, e.root)

	_, f := e.call("flowi_spec_apply", `{"apply":true}`)

	if f == nil || f.Code != mcp.CodeInvalidArguments || !strings.Contains(f.Message, "base") || len(f.Next) == 0 {
		t.Errorf("%+v", f)
	}
	if !maps.Equal(before, treeOf(t, e.root)) {
		t.Error("a refused apply wrote")
	}
}

func TestSpecApply_Given_a_base_that_is_no_longer_current_Then_it_is_a_conflict_and_nothing_is_written(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	base := e.ok("flowi_spec_apply", `{}`)["base"].(string)
	// The owner publishes yet another version after the preview.
	writeSpecFile(t, filepath.Join(e.root, filepath.FromSlash(newerRel)), strings.Replace(string(newerPetstore(t)), "title: ", "title: Renamed ", 1)+"\n# changed\n")
	before := treeOf(t, e.root)

	_, f := e.call("flowi_spec_apply", `{"apply":true,"base":"`+base+`"}`)

	if f == nil || f.Code != mcp.CodeConflict || len(f.Next) == 0 {
		t.Fatalf("%+v", f)
	}
	if !maps.Equal(before, treeOf(t, e.root)) {
		t.Error("a conflict wrote")
	}
}

func TestSpecApply_Given_the_preview_base_Then_the_requests_are_updated_the_description_is_kept_and_the_validation_is_returned(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	base := e.ok("flowi_spec_apply", `{}`)["base"].(string)

	out := e.ok("flowi_spec_apply", `{"apply":true,"base":"`+base+`"}`)

	if out["written"] != true || out["validation"] == nil || out["validation"].(map[string]any)["ok"] == nil {
		t.Errorf("result %v", out)
	}
	if got := e.ok("flowi_spec_check", `{}`); got["total"] != float64(0) {
		t.Errorf("after an apply the description matches its source, but the check lists %v", got["total"])
	}
	if kept, err := os.ReadFile(filepath.Join(e.root, "descriptions", keptName+".openapi.yaml")); err != nil || string(kept) != string(newerPetstore(t)) {
		t.Errorf("the kept description is not the newer one: %v", err)
	}
	if _, f := e.call("flowi_spec_apply", `{"apply":true,"base":"`+base+`"}`); f != nil {
		// The same base is now stale or the update is a no-op: either way it must not write twice.
		if f.Code != mcp.CodeConflict {
			t.Errorf("%+v", f)
		}
	}
}

func TestSpecApply_Given_only_some_change_ids_Then_only_those_requests_are_written_and_the_rest_still_shows_in_the_check(t *testing.T) {
	// Before: n/a. The update was all or nothing, which a model reviewing changes one at a time could not follow.
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	check := e.ok("flowi_spec_check", `{}`)
	var pick, other string
	for _, c := range changesOf(check) {
		if c["kind"] == "param_now_required" {
			pick = c["id"].(string)
		} else {
			other = c["id"].(string)
		}
	}
	if pick == "" || other == "" {
		t.Fatalf("the fixture changed: %v", check)
	}
	preview := e.ok("flowi_spec_apply", `{"only":["`+pick+`"]}`)
	kept := treeOf(t, e.root)[filepath.Join(e.root, "descriptions", keptName+".openapi.yaml")]

	out := e.ok("flowi_spec_apply", `{"only":["`+pick+`"],"apply":true,"base":"`+preview["base"].(string)+`"}`)

	if !strings.HasPrefix(out["kept_description"].(string), "unchanged") {
		t.Errorf("a part must leave the kept description as it was: %v", out["kept_description"])
	}
	if now := treeOf(t, e.root)[filepath.Join(e.root, "descriptions", keptName+".openapi.yaml")]; now != kept {
		t.Error("the kept description changed on a partial apply")
	}
	if after := e.ok("flowi_spec_check", `{}`); after["total"] != float64(6) {
		t.Errorf("the rest must still show: %v", after["total"])
	}
	if _, f := e.call("flowi_spec_apply", `{"only":["c_nope"]}`); f == nil || f.Code != mcp.CodeInvalidArguments || len(f.Suggest) == 0 {
		t.Errorf("an unknown change id: %+v", f)
	}
}

func TestSpecApply_Given_a_plan_that_removes_or_touches_the_workspace_Then_those_files_are_not_written(t *testing.T) {
	// Before: n/a. No tool deletes, and a sync's plan removes the response schemas the newer description no longer has.
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	rv := specReview{sync: SpecSync{Plan: ImportPlan{Files: []PlannedFile{
		{Rel: "requests/a.req.yaml", File: "a"}, {Rel: "requests/a.schemas/1-404.json", File: "b", Remove: true, Exists: true},
		{Rel: "environments/x.env.yaml", File: "c", Workspace: true},
	}}}}

	plan, partial, err := e.m.planFiles(rv, nil)

	if err != nil || partial || len(plan.Files) != 1 || plan.Files[0].Rel != "requests/a.req.yaml" || staleSchemas(rv.sync.Plan) != 1 {
		t.Errorf("files %+v partial %v err %v", plan.Files, partial, err)
	}
}

func TestSpecApply_Given_only_one_change_Then_the_preview_lists_fewer_files_than_the_whole_update(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	var pick string
	for _, c := range changesOf(e.ok("flowi_spec_check", `{}`)) {
		if c["kind"] == "param_now_required" {
			pick = c["id"].(string)
		}
	}

	all := e.ok("flowi_spec_apply", `{}`)["files"].(map[string]any)
	part := e.ok("flowi_spec_apply", `{"only":["`+pick+`"]}`)["files"].(map[string]any)

	count := func(m map[string]any) float64 { return m["add"].(float64) + m["rewrite"].(float64) }
	if count(part) == 0 || count(part) >= count(all) {
		t.Errorf("a part touches %v files, the whole update %v", count(part), count(all))
	}
}

func TestMockPlan_Given_a_collection_with_no_pinned_example_Then_the_gaps_come_first_with_what_would_be_created_and_nothing_is_written(t *testing.T) {
	// Before: n/a. Whether flowi serve could answer a call was found out by calling it.
	e := newSpecsEnv(t, MCPOptions{})
	before := treeOf(t, e.root)

	out := e.ok("flowi_mock_plan", `{}`)

	items := out["items"].([]any)
	if len(items) == 0 || out["total"] != float64(len(items)) {
		t.Fatalf("plan %v", out)
	}
	first := items[0].(map[string]any)
	if first["gap"] == nil || first["op"] == "" || first["request"] == "" {
		t.Errorf("an operation with no example is a gap and comes first: %v", first)
	}
	if out["spec"].(map[string]any)["would_create"].(float64) == 0 {
		t.Errorf("spec %v", out["spec"])
	}
	if out["untrusted"] == nil || !maps.Equal(before, treeOf(t, e.root)) {
		t.Error("the untrusted note is missing, or the plan wrote")
	}
}

func TestMockPlan_Given_a_small_budget_Then_the_plan_is_a_handle_and_an_outline(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{MaxOutput: 300})

	out := e.ok("flowi_mock_plan", `{}`)

	if out["truncated"] != true || out["handle"] == nil {
		t.Errorf("%v", out)
	}
}

func TestMockApply_Given_a_preview_and_its_base_Then_the_examples_are_written_and_the_gaps_close(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})
	before := treeOf(t, e.root)
	preview := e.ok("flowi_mock_apply", `{}`)
	if preview["preview"] != true || preview["would_create"].(float64) == 0 || !maps.Equal(before, treeOf(t, e.root)) {
		t.Fatalf("preview %v", preview)
	}

	if _, f := e.call("flowi_mock_apply", `{"apply":true}`); f == nil || f.Code != mcp.CodeInvalidArguments {
		t.Errorf("apply without a base: %+v", f)
	}
	if _, f := e.call("flowi_mock_apply", `{"apply":true,"base":"0000"}`); f == nil || f.Code != mcp.CodeConflict {
		t.Errorf("apply with a wrong base: %+v", f)
	}
	out := e.ok("flowi_mock_apply", `{"apply":true,"base":"`+preview["base"].(string)+`"}`)

	if out["written"] != preview["would_create"] || out["validation"] == nil {
		t.Errorf("result %v", out)
	}
	plan := e.ok("flowi_mock_plan", `{}`)
	if plan["spec"].(map[string]any)["would_create"] != float64(0) || len(pinnedUnder(t, e.root)) == 0 {
		t.Errorf("after the apply: %v", plan["spec"])
	}
	for _, it := range plan["items"].([]any) {
		if it.(map[string]any)["gap"] != nil && it.(map[string]any)["generate"] != nil {
			t.Errorf("a gap still has examples to create: %v", it)
		}
	}
}

func pinnedUnder(t *testing.T, root string) []string {
	t.Helper()
	var out []string
	for f := range treeOf(t, root) {
		if strings.Contains(filepath.ToSlash(f), ".examples/") {
			out = append(out, f)
		}
	}
	return out
}

func TestMockApply_Given_an_unknown_description_Then_the_nearest_is_suggested(t *testing.T) {
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true})

	_, f := e.call("flowi_mock_apply", `{"spec":"imprted"}`)

	if f == nil || f.Code != mcp.CodeNotFound || !slices.Contains(f.Suggest, "imported") {
		t.Errorf("%+v", f)
	}
}

func TestMockApply_Given_examples_that_hold_a_secret_or_a_literal_credential_Then_they_are_held_back_not_written(t *testing.T) {
	// Before: n/a. A description's example can carry a real token; writing it would put it in git.
	const fake = "fake-secret-value-9f3a"
	e := newSpecsEnv(t, MCPOptions{AllowWrites: true, Environ: []string{"FLOWI_SECRET_TEST=" + fake}})
	file := func(body string) store.FileChange { return store.FileChange{New: []byte(body)} }
	plan := SpecMock{Examples: []MockExample{{Request: "a", Status: 200}, {Request: "b", Status: 200}, {Request: "c", Status: 200}}}
	plan.files = append(plan.files, file(`{"body":{"note":"`+fake+`"}}`), file(`{"body":{"access_token":"abcdefgh12345678"}}`), file(`{"body":{"token":"string","name":"x"}}`))

	safe, held := e.m.screenMock(plan)

	if len(safe.Examples) != 1 || safe.Examples[0].Request != "c" || len(held) != 2 {
		t.Errorf("safe %v held %v", safe.Examples, held)
	}
	data, _ := json.Marshal(held)
	if strings.Contains(string(data), fake) || !strings.Contains(string(data), "{{secret.name}}") {
		t.Errorf("held %s", data)
	}
}

// Before: the recorded address was checked against private networks, and a redirect then led anywhere.
func TestSpecCheck_Given_the_recorded_address_redirects_to_another_server_Then_it_is_not_followed(t *testing.T) {
	reached := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached++
		_, _ = w.Write(newerPetstore(t))
	}))
	t.Cleanup(other.Close)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/elsewhere?token=fake-query-token", http.StatusFound)
	}))
	t.Cleanup(srv.Close)
	e := newSpecsEnv(t, MCPOptions{})
	writeSpecFile(t, filepath.Join(e.root, "descriptions", keptName+specSourceSuffix), srv.URL+"/petstore.yaml\n")

	_, f := e.call("flowi_spec_check", `{}`)

	if f == nil || reached != 0 || !strings.Contains(f.Message, "redirect") || strings.Contains(f.Text(), "fake-query-token") {
		t.Fatalf("the other server was reached %d time(s): %+v", reached, f)
	}
}
