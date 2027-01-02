// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const notebookFile = "notebooks/first-login.md"

// appendTo writes text after what a file of the collection holds.
func appendTo(t *testing.T, root, rel, text string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, append(data, text...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitAll(t *testing.T, root string) {
	t.Helper()
	repo := filepath.Dir(root)
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "more")
}

func flaggedPlaces(it Item) []string {
	var out []string
	for _, f := range it.Secrets {
		out = append(out, f.Where)
	}
	return out
}

func TestReview_Given_a_changed_notebook_When_reviewed_Then_it_is_listed(t *testing.T) {
	// Before: notebooks/ was not one of the folders the review reads, so an edited notebook was "nothing changed".
	root := committed(t)
	appendTo(t, root, notebookFile, "\nOne more line.\n")

	r := review(t, root, options())

	it := itemFor(t, r, notebookFile)
	if it.Kind != KindFile || it.State != Modified || it.Summary != "A notebook" {
		t.Errorf("want a modified notebook, got %+v", it)
	}
	if len(it.Secrets) != 0 {
		t.Errorf("a line of prose is no credential, got %+v", it.Secrets)
	}
}

func TestReview_Given_a_credential_typed_into_a_notebook_When_reviewed_Then_it_is_flagged(t *testing.T) {
	// Before: a token typed into a notebook was committed without a word, because the review never read the file.
	cases := []struct {
		name  string
		text  string
		where string
		level Level
	}{
		{"an input of a block", "```flowi\nrequest: auth/login\nwith:\n  password: fake-hunter22\n```\n", "step input password", LevelMedium},
		{"a random value under an innocent name in a block", "```flowi\nflow: shared/login\ninputs:\n  code: Zq8vN3kTj6WpR2mXs9LdB4hY\n```\n", "input code", LevelMedium},
		{"a block that cannot be read", "```flowi\nrequest: [\npassword: fake-hunter22\n```\n", "field password", LevelMedium},
		{"a header in a code fence", "```http\nAuthorization: Bearer fake-token-12345\n```\n", "field Authorization", LevelHigh},
		{"a header of a curl command", "```sh\ncurl -H 'X-Api-Key: fake-key-12345' https://example.test/v1\n```\n", "field X-Api-Key", LevelMedium},
		{"a variable of a shell command", "```sh\nexport API_KEY=fake-key-12345 && ./run\n```\n", "field API_KEY", LevelMedium},
		{"a form body in a command", "```sh\ncurl -d 'user=ada&password=fake-hunter22' https://example.test/v1\n```\n", "field password", LevelMedium},
		{"a JSON body of a saved result", "<!-- flowi:result -->\n```json\n{\"user\":\"ada\",\"access_token\":\"fake-token-12345\"}\n```\n<!-- /flowi:result -->\n", "field access_token", LevelMedium},
		{"a table of values of a saved result", "| value | |\n|---|---|\n| `token` | fake-token-12345 |\n", "field token", LevelMedium},
		{"bold prose", "**Password:** fake-hunter22\n", "field Password", LevelMedium},
		{"a known shape with no name", "Use " + fakeStripeKey() + " for the payment calls.\n", "text", LevelHigh},
		{"a password in an address", "Connect to postgres://app:fake-hunter22@db.example.test/shop.\n", "address", LevelHigh},
		{"a private key", "```\n-----BEGIN PRIVATE KEY-----\nZmFrZQ==\n-----END PRIVATE KEY-----\n```\n", "text", LevelHigh},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := committed(t)
			appendTo(t, root, notebookFile, "\n"+tc.text)

			r := review(t, root, options())

			it := itemFor(t, r, notebookFile)
			if !slices.Equal(flaggedPlaces(it), []string{tc.where}) {
				t.Fatalf("want one finding in %q, got %+v", tc.where, it.Secrets)
			}
			if it.Secrets[0].Level != tc.level {
				t.Errorf("want level %s, got %+v", tc.level, it.Secrets[0])
			}
		})
	}
}

func TestReview_Given_a_notebook_that_names_no_credential_When_reviewed_Then_nothing_is_flagged(t *testing.T) {
	// Before: nothing was read. Reading Markdown must not turn references, placeholders and prose into warnings.
	root := committed(t)
	appendTo(t, root, notebookFile, "\nPassword: ask your team lead.\n\n"+
		"```flowi\nrequest: services/orders/createOrderDraftV2\nwith:\n  password: \"{{secret.password}}\"\n  token: \"{{blocks.login.token}}\"\nassert:\n  - response.body.data.token != empty\n```\n\n"+
		"```sh\ncurl -H \"Authorization: Bearer {{secret.token}}\" -d password={{secret.password}} https://example.test/v1\nexport TOKEN=$TOKEN api_key=<your key>\n```\n\n"+
		"Connect to postgres://app:{{secret.db}}@db.example.test/shop. The token_url: https://example.test/oauth.\n\n"+
		"Send `Authorization: Bearer <your-token>` or Authorization: Bearer ... and the API answers.\n\n"+
		"| Key | Meaning |\n|:---|---:|\n| status | the answer |\n\n"+
		"| checks | |\n|---|---|\n| status == 200 | ✓ |\n")

	r := review(t, root, options())

	it := itemFor(t, r, notebookFile)
	if len(it.Secrets) != 0 {
		t.Fatalf("nothing here is a credential, got %+v", it.Secrets)
	}
}

func TestReview_Given_a_new_notebook_with_a_token_When_reviewed_Then_it_is_listed_as_new_and_flagged(t *testing.T) {
	// Before: an untracked notebook was not listed at all.
	root := committed(t)
	writeNew(t, root, "notebooks/guides/call-login.md", "# Call login\n\napi_key: fake-key-12345\n")

	r := review(t, root, options())

	it := itemFor(t, r, "notebooks/guides/call-login.md")
	if it.State != Added || len(it.Secrets) != 1 {
		t.Fatalf("want a new notebook with one finding, got %+v", it)
	}
}

func TestReview_Given_a_committed_credential_in_a_notebook_When_other_text_changes_Then_it_is_not_flagged_again(t *testing.T) {
	// Before: notebooks were not read. As for the other files, only what the change adds is this commit's doing.
	root := committed(t)
	appendTo(t, root, notebookFile, "\napi_key: fake-key-12345\n")
	commitAll(t, root)
	appendTo(t, root, notebookFile, "\nOne more line.\n\npassword: fake-hunter22\n")

	r := review(t, root, options())

	it := itemFor(t, r, notebookFile)
	if !slices.Equal(flaggedPlaces(it), []string{"field password"}) {
		t.Fatalf("only the added credential is flagged, got %+v", it.Secrets)
	}
}

func TestReview_Given_a_notebook_with_a_committed_credential_When_it_is_moved_Then_it_is_not_flagged_again(t *testing.T) {
	// Before: notebooks were not read. A notebook has no id, and git reports a move as a deleted file and a new one.
	root := committed(t)
	appendTo(t, root, notebookFile, "\napi_key: fake-key-12345\n")
	commitAll(t, root)
	moved := "notebooks/guides/first-login.md"
	if err := os.MkdirAll(filepath.Join(root, "notebooks", "guides"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := renameFile(root, notebookFile, moved); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	if it := itemFor(t, r, moved); len(it.Secrets) != 0 {
		t.Fatalf("the credential is already committed, got %+v", it.Secrets)
	}
	if it := itemFor(t, r, notebookFile); it.State != Deleted {
		t.Errorf("the old place is deleted, got %+v", it)
	}
}

func TestReview_Given_a_credential_in_a_notebook_When_reported_Then_its_value_is_not_in_the_report(t *testing.T) {
	// Before: the notebook was not in the report. Now that it is, its findings must not carry what they found.
	root := committed(t)
	appendTo(t, root, notebookFile, "\npassword: fake-hunter22\n\nUse "+fakeStripeKey()+" here, or postgres://app:fake-dbpass@db.example.test/shop.\n")

	r := review(t, root, options())

	out := dump(r)
	for _, value := range []string{"fake-hunter22", fakeStripeKey()[8:], "fake-dbpass"} {
		if strings.Contains(out, value) {
			t.Errorf("the report holds %q: %s", value, out)
		}
	}
	if len(itemFor(t, r, notebookFile).Secrets) != 3 {
		t.Errorf("all three are flagged, got %+v", itemFor(t, r, notebookFile).Secrets)
	}
}
