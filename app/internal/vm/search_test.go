// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func searchCollection() model.Collection {
	c := vmtest.SampleCollection()
	c.Manifest.Variables = []model.KeyValue{{Key: "region", Value: "eu-west-1"}}
	c.Auths = []model.NamedAuth{{Meta: model.Meta{Name: "partner", Description: "Signs partner\ncalls"}, Auth: model.Auth{Type: "bearer"}}}
	c.Requests[0].Operation = "loginUser"
	c.Requests[0].Tags = []string{"smoke"}
	c.Requests[0].Versions[0].URL = "https://user:hunter2@api.test/v1/login"
	c.Requests[0].Versions[0].Headers = []model.KeyValue{{Key: "X-Trace", Value: "secret-value"}}
	c.Flows[0].Nodes = []model.Node{
		{ID: "n1", Name: "Create account"},
		{ID: "n2", Body: []model.Node{{ID: "inner", Name: "Send welcome mail"}}},
	}
	return c
}

func searchIndexOf(t *testing.T, schedules []model.Schedule) map[string]vm.SearchEntry {
	t.Helper()
	ws, _ := loadedWorkspace(t, &vmtest.Backend{Cols: []model.Collection{searchCollection()}})
	out := map[string]vm.SearchEntry{}
	for _, e := range ws.SearchIndex(schedules) {
		out[e.ID] = e
	}
	return out
}

func fieldText(e vm.SearchEntry, label string) string {
	for _, f := range e.Fields {
		if f.Label == label {
			return f.Text
		}
	}
	return ""
}

// Before: Cmd+K read a row's name, method, status and tags only, so a URL, a header or a step could not be found.
func TestSearchIndex_Given_a_request_When_indexed_Then_it_carries_its_url_path_operation_and_header_names(t *testing.T) {
	idx := searchIndexOf(t, nil)

	e := idx["r:C1:R1"]

	if e.Kind != vm.SearchRequest || e.Title != "Login" || e.Method != "POST" || e.Node != "r:C1:R1" || e.Where != "Shop / auth" {
		t.Errorf("entry %+v", e)
	}
	if got := fieldText(e, "URL"); got != "https://user:***@api.test/v1/login" {
		t.Errorf("url %q: the password must not be indexed", got)
	}
	if fieldText(e, "Operation") != "loginUser" || fieldText(e, "Path") != "auth/login" || fieldText(e, "Headers") != "X-Trace" {
		t.Errorf("fields %+v", e.Fields)
	}
	if len(e.Tags) != 1 || e.Tags[0] != "smoke" {
		t.Errorf("tags %v", e.Tags)
	}
}

func TestSearchIndex_Given_a_flow_with_nested_steps_When_indexed_Then_every_step_name_is_a_field(t *testing.T) {
	idx := searchIndexOf(t, nil)

	e := idx["f:C1:F1"]

	var steps []string
	for _, f := range e.Fields {
		if f.Label == "Step" {
			steps = append(steps, f.Text)
		}
	}
	if strings.Join(steps, "|") != "Create account|n2|Send welcome mail" {
		t.Errorf("steps %v", steps)
	}
}

func TestSearchIndex_Given_variables_When_indexed_Then_names_only_and_secrets_are_marked(t *testing.T) {
	ws, _ := loadedWorkspace(t, &vmtest.Backend{Cols: []model.Collection{searchCollection()}})

	entries := ws.SearchIndex(nil)

	seen := map[string]vm.SearchEntry{}
	for _, e := range entries {
		if e.Kind == vm.SearchVariable {
			seen[e.Title] = e
		}
		for _, f := range e.Fields {
			if strings.Contains(f.Text, "hunter2") || strings.Contains(f.Text, "secret-value") {
				t.Errorf("a value reached the index: %+v", e)
			}
		}
	}
	if seen["password"].Detail != "secret" || seen["password"].Where != "staging" || seen["password"].Node != "e:/c/environments/staging.yaml" {
		t.Errorf("secret %+v", seen["password"])
	}
	if seen["base_url"].Detail != "environment variable" {
		t.Errorf("env var %+v", seen["base_url"])
	}
	if r := seen["region"]; r.Detail != "collection variable" || r.Screen != "screen:collection:C1" || r.Where != "Shop" {
		t.Errorf("collection variable %+v", r)
	}
}

func TestSearchIndex_Given_environments_auths_and_schedules_When_indexed_Then_each_opens_somewhere(t *testing.T) {
	idx := searchIndexOf(t, []model.Schedule{{Name: "nightly", Flow: "signup", Cron: "0 3 * * *", Env: "staging"}})

	if e := idx["e:/c/environments/staging.yaml"]; e.Kind != vm.SearchEnvironment || e.Title != "staging" || e.Node == "" {
		t.Errorf("environment %+v", e)
	}
	if e := idx["a:C1:partner"]; e.Kind != vm.SearchAuth || e.Screen != "screen:auths" || e.Detail != "bearer" || fieldText(e, "About") != "Signs partner calls" {
		t.Errorf("auth %+v", e)
	}
	if e := idx["s:nightly"]; e.Kind != vm.SearchSchedule || e.Screen != "screen:schedules" || fieldText(e, "Flow") != "signup" || fieldText(e, "Environment") != "staging" {
		t.Errorf("schedule %+v", e)
	}
}

func TestSearchIndex_Given_a_flow_with_many_steps_When_indexed_Then_the_steps_are_capped(t *testing.T) {
	c := searchCollection()
	c.Flows[0].Nodes = nil
	for i := 0; i < 200; i++ {
		c.Flows[0].Nodes = append(c.Flows[0].Nodes, model.Node{ID: "n", Name: "step"})
	}
	ws, _ := loadedWorkspace(t, &vmtest.Backend{Cols: []model.Collection{c}})

	var got vm.SearchEntry
	for _, e := range ws.SearchIndex(nil) {
		if e.Kind == vm.SearchFlow {
			got = e
		}
	}

	if len(got.Fields) > 61 { // the path and at most 60 steps
		t.Errorf("%d fields", len(got.Fields))
	}
}

func TestSearchIndex_Given_a_body_and_template_reads_When_indexed_Then_the_body_has_no_token_and_uses_lists_the_names(t *testing.T) {
	// Before: a body and the names a request reads could not be found, and a pasted key would have been indexed with them.
	c := searchCollection()
	pasted := "sk_" + "live_" + "4eC39HqLyjWDarjt" + "T1zdp7dc" // joined here so no key-shaped text sits in the source
	c.Requests[0].Versions[0].Body = model.Body{JSON: `{"customer":"ada","key":"` + pasted + `","pw":"{{secret.db_password}}"}`}
	c.Requests[0].Versions[0].Auth = &model.Auth{Use: "partner"}
	c.Flows[0].Nodes = []model.Node{{ID: "n1", Name: "Pay", Body: nil}}
	ws, _ := loadedWorkspace(t, &vmtest.Backend{Cols: []model.Collection{c}})
	var e vm.SearchEntry
	for _, x := range ws.SearchIndex(nil) {
		if x.ID == "r:C1:R1" {
			e = x
		}
	}

	if !strings.Contains(e.Body, `"customer":"ada"`) || strings.Contains(e.Body, "4eC39") {
		t.Errorf("body %q: words stay, the key goes", e.Body)
	}
	for _, want := range []string{"db_password", "secret.db_password", "partner"} {
		if !contains(e.Uses, want) {
			t.Errorf("uses %v lacks %q", e.Uses, want)
		}
	}
}

func TestSearchIndex_Given_text_quoted_in_a_template_Then_it_is_not_a_name_that_is_read(t *testing.T) {
	// Before: {{orderId ?? 'ord_1'}} listed "ord_1" among what the request reads.
	// Arrange
	c := searchCollection()
	c.Requests[0].Versions[0].URL = `https://shop.test/orders/{{orderId ?? 'ord_1'}}?q={{term ?? "all_of_it"}}`
	ws, _ := loadedWorkspace(t, &vmtest.Backend{Cols: []model.Collection{c}})

	// Act
	var uses []string
	for _, x := range ws.SearchIndex(nil) {
		if x.ID == "r:C1:R1" {
			uses = x.Uses
		}
	}

	// Assert
	if !contains(uses, "orderId") || !contains(uses, "term") || contains(uses, "ord_1") || contains(uses, "all_of_it") {
		t.Errorf("uses = %v", uses)
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
