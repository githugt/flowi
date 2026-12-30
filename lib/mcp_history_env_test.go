// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
)

// saveResponseFrom stores a response as a send in environment env does.
func saveResponseFrom(t *testing.T, x *exploreFixture, path, env, name string, status int) {
	t.Helper()
	for _, r := range x.c.Requests {
		if r.Path != path {
			continue
		}
		rec := fmt.Sprintf(`{"id":%q,"request_id":%q,"version":"1","at":"2026-12-01T10:00:00Z","status":%d,"env":%q,"request":{"method":"POST","url":"http://%s.test/"},"body":{"text":"{\"from\":\"%s\"}","content_type":"application/json","size":20}}`,
			name+env, r.ID, status, env, env, env)
		file := filepath.Join(x.w.Collections().DataDir(x.c.Manifest.ID), "responses", string(r.ID), "1", name+".json")
		if err := writeExploreFile(file, rec); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("no request %s", path)
}

func TestMCP_Given_a_response_saved_from_an_environment_that_is_not_allowed_Then_no_tool_shows_it(t *testing.T) {
	// Before: the server would not send to the environment, but read out what the person had got from it.
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	saveResponseFrom(t, x, "auth/login", "staging", "last", 500)

	history := x.decode("flowi_history", `{"ref":"auth/login"}`)
	explained := x.ok("flowi_explain", `{"request":"auth/login"}`)

	if items := history["items"].([]any); len(items) != 0 {
		t.Errorf("history: %v", items)
	}
	if strings.Contains(explained, "staging.test") || !strings.Contains(explained, "no_record") {
		t.Errorf("explain: %s", explained)
	}
}

func TestMCP_Given_a_response_saved_from_an_allowed_environment_Then_it_is_shown(t *testing.T) {
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	saveResponseFrom(t, x, "auth/login", "local", "last", 200)

	history := x.decode("flowi_history", `{"ref":"auth/login"}`)

	if items := history["items"].([]any); len(items) != 1 {
		t.Errorf("history: %v", items)
	}
}

func TestMCP_Given_a_run_of_an_environment_that_is_not_allowed_Then_explain_does_not_read_it(t *testing.T) {
	// Before: only the history list left it out; explain and diff read its steps.
	x := newExploreFixture(t, MCPOptions{AllowEnvs: []string{"local"}}, nil)
	flow := exploreFlowNamed(x, "user-creation")
	file := filepath.Join(x.w.Collections().DataDir(x.c.Manifest.ID), "runs", string(flow.ID), "01JB00000000000000000000A2.json")
	if err := writeExploreFile(file, `{"id":"01JB00000000000000000000A2","kind":"flow","env":"staging","status":"failed","started":"2026-12-01T09:00:00Z",
"nodes":[{"path":"verify","id":"verify","type":"request","status":"failed","checks":[{"line":"status == 204","verdict":"failed","note":"got 418"}]}]}`); err != nil {
		t.Fatal(err)
	}

	out, f := x.call("flowi_explain", `{"flow":"user-creation"}`)

	if strings.Contains(out, "418") || f != nil && f.Code == mcp.CodeInternal {
		t.Errorf("explain: %s %+v", out, f)
	}
}
