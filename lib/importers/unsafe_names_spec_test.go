// SPDX-License-Identifier: Apache-2.0

package importers_test

import (
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/githugt/flowi/lib/asyncapi"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers/bruno"
	"github.com/githugt/flowi/lib/importers/httpfile"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
)

// safePath reports whether p stays inside the collection and holds nothing a file system refuses.
func safePath(p string) bool {
	return p != "" && !path.IsAbs(p) && !strings.ContainsAny(p, "\\:*?\"<>|\x00") && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../")
}

// The specification and file importers take names from the document too: an operation id, a tag, a channel address,
// an `# @name`, a Bruno request or folder. Each becomes a path inside the collection.
func TestImport_should_turn_a_hostile_name_into_a_safe_path_in_the_spec_and_file_importers(t *testing.T) {
	const hostile = `../../etc/pass wd/..\\x:*?<>|`
	newID := func() model.ID { return "01JA0000000000000000000001" }
	paths := map[string]func() ([]string, diag.List){
		"openapi": func() ([]string, diag.List) {
			doc := `{"openapi":"3.0.3","info":{"title":"t","version":"1"},"paths":{"/p":{"get":{"operationId":"` + hostile + `","tags":["` + hostile + `"],"responses":{"200":{"description":"ok"}}}}}}`
			r, d := openapi.Import([]byte(doc), openapi.Options{NewID: newID})
			var out []string
			for _, q := range r.Requests {
				out = append(out, q.Path)
			}
			return out, d
		},
		"asyncapi": func() ([]string, diag.List) {
			doc := `{"asyncapi":"3.0.0","info":{"title":"t","version":"1"},"servers":{"s":{"host":"h:1","protocol":"nats"}},` +
				`"channels":{"c":{"address":"` + hostile + `","messages":{"m":{"payload":{"type":"string"}}}}},` +
				`"operations":{"` + hostile + `":{"action":"send","channel":{"$ref":"#/channels/c"}}}}`
			r, d := asyncapi.Import([]byte(doc), asyncapi.Options{NewID: newID})
			var out []string
			for _, q := range r.Requests {
				out = append(out, q.Path)
			}
			return out, d
		},
		"httpfile": func() ([]string, diag.List) {
			r, d := httpfile.Import([]byte("### x\n# @name ../../etc/pass wd\nGET https://example.com/a\n"), "x.http")
			var out []string
			for _, q := range r.Requests {
				out = append(out, q.Path)
			}
			return out, d
		},
		"bruno": func() ([]string, diag.List) {
			request := "\n\nget {\n  url: https://example.com\n  body: none\n  auth: none\n}\n"
			fsys := fstest.MapFS{
				"bruno.json":          {Data: []byte(`{"version":"1","name":"B","type":"collection"}`)},
				"a/b.bru":             {Data: []byte("meta {\n  name: ../../etc/x:y\n}" + request)},
				"..%2f/c.bru":         {Data: []byte("meta {\n  name: c\n}" + request)},
				"folder:x/folder.bru": {Data: []byte("meta {\n  name: ../..\n}\n")},
				"folder:x/d.bru":      {Data: []byte("meta {\n  name: d\n}" + request)},
			}
			r, d := bruno.Import(fsys, ".")
			var out []string
			for _, q := range r.Requests {
				out = append(out, q.Path)
			}
			return out, d
		},
	}

	for name, run := range paths {
		t.Run(name, func(t *testing.T) {
			got, fatal := run()

			if fatal.HasErrors() || len(got) == 0 {
				t.Fatalf("fatal %v, paths %v", fatal, got)
			}
			for _, p := range got {
				if !safePath(p) {
					t.Errorf("path %q is not a safe path inside the collection", p)
				}
			}
		})
	}
}
