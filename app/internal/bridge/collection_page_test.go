// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

func pageFixture() pageInput {
	c := model.Collection{
		Manifest: model.Manifest{
			Meta:      model.Meta{ID: "C1", Name: "Pets", Description: "The pet shop API"},
			DependsOn: []model.Dependency{{ID: "C2", Name: "Shared", Repo: "git@example.test:shared.git"}, {ID: "C3", Name: "Gone"}},
			Variables: []model.KeyValue{{Key: "base_url", Value: "https://pets.test", Description: "where it lives"}, {Key: "token", Value: ""}},
		},
		Requests: []model.Request{{Meta: model.Meta{ID: "r1"}, Path: "pets/list"}, {Meta: model.Meta{ID: "r2"}, Path: "pets/add"}},
		Flows:    []model.Flow{{Meta: model.Meta{ID: "f1", Name: "checkout"}, Path: "checkout"}, {Meta: model.Meta{ID: "f2", Name: "soak"}, Path: "soak"}},
		Auths:    []model.NamedAuth{{Meta: model.Meta{Name: "bearer"}}},
		Broken:   []model.BrokenFile{{Path: "pets/odd", Kind: "request"}},
	}
	return pageInput{
		Collection: c,
		Specs:      []string{"descriptions/pets.openapi.yaml"},
		Coverage: analysis.Coverage{Operations: []analysis.OperationCoverage{
			{Collection: "C1", Request: "pets/list", Used: []string{"checkout"}, Statuses: []analysis.StatusSeen{{Status: 200, Seen: true}, {Status: 404}}},
			{Collection: "C1", Request: "pets/add", Statuses: []analysis.StatusSeen{{Status: 201}}, Unread: []string{"$.id"}},
		}},
		LastRun: map[model.ID]*flowi.RunSummary{"f1": {Status: "failed", Env: "staging", Started: time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)}},
		Workspace: []model.Environment{
			{Meta: model.Meta{Name: "staging"}, Vars: []model.EnvVar{{Name: "base_url", Value: "https://staging.pets.test"}, {Name: "token", Value: "s3cret", Secret: true}, {Name: "other"}}},
			{Meta: model.Meta{Name: "local"}},
		},
		Own:     []model.Environment{{Meta: model.Meta{Name: "staging"}}, {Meta: model.Meta{Name: "perf"}}},
		Mounted: map[model.ID]bool{"C2": true},
	}
}

func TestPageOf_Given_a_collection_When_built_Then_about_and_counts(t *testing.T) {
	in := pageFixture()

	page := pageOf(in)

	if page.About.Name != "Pets" || page.About.Description != "The pet shop API" {
		t.Fatalf("about = %+v", page.About)
	}
	if got := page.About.Counts[0]; got.Label != "Requests" || got.Count != 2 {
		t.Fatalf("first count = %+v", got)
	}
	if got := page.About.Counts[2]; got.Label != "Documented operations" || got.Count != 2 {
		t.Fatalf("operations count = %+v", got)
	}
}

func TestPageOf_Given_flows_When_built_Then_failing_and_never_run_are_counted(t *testing.T) {
	in := pageFixture()

	st := pageOf(in).State

	if st.Failing != 1 || st.NeverRan != 1 {
		t.Fatalf("failing %d, never ran %d", st.Failing, st.NeverRan)
	}
	if st.Flows[0].Name != "checkout" || st.Flows[0].Status != "failed" || st.Flows[0].Env != "staging" || st.Flows[0].Ran == "" || st.Flows[0].Node != "f:C1:f1" {
		t.Fatalf("checkout = %+v", st.Flows[0])
	}
	if st.Flows[1].Status != "" || st.Flows[1].Ran != "" {
		t.Fatalf("soak = %+v", st.Flows[1])
	}
	if len(st.Broken) != 1 || st.Broken[0] != "pets/odd" {
		t.Fatalf("broken = %v", st.Broken)
	}
}

// Before: the Uses page listed the secrets too; they are on the Variables tab now, with the variables they sit among.
func TestPageOf_When_built_Then_Uses_lists_the_authentications_blueprints_and_overlays(t *testing.T) {
	in := pageFixture()

	uses := pageOf(in).Uses

	if len(uses.Auths) != 1 || uses.Auths[0].Name != "bearer" {
		t.Fatalf("auths = %+v", uses.Auths)
	}
}

func TestPageOf_Given_variables_When_built_Then_each_shows_the_environments_that_override_it_without_secrets(t *testing.T) {
	in := pageFixture()

	setup := pageOf(in).Setup

	base := setup.Variables[0]
	if base.Name != "base_url" || base.Value != "https://pets.test" || len(base.PerEnv) != 1 || base.PerEnv[0].Env != "staging" || base.PerEnv[0].Value != "https://staging.pets.test" {
		t.Fatalf("base_url = %+v", base)
	}
	token := setup.Variables[1]
	if len(token.PerEnv) != 1 || !token.PerEnv[0].Secret || token.PerEnv[0].Value != "" {
		t.Fatalf("token = %+v", token)
	}
	if setup.Environments[0].Name != "staging" || setup.Environments[0].Overrides != 2 || setup.Environments[1].Overrides != 0 {
		t.Fatalf("environments = %+v", setup.Environments)
	}
	if len(setup.Own) != 2 || !setup.Own[0].Have || setup.Own[1].Have {
		t.Fatalf("own = %+v", setup.Own)
	}
}

func TestPageOf_Given_an_empty_collection_When_built_Then_lists_are_empty_not_nil(t *testing.T) {
	in := pageInput{Collection: model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C9", Name: "Empty"}}}}

	page := emptyCollections(pageOf(in))

	if page.State.Problems == nil || page.State.NotExercised == nil || page.State.Flows == nil || page.Setup.Variables == nil || page.About.Documents == nil {
		t.Fatalf("a list is nil: %+v", page)
	}
}

func TestPageOf_Given_spec_findings_When_built_Then_only_this_collections_are_grouped_errors_first(t *testing.T) {
	in := pageFixture()
	in.Collection.Root = "/work/pets"
	at := func(file string, code diag.Code, sev diag.Severity) diag.Diagnostic {
		return diag.Diagnostic{Code: code, Severity: sev, Location: diag.Location{File: file, Path: "$.info"}, Args: map[string]string{"spec": "pets", "where": "GET /pets"}}
	}
	in.SpecFindings = diag.List{
		at("/work/pets/descriptions/pets.openapi.yaml", diag.CodeSpecInfo, diag.SeverityWarning),
		at("/work/pets/descriptions/pets.openapi.yaml", diag.CodeSpecSummary, diag.SeverityError),
		at("/work/other/descriptions/x.openapi.yaml", diag.CodeSpecInfo, diag.SeverityWarning),
		{Code: diag.CodeWSMissing, Location: diag.Location{File: "/work/pets/flowi.yaml"}},
	}

	st := pageOf(in).State

	if st.SpecTotal != 2 || st.SpecErrors != 1 || len(st.Spec) != 2 {
		t.Fatalf("total %d errors %d groups %+v", st.SpecTotal, st.SpecErrors, st.Spec)
	}
	if g := st.Spec[0]; g.Severity != "error" || g.Rule != "operation-description" || g.About == "" || g.Hint == "" || g.Count != 1 || g.Places[0].Path != "$.info" || g.Places[0].File != "descriptions/pets.openapi.yaml" {
		t.Fatalf("first = %+v", g)
	}
}

func TestPageOf_Given_notes_among_the_findings_When_built_Then_they_come_last_and_are_not_problems(t *testing.T) {
	// Before: a missing tag was a warning, so it counted on the State tab and in the Problems panel.
	in := pageFixture()
	in.Collection.Root = "/work/pets"
	at := func(code diag.Code, sev diag.Severity) diag.Diagnostic {
		return diag.Diagnostic{Code: code, Severity: sev, Location: diag.Location{File: "/work/pets/descriptions/pets.openapi.yaml", Path: "$.info"}, Args: map[string]string{"spec": "pets", "where": "GET /pets"}}
	}
	in.SpecFindings = diag.List{
		at(diag.CodeSpecTags, diag.SeverityNote),
		at(diag.CodeSpecInfo, diag.SeverityWarning),
	}

	st := pageOf(in).State

	if st.SpecTotal != 1 || st.SpecNotes != 1 || st.SpecErrors != 0 || len(st.Spec) != 2 {
		t.Fatalf("total %d notes %d errors %d groups %+v", st.SpecTotal, st.SpecNotes, st.SpecErrors, st.Spec)
	}
	if st.Spec[0].Severity != "warning" || st.Spec[1].Severity != "note" {
		t.Errorf("order %q then %q, want the warning first and the note last", st.Spec[0].Severity, st.Spec[1].Severity)
	}
}

// Before: thirty operations with no tag were thirty rows saying the same sentence, and the ones past the cap of 40 were
// never listed.
func TestSpecFindingsOf_Given_many_findings_of_one_rule_When_grouped_Then_the_rule_is_said_once_and_every_place_is_listed(t *testing.T) {
	// Arrange
	in := pageFixture()
	in.Collection.Root = "/work/pets"
	for i := 0; i < 45; i++ {
		in.SpecFindings = append(in.SpecFindings, diag.Diagnostic{Code: diag.CodeSpecTags, Severity: diag.SeverityNote, Location: diag.Location{File: "/work/pets/descriptions/a.openapi.yaml", Pos: diag.Position{Line: i + 1}}, Args: map[string]string{"spec": "a", "where": "GET /p" + string(rune('a'+i%26))}})
	}

	// Act
	groups, total, _, notes := specFindingsOf(in, nil)

	// Assert
	if len(groups) != 1 || groups[0].Count != 45 || len(groups[0].Places) != 45 || total != 0 || notes != 45 {
		t.Fatalf("groups %d, count %d, places %d, total %d, notes %d", len(groups), groups[0].Count, len(groups[0].Places), total, notes)
	}
	if g := groups[0]; g.Rule != "operation-tags" || g.About != "Every operation has a tag." || g.Places[2].Line != 3 {
		t.Fatalf("group = %+v", g)
	}
}

func TestSpecFindingsOf_Given_an_operation_finding_When_a_request_is_made_from_it_Then_the_place_opens_that_request(t *testing.T) {
	// Arrange
	in := pageFixture()
	in.Collection.Root = "/work/pets"
	finding := func(locator string) diag.Diagnostic {
		return diag.Diagnostic{Code: diag.CodeSpecTags, Severity: diag.SeverityNote, Location: diag.Location{File: "/work/pets/descriptions/a.openapi.yaml"}, Args: map[string]string{"spec": "a", "where": "List pets (" + locator + ")", "locator": locator}}
	}
	in.SpecFindings = diag.List{finding("GET /pets/{petId}"), finding("GET /owners"), finding("PUBLISH pets/created")}
	endpoints := []PageEndpoint{
		{Node: "r:C1:r1", Verb: "GET", Where: "/v1/pets/{{petId}}"},
		{Node: "r:C1:r2", Verb: "POST", Where: "/v1/owners"},
		{Node: "r:C1:r3", Verb: "MQTT", Where: "pets/created"},
	}

	// Act
	groups, _, _, _ := specFindingsOf(in, endpoints)

	// Assert
	nodes := []string{groups[0].Places[0].Node, groups[0].Places[1].Node, groups[0].Places[2].Node}
	if nodes[0] != "r:C1:r1" || nodes[1] != "" || nodes[2] != "r:C1:r3" {
		t.Fatalf("nodes = %v, want the GET found through its base path and parameter, the owners one left open (it is a POST) and the channel found", nodes)
	}
}

func TestNodeOfLocator_Given_two_requests_that_both_fit_When_matched_Then_none_is_chosen(t *testing.T) {
	// Arrange
	endpoints := []PageEndpoint{{Node: "a", Verb: "GET", Where: "/pets"}, {Node: "b", Verb: "GET", Where: "/v2/pets"}}

	// Act
	got := nodeOfLocator(endpoints, "GET /pets")

	// Assert
	if got != "" {
		t.Fatalf("node = %q", got)
	}
}

func TestPageOf_Given_requests_When_built_Then_endpoints_carry_verb_url_path_tags_status_and_coverage(t *testing.T) {
	in := pageFixture()
	in.Collection.Manifest.Statuses = nil
	in.Collection.Requests = []model.Request{
		{Meta: model.Meta{ID: "r1", Name: "List pets", Description: "All pets"}, Path: "pets/list", Tags: []string{"read"}, Status: "review", Operation: "listPets", Default: "2",
			Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/old"}, {Label: "2", Method: "GET", URL: "{{env.base_url}}/pets?limit=5"}}},
		{Meta: model.Meta{ID: "r2", Name: "Feed"}, Path: "events/feed", Versions: []model.RequestVersion{{Label: "1", Async: &model.Async{Protocol: "ws", Channel: "feed.updates"}, Docs: "Live updates.\nMore text."}}},
		{Meta: model.Meta{ID: "r3", Name: "Top"}, Path: "top", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "https://api.example.test"}}},
	}
	in.Collection.Flows = []model.Flow{{Meta: model.Meta{ID: "f9", Name: "tour"}, Path: "tour", Nodes: []model.Node{
		{ID: "a", Type: "batch", Body: []model.Node{{ID: "b", Type: "request", Request: &model.RequestCall{Request: model.Ref{Path: "top"}}}}},
		{ID: "c", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: "r1"}}},
	}}}
	in.Coverage = analysis.Coverage{Operations: []analysis.OperationCoverage{
		{Request: "pets/list", Used: []string{"checkout"}, Statuses: []analysis.StatusSeen{{Status: 200, Seen: true}}, Unread: []string{"$.a"}},
	}}

	got := pageOf(in).Endpoints

	if len(got) != 3 || got[0].Where != "/" || got[1].Where != "/pets" || got[2].Where != "feed.updates" && got[2].Where != "events/feed" {
		t.Fatalf("endpoints %+v", got)
	}
	pets := got[1]
	if pets.Verb != "GET" || pets.Folder != "pets" || pets.Summary != "All pets" || pets.Operation != "listPets" || len(pets.Versions) != 2 || pets.Node != "r:C1:r1" {
		t.Fatalf("pets = %+v", pets)
	}
	if len(pets.Used) != 2 || pets.Used[0] != "checkout" || pets.Used[1] != "tour" || got[0].Used[0] != "tour" || len(pets.Statuses) != 1 || !pets.Statuses[0].Seen || pets.Unread != 1 || len(pets.Tags) == 0 || pets.Status == nil || pets.Status.Name != "review" {
		t.Fatalf("pets facts = %+v", pets)
	}
	feed := got[2]
	if feed.Verb == "" || feed.Summary != "Live updates." || feed.Where != "feed.updates" {
		t.Fatalf("feed = %+v", feed)
	}
}

func TestPageURLPath_should_drop_the_host_the_template_base_and_the_query(t *testing.T) {
	for in, want := range map[string]string{
		"{{env.base_url}}/pets?x=1": "/pets", "https://h.test/a/b": "/a/b", "https://h.test": "/", "pets": "/pets", "{{env.base_url}}": "/", "/x": "/x",
		// Before: cut at the "?" of "??".
		"https://h.test/pets/{{id ?? 'p1'}}": "/pets/{{id ?? 'p1'}}",
	} {
		if got := pageURLPath(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// Before: the page's headline knew of failing flows and spec findings, not of a request something reads that no
// longer fits, nor of a response that moved.
func TestPageOf_Given_broken_readers_and_drift_When_built_Then_the_state_counts_the_requests_and_the_rows_carry_the_words(t *testing.T) {
	in := pageFixture()
	in.Impact = []analysis.Report{
		{CollectionID: "C1", Request: "pets/list", Versions: []analysis.VersionUsage{{Consumers: []analysis.Consumer{{Flow: "checkout", Node: "list", Status: analysis.Broken, Reason: "the request is gone"}}}}},
		{CollectionID: "C1", Request: "pets/add", Versions: []analysis.VersionUsage{{Consumers: []analysis.Consumer{{Status: analysis.Compatible}}}}},
	}
	in.Drift = []flowDrift{{flow: "f1", label: "checkout", at: time.Date(2026, 11, 24, 9, 30, 0, 0, time.Local), seen: []flowi.RequestDrift{
		{Request: "pets/list", Status: 200, Differences: []schemainfer.Difference{{Path: "$.id", Kind: schemainfer.DriftMissing}}},
	}}, {flow: "gone", label: "deleted flow", at: time.Now(), seen: []flowi.RequestDrift{
		{Request: "pets/add", Status: 201, Differences: []schemainfer.Difference{{Path: "$.x", Kind: schemainfer.DriftNew}}},
	}}}

	page := pageOf(in)

	if page.State.ImpactBroken != 1 || page.State.DriftMoved != 1 {
		t.Fatalf("state %+v, want one broken and one drifted (the deleted flow's check does not count)", page.State)
	}
	var list PageEndpoint
	for _, e := range page.Endpoints {
		if e.Path == "pets/list" {
			list = e
		}
	}
	if list.Impact.Broken != 1 || list.Impact.Notes[0] != "checkout · list: the request is gone" || list.Drift.Missing != 1 || list.Drift.At != "2026-11-24 09:30" {
		t.Fatalf("endpoint %+v", list)
	}
}

// Before: which requests are checked could be learned only by opening each.
func TestRequestsWithAssertions_Given_requests_Then_only_those_that_assert_are_counted(t *testing.T) {
	c := model.Collection{Requests: []model.Request{
		{Versions: []model.RequestVersion{{Label: "1", Assert: []string{"response.status == 200"}}}},
		{Versions: []model.RequestVersion{{Label: "1"}}},
		{},
	}}

	got := requestsWithAssertions(c)

	if got != 1 {
		t.Fatalf("got %d", got)
	}
}
