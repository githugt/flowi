// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// shown is every before and after text of a list of changes, as a person (or a pull request) would read it.
func shown(cs []Change) string {
	var b strings.Builder
	for _, c := range cs {
		b.WriteString(c.Label + "\n" + c.Before + "\n" + c.After + "\n" + c.Detail + "\n")
	}
	return b.String()
}

func requestWith(v model.RequestVersion) model.Request {
	v.Label = "1"
	return model.Request{Name: "r", Versions: []model.RequestVersion{v}}
}

func TestDiffRequest_Given_a_credential_changed_anywhere_in_a_version_Then_no_change_shows_it(t *testing.T) {
	// Before: the password of a database connection string (a dataset request's server), which has no sentence of its own, was
	// listed as it was written in the review. A review is shown on screen and pasted into pull requests, so a credential is never in it.
	const old, now = "pw-old-1234567890abcdef", "pw-new-1234567890abcdef"
	cases := []struct {
		name string
		a, b model.RequestVersion
	}{
		{"a header", model.RequestVersion{Headers: []model.KeyValue{{Key: "X-Api-Key", Value: old}}}, model.RequestVersion{Headers: []model.KeyValue{{Key: "X-Api-Key", Value: now}}}},
		{"a query parameter", model.RequestVersion{Query: []model.KeyValue{{Key: "access_token", Value: old}}}, model.RequestVersion{Query: []model.KeyValue{{Key: "access_token", Value: now}}}},
		{"a form field", model.RequestVersion{Body: model.Body{Form: []model.KeyValue{{Key: "password", Value: old}}}}, model.RequestVersion{Body: model.Body{Form: []model.KeyValue{{Key: "password", Value: now}}}}},
		{"a JSON body field", model.RequestVersion{Body: model.Body{JSON: `{"name":"a","password":"` + old + `"}`}}, model.RequestVersion{Body: model.Body{JSON: `{"name":"a","password":"` + now + `"}`}}},
		{"a JSON body field nested in a list", model.RequestVersion{Body: model.Body{JSON: `{"users":[{"client_secret":"` + old + `"}]}`}}, model.RequestVersion{Body: model.Body{JSON: `{"users":[{"client_secret":"` + now + `"}]}`}}},
		{"an authentication setting", model.RequestVersion{Auth: &model.Auth{Type: "apikey", Params: []model.KeyValue{{Key: "token", Value: old}}}}, model.RequestVersion{Auth: &model.Auth{Type: "apikey", Params: []model.KeyValue{{Key: "token", Value: now}}}}},
		{"the password of the address", model.RequestVersion{Method: "GET", URL: "https://svc:" + old + "@api.example.test/v1"}, model.RequestVersion{Method: "GET", URL: "https://svc:" + now + "@api.example.test/v1"}},
		{"the connection string of a database", model.RequestVersion{Dataset: &model.Dataset{Driver: "postgres", Server: "postgres://app:" + old + "@db.example.test/shop", Query: "SELECT 1"}}, model.RequestVersion{Dataset: &model.Dataset{Driver: "postgres", Server: "postgres://app:" + now + "@db.example.test/shop", Query: "SELECT 1"}}},
	}

	for _, c := range cases {
		got := shown(diffRequest(requestWith(c.a), requestWith(c.b)))

		if strings.Contains(got, old) || strings.Contains(got, now) || strings.Contains(got, old[3:]) || strings.Contains(got, now[3:]) {
			t.Errorf("%s: the credential is in the change:\n%s", c.name, got)
		}
		if strings.TrimSpace(got) == "" {
			t.Errorf("%s: a changed credential must still show as a change", c.name)
		}
	}
}

func TestDiffRequest_Given_a_template_in_place_of_a_credential_Then_it_is_shown_as_written(t *testing.T) {
	a := requestWith(model.RequestVersion{Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.token}}"}}})
	b := requestWith(model.RequestVersion{Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.other_token}}"}}})

	got := diffRequest(a, b)

	if len(got) != 1 || got[0].Before != "Authorization: Bearer {{secret.token}}" || got[0].After != "Authorization: Bearer {{secret.other_token}}" {
		t.Fatalf("got %+v", got)
	}
}

func TestDiffRequest_Given_the_body_changes_Then_each_case_is_worded(t *testing.T) {
	cases := []struct {
		name         string
		a, b         model.Body
		label        string
		before, want string
	}{
		{"a body added", model.Body{}, model.Body{Text: "hello"}, "Body added", "", "hello"},
		{"a body removed", model.Body{Text: "hello"}, model.Body{}, "Body removed", "hello", ""},
		{"a type changed", model.Body{Text: "hello"}, model.Body{JSON: `{"a":1}`}, "Body type changed: text to JSON", "hello", `{"a":1}`},
		{"a text changed", model.Body{Text: "hello"}, model.Body{Text: "world"}, "Body changed", "hello", "world"},
		{"a file changed", model.Body{File: "a.bin"}, model.Body{File: "b.bin"}, "Body changed", "file a.bin", "file b.bin"},
	}

	for _, c := range cases {
		got := diffBody(c.a, c.b)

		if len(got) != 1 || got[0].Label != c.label || got[0].Before != c.before || got[0].After != c.want {
			t.Errorf("%s: got %+v", c.name, got)
		}
	}
}

func TestDiffBody_Given_json_that_is_the_same_but_written_differently_Then_it_is_no_change(t *testing.T) {
	a := model.Body{JSON: `{"a":1,"b":[1,2]}`}
	b := model.Body{JSON: "{\n  \"b\": [1, 2],\n  \"a\": 1\n}"}

	got := diffBody(a, b)

	if len(got) != 0 {
		t.Fatalf("the order of keys and white space are no change: %+v", got)
	}
}

func TestDiffBody_Given_only_a_credential_in_the_body_changed_Then_the_change_says_it_is_not_shown(t *testing.T) {
	a := model.Body{JSON: `{"name":"a","password":"pw-old-1234567890abcdef"}`}
	b := model.Body{JSON: `{"name":"a","password":"pw-new-1234567890abcdef"}`}

	got := diffBody(a, b)

	if len(got) != 1 || got[0].Label != "Body changed" || !strings.Contains(got[0].Detail, "not shown") {
		t.Fatalf("got %+v", got)
	}
	if strings.Contains(got[0].Before+got[0].After, "1234567890abcdef") {
		t.Errorf("the credential is shown: %+v", got[0])
	}
}

func TestDiffBody_Given_a_huge_body_Then_the_change_is_clipped(t *testing.T) {
	a := model.Body{Text: strings.Repeat("a ", 100)}
	b := model.Body{Text: strings.Repeat("b ", 5000)}

	got := diffBody(a, b)

	if len(got) != 1 || len(got[0].After) > maxText+len("…") || !strings.HasSuffix(got[0].After, "…") {
		t.Fatalf("a megabyte of body is not a line in a list: %d bytes", len(got[0].After))
	}
}

func TestDiffAuth_Given_the_authentication_is_added_removed_or_changed_Then_each_is_worded_without_a_credential(t *testing.T) {
	apiKey := &model.Auth{Type: "apikey", Params: []model.KeyValue{{Key: "token", Value: "pw-1234567890abcdef1234"}}}
	named := &model.Auth{Use: "staging admin"}
	basic := &model.Auth{Type: "basic"}

	added := diffAuth(nil, apiKey)
	removed := diffAuth(named, nil)
	retyped := diffAuth(apiKey, basic)
	renamed := diffAuth(&model.Auth{Use: "partner"}, named)

	if len(added) != 1 || added[0].Label != "Authentication added" || added[0].After != "apikey" {
		t.Errorf("added: %+v", added)
	}
	if len(removed) != 1 || removed[0].Label != "Authentication removed" || removed[0].Before != "uses staging admin" {
		t.Errorf("removed: %+v", removed)
	}
	if got := shown(retyped); !strings.Contains(got, "Authentication type changed") || strings.Contains(got, "1234567890abcdef") {
		t.Errorf("retyped: %s", got)
	}
	if len(renamed) != 1 || renamed[0].Label != "Named authentication changed" || renamed[0].Before != "partner" || renamed[0].After != "staging admin" {
		t.Errorf("renamed: %+v", renamed)
	}
	if got := diffAuth(nil, nil); got != nil {
		t.Errorf("no authentication on either side is no change: %+v", got)
	}
}

func TestDiffOutcomes_Given_outcomes_added_removed_and_changed_Then_each_is_listed_by_name(t *testing.T) {
	a := []model.Outcome{{Name: "created", When: "status == 201"}, {Name: "gone"}, {Name: "same"}}
	b := []model.Outcome{{Name: "created", When: "status == 201", Disabled: true}, {Name: "same"}, {Name: "late", When: "elapsed > 2"}}

	got := diffOutcomes(a, b)

	labels := make([]string, len(got))
	for i, c := range got {
		labels[i] = c.Label
	}
	want := "Outcome changed: created|Outcome removed: gone|Outcome added: late"
	if strings.Join(labels, "|") != want {
		t.Fatalf("got %v, want %s", labels, want)
	}
	if got[0].After != "created when status == 201 (switched off)" || got[2].After != "late when elapsed > 2" {
		t.Errorf("the lines: %+v", got)
	}
}

func TestDiffEnvironment_Given_variables_secrets_and_protection_change_Then_no_secret_value_is_shown(t *testing.T) {
	a := model.Environment{Name: "staging", Vars: []model.EnvVar{
		{Name: "base_url", Value: "https://a.example.test"},
		{Name: "api_token", Value: "pw-old-1234567890abcdef1234"},
		{Name: "was_plain", Value: "visible"},
		{Name: "gone", Value: "x"},
	}}
	b := model.Environment{Name: "staging", Protected: true, Vars: []model.EnvVar{
		{Name: "base_url", Value: "https://b.example.test"},
		{Name: "api_token", Value: "pw-new-1234567890abcdef1234"},
		{Name: "was_plain", Secret: true},
		{Name: "added", Value: "y"},
	}}

	got := diffEnvironment(a, b)

	text := shown(got)
	for _, want := range []string{"Protection turned on", "Variable changed: base_url", "Variable changed: api_token", "Moved to a secret: was_plain", "Variable removed: gone", "Variable added: added"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if strings.Contains(text, "1234567890abcdef") {
		t.Errorf("a credential is shown:\n%s", text)
	}
	if !strings.Contains(text, "The value changed. It is not shown") {
		t.Errorf("a credential that changed must say why it shows as hidden:\n%s", text)
	}
	if strings.Contains(shown(diffEnvironment(b, a)), "Protection turned on") || !strings.Contains(shown(diffEnvironment(b, a)), "Protection turned off") {
		t.Error("turning protection off must be worded as such")
	}
	if !strings.Contains(shown(diffEnvironment(b, a)), "No longer a secret: was_plain") {
		t.Error("a secret that became plain must be said")
	}
}

func TestDiffRequest_Given_a_secret_variable_Then_its_value_is_never_a_line(t *testing.T) {
	v := model.EnvVar{Name: "api_token", Secret: true, Value: "pw-leak-1234567890abcdef1234"}

	if got := varLine(v); got != "api_token: (secret, kept in the vault)" {
		t.Fatalf("got %q", got)
	}
}

func TestDiffRequest_Given_extractions_renamed_and_changed_Then_a_rename_says_who_breaks(t *testing.T) {
	a := []model.Extraction{{Name: "tok", From: "body", Path: "$.token"}, {Name: "id", From: "header", Header: "X-Id"}, {Name: "kept", From: "cookie", Cookie: "sid", Keep: "collection"}}
	b := []model.Extraction{{Name: "token", From: "body", Path: "$.token"}, {Name: "id", From: "header", Header: "X-Request-Id"}, {Name: "kept", From: "cookie", Cookie: "sid", Keep: "collection"}}

	got := diffExtractions(a, b)

	text := shown(got)
	for _, want := range []string{"Extraction renamed: tok to token", "A step that reads tok finds nothing", "Extraction changed: id", "id = header X-Request-Id"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if line := extractionLine(a[2]); line != "kept = cookie sid (kept: collection)" {
		t.Errorf("a kept value says where it is kept: %q", line)
	}
}

func TestDiffRequest_Given_a_changed_setting_without_a_sentence_of_its_own_Then_it_is_worded_by_field(t *testing.T) {
	a := model.RequestVersion{Settings: model.Settings{"timeout": "5s"}}
	b := model.RequestVersion{Settings: model.Settings{"timeout": "30s"}}

	got := diffVersion(a, b)

	if len(got) != 1 || !strings.HasPrefix(got[0].Label, "Settings changed: ") || !strings.Contains(strings.ToLower(got[0].Label), "timeout") || got[0].Before != `"5s"` || got[0].After != `"30s"` {
		t.Fatalf("got %+v", got)
	}
}

func TestDiffRequest_Given_a_version_added_and_removed_Then_it_is_matched_by_label_and_described(t *testing.T) {
	a := model.Request{Name: "r", Default: "1", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/a"}, {Label: "old", Dataset: &model.Dataset{Driver: "sqlite", Server: "x.db", Query: "SELECT 1"}}}}
	b := model.Request{Name: "r", Default: "2", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "{{env.base_url}}/a"}, {Label: "2", Method: "POST", URL: "{{env.base_url}}/b"}}}

	got := diffRequest(a, b)

	text := shown(got)
	for _, want := range []string{"Default version changed", "Version removed", "query", "Version added", "POST {{env.base_url}}/b"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in\n%s", want, text)
		}
	}
	if len(got) != 3 {
		t.Errorf("version 1 is unchanged and must not be listed: %+v", got)
	}
}

func TestChange_should_marshal_without_leaking_the_unhidden_value(t *testing.T) {
	c := diffRequest(requestWith(model.RequestVersion{Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer pw-old-1234567890abcdef1234"}}}),
		requestWith(model.RequestVersion{Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer pw-new-1234567890abcdef1234"}}}))

	raw, err := json.Marshal(c)

	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "1234567890abcdef1234") || !strings.Contains(string(raw), Hidden) {
		t.Fatalf("got %s", raw)
	}
}
