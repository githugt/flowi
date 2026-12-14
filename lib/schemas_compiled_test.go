// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"testing"

	"github.com/githugt/flowi/lib/schemainfer"
)

func TestCompiledSchemas_should_reuse_a_schema_until_its_file_changes(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	part := SchemaPart{Kind: "response", Status: 200}
	if err := w.Schemas().Replace(target, "1", part, schemainfer.Schema{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	first, ok := w.compiledSchemaFor(target, "1", part)
	again, _ := w.compiledSchemaFor(target, "1", part)
	if !ok || first != again {
		t.Fatalf("an unchanged schema was compiled again: %p %p ok=%v", first, again, ok)
	}

	// Before: a hand edit was only seen because every send read and compiled the file again.
	if err := w.Schemas().Replace(target, "1", part, schemainfer.Schema{"type": "object", "required": []any{"nope"}}); err != nil {
		t.Fatal(err)
	}
	edited, _ := w.compiledSchemaFor(target, "1", part)

	vs, err := edited.Validate(map[string]any{})
	if edited == first || err != nil || len(vs) != 1 {
		t.Fatalf("the edited schema was not used: same=%v violations %v err %v", edited == first, vs, err)
	}
}

func TestCompiledSchemas_Given_a_deleted_or_unusable_file_Then_there_is_no_schema_to_check(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	part := SchemaPart{Kind: "response", Status: 200}
	if err := w.Schemas().Replace(target, "1", part, schemainfer.Schema{"type": "object"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := w.compiledSchemaFor(target, "1", part); !ok {
		t.Fatal("no compiled schema")
	}
	file := schemaPathOf(t, w, target, "1-200.json")

	if err := os.WriteFile(file, []byte(`{"type":"nonsense"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, badOK := w.compiledSchemaFor(target, "1", part)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	_, goneOK := w.compiledSchemaFor(target, "1", part)

	if badOK || goneOK {
		t.Fatalf("an unusable schema checks nothing: bad=%v deleted=%v", badOK, goneOK)
	}
}
