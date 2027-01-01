// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"reflect"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// seededRequest is a new request as the app makes it, with its collection.
func seededRequest(t *testing.T, w *Workspace, path string) (model.Collection, model.Request) {
	t.Helper()
	rt := newSeedRequest(t, w, path)
	if err := w.Requests().SeedHooks(rt); err != nil {
		t.Fatal(err)
	}
	c, r, err := w.requestFor(rt)
	if err != nil {
		t.Fatal(err)
	}
	return c, r
}

func asGRPC(r model.Request) model.Request {
	v := r.Versions[0]
	v.Method, v.GRPC = "", &model.GRPC{}
	r.Versions = []model.RequestVersion{v}
	return r
}

func checkOf(hooks []model.HookStep) any {
	return hooks[0].Inline[1].Params[0].Value
}

// Before: a request made as HTTP and switched to gRPC kept the 2xx check.
func TestRehook_Given_untouched_hooks_When_the_kind_changes_Then_the_new_kinds_defaults_replace_them(t *testing.T) {
	w := demoWorkspace(t)
	c, was := seededRequest(t, w, "rehook/switch")

	got := Rehook(c, was, asGRPC(was))

	if len(got.Hooks.Pre) != 1 || len(got.Hooks.Post) != 1 || checkOf(got.Hooks.Post) != `code == "OK"` {
		t.Fatalf("hooks %+v", got.Hooks)
	}
	if reflect.DeepEqual(got.Versions[0].Outcomes, was.Versions[0].Outcomes) {
		t.Errorf("outcomes still speak of HTTP: %+v", got.Versions[0].Outcomes)
	}
	if back := Rehook(c, got, was); !reflect.DeepEqual(back.Hooks, was.Hooks) {
		t.Errorf("and back again: %+v", back.Hooks)
	}
}

func TestRehook_Given_a_query_made_a_subscription_Then_it_gets_the_message_hooks(t *testing.T) {
	w := demoWorkspace(t)
	c, was := seededRequest(t, w, "rehook/subscribe")
	now := was
	v := was.Versions[0]
	v.Body.GraphQL = &model.GraphQL{Query: "subscription { tick }"}
	now.Versions = []model.RequestVersion{v}

	got := Rehook(c, was, now)

	if checkOf(got.Hooks.Post) != `outcome == "ok"` {
		t.Fatalf("hooks %+v", got.Hooks)
	}
}

func TestRehook_Given_edited_hooks_When_the_kind_changes_Then_they_are_left_alone(t *testing.T) {
	w := demoWorkspace(t)
	c, was := seededRequest(t, w, "rehook/mine")
	was.Hooks.Post[0].Inline[1].Params = []model.Field{{Key: "check", Value: "response.status == 201"}}

	got := Rehook(c, was, asGRPC(was))

	if !reflect.DeepEqual(got.Hooks, was.Hooks) {
		t.Fatalf("hooks %+v", got.Hooks)
	}
}

func TestRehook_Given_removed_hooks_When_the_kind_changes_Then_none_are_added(t *testing.T) {
	w := demoWorkspace(t)
	c, was := seededRequest(t, w, "rehook/none")
	was.Hooks = model.Hooks{}

	got := Rehook(c, was, asGRPC(was))

	if len(got.Hooks.Pre)+len(got.Hooks.Post) != 0 {
		t.Fatalf("hooks %+v", got.Hooks)
	}
}

func TestRehook_Given_the_collections_own_default_Then_it_is_recognised_and_given(t *testing.T) {
	w := demoWorkspace(t)
	flow, _ := onboardingFlow(t, w)
	writeBlueprint(t, w, flow.Collection, DefaultBlueprintPath("grpc", "post"), model.Blueprint{
		Phase: "post",
		Body:  model.Flow{Nodes: []model.Node{{ID: "ours", Type: "log", Params: []model.Field{{Key: "value", Value: "ours"}}}}},
	})
	c, was := seededRequest(t, w, "rehook/custom")

	got := Rehook(c, was, asGRPC(was))

	if len(got.Hooks.Post) != 1 || got.Hooks.Post[0].Inline[0].ID != "ours" {
		t.Fatalf("hooks %+v", got.Hooks)
	}
	if back := Rehook(c, got, was); !reflect.DeepEqual(back.Hooks, was.Hooks) {
		t.Errorf("the collection's own was not recognised: %+v", back.Hooks)
	}
}
