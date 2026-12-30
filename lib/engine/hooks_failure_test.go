// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func TestSend_Given_a_pre_hook_names_a_flow_that_does_not_exist_Then_nothing_is_sent_and_the_flow_is_named(t *testing.T) {
	// Arrange
	f := newFixture(t)
	v := get("/echo/")
	v.Hooks.Pre = []model.HookStep{{Flow: &model.Ref{ID: "01JZ000000000000000000GONE", Path: "hooks/gone"}}}
	r := f.addRequest("x", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || res.Record != nil || f.hits.Load() != 0 || !hasCode(res.Diags, diag.CodeRefUnknownFlow) {
		t.Fatalf("status %s record %v hits %d diags %v", res.Status, res.Record, f.hits.Load(), res.Diags)
	}
	if !strings.Contains(res.Diags.Err().Error(), "hooks/gone") {
		t.Errorf("the message does not name the missing hook flow: %v", res.Diags.Err())
	}
}

func TestSend_Given_a_post_hook_fails_Then_the_send_fails_but_keeps_the_response_it_got(t *testing.T) {
	// Arrange
	f := newFixture(t)
	v := get("/echo/")
	v.Hooks.Post = []model.HookStep{inlineHook(assertNode("never", "1 == 2"))}
	r := f.addRequest("x", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || res.Record == nil || res.Record.Status != 200 || !hasCode(res.Diags, diag.CodeRunAssertFailed) {
		t.Fatalf("status %s record %v diags %v", res.Status, res.Record, res.Diags)
	}
}

func TestSend_Given_a_pre_hook_fails_Then_the_post_hooks_do_not_run(t *testing.T) {
	// Arrange
	f := newFixture(t)
	v := get("/echo/")
	v.Hooks.Pre = []model.HookStep{inlineHook(assertNode("never", "1 == 2"))}
	v.Hooks.Post = []model.HookStep{inlineHook(setNode("p", "vars.post", "ran"))}
	r := f.addRequest("x", v)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || res.Vars["post"] == "ran" || f.hits.Load() != 0 {
		t.Fatalf("status %s vars %v hits %d", res.Status, res.Vars, f.hits.Load())
	}
}

// Requests sent from hook flows run their own hooks only with hooks.nested, and no deeper than hooks.max_depth.
func TestSend_Given_nested_hooks_go_deeper_than_max_depth_Then_the_deepest_request_fails_with_the_limit(t *testing.T) {
	// Arrange: main -> flow one -> r1 -> flow two -> r2 -> flow three -> r3, with a depth limit of 1
	f := newFixture(t)
	limit := model.Settings{"hooks.nested": true, "hooks.max_depth": int64(1)}
	hookTo := func(name string, to model.Request) model.HookStep {
		fl := f.addFlow("hooks/"+name, model.Node{ID: "go", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: to.ID, Path: to.Path}}})
		return model.HookStep{Flow: &model.Ref{ID: fl.ID, Path: fl.Path}}
	}
	deep := get("/config")
	deep.Settings = limit
	r3 := f.addRequest("r3", deep)
	v2 := get("/config")
	v2.Settings = limit
	v2.Hooks.Pre = []model.HookStep{hookTo("three", r3)}
	r2 := f.addRequest("r2", v2)
	v1 := get("/config")
	v1.Settings = limit
	v1.Hooks.Pre = []model.HookStep{hookTo("two", r2)}
	r1 := f.addRequest("r1", v1)
	top := get("/echo/")
	top.Hooks.Pre = []model.HookStep{hookTo("one", r1)}
	r := f.addRequest("main", top)

	// Act
	res, _ := f.send(f.input(r))

	// Assert
	if res.Status != StatusFailed || !hasCode(res.Diags, diag.CodeRunHookDepth) {
		t.Fatalf("status %s diags %v", res.Status, res.Diags)
	}
}
