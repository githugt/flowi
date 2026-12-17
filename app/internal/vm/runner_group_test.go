// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// blog is a second collection, with a request whose path is also in shop (health).
func blog() model.Collection {
	v := []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/h"}}
	return model.Collection{
		Root:     "/b",
		Manifest: model.Manifest{Meta: model.Meta{ID: "C2", Name: "Blog"}},
		Requests: []model.Request{
			{Meta: model.Meta{ID: "B-health", Name: "Blog health"}, Path: "health", File: "/b/requests/health.req.yaml", Versions: v},
			{Meta: model.Meta{ID: "B-post", Name: "Publish"}, Path: "posts/publish", File: "/b/requests/posts/publish.req.yaml", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base_url}}/p"}}},
		},
	}
}

func requestOf(c model.Collection, id model.ID) model.Request {
	return c.Requests[slices.IndexFunc(c.Requests, func(q model.Request) bool { return q.ID == id })]
}

func TestNewGroupRunner_Given_requests_of_two_collections_Then_they_run_in_the_order_given_and_the_other_collection_is_reached(t *testing.T) {
	s, b := shop(), blog()

	r, err := vm.NewGroupRunner("Both", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-health")}, {Collection: b, Request: requestOf(b, "B-health")}, {Collection: s, Request: requestOf(s, "R-pay")}})

	if err != nil {
		t.Fatal(err)
	}
	if got := runIDs(r); !slices.Equal(got, []string{"R-health", "B-health", "R-pay"}) {
		t.Fatalf("steps %v", got)
	}
	steps := r.Steps()
	if steps[1].Group != "Blog" || steps[0].Group != "Shop" || steps[1].Collection != "C2" || steps[1].Path != "health" {
		t.Fatalf("a step shows the collection it is of: %+v", steps[1])
	}
	if r.Scope() != vm.RunGroup || r.Title() != "Both" || r.Collection().Manifest.ID != "C1" {
		t.Fatalf("scope %q title %q collection %q", r.Scope(), r.Title(), r.Collection().Manifest.ID)
	}
	if got := r.Reach(); !slices.Equal(got, []model.ID{"C2"}) {
		t.Fatalf("reach %v", got)
	}
	if steps[0].Node == steps[1].Node || steps[0].Node != "health" || steps[1].Node != "health_2" {
		t.Fatalf("two requests called health keep two ids in the flow: %q %q", steps[0].Node, steps[1].Node)
	}
}

func TestNewGroupRunner_Given_the_draft_Then_a_request_of_another_collection_names_it_and_the_runs_own_does_not(t *testing.T) {
	s, b := shop(), blog()
	r, _ := vm.NewGroupRunner("Both", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-health")}, {Collection: b, Request: requestOf(b, "B-post")}})

	f, err := r.Draft("both", true)

	if err != nil || len(f.Nodes) != 2 {
		t.Fatalf("draft %+v err %v", f, err)
	}
	own, other := f.Nodes[0].Request.Request, f.Nodes[1].Request.Request
	if own.Collection != "" || own.ID != "R-health" || own.Path != "health" {
		t.Fatalf("the run's own request: %+v", own)
	}
	if other.Collection != "C2" || other.ID != "B-post" || other.Path != "posts/publish" {
		t.Fatalf("the other collection's request: %+v", other)
	}
}

func TestNewGroupRunner_Given_requests_of_one_collection_Then_nothing_is_reached_and_a_folder_groups_them(t *testing.T) {
	s := shop()

	r, err := vm.NewGroupRunner("Orders", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-get")}, {Collection: s, Request: requestOf(s, "R-health")}})

	if err != nil || len(r.Reach()) != 0 {
		t.Fatalf("err %v reach %v", err, r.Reach())
	}
	if g := r.Steps(); g[0].Group != "orders" || g[1].Group != "" {
		t.Fatalf("groups %q %q", g[0].Group, g[1].Group)
	}
}

func TestNewGroupRunner_Given_the_other_collections_steps_are_unticked_Then_nothing_is_reached(t *testing.T) {
	s, b := shop(), blog()
	r, _ := vm.NewGroupRunner("Both", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-health")}, {Collection: b, Request: requestOf(b, "B-post")}})

	r.Toggle("B-post")

	if got := r.Reach(); len(got) != 0 {
		t.Fatalf("reach %v", got)
	}
}

func TestNewGroupRunner_Given_a_request_twice_or_none_Then_it_is_one_line_or_an_error(t *testing.T) {
	s := shop()
	r, err := vm.NewGroupRunner("Twice", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-pay")}, {Collection: s, Request: requestOf(s, "R-pay")}})
	_, none := vm.NewGroupRunner("None", nil)

	if err != nil || len(r.Steps()) != 1 {
		t.Fatalf("err %v steps %v", err, runIDs(r))
	}
	if none == nil {
		t.Fatal("a run with no request was accepted")
	}
}

func TestRunner_WriteDrafts_Given_requests_of_two_collections_Then_each_collections_steps_are_one_flow_of_its_own(t *testing.T) {
	s, b := shop(), blog()
	r, _ := vm.NewGroupRunner("Both", []vm.GroupRequest{{Collection: s, Request: requestOf(s, "R-pay")}, {Collection: b, Request: requestOf(b, "B-post")}, {Collection: s, Request: requestOf(s, "R-health")}})
	r.Toggle("R-health")

	parts := r.WriteDrafts()

	if len(parts) != 2 || parts[0].Collection != "C1" || parts[1].Collection != "C2" {
		t.Fatalf("parts %+v", parts)
	}
	if len(parts[0].Flow.Nodes) != 1 || parts[0].Flow.Nodes[0].Request.Request.ID != "R-pay" || parts[1].Flow.Nodes[0].Request.Request.Collection != "" {
		t.Fatalf("each part names its requests plainly, and only the ticked: %+v", parts)
	}
	if mustRunner(t, vm.RunCollection, "").WriteDrafts() != nil {
		t.Fatal("a run of one collection is asked as a whole")
	}
}
