// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/respdocs"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"
)

const petsSpec = `openapi: 3.0.3
info: {title: pets, version: "1"}
paths:
  /pets/{id}:
    get:
      operationId: getPet
      parameters:
        - {name: id, in: path, required: true, schema: {type: string}}
      responses:
        "200":
          description: the pet
          content:
            application/json:
              schema: {type: object, required: [name], properties: {name: {type: string}}}
        "404": {description: no such pet}
        "5XX":
          description: the server failed
          content:
            application/problem+json: {}
`

// conformanceWorkspace imports petsSpec into a collection and points its environment at a server that answers each
// pet id with a different kind of response.
func conformanceWorkspace(t *testing.T) (*Workspace, RequestTarget) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/pets/") {
		case "ok":
			rw.Header().Set("Content-Type", "application/json")
			_, _ = rw.Write([]byte(`{"name":"rex"}`))
		case "wrongbody":
			rw.Header().Set("Content-Type", "application/json")
			_, _ = rw.Write([]byte(`{"name":5}`))
		case "gone":
			rw.WriteHeader(http.StatusNotFound)
		case "teapot":
			rw.Header().Set("Content-Type", "application/json")
			rw.WriteHeader(http.StatusTeapot)
			_, _ = rw.Write([]byte(`{"name":"rex"}`))
		case "boom":
			rw.Header().Set("Content-Type", "application/problem+json")
			rw.WriteHeader(http.StatusBadGateway)
			_, _ = rw.Write([]byte(`{"title":"down"}`))
		case "text":
			rw.Header().Set("Content-Type", "text/plain")
			_, _ = rw.Write([]byte("rex"))
		}
	}))
	t.Cleanup(srv.Close)
	e := newEnv(t)
	envFile := filepath.Join(workspace.EnvironmentsDir(e.opts.Paths, workspace.DefaultName), "local.yaml")
	if err := os.MkdirAll(filepath.Dir(envFile), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envFile, []byte("id: 01JA0000000000000000000099\nvars:\n  base_url: "+srv.URL+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := e.open(t)
	m, err := w.Collections().Init(filepath.Join(t.TempDir(), "pets"), "pets", true)
	if err != nil {
		t.Fatal(err)
	}
	importMatrix(t, w, m.ID, ImportSource{Kind: ImportOpenAPI, Name: "pets.openapi.yaml", Data: []byte(petsSpec)})
	target, err := w.Requests().Find("getPet", "")
	if err != nil {
		t.Fatal(err)
	}
	return w, target
}

func sendPet(t *testing.T, w *Workspace, target RequestTarget, id string) engine.SendResult {
	t.Helper()
	s, err := w.Sending().Send(t.Context(), target, SendOptions{Env: "local", With: map[string]string{"id": id}})
	if err != nil {
		t.Fatal(err)
	}
	return drain(s)
}

func conformCodes(res engine.SendResult) []diag.Code {
	var out []diag.Code
	for _, d := range res.Diags {
		switch d.Code {
		case diag.CodeConformStatus, diag.CodeConformContentType, diag.CodeConformBody, diag.CodeConformNoDocs:
			out = append(out, d.Code)
		}
	}
	return out
}

func TestImport_should_keep_the_documented_responses_and_mark_schemas_as_from_the_description(t *testing.T) {
	// Before: the import kept only the JSON schemas, so a 204 or a 404 without a body was not known to be documented,
	// and the schema was not marked, so a later response could widen it.
	w, target := conformanceWorkspace(t)

	_, r, err := w.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}
	docs, kept := respdocs.Read(r.File, "1")
	_, source, found := w.Schemas().For(target, "1", SchemaPart{Kind: "response", Status: 200})

	if !kept || len(docs["404"]) != 0 || docs["5XX"][0] != "application/problem+json" || docs["200"][0] != "application/json" {
		t.Errorf("kept %v docs %v", kept, docs)
	}
	if !found || source != SchemaOpenAPI {
		t.Errorf("schema found %v source %q", found, source)
	}
}

func TestSendRequest_Given_validate_responses_warn_Then_each_kind_of_straying_is_a_warning_and_a_good_response_is_clean(t *testing.T) {
	w, target := conformanceWorkspace(t)
	if err := w.Settings().Set(settings.LayerUser, "validate_responses", "warn"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, id string
		want     []diag.Code
	}{
		{"documented status, type and body", "ok", nil},
		{"documented status without a body", "gone", nil},
		{"a documented range, with its media type", "boom", nil},
		{"status the description does not document", "teapot", []diag.Code{diag.CodeConformStatus}},
		{"body that breaks the schema", "wrongbody", []diag.Code{diag.CodeConformBody}},
		{"content type the description does not give", "text", []diag.Code{diag.CodeConformContentType}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := sendPet(t, w, target, tc.id)

			got := conformCodes(res)
			if strings.Join(codesAsText(got), ",") != strings.Join(codesAsText(tc.want), ",") {
				t.Errorf("got %v want %v (diags %v)", got, tc.want, res.Diags)
			}
			for _, d := range res.Diags {
				if len(got) > 0 && d.Code == got[0] && d.Severity != diag.SeverityWarning {
					t.Errorf("%s is %v, want a warning", d.Code, d.Severity)
				}
			}
		})
	}
}

func codesAsText(l []diag.Code) []string {
	out := make([]string, len(l))
	for i, c := range l {
		out[i] = string(c)
	}
	return out
}

func TestSendRequest_Given_validate_responses_error_Then_a_response_that_strays_fails_the_send_and_a_good_one_passes(t *testing.T) {
	w, target := conformanceWorkspace(t)
	if err := w.Settings().Set(settings.LayerUser, "validate_responses", "error"); err != nil {
		t.Fatal(err)
	}

	strays := sendPet(t, w, target, "wrongbody")
	fine := sendPet(t, w, target, "ok")

	if strays.Status != engine.StatusFailed || len(conformCodes(strays)) != 1 || !strays.Diags.HasErrors() {
		t.Errorf("a body that breaks the schema: %s %v", strays.Status, strays.Diags)
	}
	if fine.Status != engine.StatusPassed || len(conformCodes(fine)) != 0 {
		t.Errorf("a conforming response: %s %v", fine.Status, fine.Diags)
	}
}

func TestSendRequest_Given_validate_responses_off_Then_nothing_is_checked(t *testing.T) {
	w, target := conformanceWorkspace(t)

	res := sendPet(t, w, target, "wrongbody")

	if got := conformCodes(res); len(got) != 0 {
		t.Errorf("off must check nothing: %v", got)
	}
}

func TestSendRequest_Given_a_response_that_differs_from_the_description_Then_the_description_schema_is_not_widened(t *testing.T) {
	// Before: an imported schema counted as learned, so a 200 with another shape widened it and the run never
	// said the response broke the description.
	w, target := conformanceWorkspace(t)

	sendPet(t, w, target, "wrongbody")

	got, source, _ := w.Schemas().For(target, "1", SchemaPart{Kind: "response", Status: 200})
	props, _ := got["properties"].(map[string]any)
	name, _ := props["name"].(map[string]any)
	if source != SchemaOpenAPI || name["type"] != "string" {
		t.Errorf("source %q schema %v", source, got)
	}
}

func TestConformance_Given_a_request_imported_before_documentation_was_kept_Then_one_note_says_so(t *testing.T) {
	w, target := conformanceWorkspace(t)
	_, r, _ := w.requestFor(target)
	if err := os.Remove(respdocs.Path(r.File, "1")); err != nil {
		t.Fatal(err)
	}

	got := schemaChecker{w}.Conformance(w.Collections().List()[0], r, "1", engine.Record{Status: 200})

	if len(got) != 1 || got[0].Code != diag.CodeConformNoDocs || got[0].Severity != diag.SeverityWarning {
		t.Errorf("got %v", got)
	}
}

func TestConformance_Given_a_request_that_is_not_from_a_description_Then_nothing_is_checked(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	_, r, _ := w.requestFor(target)

	got := schemaChecker{w}.Conformance(w.Collections().List()[0], r, "1", engine.Record{Status: 418})

	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestRunFlow_Given_the_run_asks_for_error_while_the_setting_is_off_Then_a_response_that_strays_fails_the_step(t *testing.T) {
	// Before: validate_responses had no per-run choice, so a CI job could not turn the check on without editing the
	// collection.
	w, target := conformanceWorkspace(t)
	_, r, _ := w.requestFor(target)
	c := w.Collections().List()[0]
	ft, err := w.Flows().New(c.Manifest.ID, "pet-flow")
	if err != nil {
		t.Fatal(err)
	}
	flow := model.Flow{Meta: model.Meta{ID: ft.Flow, Name: "pet-flow"}, Path: "pet-flow",
		Nodes: []model.Node{{ID: "pet", Type: "request", Request: &model.RequestCall{Request: model.Ref{ID: r.ID, Path: r.Path}, With: []model.KeyValue{{Key: "id", Value: "wrongbody"}}}}}}
	if err := w.Flows().Save(ft, flow, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	run := func(mode string) engine.RunResult {
		started, err := w.Flows().Run(t.Context(), ft, RunOptions{Env: "local", ValidateResponses: mode})
		if err != nil {
			t.Fatal(err)
		}
		return drainRun(started)
	}

	off, warn, fail := run(""), run("warn"), run("error")

	if off.Status != engine.StatusPassed || warn.Status != engine.StatusPassed || fail.Status != engine.StatusFailed {
		t.Errorf("off %s warn %s error %s (%v)", off.Status, warn.Status, fail.Status, fail.Diags)
	}
	if hasConform(off) || !hasConform(warn) || !hasConform(fail) {
		t.Errorf("diagnostics: off %v warn %v error %v", off.Report.Nodes, warn.Report.Nodes, fail.Report.Nodes)
	}
	if got := warn.Report.Nodes[0].Diagnostics; len(got) == 0 || got[0].Code != string(diag.CodeConformBody) || got[0].Severity != "warning" {
		t.Errorf("the step carries the problem as a warning: %v", got)
	}
}

// hasConform says whether a node of the run's report carries a body conformance problem.
func hasConform(res engine.RunResult) bool {
	for _, n := range res.Report.Nodes {
		for _, d := range n.Diagnostics {
			if d.Code == string(diag.CodeConformBody) {
				return true
			}
		}
	}
	return false
}
