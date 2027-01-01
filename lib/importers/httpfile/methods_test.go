// SPDX-License-Identifier: Apache-2.0

package httpfile

import (
	"testing"
)

func TestRequestLine_Given_query_Then_it_is_a_method_not_a_url(t *testing.T) {
	// Act
	m := requestLine.FindStringSubmatch("QUERY https://api.example.com/search")

	// Assert
	if m == nil || m[1] != "QUERY" || m[2] != "https://api.example.com/search" {
		t.Fatalf("match %q", m)
	}
}

// Before: any one word on its own line, "{" or "null" included, became a GET request to it.
func TestImport_Given_a_line_that_is_neither_a_method_nor_an_address_Then_it_is_not_a_request(t *testing.T) {
	for _, text := range []string{"{", "[", "null", "hello", "---", "<html>", "openapi:", `"name":`, "{{", `{"id":"{{x}}"}`} {
		t.Run(text, func(t *testing.T) {
			r, _ := Import([]byte(text+"\n"), "x.http")

			if len(r.Requests) != 0 {
				t.Errorf("imported as %s %s", r.Requests[0].Versions[0].Method, r.Requests[0].Versions[0].URL)
			}
		})
	}
}

// Before: n/a. REST Client allows an address on its own, without a method.
func TestImport_Given_an_address_without_a_method_Then_it_is_a_get(t *testing.T) {
	for _, address := range []string{
		"https://x.test/pets", "/pets?limit=1", "{{host}}/pets", "{{host}}", "example.com", "api.example.com/pets",
		"localhost:8080/pets", "localhost", "127.0.0.1:{{port}}/x", "api:8080", "[::1]:8080/x", "ws://x.test/feed", "api-{{stage}}.example.com/x",
	} {
		t.Run(address, func(t *testing.T) {
			r, _ := Import([]byte(address+"\n"), "x.http")

			if len(r.Requests) != 1 || r.Requests[0].Versions[0].Method != "GET" {
				t.Fatalf("got %+v", r.Items)
			}
		})
	}
}
