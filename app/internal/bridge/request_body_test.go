// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestRequestService_body_setters_Given_a_urlencoded_form_Then_the_rows_become_the_body_and_the_text_is_gone(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetBodyKind(v.Node, "text")
	reqs.SetBodyText(v.Node, `{"a":1}`)

	// Act
	reqs.SetBodyKind(v.Node, "form")
	reqs.SetFormRows(v.Node, []model.KeyValue{{Key: "email", Value: "a@example.com"}, {Key: "role", Value: "admin"}})
	got := pub.last["request"].(bridge.RequestView)

	// Assert
	if got.BodyKind != "form" || len(got.Current.Body.Form) != 2 || got.Current.Body.Form[1].Key != "role" || got.Current.Body.JSON != "" || got.Current.Body.Text != "" || !got.Dirty {
		t.Fatalf("kind %q, body %+v, dirty %v", got.BodyKind, got.Current.Body, got.Dirty)
	}
}

func TestRequestService_body_setters_Given_a_file_body_Then_the_path_is_the_body_and_the_other_kinds_are_cleared(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetBodyKind(v.Node, "form")
	reqs.SetFormRows(v.Node, []model.KeyValue{{Key: "a", Value: "b"}})

	// Act
	reqs.SetBodyKind(v.Node, "file")
	reqs.SetBodyFile(v.Node, "payloads/upload.bin")
	got := pub.last["request"].(bridge.RequestView)

	// Assert
	if got.BodyKind != "file" || got.Current.Body.File != "payloads/upload.bin" || len(got.Current.Body.Form) != 0 {
		t.Fatalf("kind %q, body %+v", got.BodyKind, got.Current.Body)
	}
}

func TestRequestService_body_setters_Given_a_multipart_form_Then_parts_are_kept_with_their_files_and_types(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetBodyKind(v.Node, "form")

	// Act
	reqs.SetMultipart(v.Node, true)
	reqs.SetParts(v.Node, []bridge.MultipartPartView{
		{Name: "title", Value: "report"},
		{Name: "doc", File: true, Value: "files/report.pdf", ContentType: "application/pdf"},
	})
	got := pub.last["request"].(bridge.RequestView)

	// Assert
	if len(got.Parts) != 2 || got.Parts[0].File || !got.Parts[1].File || got.Parts[1].Value != "files/report.pdf" || got.Parts[1].ContentType != "application/pdf" {
		t.Fatalf("parts %+v, body %+v", got.Parts, got.Current.Body)
	}
}

func TestRequestService_body_setters_Given_the_body_becomes_a_json_rpc_call_Then_method_and_id_are_edited_in_place(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetBodyKind(v.Node, "text")
	reqs.SetBodyFormat(v.Node, "json")
	reqs.SetBodyText(v.Node, `{"limit": 10}`)

	// Act
	reqs.MakeJSONRPC(v.Node)
	reqs.SetJSONRPC(v.Node, "method", "pets.list")
	got := pub.last["request"].(bridge.RequestView)

	// Assert
	body := got.Current.Body.JSON
	if !strings.Contains(body, `"jsonrpc"`) || !strings.Contains(body, `"pets.list"`) || !strings.Contains(body, `"limit"`) {
		t.Fatalf("body %s", body)
	}
}

func TestRequestService_SetExpect_Given_a_status_text_Then_it_is_saved_in_the_version_and_a_wrong_one_is_refused_with_the_reason(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)

	// Act
	okProblem := reqs.SetExpect(v.Node, " 401 ")
	afterOK := pub.last["request"].(bridge.RequestView)
	badProblem := reqs.SetExpect(v.Node, "fine")
	afterBad := pub.last["request"].(bridge.RequestView)
	clearProblem := reqs.SetExpect(v.Node, "")
	afterClear := pub.last["request"].(bridge.RequestView)

	// Assert
	if okProblem != "" || afterOK.Current.Expect != "401" {
		t.Fatalf("a good expectation: problem %q, saved %q", okProblem, afterOK.Current.Expect)
	}
	if badProblem == "" || afterBad.Current.Expect != "401" {
		t.Fatalf("a bad expectation: problem %q, the version holds %q", badProblem, afterBad.Current.Expect)
	}
	if clearProblem != "" || afterClear.Current.Expect != "" {
		t.Fatalf("clearing: problem %q, saved %q", clearProblem, afterClear.Current.Expect)
	}
}

func TestRequestService_SetVersionDetails_and_SetDocs_Then_the_title_is_trimmed_and_the_notes_are_kept_as_written(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)

	// Act
	reqs.SetVersionDetails(v.Node, "  Sign in with a password ", "Needs the `password` secret.\n\n- step one")
	got := pub.last["request"].(bridge.RequestView)
	reqs.SetDocs(v.Node, "Changed notes")
	afterDocs := pub.last["request"].(bridge.RequestView)

	// Assert
	if got.Current.Name != "Sign in with a password" || got.Current.Docs != "Needs the `password` secret.\n\n- step one" {
		t.Fatalf("details %q / %q", got.Current.Name, got.Current.Docs)
	}
	if afterDocs.Current.Docs != "Changed notes" || afterDocs.Current.Name != "Sign in with a password" {
		t.Fatalf("after docs: %q / %q", afterDocs.Current.Name, afterDocs.Current.Docs)
	}
}

func TestRequestService_SetAuthParam_Given_an_auth_block_Then_a_parameter_is_set_and_an_empty_value_removes_it(t *testing.T) {
	// Arrange
	reqs, v, pub, _ := openLogin(t)
	reqs.SetAuthScheme(v.Node, model.AuthAPIKey)

	// Act
	reqs.SetAuthParam(v.Node, "name", "X-Api-Key")
	reqs.SetAuthParam(v.Node, "value", "{{secret.api_key}}")
	set := pub.last["request"].(bridge.RequestView)
	reqs.SetAuthParam(v.Node, "name", "")
	removed := pub.last["request"].(bridge.RequestView)

	// Assert
	values := func(v bridge.RequestView) map[string]string {
		out := map[string]string{}
		for _, f := range v.Auth.Fields {
			out[f.Name] = f.Value
		}
		return out
	}
	if got := values(set); got["name"] != "X-Api-Key" || got["value"] != "{{secret.api_key}}" {
		t.Fatalf("fields %+v", set.Auth.Fields)
	}
	if got := values(removed); got["name"] != "" || got["value"] != "{{secret.api_key}}" {
		t.Fatalf("after removing the name: %+v", removed.Auth.Fields)
	}
}
