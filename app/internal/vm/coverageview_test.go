// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestCountByTag_Given_requests_in_folders_When_counted_Then_each_tag_has_what_is_used_of_how_many(t *testing.T) {
	// Before: coverage was one total, with nothing to say which part of the API was behind.
	var tags []vm.TagCoverage

	for _, op := range []struct {
		request string
		used    bool
	}{{"users/get", true}, {"orders/list", false}, {"users/delete", false}, {"health", true}} {
		tags = vm.CountByTag(tags, op.request, op.used)
	}

	want := []vm.TagCoverage{{Name: "orders", Total: 1}, {Name: "untagged", Used: 1, Total: 1}, {Name: "users", Used: 1, Total: 2}}
	if !slices.Equal(tags, want) {
		t.Fatalf("tags %+v", tags)
	}
}

func TestOperationPath_Given_an_address_When_read_Then_only_the_path_as_described(t *testing.T) {
	// Before: the screen named operations by their file, not by the path the description uses.
	tests := []struct{ address, want string }{
		{"{{env.base_url}}/users/{{id}}", "/users/{id}"},
		{"https://api.example.com/orders?limit=1", "/orders"},
		{"{{base_url}}", "/"},
		{"/payments/{{ payment_id }}/refund", "/payments/{payment_id}/refund"},
	}
	for _, tt := range tests {
		t.Run(tt.address, func(t *testing.T) {
			got := vm.OperationPath(tt.address)

			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
