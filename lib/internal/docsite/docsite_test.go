// SPDX-License-Identifier: Apache-2.0

package docsite

import (
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func sample() Input {
	return Input{
		Collection: model.Collection{
			Manifest: model.Manifest{Meta: model.Meta{Name: "Shop", Description: "The **shop** API."}},
			Requests: []model.Request{
				{Meta: model.Meta{Name: "Create order", Description: "Makes an order."}, Path: "orders/create", Default: "1", Tags: []string{"orders"},
					Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "{{env.base}}/orders",
						Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer typed-secret"}, {Key: "X-Api-Key", Value: "{{secret.key}}"}, {Key: "Accept", Value: "application/json"}, {Key: "X-Off", Value: "off", Disabled: true}},
						Query:   []model.KeyValue{{Key: "token", Value: "typed-token"}, {Key: "limit", Value: "10", Description: "how many"}},
						Body:    model.Body{JSON: `{"email": "a@b.c", "password": "typed-pw"}`},
						Extract: []model.Extraction{{Name: "orderId", From: "body", Path: "$.id"}},
						Assert:  []string{"status == 201"}}}},
				{Meta: model.Meta{Name: "Get order"}, Path: "orders/get", Default: "1",
					Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base}}/orders/{{orderId}}"}}},
			},
			Flows: []model.Flow{{Meta: model.Meta{Name: "Checkout", Description: "Order then read it back.\nMore."}, Path: "checkout",
				Inputs: []model.Input{{Name: "email", Type: "string"}, {Name: "password", Default: "typed-default"}},
				Nodes: []model.Node{
					{ID: "make", Type: "request", Name: "Make it", Request: &model.RequestCall{Request: model.Ref{Path: "orders/create"}}},
					{ID: "read", Type: "request", When: "make.ok", Request: &model.RequestCall{Request: model.Ref{Path: "orders/get"}}},
				}}},
		},
		Examples:  map[string]map[string]any{"orders/create": {"201": map[string]any{"id": "o-1", "access_token": "typed-example-token"}}},
		Notebooks: map[string]string{"intro": "# Intro\n\nSee [the shop](https://example.com).\n"},
		Style:     "body{}",
	}
}

func TestBuild_Given_a_collection_Then_there_is_a_page_for_the_index_each_request_flow_and_notebook(t *testing.T) {
	// Before: n/a. A collection could only be read inside Flowi.
	pages := Build(sample())

	for _, want := range []string{"index.html", "requests/orders/create.html", "requests/orders/get.html", "flows/checkout.html", "notebooks/intro.html"} {
		if _, ok := pages[want]; !ok {
			t.Errorf("no page %s; have %v", want, keys(pages))
		}
	}
	index := pages["index.html"]
	if !strings.Contains(index, "<h1>Shop</h1>") || !strings.Contains(index, "<strong>shop</strong>") || !strings.Contains(index, `href="requests/orders/create.html"`) || !strings.Contains(index, `href="notebooks/intro.html"`) || !strings.Contains(index, "Order then read it back.") {
		t.Errorf("index:\n%s", index)
	}
}

func TestBuild_Given_credentials_in_the_collection_Then_no_page_shows_a_typed_one(t *testing.T) {
	// Before: n/a. A docs site goes to people who must not get a key from it.
	for file, page := range Build(sample()) {
		for _, secret := range []string{"typed-secret", "typed-token", "typed-pw", "typed-default", "typed-example-token"} {
			if strings.Contains(page, secret) {
				t.Errorf("%s shows %q", file, secret)
			}
		}
	}
	create := Build(sample())["requests/orders/create.html"]
	for _, want := range []string{"(redacted)", "{{secret.key}}", "application/json", "how many", "$.id", "status == 201"} {
		if !strings.Contains(create, want) {
			t.Errorf("the request page lacks %q:\n%s", want, create)
		}
	}
	if strings.Contains(create, "X-Off") {
		t.Error("a switched-off header is shown")
	}
}

func TestBuild_Given_names_with_html_and_paths_that_climb_Then_nothing_is_live_and_every_page_stays_in_the_site(t *testing.T) {
	in := sample()
	in.Collection.Manifest.Name = `<script>alert(1)</script>`
	in.Collection.Requests = append(in.Collection.Requests, model.Request{Meta: model.Meta{Name: `<img src=x onerror=alert(1)>`}, Path: "../../etc/passwd", Default: "1",
		Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: `"><script>x</script>`}}})
	in.Notebooks["../escape"] = "<script>x</script>"

	pages := Build(in)

	for file, page := range pages {
		if strings.Contains(page, "<script") || strings.Contains(page, "<img") || strings.Contains(page, `onerror=alert`) && strings.Contains(page, "<img") {
			t.Errorf("%s has live markup:\n%s", file, page)
		}
		if path.IsAbs(file) || strings.Contains(file, "..") || strings.Contains(file, "\\") {
			t.Errorf("page %q is outside the site", file)
		}
	}
}

var href = regexp.MustCompile(`href="([^"#]+)"`)

func TestBuild_Given_a_site_Then_every_link_between_pages_goes_to_a_page_that_exists(t *testing.T) {
	pages := Build(sample())

	for file, page := range pages {
		for _, m := range href.FindAllStringSubmatch(page, -1) {
			target := m[1]
			if strings.Contains(target, "://") {
				continue
			}
			resolved := path.Clean(path.Join(path.Dir(file), target))
			if _, ok := pages[resolved]; !ok {
				t.Errorf("%s links to %s, which resolves to %s: no such page", file, target, resolved)
			}
		}
	}
}

func TestBuild_Given_a_flow_Then_its_steps_are_listed_in_order_with_links_to_the_requests_they_run(t *testing.T) {
	flow := Build(sample())["flows/checkout.html"]

	first, second := strings.Index(flow, "Make it"), strings.Index(flow, "<strong>read</strong>")
	if first < 0 || second < first || !strings.Contains(flow, `href="../requests/orders/create.html"`) || !strings.Contains(flow, "when <code>make.ok</code>") {
		t.Errorf("flow:\n%s", flow)
	}
}

func TestBuild_Given_the_same_input_Then_the_same_pages_come_out(t *testing.T) {
	a, b := Build(sample()), Build(sample())

	if len(a) != len(b) {
		t.Fatalf("%d pages then %d", len(a), len(b))
	}
	for file, page := range a {
		if b[file] != page {
			t.Errorf("%s differs between two builds", file)
		}
	}
}

func keys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestBuild_Given_a_notebook_in_a_folder_Then_its_page_is_in_that_folder_and_links_back_to_the_index(t *testing.T) {
	// Before: n/a. Notebooks sit in folders, so a page's name has slashes in it.
	in := sample()
	in.Notebooks["guides/start/first"] = "# First\n"

	pages := Build(in)

	page, ok := pages["notebooks/guides/start/first.html"]
	if !ok || !strings.Contains(page, `href="../../../index.html"`) || !strings.Contains(pages["index.html"], `notebooks/guides/start/first.html`) {
		t.Errorf("have %v\n%s", keys(pages), page)
	}
}
