// SPDX-License-Identifier: Apache-2.0

package har

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func TestEndpointOf_Given_calls_to_one_endpoint_Then_they_share_a_key_and_ids_are_variables(t *testing.T) {
	a, ok := EndpointOf("get", "https://api.example.com/v1/orders/1042?x=1")
	b, _ := EndpointOf("GET", "https://api.example.com/v1/orders/77")
	if !ok || a.Key() != b.Key() || a.Path != "/v1/orders/{{id}}" || a.Method != "GET" || a.Host != "api.example.com" {
		t.Errorf("a = %+v, b = %+v", a, b)
	}
	if _, ok := EndpointOf("GET", "/orders"); ok {
		t.Error("a URL without a host is not an endpoint")
	}
}

const twoStatuses = `{"log":{"entries":[
 {"_resourceType":"xhr","request":{"method":"GET","url":"https://api.example.com/orders/1","headers":[],"queryString":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"application/json","text":"{\"id\":1}"}}},
 {"_resourceType":"xhr","request":{"method":"GET","url":"https://api.example.com/orders/2","headers":[],"queryString":[]},
  "response":{"status":404,"headers":[],"content":{"mimeType":"application/json","text":"{\"error\":\"none\"}"}}},
 {"_resourceType":"xhr","request":{"method":"GET","url":"https://api.example.com/orders/3","headers":[],"queryString":[]},
  "response":{"status":200,"headers":[],"content":{"mimeType":"application/json","text":"{\"id\":3}"}}}
]}}`

func TestImportWith_Given_per_status_examples_Then_each_status_is_pinned_once(t *testing.T) {
	// Before: only the first 2xx JSON answer of an endpoint was kept as an example.
	plain, _ := Import([]byte(twoStatuses), "x.har")
	if len(plain.Examples) != 1 || plain.Examples[0].Status != 200 {
		t.Fatalf("default examples = %+v, want the first 2xx one", plain.Examples)
	}
	res, _ := ImportWith([]byte(twoStatuses), "x.har", Options{ExamplesPerStatus: true})
	if len(res.Examples) != 2 || res.Examples[0].Status != 200 || res.Examples[1].Status != 404 {
		t.Errorf("examples = %+v, want 200 then 404", res.Examples)
	}
	if res.Examples[0].Name != "har-200" || res.Examples[1].Name != "har-404" {
		t.Errorf("example names = %q, %q", res.Examples[0].Name, res.Examples[1].Name)
	}
}

func TestImportWith_Given_a_path_and_customize_Then_requests_land_there_with_that_name(t *testing.T) {
	res, _ := ImportWith([]byte(twoStatuses), "x.har", Options{
		Path: func(method, _, _ string) string { return "recorded/orders/" + strings.ToLower(method) },
		Customize: func(req *model.Request, _, _, _ string) {
			req.Name, req.Status = "Get an order", "review"
		},
	})
	if len(res.Requests) != 1 {
		t.Fatalf("requests = %d, want 1", len(res.Requests))
	}
	if r := res.Requests[0]; r.Path != "recorded/orders/get" || r.Name != "Get an order" || r.Status != "review" {
		t.Errorf("request = path %q name %q status %q", r.Path, r.Name, r.Status)
	}
	for _, ex := range res.Examples {
		if ex.RequestPath != "recorded/orders/get" {
			t.Errorf("an example points at %q, not the request's path", ex.RequestPath)
		}
	}
}
