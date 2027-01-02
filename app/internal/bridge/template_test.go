// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"slices"
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

// Before: passing a value on meant knowing how to write {{nodes.<step>.<name>}}.
func TestEarlierValue_Given_completions_Then_only_the_values_a_step_gives_are_offered(t *testing.T) {
	var got []string
	for _, c := range []flowi.Completion{
		{Text: "nodes.login", Detail: "request node"}, {Text: "nodes.login.status", Detail: "request output"},
		{Text: "nodes.login.token", Detail: "extract $.token"}, {Text: "nodes.login.body.user.id", Detail: "from the pinned example"}, {Text: "env.base_url"},
	} {
		if v, ok := earlierValue(c); ok {
			got = append(got, v.Label+" "+v.Template)
		}
	}

	want := []string{"token, from login {{nodes.login.token}}", "body.user.id, from login {{nodes.login.body.user.id}}"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
