// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

const keyedDoc = `openapi: 3.0.3
info: {title: Library, version: "1"}
servers:
  - url: /relative
  - url: http://localhost:9999/{base}/
    variables: {base: {default: api}}
components:
  securitySchemes:
    key: {type: apiKey, in: header, name: X-Api-Key}
    sso: {type: openIdConnect, openIdConnectUrl: "http://localhost:9999/oidc"}
security:
  - key: []
paths:
  /books:
    get: {operationId: getBooks, responses: {"200": {description: ok}}}
  /health:
    get: {operationId: health, security: [], responses: {"200": {description: ok}}}
`

// Before: the server address and the authentication of an OpenAPI document were dropped: every imported request
// lacked base_url and none sent the key.
func TestImport_Given_a_document_with_a_server_and_a_key_Then_the_requests_can_be_sent_once_the_key_is_set(t *testing.T) {
	w, c := petsCollection(t)
	plan, err := w.previewImport(ImportOpenAPI, []byte(keyedDoc), c)
	if err != nil {
		t.Fatal(err)
	}
	want := []ImportSetUp{
		{Label: "Environment", Name: "library", Text: "base_url = http://localhost:9999/api"},
		{Label: "Auth", Name: "key", Text: "header X-Api-Key from the secret api_key", Secret: "api_key", Environment: "library"},
	}
	if !slices.Equal(plan.SetUp, want) {
		t.Errorf("set up %+v", plan.SetUp)
	}

	if err := w.Imports().Apply(plan, ApplyOptions{}); err != nil {
		t.Fatal(err)
	}

	books, health := requestAt(t, w, c, "getBooks"), requestAt(t, w, c, "health")
	if a := books.Versions[0].Auth; a == nil || a.Use != "key" || health.Versions[0].Auth != nil {
		t.Errorf("auth %+v and %+v", books.Versions[0].Auth, health.Versions[0].Auth)
	}
	envs := w.Environments().List()
	i := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == "library" })
	if i < 0 || len(envs[i].Vars) != 2 || !envs[i].Vars[1].Secret || envs[i].Vars[1].Value != "" {
		t.Errorf("environments %+v", envs)
	}

	again, err := w.previewImport(ImportOpenAPI, []byte(keyedDoc), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(again.SetUp) != 0 {
		t.Errorf("a second import sets up %+v: what is there is left as it is", again.SetUp)
	}
}

// Before: nothing said that a value one request takes is what another reads.
func TestImport_Given_a_chain_of_postman_scripts_Then_the_preview_says_who_takes_and_who_reads(t *testing.T) {
	w, c := petsCollection(t)
	src := `{"info":{"name":"Billing","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
"variable":[{"key":"baseUrl","value":"http://localhost:9999"}],
"item":[
 {"name":"List invoices","request":{"method":"GET","url":"{{baseUrl}}/invoices"},
  "event":[{"listen":"test","script":{"exec":["pm.collectionVariables.set(\"invoiceId\", pm.response.json().id);"]}}]},
 {"name":"Pay invoice","request":{"method":"POST","url":"{{baseUrl}}/invoices/{{invoiceId}}/pay"}}
]}`

	plan, err := w.previewImport(ImportPostman, []byte(src), c)
	if err != nil {
		t.Fatal(err)
	}

	want := []ImportSetUp{
		{Label: "Environment", Name: "billing", Text: "baseUrl"},
		{Name: "invoiceId", Text: "taken by List invoices, kept for the collection, read by Pay invoice"},
	}
	if !slices.Equal(plan.SetUp, want) {
		t.Errorf("set up %+v", plan.SetUp)
	}
}
