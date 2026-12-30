// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/model"
)

func TestMCPSend_Given_allow_writes_and_save_Then_the_response_is_kept_and_the_secret_the_API_echoed_is_in_no_file(t *testing.T) {
	// probe/secret sends the vault's password in a header, and the demo API echoes the headers back in the body.
	fx := dbgFixture(t, MCPOptions{AllowWrites: true})
	root := fx.w.Collections().List()[0].Root
	before := snapshotTree(t, root)

	text, f := fx.call("flowi_send", `{"request":"probe/secret","env":"local","save":"last"}`)

	if f != nil {
		t.Fatalf("a send that may save failed: %s", text)
	}
	if snapshotTree(t, root) == before {
		t.Error("save=last on a server that may write kept nothing")
	}
	if strings.Contains(text, dbgSecretSentinel) {
		t.Errorf("the secret is in the result: %s", text)
	}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if data, readErr := os.ReadFile(p); readErr == nil && strings.Contains(string(data), dbgSecretSentinel) {
			t.Errorf("the secret was written to %s", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestMCPSend_Given_save_is_none_on_a_read_only_server_Then_the_send_goes_out_and_no_file_changes(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{})
	root := fx.w.Collections().List()[0].Root
	before := snapshotTree(t, root)

	out := fx.ok("flowi_send", `{"request":"probe/echo","env":"local","with":{"n":"1"},"save":"none"}`)

	if out["http_status"] != float64(200) {
		t.Errorf("the send did not go out: %v", out)
	}
	if after := snapshotTree(t, root); after != before {
		t.Errorf("a read-only server changed the collection's files")
	}
}

func TestMCPSend_Given_an_API_that_never_answers_Then_the_call_ends_at_the_time_limit_as_an_upstream_failure_and_the_session_is_not_stuck(t *testing.T) {
	// Before: a call had no time limit, so an API that hung kept the model waiting for ever.
	release := make(chan struct{})
	hung := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(func() { close(release); hung.Close() })
	fx := dbgFixture(t, MCPOptions{CallTimeout: 50 * time.Millisecond})
	fx.addThingRequest("quality/hung", hung.URL+"/never")

	text, f := fx.call("flowi_send", `{"request":"quality/hung","env":"local"}`)

	failureOf(t, f, "upstream")
	if !strings.Contains(text, "did not finish in") || !strings.Contains(mustJSON(f), "--call-timeout") {
		t.Errorf("the failure must say it was a time limit and how the person raises it: %s %s", text, mustJSON(f))
	}
}

func TestMCPRunFlow_Given_a_flow_that_does_not_exist_or_an_environment_that_is_not_allowed_Then_nothing_runs(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{AllowEnvs: []string{"local"}})
	th := newThing(t)
	fx.addThingRequest("quality/thing", th.srv.URL+"/thing")
	fx.addFlow("quality/watch", []model.Node{fx.requestNode("t", "quality/thing")})

	text, notFound := fx.call("flowi_run_flow", `{"flow":"quality/wacth","env":"local"}`)
	_, outOfScope := fx.call("flowi_run_flow", `{"flow":"quality/watch","env":"staging"}`)

	failureOf(t, notFound, "not_found")
	if !strings.Contains(text, "quality/watch") {
		t.Errorf("the nearest flow is not named: %s", text)
	}
	failureOf(t, outOfScope, "out_of_scope")
	if th.hits.Load() != 0 {
		t.Errorf("%d requests went out", th.hits.Load())
	}
}

func TestMCPTools_Given_a_result_over_the_budget_Then_it_is_a_handle_and_an_outline_that_flowi_read_opens(t *testing.T) {
	fx := dbgFixture(t, MCPOptions{MaxOutput: 600})

	// validate of a collection with many problems is a big result: make a flow with many broken steps.
	var nodes []model.Node
	for i := range 40 {
		id := "n" + strings.Repeat("x", i%5) + string(rune('a'+i%26)) + string(rune('a'+i/26))
		nodes = append(nodes, model.Node{ID: id, Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: model.ID("01JA00000000000000000NOPE" + string(rune('A'+i%26)) + string(rune('A'+i/26))), Path: "gone/" + id}}})
	}
	fx.addFlow("quality/many", nodes)

	out := fx.ok("flowi_validate", `{"limit":100}`)

	handle, _ := out["handle"].(string)
	if out["truncated"] != true || handle == "" || out["outline"] == nil {
		t.Fatalf("a big result must come back as a handle and an outline: %v", out)
	}
	read := fx.ok("flowi_read", `{"handle":"`+handle+`","path":"/errors"}`)
	if n, _ := read["value"].(float64); n < 40 || read["path"] != "/errors" {
		t.Errorf("flowi_read of the handle: %v", read)
	}
}
