// SPDX-License-Identifier: Apache-2.0

package importers_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/githugt/flowi/lib/asyncapi"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers/bruno"
	"github.com/githugt/flowi/lib/importers/curl"
	"github.com/githugt/flowi/lib/importers/har"
	"github.com/githugt/flowi/lib/importers/hoppscotch"
	"github.com/githugt/flowi/lib/importers/httpfile"
	"github.com/githugt/flowi/lib/importers/insomnia"
	"github.com/githugt/flowi/lib/importers/openrpc"
	"github.com/githugt/flowi/lib/importers/postman"
	"github.com/githugt/flowi/lib/importers/thunderclient"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/openapi"
)

// A file that is empty, cut off, binary or the wrong shape must come back as a diagnostic that says the import failed
// (FLW-IMPORT-002 not a document of this kind, FLW-IMPORT-004 not readable), with nothing imported and no panic.
func TestImport_Given_malformed_input_When_imported_Then_every_importer_fails_with_an_import_diagnostic_and_imports_nothing(t *testing.T) {
	newID := func() model.ID { return "01JA0000000000000000000001" }
	importers := map[string]func([]byte) (int, diag.List){
		"postman":       func(b []byte) (int, diag.List) { r, d := postman.Import(b, "x.json"); return len(r.Requests), d },
		"insomnia":      func(b []byte) (int, diag.List) { r, d := insomnia.Import(b, "x.json"); return len(r.Requests), d },
		"thunderclient": func(b []byte) (int, diag.List) { r, d := thunderclient.Import(b, "x.json"); return len(r.Requests), d },
		"hoppscotch":    func(b []byte) (int, diag.List) { r, d := hoppscotch.Import(b, "x.json"); return len(r.Requests), d },
		"har":           func(b []byte) (int, diag.List) { r, d := har.Import(b, "x.har"); return len(r.Requests), d },
		"curl":          func(b []byte) (int, diag.List) { r, d := curl.Import(b, "x.sh"); return len(r.Requests), d },
		"openrpc":       func(b []byte) (int, diag.List) { r, d := openrpc.Import(b, "x.json"); return len(r.Requests), d },
		"openapi": func(b []byte) (int, diag.List) {
			r, d := openapi.Import(b, openapi.Options{NewID: newID})
			return len(r.Requests), d
		},
		"asyncapi": func(b []byte) (int, diag.List) {
			r, d := asyncapi.Import(b, asyncapi.Options{NewID: newID})
			return len(r.Requests), d
		},
		"bruno": func(b []byte) (int, diag.List) {
			r, d := bruno.Import(fstest.MapFS{"bruno.json": {Data: b}}, ".")
			return len(r.Requests), d
		},
	}
	inputs := map[string][]byte{
		"empty":     nil,
		"cut_off":   []byte("{"),
		"binary":    {0x00, 0x01, 0x02, 0xff, 0xfe},
		"a_number":  []byte("42"),
		"a_string":  []byte(`"just text"`),
		"a_list":    []byte("[]"),
		"too_deep":  []byte(strings.Repeat("[", 5000) + strings.Repeat("]", 5000)),
		"not_ours":  []byte(`{"unrelated": true}`),
		"all_blank": []byte("   \n\n\t "),
	}

	for name, run := range importers {
		for input, data := range inputs {
			if name == "bruno" && input == "not_ours" {
				continue // a bruno.json with other fields is a collection with no requests, not a malformed one
			}
			t.Run(name+"/"+input, func(t *testing.T) {
				got, d := run(data)

				if !d.HasErrors() || got != 0 {
					t.Fatalf("imported %d requests, diagnostics %v: malformed input must fail and import nothing", got, d)
				}
				if code := d[0].Code; code != diag.CodeImportInvalid && code != diag.CodeImportSyntax {
					t.Errorf("first diagnostic is %s, want an import diagnostic", code)
				}
			})
		}
	}
}

func TestImport_Given_an_http_file_with_no_request_When_imported_Then_it_fails_with_FLW_IMPORT_002(t *testing.T) {
	for name, text := range map[string]string{"empty": "", "only_comments": "# nothing here\n// at all\n###\n"} {
		t.Run(name, func(t *testing.T) {
			r, d := httpfile.Import([]byte(text), "x.http")

			if !d.HasErrors() || d[0].Code != diag.CodeImportInvalid || len(r.Requests) != 0 {
				t.Fatalf("requests %d, diagnostics %v", len(r.Requests), d)
			}
		})
	}
}
