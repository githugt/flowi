// SPDX-License-Identifier: Apache-2.0

package recording

import "testing"

func TestNameFor_Given_a_method_and_path_Then_it_reads_like_a_person_would_name_it(t *testing.T) {
	cases := []struct {
		method, path, want, from string
	}{
		{"GET", "/orders", "List orders", NameFromRule},
		{"POST", "/orders", "Create an order", NameFromRule},
		{"GET", "/orders/{{id}}", "Get an order", NameFromRule},
		{"PUT", "/orders/{{id}}", "Update an order", NameFromRule},
		{"PATCH", "/orders/{{id}}", "Update an order", NameFromRule},
		{"DELETE", "/orders/{{id}}", "Delete an order", NameFromRule},
		{"GET", "/v1/orders/{{id}}/items", "List items of an order", NameFromRule},
		{"POST", "/orders/{{id}}/items", "Add an item to an order", NameFromRule},
		{"PUT", "/orders/{{id}}/address", "Change the address of an order", NameFromRule},
		{"POST", "/orders/{{id}}/cancel", "Cancel an order", NameFromRule},
		{"POST", "/auth/login", "Login", NameFromRule},
		{"GET", "/health", "Get health", NameFromRule},
		{"GET", "/api/v2/categories", "List categories", NameFromRule},
		{"GET", "/customers/{{id}}", "Get a customer", NameFromRule},
		{"GET", "/order-items", "List order items", NameFromRule},
		{"GET", "/users/{{id}}/addresses", "List addresses of a user", NameFromRule},
		{"GET", "/status", "Get status", NameFromRule},
		{"GET", "/", "GET /", NameFromPath},
		{"OPTIONS", "/orders", "OPTIONS /orders", NameFromPath},
		{"GET", "/{{id}}", "GET /{id}", NameFromPath},
	}
	for _, c := range cases {
		got, from := NameFor(c.method, c.path)
		if got != c.want || from != c.from {
			t.Errorf("NameFor(%s %s) = %q (%s), want %q (%s)", c.method, c.path, got, from, c.want, c.from)
		}
	}
}

func TestDefaultFolder_Given_a_path_Then_it_is_the_first_word_that_is_a_name(t *testing.T) {
	for path, want := range map[string]string{
		"/orders/{{id}}":      "orders",
		"/v1/customers":       "customers",
		"/api/v2/auth/login":  "auth",
		"/{{id}}":             "",
		"/":                   "",
		"/order-items/{{id}}": "order-items",
	} {
		if got := defaultFolder(path); got != want {
			t.Errorf("defaultFolder(%q) = %q, want %q", path, got, want)
		}
	}
}
