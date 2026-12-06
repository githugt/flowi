// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	yamlcodec "github.com/githugt/flowi/lib/internal/codec/yaml"
	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/store"
)

const (
	loginFile    = "requests/auth/login.req.yaml"
	stagingFile  = "environments/staging.yaml"
	flowFile     = "flows/user-creation.arazzo.yaml"
	page2File    = "requests/onboarding/form-page-2.req.yaml"
	userCreation = "01JA0000000000000000000020" // the flow of the example collection
	loginID      = "01JA0000000000000000000010"
)

// git runs a git command in dir, to set a repository up. Tests never touch any repository but their own temporary one.
func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	full := append([]string{"-C", dir, "-c", "user.email=review@example.test", "-c", "user.name=review", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + t.TempDir(), "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)
	if out, err := exec.CommandContext(t.Context(), "git", full...).CombinedOutput(); err != nil { //nolint:gosec // test helper: fixed program, arguments from the test
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func needGit(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
}

// committed copies the example collection to a temporary repository and commits it. The collection sits in a folder
// of the repository, as it does when a repository holds more than the collection.
func committed(t *testing.T) string {
	t.Helper()
	needGit(t)
	repo := t.TempDir()
	root := filepath.Join(repo, "api")
	if err := os.CopyFS(root, os.DirFS("../examples/user-creation")); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "init", "-q", "-b", "main")
	git(t, repo, "add", "-A")
	git(t, repo, "commit", "-q", "-m", "the collection")
	return root
}

func edit(t *testing.T, root, rel, old, now string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(data), old) == 0 {
		t.Fatalf("%s has no %q to change", rel, old)
	}
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(string(data), old, now)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func options() Options {
	st := store.New(yamlcodec.New(settings.Schema()))
	return Options{Git: ExecGit{}, Load: st.Load}
}

func review(t *testing.T, root string, o Options) Report {
	t.Helper()
	r, err := Review(context.Background(), root, o)
	if err != nil {
		t.Fatalf("Review: %v", err)
	}
	return r
}

func itemFor(t *testing.T, r Report, file string) Item {
	t.Helper()
	for _, it := range r.Items {
		if it.File == file {
			return it
		}
	}
	t.Fatalf("no item for %s in %+v", file, r.Items)
	return Item{}
}

func labels(it Item) []string {
	var out []string
	for _, c := range it.Changes {
		out = append(out, c.Label)
	}
	return out
}

func TestReview_Given_a_clean_checkout_When_reviewed_Then_nothing_changed(t *testing.T) {
	root := committed(t)

	r := review(t, root, options())

	if len(r.Items) != 0 {
		t.Fatalf("a clean checkout has no changes, got %+v", r.Items)
	}
	if r.Collection != "User creation" {
		t.Errorf("the report names the collection, got %q", r.Collection)
	}
}

func TestReview_Given_no_repository_When_reviewed_Then_it_says_not_a_repository(t *testing.T) {
	needGit(t)
	root := filepath.Join(t.TempDir(), "api")
	if err := os.CopyFS(root, os.DirFS("../examples/user-creation")); err != nil {
		t.Fatal(err)
	}

	_, err := Review(context.Background(), root, options())

	if !errors.Is(err, ErrNotRepository) {
		t.Fatalf("want ErrNotRepository, got %v", err)
	}
}

func TestReview_Given_no_git_program_When_reviewed_Then_it_says_git_is_unavailable(t *testing.T) {
	root := t.TempDir()
	o := options()
	o.Git = ExecGit{Bin: "flowi-no-such-git-program"}

	_, err := Review(context.Background(), root, o)

	if !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("want ErrGitUnavailable, got %v", err)
	}
}

func TestReview_Given_a_repository_with_no_commit_When_reviewed_Then_every_item_is_new(t *testing.T) {
	needGit(t)
	repo := t.TempDir()
	root := filepath.Join(repo, "api")
	if err := os.CopyFS(root, os.DirFS("../examples/user-creation")); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "init", "-q", "-b", "main")

	r := review(t, root, options())

	if !r.Unborn {
		t.Error("a repository with no commit is unborn")
	}
	if it := itemFor(t, r, loginFile); it.State != Added || it.Kind != KindRequest {
		t.Errorf("login should be a new request, got %+v", it)
	}
	if it := itemFor(t, r, "flowi.yaml"); it.State != Added || it.Kind != KindCollection {
		t.Errorf("the collection file should be new, got %+v", it)
	}
}

func TestReview_Given_edited_items_When_reviewed_Then_each_change_is_worded_in_the_apps_terms(t *testing.T) {
	cases := []struct {
		name   string
		file   string
		kind   Kind
		edit   func(t *testing.T, root string)
		want   []string // labels that must be among the changes
		before string   // a Before or After value that must appear in some change
		after  string
	}{
		{
			name: "a URL changes", file: loginFile, kind: KindRequest,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, `{{env.base_url}}/v1/login`, `{{env.base_url}}/v1/signin`)
			},
			want: []string{"URL changed"}, before: "{{env.base_url}}/v1/login", after: "{{env.base_url}}/v1/signin",
		},
		{
			name: "a method changes", file: loginFile, kind: KindRequest,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, "method: POST\n    url: \"{{env.base_url}}/v1/login\"", "method: PUT\n    url: \"{{env.base_url}}/v1/login\"")
			},
			want: []string{"Method changed"}, before: "POST", after: "PUT",
		},
		{
			name: "a header is added", file: loginFile, kind: KindRequest,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, "      Content-Type: application/json\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }",
					"      Content-Type: application/json\n      Idempotency-Key: \"{{$uuid}}\"\n    body:\n      json: |\n        { \"email\": \"{{email}}\", \"password\": \"{{secret.password}}\" }")
			},
			want: []string{"Header added: Idempotency-Key"}, after: "Idempotency-Key: {{$uuid}}",
		},
		{
			name: "an extraction is renamed", file: loginFile, kind: KindRequest,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, "      token:\n        from: body\n        path: $.data.token", "      access_token:\n        from: body\n        path: $.data.token")
			},
			want: []string{"Extraction renamed: token to access_token"},
		},
		{
			name: "a check is added", file: loginFile, kind: KindRequest,
			edit: func(t *testing.T, root string) {
				edit(t, root, loginFile, "    extract:\n      token:\n        from: body\n        path: $.data.token", "    assert:\n      - status == 200\n    extract:\n      token:\n        from: body\n        path: $.data.token")
			},
			want: []string{"Check added"}, after: "status == 200",
		},
		{
			name: "an environment value changes", file: stagingFile, kind: KindEnvironment,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "verify_wait: 2s", "verify_wait: 5s")
			},
			want: []string{"Variable changed: verify_wait"}, before: "verify_wait: 2s", after: "verify_wait: 5s",
		},
		{
			name: "an environment variable is added", file: stagingFile, kind: KindEnvironment,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "  verify_wait: 2s", "  verify_wait: 2s\n  region: eu-west")
			},
			want: []string{"Variable added: region"}, after: "region: eu-west",
		},
		{
			name: "an environment variable is removed", file: stagingFile, kind: KindEnvironment,
			edit: func(t *testing.T, root string) {
				edit(t, root, stagingFile, "  verify_wait: 2s\n", "")
			},
			want: []string{"Variable removed: verify_wait"},
		},
		{
			name: "a step input of a flow changes", file: flowFile, kind: KindFlow,
			edit: func(t *testing.T, root string) {
				edit(t, root, flowFile, `            code: "123456"`+"\n        - id: profile", `            code: "654321"`+"\n        - id: profile")
			},
			want: []string{"Step changed: verify (with code)"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := committed(t)
			tc.edit(t, root)

			r := review(t, root, options())

			if len(r.Items) != 1 {
				t.Fatalf("one file changed, got %d items: %+v", len(r.Items), r.Items)
			}
			it := itemFor(t, r, tc.file)
			if it.Kind != tc.kind || it.State != Modified {
				t.Errorf("want a modified %s, got %s %s", tc.kind, it.State, it.Kind)
			}
			for _, want := range tc.want {
				if !slices.Contains(labels(it), want) {
					t.Errorf("want the change %q, got %q", want, labels(it))
				}
			}
			if it.Summary == "" || it.FormatOnly {
				t.Errorf("a real change has a summary and is not format-only: %+v", it)
			}
			for _, v := range []string{tc.before, tc.after} {
				if v != "" && !slices.ContainsFunc(it.Changes, func(c Change) bool { return strings.Contains(c.Before, v) || strings.Contains(c.After, v) }) {
					t.Errorf("no change shows %q: %+v", v, it.Changes)
				}
			}
		})
	}
}

func TestReview_Given_a_comment_added_When_reviewed_Then_the_file_is_format_only(t *testing.T) {
	// Before: a comment and a changed URL both read as "the file changed".
	root := committed(t)
	edit(t, root, loginFile, "default: \"1\"", "default: \"1\" # the version used by default")

	r := review(t, root, options())

	it := itemFor(t, r, loginFile)
	if !it.FormatOnly || len(it.Changes) != 0 {
		t.Fatalf("a comment is no change the app reads: %+v", it)
	}
}

func TestReview_Given_a_file_touched_but_not_changed_When_reviewed_Then_it_is_not_listed(t *testing.T) {
	root := committed(t)
	file := filepath.Join(root, filepath.FromSlash(loginFile))
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	if len(r.Items) != 0 {
		t.Fatalf("rewriting the same bytes is no change, got %+v", r.Items)
	}
}

func TestReview_Given_a_request_deleted_added_and_moved_When_reviewed_Then_each_state_is_found(t *testing.T) {
	root := committed(t)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(page2File))); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "requests/auth/verify.req.yaml"), filepath.Join(root, "requests/auth/confirm.req.yaml")); err != nil {
		t.Fatal(err)
	}
	added := "id: 01JA0000000000000000000099\nname: Refund\nversions:\n  \"1\":\n    method: POST\n    url: \"{{env.base_url}}/v1/refund\"\n"
	if err := os.WriteFile(filepath.Join(root, "requests/refund.req.yaml"), []byte(added), 0o600); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	if it := itemFor(t, r, page2File); it.State != Deleted {
		t.Errorf("a removed file is a deleted request, got %s", it.State)
	}
	moved := itemFor(t, r, "requests/auth/confirm.req.yaml")
	if moved.State != Renamed || moved.OldFile != "requests/auth/verify.req.yaml" {
		t.Errorf("a moved file keeps its id, so it is a rename, got %+v", moved)
	}
	if it := itemFor(t, r, "requests/refund.req.yaml"); it.State != Added || it.Changes[0].After != "POST {{env.base_url}}/v1/refund" {
		t.Errorf("a new request shows what it sends, got %+v", it)
	}
	for _, it := range r.Items {
		if it.File == "requests/auth/verify.req.yaml" {
			t.Errorf("the old path of a rename is not an item of its own: %+v", it)
		}
	}
}

func TestReview_Given_a_file_with_git_conflict_markers_When_reviewed_Then_the_problem_is_said(t *testing.T) {
	root := committed(t)
	edit(t, root, loginFile, "name: Login", "<<<<<<< ours\nname: Login\n=======\nname: Sign in\n>>>>>>> theirs")

	r := review(t, root, options())

	it := itemFor(t, r, loginFile)
	if it.Problem == "" {
		t.Fatalf("an unreadable file says why: %+v", it)
	}
	if it.State == Deleted {
		t.Errorf("a file that exists is not deleted: %+v", it)
	}
	if r.Count().Problems != 1 {
		t.Errorf("the count has one unreadable file, got %+v", r.Count())
	}
}

func TestReview_Given_files_outside_the_collection_changed_When_reviewed_Then_they_are_not_listed(t *testing.T) {
	root := committed(t)
	repo := filepath.Dir(root)
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	if len(r.Items) != 0 {
		t.Fatalf("a file of the repository outside the collection is not the collection's change: %+v", r.Items)
	}
}

func TestReview_Given_a_saved_example_changed_When_reviewed_Then_it_is_listed_with_a_warning_about_tokens(t *testing.T) {
	root := committed(t)
	if err := os.WriteFile(filepath.Join(root, "requests/auth/login.examples/new.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	r := review(t, root, options())

	it := itemFor(t, r, "requests/auth/login.examples/new.json")
	if it.Kind != KindFile || !strings.Contains(it.Summary, "tokens") {
		t.Errorf("a saved response is listed as a file that may hold tokens, got %+v", it)
	}
}

func TestReview_never_writes_to_the_repository(t *testing.T) {
	// The review is read-only: the index, HEAD and the refs are the same after it as before.
	root := committed(t)
	edit(t, root, loginFile, `{{env.base_url}}/v1/login`, `{{env.base_url}}/v1/signin`)
	repo := filepath.Dir(root)
	before := snapshotDir(t, filepath.Join(repo, ".git"))

	review(t, root, options())

	after := snapshotDir(t, filepath.Join(repo, ".git"))
	for name, was := range before {
		if got, ok := after[name]; !ok || got != was {
			t.Errorf("%s changed under .git during a review", name)
		}
	}
	for name := range after {
		if _, ok := before[name]; !ok {
			t.Errorf("%s appeared under .git during a review", name)
		}
	}
}

// snapshotDir maps every file under dir to its size and modification time.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		// Before: on macOS a background `git maintenance` started by the set-up commit made and removed
		// objects/maintenance.lock while the walk ran, so the lstat failed. A lock file is transient, not part of the
		// repository's state, and a file that vanished between listing and stat is not a change a review made.
		if strings.HasSuffix(p, ".lock") {
			return nil
		}
		info, err := d.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		out[p] = info.ModTime().String() + "/" + strconv.FormatInt(info.Size(), 10)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestReport_marshals_without_a_credential(t *testing.T) {
	// A report goes to the screen and into pull requests: a value that looks like a credential is never in it.
	root := committed(t)
	edit(t, root, stagingFile, "verify_wait: 2s", "verify_wait: 2s\n  api_key: "+fakeStripeKey())

	r := review(t, root, options())

	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), fakeStripeKey()) || strings.Contains(string(raw), fakeStripeKey()[8:]) {
		t.Fatalf("the credential is in the report: %s", raw)
	}
}

func TestExecGit_Head_reads_the_committed_bytes(t *testing.T) {
	root := committed(t)
	edit(t, root, loginFile, `/v1/login`, `/v1/signin`)

	head, err := ExecGit{}.Head(context.Background(), root, func(rel string) bool { return rel == loginFile })

	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(head[loginFile]), "/v1/login") || strings.Contains(string(head[loginFile]), "/v1/signin") {
		t.Fatalf("Head must give the last commit's file, not the working copy: %q", head[loginFile])
	}
	if len(head) != 1 {
		t.Errorf("only the wanted file is read, got %d", len(head))
	}
}

func TestStatusPaths_takes_the_folder_prefix_off(t *testing.T) {
	out := []byte(" M api/requests/a.req.yaml\x00?? api/flows/b.arazzo.yaml\x00")

	got := statusPaths(out, "api/")

	want := []string{"requests/a.req.yaml", "flows/b.arazzo.yaml"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestSummarise_names_the_kinds_of_change_once(t *testing.T) {
	got := summarise([]Change{{Label: "Header added: A"}, {Label: "Header added: B"}, {Label: "URL changed"}})

	if got != "Header added, URL changed" {
		t.Fatalf("got %q", got)
	}
}

func removeFile(root, rel string) error {
	return os.Remove(filepath.Join(root, filepath.FromSlash(rel)))
}

func renameFile(root, from, to string) error {
	return os.Rename(filepath.Join(root, filepath.FromSlash(from)), filepath.Join(root, filepath.FromSlash(to)))
}

func writeNew(t *testing.T, root, rel, text string) {
	t.Helper()
	file := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dump is the whole report as text, for asserting what it must not hold.
func dump(r Report) string {
	raw, err := json.Marshal(r)
	if err != nil {
		return err.Error()
	}
	return string(raw)
}
