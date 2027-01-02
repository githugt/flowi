// SPDX-License-Identifier: Apache-2.0

package template_test

import (
	"testing"

	"github.com/githugt/flowi/lib/template"
)

// Before: nodes.request-2.status was read as a subtraction and failed with "bad number syntax".
func TestCheck_Given_a_step_name_with_a_hyphen_When_read_through_nodes_Then_it_is_that_step(t *testing.T) {
	scope := template.Scope{Values: map[string]any{"nodes": map[string]any{"request-2": map[string]any{"status": 200}, "create-user": map[string]any{"status": 201}}}}

	for _, line := range []string{"nodes.request-2.status == 200", "nodes.create-user.status == 201", `nodes["request-2"].status - 1 == 199`, "nodes.request-2.status - 1 == 199"} {
		if ok, _, err := template.Check(line, scope); err != nil || !ok {
			t.Errorf("%s: %v %v", line, ok, err)
		}
	}
}
