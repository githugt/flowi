// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

func itemFor(t *testing.T, items []PageItem, kind, subject string) PageItem {
	t.Helper()
	for _, i := range items {
		if i.Kind == kind && i.Subject == subject {
			return i
		}
	}
	t.Fatalf("no %s %q in %+v", kind, subject, items)
	return PageItem{}
}

// Before: a failing flow, a request something reads wrongly and "no flow calls this" were in different lists or one
// badge, with the most serious (a file that cannot be read) last.
func TestPageOf_Given_problems_When_built_Then_they_are_listed_worst_first(t *testing.T) {
	in := pageFixture()
	in.Impact = []analysis.Report{{CollectionID: "C1", Request: "pets/list", Versions: []analysis.VersionUsage{{Consumers: []analysis.Consumer{{Flow: "checkout", Node: "list", Status: analysis.Broken, Reason: "the request is gone"}}}}}}
	in.Drift = []flowDrift{{flow: "f1", label: "checkout", at: time.Now(), seen: []flowi.RequestDrift{
		{Request: "pets/add", Status: 201, Differences: []schemainfer.Difference{{Path: "$.id", Kind: schemainfer.DriftMissing}, {Path: "$.x", Kind: schemainfer.DriftNew}}},
	}}}

	got := pageOf(in).State.Problems

	kinds := []string{}
	for _, p := range got {
		kinds = append(kinds, p.Kind)
	}
	if !slices.Equal(kinds, []string{"file", "flow", "contract", "drift"}) {
		t.Fatalf("order %v: %+v", kinds, got)
	}
	if f := itemFor(t, got, "flow", "checkout"); !strings.HasPrefix(f.Why, "Last run failed in staging, ") || f.Node != "f:C1:f1" {
		t.Errorf("flow %+v", f)
	}
	if c := itemFor(t, got, "contract", "pets/list"); !strings.Contains(c.Why, "1 reader") || c.Notes[0] != "checkout · list: the request is gone" || c.Node != "r:C1:r1" {
		t.Errorf("contract %+v", c)
	}
	if d := itemFor(t, got, "drift", "pets/add"); !strings.Contains(d.Why, "1 new, 1 missing") {
		t.Errorf("drift %+v", d)
	}
}

// Before: "no flow calls it" and "never ran" were counted with the failures, though neither is wrong.
func TestPageOf_Given_unexercised_parts_When_built_Then_they_are_listed_apart_and_not_as_problems(t *testing.T) {
	in := pageFixture()

	st := pageOf(in).State

	for _, p := range st.Problems {
		if p.Kind == "request" || strings.Contains(p.Why, "Never ran") {
			t.Errorf("not a problem: %+v", p)
		}
	}
	if f := itemFor(t, st.NotExercised, "flow", "soak"); f.Why != "Never ran." {
		t.Errorf("soak %+v", f)
	}
	add := itemFor(t, st.NotExercised, "request", "pets/add")
	if add.Why != "no flow calls it · 1 of 1 documented statuses never returned · 1 response field no flow reads" {
		t.Errorf("add: %q", add.Why)
	}
	if list := itemFor(t, st.NotExercised, "request", "pets/list"); list.Why != "1 of 2 documented statuses never returned" {
		t.Errorf("list: %q", list.Why)
	}
	if st.RequestsTotal != 2 || st.RequestsUncalled != 1 {
		t.Errorf("counts %d of %d", st.RequestsUncalled, st.RequestsTotal)
	}
}

// Before: only a request imported from a document was measured, so a collection made by hand said nothing.
func TestPageOf_Given_a_request_made_by_hand_When_built_Then_it_is_measured_too(t *testing.T) {
	in := pageFixture()
	in.Coverage = analysis.Coverage{}
	in.Collection.Requests = append(in.Collection.Requests, model.Request{Meta: model.Meta{ID: "r3"}, Path: "hand/made"})

	st := pageOf(in).State

	if made := itemFor(t, st.NotExercised, "request", "hand/made"); made.Why != "no flow calls it" {
		t.Errorf("made %+v", made)
	}
	if st.RequestsTotal != 3 || st.RequestsUncalled != 3 {
		t.Errorf("counts %d of %d", st.RequestsUncalled, st.RequestsTotal)
	}
}

// Before: with no flow at all every request was "not called by a flow", which is noise, not news.
func TestPageOf_Given_no_flows_When_built_Then_no_request_is_called_neglected(t *testing.T) {
	in := pageFixture()
	in.Collection.Flows = nil
	in.Coverage = analysis.Coverage{}

	st := pageOf(in).State

	if len(st.NotExercised) != 0 || st.RequestsUncalled != 0 {
		t.Errorf("not exercised %+v, uncalled %d", st.NotExercised, st.RequestsUncalled)
	}
}

// Before: nothing said whether a request changed data, so a check could not ask more strictly for one that does.
func TestPageOf_Given_requests_of_each_kind_When_built_Then_endpoints_say_what_they_write_and_whether_they_can_be_checked(t *testing.T) {
	in := pageFixture()
	in.Collection.Requests = []model.Request{
		{Meta: model.Meta{ID: "a"}, Path: "a", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "http://x/a"}}},
		{Meta: model.Meta{ID: "b"}, Path: "b", Versions: []model.RequestVersion{{Label: "1", Method: "DELETE", URL: "http://x/b"}}},
		{Meta: model.Meta{ID: "c"}, Path: "c", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x/g", Body: model.Body{GraphQL: &model.GraphQL{Query: `mutation M { like(id: 1) }`}}}}},
		{Meta: model.Meta{ID: "d"}, Path: "d", Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "mqtt", Channel: "t", Send: &model.AsyncSend{}}}}},
		{Meta: model.Meta{ID: "e"}, Path: "e", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x/g", Body: model.Body{GraphQL: &model.GraphQL{Query: `subscription S { tick }`}}}}},
	}

	got := map[string]PageEndpoint{}
	for _, e := range pageOf(in).Endpoints {
		got[e.Path] = e
	}

	for path, want := range map[string]struct {
		writes    string
		checkable bool
	}{"a": {"", true}, "b": {"DELETE", true}, "c": {"GraphQL mutation", true}, "d": {"MQTT message sent", false}, "e": {"", false}} {
		if g := got[path]; g.Writes != want.writes || g.Checkable != want.checkable {
			t.Errorf("%s: writes %q checkable %v, want %q %v", path, g.Writes, g.Checkable, want.writes, want.checkable)
		}
	}
}
