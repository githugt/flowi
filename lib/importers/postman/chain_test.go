// SPDX-License-Identifier: Apache-2.0

package postman_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/importers/postman"
	"github.com/githugt/flowi/lib/model"
)

const chainCollection = `{"info":{"name":"Billing","schema":"https://schema.getpostman.com/json/collection/v2.1.0/collection.json"},
"variable":[{"key":"baseUrl","value":"http://localhost:9999"},{"key":"invoiceId","value":""}],
"item":[
 {"name":"List invoices","request":{"method":"GET","url":"{{baseUrl}}/invoices"},
  "event":[{"listen":"test","script":{"exec":["pm.collectionVariables.set(\"invoiceId\", pm.response.json().items[0].id);"]}}]},
 {"name":"Pay invoice","request":{"method":"POST","url":"{{baseUrl}}/invoices/{{invoiceId}}/pay"}}
]}`

// Before: the value a script set was kept for that send only and the next request read it as {{env.invoiceId}}, which
// nothing set, so the chain did not carry over.
func TestImport_Given_a_script_that_sets_a_value_When_another_request_reads_it_Then_it_reads_what_was_taken(t *testing.T) {
	got, diags := postman.Import([]byte(chainCollection), "billing.postman_collection.json")
	if diags.HasErrors() {
		t.Fatal(diags)
	}

	list, pay := got.Requests[0].Versions[0], got.Requests[1].Versions[0]

	if len(list.Extract) != 1 || list.Extract[0].Keep != model.KeepCollection {
		t.Errorf("extract %+v, want invoiceId kept for the collection", list.Extract)
	}
	if !strings.HasSuffix(pay.URL, "/invoices/{{invoiceId}}/pay") || !strings.HasPrefix(pay.URL, "{{env.baseUrl}}") {
		t.Errorf("url %q", pay.URL)
	}
	if len(got.Environments) != 1 || len(got.Environments[0].Vars) != 1 {
		t.Errorf("environment %+v, want only baseUrl: an empty invoiceId there would hide the taken one", got.Environments)
	}
}
