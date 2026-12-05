// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

// The credentials below are made up and assembled at run time, so no scanner takes the source for a leak.
func fakeStripeKey() string { return "sk_" + "test_" + strings.Repeat("a1B2", 6) }
func fakeGitHubPAT() string { return "ghp_" + strings.Repeat("Ab3dE", 8) }
func fakeAWSKeyID() string  { return "AKIA" + "IOSFODNN7EXAMPLE" }

func hasImpact(it Item, level Level, contains string) bool {
	return slices.ContainsFunc(it.Impact, func(i Impact) bool { return i.Level == level && strings.Contains(i.Text, contains) })
}

func TestReview_Given_an_extraction_a_flow_reads_is_renamed_When_reviewed_Then_the_flow_is_said_to_break(t *testing.T) {
	// Before: a rename done outside the app, or five saves over an afternoon, was never looked at together, so the
	// flow that read {{nodes.login.token}} failed at its next run.
	root := committed(t)
	edit(t, root, loginFile, "      token:\n        from: body", "      access_token:\n        from: body")

	r := review(t, root, options())

	it := itemFor(t, r, loginFile)
	if !hasImpact(it, LevelBreaks, "token") || !hasImpact(it, LevelBreaks, "User creation journey") {
		t.Fatalf("the flow that reads token must be named as broken, got %+v", it.Impact)
	}
	if r.Count().Breaks == 0 {
		t.Errorf("the count says what breaks: %+v", r.Count())
	}
}

func TestReview_Given_a_renamed_extraction_nothing_reads_When_reviewed_Then_nothing_breaks(t *testing.T) {
	// "subject" is read by the flow too, so rename one nothing reads: the second extraction of an unused version.
	root := committed(t)
	edit(t, root, "requests/config.req.yaml", "assert:\n      - status == 200", "assert:\n      - status == 200\n      - response.time < 9s")

	r := review(t, root, options())

	if r.Count().Breaks != 0 {
		t.Fatalf("a new check breaks no reader: %+v", r.Items)
	}
}

func TestReview_Given_a_changed_request_a_flow_runs_When_reviewed_Then_it_says_who_uses_it(t *testing.T) {
	root := committed(t)
	edit(t, root, loginFile, `{{env.base_url}}/v1/login`, `{{env.base_url}}/v1/signin`)

	r := review(t, root, options())

	it := itemFor(t, r, loginFile)
	if !hasImpact(it, LevelInfo, "Used by") || !hasImpact(it, LevelChanges, "the URL") {
		t.Fatalf("want who uses it and that what they send changes, got %+v", it.Impact)
	}
}

func TestReview_Given_a_schedule_runs_the_flow_When_a_request_it_uses_changes_Then_the_schedule_is_named(t *testing.T) {
	root := committed(t)
	edit(t, root, loginFile, `{{env.base_url}}/v1/login`, `{{env.base_url}}/v1/signin`)
	o := options()
	st, _, err := o.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	o.Schedules = []Schedule{{Name: "nightly", Cron: "0 2 * * *", Flow: userCreation, Collection: st.Manifest.ID}}

	r := review(t, root, o)

	if it := itemFor(t, r, loginFile); !hasImpact(it, LevelInfo, "Schedule nightly") {
		t.Errorf("the request item names the schedule that runs it, got %+v", it.Impact)
	}
}

func TestReview_Given_a_flow_a_schedule_runs_changes_Then_the_schedule_is_told(t *testing.T) {
	root := committed(t)
	edit(t, root, flowFile, `            code: "123456"`+"\n        - id: profile", `            code: "654321"`+"\n        - id: profile")
	o := options()
	st, _, err := o.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	o.Schedules = []Schedule{{Name: "nightly", Cron: "0 2 * * *", Flow: userCreation, Collection: st.Manifest.ID}}

	r := review(t, root, o)

	if it := itemFor(t, r, flowFile); !hasImpact(it, LevelChanges, "next run uses the changed steps") {
		t.Errorf("want the schedule named, got %+v", it.Impact)
	}
}

func TestReview_Given_a_request_deleted_a_flow_still_runs_When_reviewed_Then_the_flow_is_said_to_break(t *testing.T) {
	root := committed(t)
	if err := removeFile(root, page2File); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	if it := itemFor(t, r, page2File); !hasImpact(it, LevelBreaks, "which is deleted") {
		t.Fatalf("the flow that runs the deleted request must be named, got %+v", it.Impact)
	}
}

func TestReview_Given_an_environment_variable_a_request_reads_is_removed_When_reviewed_Then_the_readers_are_named(t *testing.T) {
	root := committed(t)
	edit(t, root, stagingFile, "  base_url: https://staging.example.com\n", "")
	o := options()
	o.Reads = func(c model.Collection) []Reader {
		var out []Reader
		for _, r := range c.Requests {
			out = append(out, Reader{Namespace: "env", Name: "base_url", Kind: "request", Owner: r.Path})
		}
		return out
	}

	r := review(t, root, o)

	it := itemFor(t, r, stagingFile)
	if !hasImpact(it, LevelBreaks, "base_url") {
		t.Fatalf("a removed variable that requests read breaks them, got %+v", it.Impact)
	}
}

func TestReview_Given_a_named_authentication_renamed_When_requests_use_it_Then_they_are_said_to_break(t *testing.T) {
	root := committed(t)
	writeNew(t, root, "auths/corp.auth.yaml", "id: 01JA0000000000000000000077\ntype: apikey\nparams:\n  name: X-Key\n  value: \"{{secret.key}}\"\n")
	writeNew(t, root, "requests/signed.req.yaml", "id: 01JA0000000000000000000078\nversions:\n  \"1\":\n    method: GET\n    url: \"{{env.base_url}}/x\"\n    auth:\n      use: corp\n")
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "an authentication")
	if err := renameFile(root, "auths/corp.auth.yaml", "auths/company.auth.yaml"); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	it := itemFor(t, r, "auths/company.auth.yaml")
	if it.State != Renamed || !hasImpact(it, LevelBreaks, "signed") {
		t.Fatalf("a renamed authentication breaks the requests that name it, got %+v", it)
	}
}

func TestReview_Given_a_pinned_contract_When_the_old_side_is_judged_Then_the_same_contract_is_used(t *testing.T) {
	// Before: the committed collection had no saved example or last response, so every request looked changed.
	root := committed(t)
	edit(t, root, loginFile, `{{env.base_url}}/v1/login`, `{{env.base_url}}/v1/signin`)

	r := review(t, root, options())

	if r.Count().Breaks != 0 {
		t.Fatalf("a URL change alone breaks no reader: %+v", itemFor(t, r, loginFile).Impact)
	}
}

func TestReview_Given_a_literal_credential_added_When_reviewed_Then_the_secrets_check_flags_it_without_showing_it(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		edit  func(t *testing.T, root string)
		where string
		level Level
	}{
		{
			name: "a key typed into an environment", file: stagingFile, where: "variable api_key", level: LevelHigh,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  api_key: "+fakeStripeKey())
			},
		},
		{
			name: "a bearer token in a header", file: loginFile, where: "header Authorization (version 1)", level: LevelHigh,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, "      Content-Type: application/json\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }",
					"      Content-Type: application/json\n      Authorization: Bearer "+fakeGitHubPAT()+"\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }")
			},
		},
		{
			name: "a password in a JSON body", file: loginFile, where: "body field password (version 1)", level: LevelMedium,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, `"password": "{{secret.password}}" }`+"\n    extract:\n      token:\n        from: body\n        path: $.data.token", `"password": "hunter2hunter2" }`+"\n    extract:\n      token:\n        from: body\n        path: $.data.token")
			},
		},
		{
			name: "an AWS key id in a plain variable", file: stagingFile, where: "variable aws_key", level: LevelHigh,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  aws_key: "+fakeAWSKeyID())
			},
		},
		{
			name: "a password in an address", file: stagingFile, where: "variable db_url", level: LevelHigh,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  db_url: postgres://app:s3cretpass@db.example.test/app")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := committed(t)
			tc.edit(t, root)

			r := review(t, root, options())

			it := itemFor(t, r, tc.file)
			i := slices.IndexFunc(it.Secrets, func(f Finding) bool { return f.Where == tc.where })
			if i < 0 {
				t.Fatalf("want a finding at %q, got %+v", tc.where, it.Secrets)
			}
			if it.Secrets[i].Level != tc.level || it.Secrets[i].Why == "" || it.Secrets[i].Hint == "" {
				t.Errorf("want level %s with a reason and a hint, got %+v", tc.level, it.Secrets[i])
			}
			if r.Count().Secrets != len(it.Secrets) || r.Count().Secrets == 0 {
				t.Errorf("the count has the findings: %+v", r.Count())
			}
			assertNoValues(t, r, fakeStripeKey(), fakeGitHubPAT(), fakeAWSKeyID(), "hunter2hunter2", "s3cretpass")
		})
	}
}

func assertNoValues(t *testing.T, r Report, values ...string) {
	t.Helper()
	text := dump(r)
	for _, v := range values {
		if strings.Contains(text, v) {
			t.Errorf("the report holds %q, a credential value", v)
		}
	}
}

func TestReview_Given_text_that_is_not_a_credential_When_reviewed_Then_the_secrets_check_is_quiet(t *testing.T) {
	root := committed(t)
	edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  api_key: \"{{secret.password}}\"\n  token_url: https://auth.example.test/token\n  auth_type: oauth2\n  api_token: changeme\n  tenant: 01JA0000000000000000000003")
	edit(t, root, loginFile, "      Content-Type: application/json\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }",
		"      Content-Type: application/json\n      Authorization: Bearer {{token}}\n      X-Request-Id: \"{{$uuid}}\"\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }")

	r := review(t, root, options())

	if r.Count().Secrets != 0 {
		t.Fatalf("templates, urls, placeholders and ids are not credentials: %+v / %+v", itemFor(t, r, stagingFile).Secrets, itemFor(t, r, loginFile).Secrets)
	}
}

func TestReview_Given_a_credential_already_committed_When_the_file_is_edited_Then_it_is_not_flagged_again(t *testing.T) {
	// Before: only what this change adds is the commit's doing; text already in history is history.
	root := committed(t)
	edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  api_key: "+fakeStripeKey())
	git(t, root, "add", "-A")
	git(t, root, "commit", "-q", "-m", "a key, by mistake")
	edit(t, root, stagingFile, "verify_wait: 2s", "verify_wait: 3s")

	r := review(t, root, options())

	if it := itemFor(t, r, stagingFile); len(it.Secrets) != 0 {
		t.Fatalf("a credential the last commit already has is not new: %+v", it.Secrets)
	}
}

func TestReview_Given_a_secret_variable_is_declared_When_reviewed_Then_nothing_is_flagged(t *testing.T) {
	// The environment holds the declaration only: the value is in the vault, outside the repository.
	root := committed(t)
	edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  api_key:\n    secret: true")

	r := review(t, root, options())

	it := itemFor(t, r, stagingFile)
	if len(it.Secrets) != 0 || !slices.Contains(labels(it), "Variable added: api_key") {
		t.Fatalf("a secret declaration is the safe way to add a key: %+v", it)
	}
}

func TestJudge(t *testing.T) {
	cases := []struct {
		name, key, value string
		pair             bool
		flagged          bool
		level            Level
	}{
		{"stripe shape", "x", fakeStripeKey(), false, true, LevelHigh},
		{"private key block", "x", "-----BEGIN RSA PRIVATE KEY-----", false, true, LevelHigh},
		{"authorization literal", "Authorization", "Basic dXNlcjpwYXNzd29yZA==", true, true, LevelHigh},
		{"authorization template", "Authorization", "Bearer {{token}}", true, false, ""},
		{"token name, typed value", "access_token", "abc12345def", true, true, LevelMedium},
		{"token name, placeholder", "access_token", "changeme", true, false, ""},
		{"token name, short word", "access_token", "none", true, false, ""},
		{"token name, tag", "access_token", "<your token>", true, false, ""},
		{"kind of token, not a token", "token_type", "bearer-abcdefgh", true, false, ""},
		{"token url", "token_url", "https://auth.example.test/oauth/token", true, false, ""},
		{"ulid", "tenant", "01JA0000000000000000000003", true, false, ""},
		{"uuid", "tenant", "6f1c2b1e-3f1a-4a7e-9d4b-2f0e8d1c9a77", true, false, ""},
		{"random token in a plain row", "region", "Zk3dQ9vLm2XcT7pRw5NsB8aH", true, true, LevelMedium},
		{"random token outside a row", "Description", "Zk3dQ9vLm2XcT7pRw5NsB8aH", false, false, ""},
		{"sentence", "note", "this is a long sentence about the token that follows", true, false, ""},
		{"empty", "api_key", "", true, false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v, ok := judge(tc.key, tc.value, tc.pair)

			if ok != tc.flagged || (ok && v.level != tc.level) {
				t.Fatalf("judge(%q, %q) = %v %v, want flagged=%v level=%s", tc.key, tc.value, v, ok, tc.flagged, tc.level)
			}
		})
	}
}
