// SPDX-License-Identifier: AGPL-3.0-or-later

package repotest

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The release script (app/scripts) runs against a throw-away repository with its own bare origin, so nothing real is
// tagged or pushed.

type releaseRepo struct {
	t      *testing.T
	dir    string
	origin string
	env    []string
}

// newReleaseRepo makes a repository on master, level with its origin, whose changelog has an entry for 0.2.0.
func newReleaseRepo(t *testing.T) releaseRepo {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the release script is bash, and a release is not made from Windows")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the git program is not installed")
	}
	r := releaseRepo{t: t, dir: t.TempDir(), origin: t.TempDir()}
	// The person's own git settings (signing, hooks) stay out of it.
	r.env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", //nolint:forbidigo // a test child process keeps the parent's HOME
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
	script, err := os.ReadFile(filepath.Join("..", "..", "scripts", "release.sh"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(r.dir, "app", "scripts", "release.sh"), string(script))
	if err := os.Chmod(filepath.Join(r.dir, "app", "scripts", "release.sh"), 0o755); err != nil { //nolint:gosec // it has to run
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(r.dir, "app", "CHANGELOG.md"), "# Changelog\n\n## [0.2.0] - 2026-01-02\n\n- something\n")
	r.git("init", "-q", "--bare", r.origin)
	r.git("init", "-q", "-b", "master")
	r.git("remote", "add", "origin", r.origin)
	r.commit("first")
	r.git("push", "-q", "origin", "master")
	return r
}

func (r releaseRepo) run(stdin, program string, args ...string) (string, error) {
	cmd := exec.CommandContext(r.t.Context(), program, args...) //nolint:gosec // git and the script under test
	cmd.Dir, cmd.Env, cmd.Stdin = r.dir, r.env, strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func (r releaseRepo) git(args ...string) string {
	r.t.Helper()
	out, err := r.run("", "git", args...)
	if err != nil {
		r.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return out
}

func (r releaseRepo) commit(message string) {
	r.t.Helper()
	r.git("add", "-A")
	r.git("commit", "-q", "-m", message)
}

func (r releaseRepo) release(answer string, args ...string) (string, error) {
	return r.run(answer, "app/scripts/release.sh", args...)
}

func (r releaseRepo) pushedTags() string { return r.git("ls-remote", "--tags", "origin") }

func TestAppRelease_Given_a_clean_master_When_confirmed_Then_the_app_tag_is_pushed(t *testing.T) {
	// Before: the app was tagged by hand, from whatever was checked out.
	r := newReleaseRepo(t)

	out, err := r.release("y\n", "v0.2.0")

	if err != nil || !strings.Contains(r.pushedTags(), "refs/tags/app/v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.pushedTags())
	}
	if !strings.Contains(out, "check that CI passed") || strings.Contains(out, "has no entry") {
		t.Fatalf("output:\n%s", out)
	}
}

func TestAppRelease_Given_a_tag_is_about_to_be_pushed_When_not_confirmed_Then_nothing_is_tagged(t *testing.T) {
	r := newReleaseRepo(t)

	out, err := r.release("\n", "0.2.0")

	if err == nil || strings.Contains(r.pushedTags(), "v0.2.0") || strings.Contains(r.git("tag", "-l"), "v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.pushedTags())
	}
}

func TestAppRelease_Given_the_changelog_has_no_entry_for_the_version_Then_it_says_so_and_can_still_release(t *testing.T) {
	r := newReleaseRepo(t)

	out, err := r.release("y\n", "0.3.0")

	if err != nil || !strings.Contains(out, "no entry for 0.3.0") || !strings.Contains(r.pushedTags(), "refs/tags/app/v0.3.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.pushedTags())
	}
}

func TestAppRelease_Given_the_remote_refuses_the_tag_Then_no_tag_is_left_behind(t *testing.T) {
	r := newReleaseRepo(t)
	writeFile(t, filepath.Join(r.origin, "hooks", "pre-receive"), "#!/usr/bin/env bash\nexit 1\n")
	if err := os.Chmod(filepath.Join(r.origin, "hooks", "pre-receive"), 0o755); err != nil { //nolint:gosec // a hook has to run
		t.Fatal(err)
	}

	out, err := r.release("y\n", "0.2.0")

	if err == nil || strings.Contains(r.git("tag", "-l"), "app/v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.git("tag", "-l"))
	}
}

func TestAppRelease_Given_master_is_not_what_origin_has_or_a_tag_exists_Then_it_is_refused(t *testing.T) {
	r := newReleaseRepo(t)
	writeFile(t, filepath.Join(r.dir, "stray.txt"), "x")

	dirty, errDirty := r.release("y\n", "0.2.0")
	r.commit("stray")
	ahead, errAhead := r.release("y\n", "0.2.0")
	r.git("push", "-q", "origin", "master")
	r.git("tag", "app/v0.2.0")
	taken, errTaken := r.release("y\n", "0.2.0")
	r.git("switch", "-q", "-c", "feature")
	branch, errBranch := r.release("y\n", "0.4.0")
	word, errWord := r.release("y\n", "next")

	for _, refused := range []struct {
		name, out, want string
		err             error
	}{
		{"dirty", dirty, "not committed", errDirty},
		{"ahead", ahead, "not the same as origin/master", errAhead},
		{"taken", taken, "exists already", errTaken},
		{"branch", branch, "from master", errBranch},
		{"word", word, "is not a version", errWord},
	} {
		if refused.err == nil || !strings.Contains(refused.out, refused.want) {
			t.Errorf("%s: %v\n%s", refused.name, refused.err, refused.out)
		}
	}
	if strings.Contains(r.pushedTags(), "app/") {
		t.Error("a refused release pushed a tag")
	}
}
