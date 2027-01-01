// SPDX-License-Identifier: Apache-2.0

package recording

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/importers"
)

func requestNamed(t *testing.T, r importers.Result, name string) int {
	t.Helper()
	for i, req := range r.Requests {
		if req.Name == name {
			return i
		}
	}
	var have []string
	for _, req := range r.Requests {
		have = append(have, req.Name)
	}
	t.Fatalf("no request named %q in %v", name, have)
	return -1
}

func TestSession_Keep_Given_a_recording_Then_it_makes_named_requests_in_the_folder_with_ids_as_variables(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "", "Authorization", "Bearer real-token")
	send(t, s, "GET", "/orders/2", "", "Authorization", "Bearer real-token")
	send(t, s, "POST", "/orders", `{"item":"mug"}`, "Content-Type", "application/json")
	send(t, s, "GET", "/health", "")

	_ = s.SetRules([]Rule{{ID: "h", Kind: KindPath, Op: OpStarts, Value: "/health"}})
	res, diags := s.Keep(KeepOptions{Folder: "recorded"})
	if diags.HasErrors() {
		t.Fatalf("diagnostics: %v", diags)
	}
	if len(res.Requests) != 2 {
		t.Fatalf("requests = %d, want 2 (the health check was ignored)", len(res.Requests))
	}
	get := res.Requests[requestNamed(t, res, "Get an order")]
	if get.Path != "recorded/orders/get-orders-id" {
		t.Errorf("path = %q, want recorded/orders/get-orders-id", get.Path)
	}
	if v := get.Versions[0]; !strings.HasSuffix(v.URL, "/orders/{{id}}") || v.Method != "GET" {
		t.Errorf("version = %+v, want GET .../orders/{{id}}", v)
	}
	// The credential is a placeholder, never the value.
	flat := fmt.Sprintf("%+v", res.Requests)
	if strings.Contains(flat, "real-token") || !strings.Contains(flat, "{{secret.authorization}}") {
		t.Errorf("credentials in the kept requests: %s", flat)
	}
	if len(res.Flows) != 0 {
		t.Error("no flow was asked for")
	}
}

func TestSession_Keep_Given_edits_and_keys_Then_only_the_chosen_requests_come_out_with_the_edits(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	send(t, s, "POST", "/orders", `{}`, "Content-Type", "application/json")
	send(t, s, "GET", "/orders", "")

	var postKey, getKey string
	for _, r := range s.Requests() {
		switch r.Name {
		case "Create an order":
			postKey = r.Key
		case "Get an order":
			getKey = r.Key
		}
	}
	name, folder, status, prefix := "Place an order", "checkout", "review", "Shop: "
	s.Update([]string{postKey}, Patch{Name: &name, Folder: &folder, Status: &status, Prefix: &prefix})

	res, _ := s.Keep(KeepOptions{Folder: "recorded", Keys: []string{postKey, getKey}})
	if len(res.Requests) != 2 {
		t.Fatalf("requests = %d, want 2 of the 3", len(res.Requests))
	}
	got := res.Requests[requestNamed(t, res, "Shop: Place an order")]
	if got.Path != "recorded/checkout/post-orders" || got.Status != "review" {
		t.Errorf("edited request = path %q status %q", got.Path, got.Status)
	}
}

func TestSession_Keep_Given_examples_on_Then_each_status_with_a_JSON_answer_is_pinned_once(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	send(t, s, "GET", "/orders/2", "") // the same status again: not a second example
	send(t, s, "GET", "/orders/99", "")

	with, _ := s.Keep(KeepOptions{Folder: "recorded", Examples: true})
	var statuses []int
	for _, ex := range with.Examples {
		statuses = append(statuses, ex.Status)
	}
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 404}) {
		t.Errorf("examples = %v, want one for 200 and one for 404", statuses)
	}
	if body := fmt.Sprint(with.Examples[0].Body); strings.Contains(body, "s3cret-token") {
		t.Errorf("an example holds the token: %s", body)
	}

	// Before: the recorder pinned nothing, and the importer only ever kept the first 2xx answer.
	without, _ := s.Keep(KeepOptions{Folder: "recorded"})
	if len(without.Examples) != 1 || without.Examples[0].Status != 200 {
		t.Errorf("examples = %+v with the option off, want only the first 2xx one", without.Examples)
	}
}

func TestSession_Keep_Given_a_base_URL_Then_requests_use_it_instead_of_the_upstream(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	res, _ := s.Keep(KeepOptions{Folder: "recorded", BaseURL: "{{env.base_url}}"})
	if got := res.Requests[0].Versions[0].URL; got != "{{env.base_url}}/orders/{{id}}" {
		t.Errorf("url = %q, want {{env.base_url}}/orders/{{id}}", got)
	}
	plain, _ := s.Keep(KeepOptions{Folder: "recorded"})
	if got := plain.Requests[0].Versions[0].URL; !strings.HasPrefix(got, "http://127.0.0.1") {
		t.Errorf("without a base URL the upstream's address stays: %q", got)
	}
}

func TestSession_Keep_Given_a_flow_name_Then_the_session_is_a_flow_in_order(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "POST", "/orders", `{}`, "Content-Type", "application/json")
	send(t, s, "GET", "/orders/42", "")
	res, _ := s.Keep(KeepOptions{Folder: "recorded", Flow: "checkout-session"})
	if len(res.Flows) != 1 || res.Flows[0].Name != "checkout-session" || res.Flows[0].Path != "recorded/checkout-session" {
		t.Fatalf("flows = %+v", res.Flows)
	}
	if got := len(res.Flows[0].Nodes); got != 2 {
		t.Errorf("nodes = %d, want 2 (one for each call)", got)
	}
}

func TestSession_Keep_Given_removed_and_ignored_calls_Then_none_of_them_is_kept(t *testing.T) {
	up := newShop(t)
	s := newSession(t, up)
	send(t, s, "GET", "/orders/1", "")
	send(t, s, "GET", "/logo.png", "")
	send(t, s, "GET", "/orders", "")
	s.Remove(s.Requests()[0].Key)
	res, _ := s.Keep(KeepOptions{Folder: "recorded"})
	if len(res.Requests) != 1 || res.Requests[0].Name != "List orders" {
		t.Errorf("kept = %v, want only List orders", res.Requests)
	}
}

// Before: a request kept from /orders/1 read {{id}} in its URL with no variable to fill it, and one that carried a
// credential read {{secret.authorization}} with no environment holding it, so neither could be sent.
func TestSession_Keep_Given_ids_and_credentials_Then_the_request_has_the_id_and_the_session_hands_over_the_credential(t *testing.T) {
	s := newSession(t, newShop(t))
	send(t, s, "GET", "/orders/7?api_key=old", "", "Authorization", "Bearer first")
	send(t, s, "GET", "/orders/8?api_key=abc", "", "Authorization", "Bearer second")
	res, _ := s.Keep(KeepOptions{Folder: "recorded"})
	get := res.Requests[requestNamed(t, res, "Get an order")].Versions[0]
	if len(get.Variables) != 1 || get.Variables[0].Key != "id" || get.Variables[0].Value != "7" {
		t.Errorf("variables = %+v, want id = 7, the first call's", get.Variables)
	}
	if names := SecretsOf(res); !slices.Equal(names, []string{"authorization", "api_key"}) && !slices.Equal(names, []string{"api_key", "authorization"}) {
		t.Errorf("secrets used = %v", names)
	}
	vals := s.SecretValues(SecretsOf(res))
	if vals["authorization"] != "Bearer second" || vals["api_key"] != "abc" {
		t.Errorf("values = %v, want the last call's", vals)
	}
	if strings.Contains(fmt.Sprintf("%+v", res), "Bearer") {
		t.Error("a credential is in the result")
	}
}
