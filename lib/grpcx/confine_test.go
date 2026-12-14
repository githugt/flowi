// SPDX-License-Identifier: Apache-2.0

package grpcx_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/grpcx"
)

func TestMethods_Given_proto_paths_outside_the_collection_Then_they_are_refused(t *testing.T) {
	// Before: Protos and Imports were joined onto the root as written, so "../x.proto", an absolute path or a
	// symlink made the compiler read files outside the collection.
	base := t.TempDir()
	root := filepath.Join(base, "col")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "x.proto")
	if err := os.WriteFile(outside, []byte(`syntax = "proto3"; package p; service S { rpc M(E) returns (E); } message E {}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link.proto")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	cases := map[string]grpcx.Call{
		"climbs out": {Root: root, Protos: []string{"../x.proto"}},
		"absolute":   {Root: root, Protos: []string{outside}},
		"symlink":    {Root: root, Protos: []string{"link.proto"}},
		"import dir": {Root: root, Protos: []string{"a.proto"}, Imports: []string{".."}},
	}
	for name, call := range cases {
		_, err := grpcx.Methods(t.Context(), call)

		if err == nil || !strings.Contains(err.Error(), "outside the collection folder") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}
