// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestCallers_Given_flows_in_another_collection_When_asked_Then_every_step_that_runs_the_request_is_listed(t *testing.T) {
	cs := loadUsage(t)
	login := Target{Collection: identityID, Request: loginID}

	got := Callers(cs, []Target{login})[login]

	var signup, legacy bool
	for _, c := range got {
		signup = signup || (c.Flow == "signup" && c.Node == "login" && c.Collection == "onboarding")
		legacy = legacy || (c.Flow == "legacy" && c.Node == "login" && c.Collection == "onboarding")
	}
	if !signup || !legacy {
		t.Fatalf("got %+v, want the signup and legacy login steps of onboarding", got)
	}
}

func TestCallers_Given_a_request_nothing_runs_When_asked_Then_it_has_no_entry(t *testing.T) {
	// Before: nothing told a delete that a request was free to go, so the window could not tell it from one in use.
	cs := loadUsage(t)
	unused := Target{Collection: identityID, Request: "01JB00000000000000000000ZZ"}

	got := Callers(cs, []Target{unused})

	if len(got) != 0 {
		t.Fatalf("got %+v, want none for an unknown request", got)
	}
}

func TestCallers_Given_named_flows_steps_and_hooks_Then_the_names_and_the_hook_in_parts_come_with_them(t *testing.T) {
	// Before: a caller was the flow's path and the step's node id, and a hook one joined label.
	login := model.Request{Meta: model.Meta{ID: "RLOGIN"}, Path: "auth/login", File: "/c/requests/auth/login.req.yaml"}
	ref := model.Ref{ID: "RLOGIN", Path: "auth/login"}
	c := model.Collection{
		Manifest: model.Manifest{Meta: model.Meta{ID: "COL", Name: "Shop"}, Hooks: model.Hooks{Post: []model.HookStep{{Inline: []model.Node{
			{ID: "again", Type: "request", Request: &model.RequestCall{Request: ref}},
		}}}}},
		Requests: []model.Request{login},
		Flows: []model.Flow{{Meta: model.Meta{ID: "F", Name: "Happy checkout"}, Path: "checkout", Nodes: []model.Node{
			{ID: "n1", Name: "Get token", Type: "request", Request: &model.RequestCall{Request: ref}},
		}}},
	}
	target := Target{Collection: "COL", Request: "RLOGIN"}

	got := Callers([]model.Collection{c}, []Target{target})[target]

	var flow, hook bool
	for _, cl := range got {
		flow = flow || (cl.FlowName == "Happy checkout" && cl.StepName == "Get token")
		hook = hook || (cl.HookPhase == "post" && cl.HookOf == "collection Shop" && cl.Node == "again")
	}
	if len(got) != 2 || !flow || !hook {
		t.Fatalf("got %+v", got)
	}
}
