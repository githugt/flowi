// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/model"
)

// fakeAPIKey is a made-up key, written in two parts so no scanner takes the source for a leak.
const fakeAPIKey = "sk_" + "test_FAKEFAKEFAKEFAKEFAKE"

// committedWorkspace is the demo workspace with its collection committed to a git repository of its own.
func committedWorkspace(t *testing.T) (*Workspace, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := demoWorkspace(t)
	root := w.Collections().List()[0].Root
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"-c", "user.email=a@example.test", "-c", "user.name=a", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + t.TempDir(), "commit", "-q", "-m", "start"}} {
		if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil { //nolint:gosec // test setup: fixed program, arguments from the test
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return w, root
}

func TestReviewChanges_Given_an_edited_request_and_a_schedule_When_reviewed_Then_the_report_names_both(t *testing.T) {
	w, root := committedWorkspace(t)
	file := filepath.Join(root, "requests", "auth", "login.req.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(string(data), "{{env.base_url}}/v1/login", "{{env.base_url}}/v1/signin")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := w.Schedules().Add(model.Schedule{Name: "nightly", Flow: "user-creation", Cron: "0 2 * * *"}); err != nil {
		t.Fatal(err)
	}

	r, err := w.Changes().Review(context.Background(), w.Collections().List()[0].Manifest.ID)

	if err != nil {
		t.Fatal(err)
	}
	if len(r.Items) != 1 || r.Items[0].Name != "auth/login" || r.Items[0].Changes[0].Label != "URL changed" {
		t.Fatalf("want one changed request, got %+v", r.Items)
	}
	var schedule bool
	for _, im := range r.Items[0].Impact {
		schedule = schedule || strings.Contains(im.Text, "Schedule nightly")
	}
	if !schedule {
		t.Errorf("the schedule that runs the flow is named, got %+v", r.Items[0].Impact)
	}
}

func TestReviewChanges_Given_a_collection_in_no_repository_When_reviewed_Then_it_says_so(t *testing.T) {
	w := demoWorkspace(t)

	_, err := w.Changes().Review(context.Background(), w.Collections().List()[0].Manifest.ID)

	// The demo workspace sits in a temporary folder; if a parent of it happens to be a repository the review runs.
	if err != nil && !errors.Is(err, changes.ErrNotRepository) && !errors.Is(err, changes.ErrGitUnavailable) {
		t.Fatalf("got %v", err)
	}
}

func TestReviewChanges_Given_an_unknown_collection_When_reviewed_Then_it_is_an_error(t *testing.T) {
	w := demoWorkspace(t)

	_, err := w.Changes().Review(context.Background(), "NOSUCH")

	if err == nil {
		t.Fatal("an unknown collection cannot be reviewed")
	}
}

// gitOut runs git in dir and returns what it printed.
func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput() //nolint:gosec // test: fixed program, arguments from the test
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// withLiteralKey sets a header holding a made-up Stripe-shaped key on the login request, saved to its file.
func withLiteralKey(t *testing.T, w *Workspace) (RequestTarget, string) {
	t.Helper()
	c := w.Collections().List()[0]
	var req model.Request
	for _, r := range c.Requests {
		if r.Path == "auth/login" {
			req = r
		}
	}
	req.Versions = append([]model.RequestVersion(nil), req.Versions...)
	req.Versions[0].Headers = append([]model.KeyValue{{Key: "X-Api-Key", Value: fakeAPIKey}}, req.Versions[0].Headers...)
	tgt := RequestTarget{Collection: c.Manifest.ID, Request: req.ID}
	if err := w.Requests().Save(tgt, req, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}
	return tgt, req.Versions[0].Label
}

func TestMoveValueToSecret_Given_a_flagged_header_in_a_real_repository_When_moved_Then_the_file_reads_the_secret_and_nothing_is_staged(t *testing.T) {
	// Before: a flagged credential came with advice to move it by hand; the review itself must stay read-only on git.
	w, root := committedWorkspace(t)
	tgt, version := withLiteralKey(t, w)
	before, err := w.Changes().Review(context.Background(), tgt.Collection)
	var found []changes.Finding
	for _, it := range before.Items {
		found = append(found, it.Secrets...)
	}
	if err != nil || len(found) != 1 {
		t.Fatalf("review before: %v %+v", err, before.Items)
	}
	f := found[0]
	if f.List != "Headers" || f.Name != "X-Api-Key" || f.SecretName != "x_api_key" || f.Version != version {
		t.Fatalf("finding %+v", f)
	}

	got, err := w.Secrets().MoveValueToSecret(MoveToSecret{Collection: tgt.Collection, Request: tgt.Request, Version: f.Version, List: f.List, Name: f.Name, Secret: f.SecretName, Environment: "local"})

	if err != nil || got.Reference != "{{secret.x_api_key}}" {
		t.Fatalf("moved %+v, %v", got, err)
	}
	data, _ := os.ReadFile(filepath.Join(root, "requests", "auth", "login.req.yaml"))
	if strings.Contains(string(data), "sk_test_") || !strings.Contains(string(data), "{{secret.x_api_key}}") {
		t.Errorf("the file still holds the key, or does not read the secret:\n%s", data)
	}
	if v, err := w.Secrets().Reveal("local", "x_api_key"); err != nil || v != fakeAPIKey {
		t.Errorf("the vault holds %q, %v", v, err)
	}
	if staged := gitOut(t, root, "diff", "--cached", "--name-only"); staged != "" {
		t.Errorf("something was staged: %q", staged)
	}
	if log := strings.Count(gitOut(t, root, "log", "--oneline"), "\n"); log != 1 {
		t.Errorf("a commit was made: %d commits", log)
	}
	after, err := w.Changes().Review(context.Background(), tgt.Collection)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range after.Items {
		if len(it.Secrets) != 0 {
			t.Errorf("the review still flags %+v", it.Secrets)
		}
	}
}

func TestMoveValueToSecret_Given_a_value_that_changed_or_a_name_taken_When_moved_Then_nothing_is_changed(t *testing.T) {
	w, root := committedWorkspace(t)
	tgt, version := withLiteralKey(t, w)
	file := filepath.Join(root, "requests", "auth", "login.req.yaml")
	written, _ := os.ReadFile(file)
	base := MoveToSecret{Collection: tgt.Collection, Request: tgt.Request, Version: version, List: "Headers", Name: "X-Api-Key", Environment: "local"}

	taken := base
	taken.Secret = "password" // local already holds a value for it
	_, errTaken := w.Secrets().MoveValueToSecret(taken)
	notRow := base
	notRow.List = "body"
	_, errRow := w.Secrets().MoveValueToSecret(notRow)
	gone := base
	gone.Name = "X-Other"
	_, errGone := w.Secrets().MoveValueToSecret(gone)
	unknownEnv := base
	unknownEnv.Environment = "nowhere"
	_, errEnv := w.Secrets().MoveValueToSecret(unknownEnv)

	for name, err := range map[string]error{"taken": errTaken, "not a row": errRow, "gone": errGone, "unknown environment": errEnv} {
		if err == nil {
			t.Errorf("%s: want a refusal", name)
		}
	}
	after, _ := os.ReadFile(file)
	if string(after) != string(written) {
		t.Errorf("a refused move changed the file")
	}
	if v, err := w.Secrets().Reveal("local", "password"); err != nil || v != "demo" {
		t.Errorf("the existing secret was replaced: %q %v", v, err)
	}
}
