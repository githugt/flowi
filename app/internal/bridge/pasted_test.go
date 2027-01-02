// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

const curlWithPassword = `curl http://x/login --json '{"password":"fake-pw"}'`

// Before: the pasted password became "(redacted)" in the request, and Send sent that.
func TestRequestService_Given_a_pasted_password_When_sent_Then_it_asks_first_and_sends_once_answered(t *testing.T) {
	reqs, v, _, b := openLogin(t)
	if _, err := reqs.FillFromPaste(v.Node, "curl", curlWithPassword); err != nil {
		t.Fatal(err)
	}

	reqs.Send(v.Node, "")
	asked, err := reqs.Open(v.Node)
	if err != nil {
		t.Fatal(err)
	}
	sentBefore := b.Called("Send")

	if sentBefore || asked.Pasted == nil || asked.Pasted.Ask != "password is not saved yet" || !strings.Contains(asked.Pasted.Offer, "a password") {
		t.Fatalf("sent %v view %+v", sentBefore, asked.Pasted)
	}
	if strings.Contains(asked.Current.Body.JSON, "fake-pw") || !strings.Contains(asked.Current.Body.JSON, "{{secret.password}}") {
		t.Errorf("body %s", asked.Current.Body.JSON)
	}

	reqs.SendWithoutSaving(v.Node)
	after, _ := reqs.Open(v.Node)

	if after.Pasted == nil || after.Pasted.Ask != "" || after.Pasted.Offer != "" {
		t.Errorf("after Send without saving: %+v", after.Pasted)
	}
	if got := reqs.RevealPasted(v.Node); got["password"] != "fake-pw" {
		t.Errorf("held %q", got)
	}
	if !b.Called("Send") {
		t.Error("nothing was sent")
	}
}

// Before: "Import as new" lost the value the paste had brought.
func TestImportService_Given_a_pasted_password_When_imported_as_new_Then_the_value_is_held(t *testing.T) {
	_, v, _, app, b := openLoginWith(t)
	b.Plan = flowi.ImportPlan{Collection: "C1", Files: []flowi.PlannedFile{{Rel: "requests/login.req.yaml", Kind: flowi.PlannedRequest, Name: "login"}}}
	imports := app.Import()
	imports.State() // the window loads it before a paste is previewed
	if err := imports.PreviewPasted("curl", curlWithPassword, v.Node); err != nil {
		t.Fatal(err)
	}
	_, heldEarly := b.HeldSecret("staging", "password")

	imports.Import("refuse", false)

	if _, held := b.HeldSecret("staging", "password"); !held || heldEarly {
		t.Errorf("held %v, before the import %v", held, heldEarly)
	}
}

// Before: after "Send without saving" the reference stayed marked as having no value, with nothing saying it was held.
func TestRequestService_Given_a_held_password_When_the_offer_is_closed_Then_it_reads_as_a_value_that_is_not_saved(t *testing.T) {
	reqs, v, _, _ := openLogin(t)
	if _, err := reqs.FillFromPaste(v.Node, "curl", curlWithPassword); err != nil {
		t.Fatal(err)
	}
	reqs.SendWithoutSaving(v.Node)

	got, err := reqs.Open(v.Node)
	if err != nil {
		t.Fatal(err)
	}
	spans := reqs.TemplateSpans(v.Node, got.Current.Body.JSON)
	hint := reqs.VariableHint("secret.password")

	if got.Pasted == nil || got.Pasted.Held != "password is held until Flowi closes, and is not saved." {
		t.Errorf("pasted %+v", got.Pasted)
	}
	for _, sp := range spans {
		if sp.Part == "unknown-variable" {
			t.Errorf("marked as unknown: %q", sp.Text)
		}
	}
	if !hint.Known || strings.Contains(hint.Text, "fake-pw") || !strings.Contains(hint.Text, "not saved") {
		t.Errorf("hint %+v", hint)
	}
}
