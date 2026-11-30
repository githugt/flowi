// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"os"
	"path/filepath"
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

func TestIgnoreFileOf_should_write_a_file_relative_to_the_collection(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "descriptions", "shop.openapi.yaml")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	tests := []struct{ name, cwd, given, want string }{
		{"nothing", root, "", ""},
		{"absolute", t.TempDir(), file, "descriptions/shop.openapi.yaml"},
		{"relative to the folder it is run in", root, "descriptions/shop.openapi.yaml", "descriptions/shop.openapi.yaml"},
		{"run from a sub folder", filepath.Join(root, "descriptions"), "shop.openapi.yaml", "descriptions/shop.openapi.yaml"},
		{"already relative to the collection, from elsewhere", t.TempDir(), "requests/login.req.yaml", "requests/login.req.yaml"},
		{"written with a ./", t.TempDir(), "./requests/login.req.yaml", "requests/login.req.yaml"},
	}
	for _, tc := range tests {
		if got := ignoreFileOf(root, tc.cwd, tc.given); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestDescribeIgnore_should_say_where_a_problem_is_ignored(t *testing.T) {
	tests := []struct {
		rule flowi.IgnoreRule
		want string
	}{
		{flowi.IgnoreRule{Code: "FLW-A"}, "FLW-A everywhere in the collection"},
		{flowi.IgnoreRule{Code: "FLW-A", File: "r.req.yaml"}, "FLW-A in r.req.yaml"},
		{flowi.IgnoreRule{Code: "FLW-A", Host: "h.test"}, "FLW-A for h.test"},
		{flowi.IgnoreRule{Code: "FLW-A", File: "r.req.yaml", Host: "h.test"}, "FLW-A in r.req.yaml for h.test"},
	}
	for _, tc := range tests {
		if got := describeIgnore(tc.rule); got != tc.want {
			t.Errorf("%q, want %q", got, tc.want)
		}
	}
}
