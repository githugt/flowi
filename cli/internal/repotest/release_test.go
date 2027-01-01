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

// The release scripts (cli/scripts) run against a throw-away repository with its own bare origin, so nothing real is
// tagged or pushed. `go` is a stand-in that only rewrites the require line, as `go get` would.

const fakeGo = `#!/usr/bin/env bash
if [ "$1" = get ] && [ -n "$FAKE_GO_FAILS" ]; then echo "proxy: not found" >&2; exit 1; fi
if [ "$1" = get ]; then
  sed "s|flowi/lib v[^ ]*|flowi/lib ${2#*@}|" go.mod >go.mod.new && mv go.mod.new go.mod
fi
touch go.sum
`

type releaseRepo struct {
	t      *testing.T
	dir    string
	origin string
	env    []string
}

// newReleaseRepo makes a repository on master whose cli/go.mod requires lib v0.1.0, which is tagged and is its lib/.
func newReleaseRepo(t *testing.T) releaseRepo {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the release scripts are bash, and a release is not made from Windows")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("the git program is not installed")
	}
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(fakeGo), 0o755); err != nil { //nolint:gosec // a stand-in for go on the path
		t.Fatal(err)
	}
	r := releaseRepo{t: t, dir: t.TempDir(), origin: t.TempDir()}
	path := bin + string(os.PathListSeparator) + os.Getenv("PATH") //nolint:forbidigo // the stand-in go goes before the real one
	// The person's own git settings (signing, hooks) stay out of it.
	r.env = append(os.Environ(), "PATH="+path, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", //nolint:forbidigo // a test child process keeps the parent's HOME
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.test", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.test")
	for _, name := range []string{"check-lib-version.sh", "release.sh"} {
		script, err := os.ReadFile(filepath.Join("..", "..", "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(r.dir, "cli", "scripts", name), string(script))
		if err := os.Chmod(filepath.Join(r.dir, "cli", "scripts", name), 0o755); err != nil { //nolint:gosec // it has to run
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(r.dir, "lib", "lib.go"), "package lib\n")
	writeFile(t, filepath.Join(r.dir, "cli", "go.mod"), "module github.com/githugt/flowi/cli\n\nrequire (\n\tgithub.com/githugt/flowi/lib v0.1.0\n)\n")
	r.git("init", "-q", "--bare", r.origin)
	r.git("init", "-q", "-b", "master")
	r.git("remote", "add", "origin", r.origin)
	r.commit("first")
	r.git("tag", "lib/v0.1.0")
	r.git("push", "-q", "origin", "master", "lib/v0.1.0")
	return r
}

func (r releaseRepo) run(stdin, program string, args ...string) (string, error) {
	cmd := exec.CommandContext(r.t.Context(), program, args...) //nolint:gosec // git and the scripts under test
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

// change writes a file, commits it and pushes master.
func (r releaseRepo) change(path, content string) {
	r.t.Helper()
	writeFile(r.t, filepath.Join(r.dir, filepath.FromSlash(path)), content)
	r.commit("change " + path)
	r.git("push", "-q", "origin", "master")
}

func (r releaseRepo) check() (string, error) { return r.run("", "cli/scripts/check-lib-version.sh") }

func (r releaseRepo) release(answer string, args ...string) (string, error) {
	return r.run(answer, "cli/scripts/release.sh", args...)
}

func (r releaseRepo) pushedTags() string { return r.git("ls-remote", "--tags", "origin") }

func TestCheckLibVersion_Given_lib_unchanged_since_the_required_tag_When_only_tests_and_notes_change_Then_it_passes(t *testing.T) {
	r := newReleaseRepo(t)
	r.change("lib/lib_test.go", "package lib\n")
	r.change("lib/testdata/a.txt", "data\n")
	r.change("lib/CHANGELOG.md", "notes\n")

	out, err := r.check()

	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestCheckLibVersion_Given_lib_changed_after_the_required_tag_Then_it_fails_and_names_the_file(t *testing.T) {
	// Before: the release only compiled the CLI against the required lib, so one that still compiled shipped without the change.
	r := newReleaseRepo(t)
	r.change("lib/examples/notebooks/tour.md", "embedded in the program\n")

	out, err := r.check()

	if err == nil || !strings.Contains(out, "lib/examples/notebooks/tour.md") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestCheckLibVersion_Given_a_commit_instead_of_a_release_is_required_Then_it_fails(t *testing.T) {
	r := newReleaseRepo(t)
	r.change("cli/go.mod", "module github.com/githugt/flowi/cli\n\nrequire github.com/githugt/flowi/lib v0.1.1-0.20261231122837-f34454e27abf\n")

	out, err := r.check()

	if err == nil || !strings.Contains(out, "not a released version") {
		t.Fatalf("err %v\n%s", err, out)
	}
}

func TestRelease_Given_lib_is_current_When_confirmed_Then_the_cli_tag_is_pushed(t *testing.T) {
	r := newReleaseRepo(t)

	out, err := r.release("y\n", "v0.2.0")

	if err != nil || !strings.Contains(r.pushedTags(), "refs/tags/cli/v0.2.0") || strings.Contains(r.pushedTags(), "lib/v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.pushedTags())
	}
}

func TestRelease_Given_a_tag_is_about_to_be_pushed_When_not_confirmed_Then_nothing_is_tagged(t *testing.T) {
	r := newReleaseRepo(t)
	r.change("lib/lib.go", "package lib\n\n// changed\n")

	out, err := r.release("\n", "0.2.0")

	if err == nil || strings.Contains(r.pushedTags(), "v0.2.0") || strings.Contains(r.git("tag", "-l"), "v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.pushedTags())
	}
}

func TestRelease_Given_lib_changed_When_run_and_the_pull_request_merged_and_run_again_Then_lib_is_released_first_and_the_cli_after(t *testing.T) {
	r := newReleaseRepo(t)
	r.change("lib/lib.go", "package lib\n\n// changed\n")

	first, err := r.release("y\n", "0.2.0")

	if err != nil || !strings.Contains(r.pushedTags(), "refs/tags/lib/v0.2.0") || strings.Contains(r.pushedTags(), "cli/v0.2.0") {
		t.Fatalf("first run: %v\n%s\ntags: %s", err, first, r.pushedTags())
	}
	if mod := r.git("show", "origin/release/cli-v0.2.0:cli/go.mod"); !strings.Contains(mod, "flowi/lib v0.2.0") {
		t.Fatalf("the branch does not require the new lib:\n%s", mod)
	}
	if head := r.git("rev-parse", "--abbrev-ref", "HEAD"); strings.TrimSpace(head) != "master" {
		t.Fatalf("left on %s", head)
	}

	// The pull request is squash merged, as they are here.
	r.git("merge", "-q", "--squash", "release/cli-v0.2.0")
	r.commit("chore(cli): require lib v0.2.0 (#1)")
	r.git("push", "-q", "origin", "master")
	second, err := r.release("y\n", "0.2.0")

	if err != nil || !strings.Contains(r.pushedTags(), "refs/tags/cli/v0.2.0") {
		t.Fatalf("second run: %v\n%s\ntags: %s", err, second, r.pushedTags())
	}
}

func TestRelease_Given_the_new_lib_cannot_be_fetched_Then_master_is_left_and_the_same_command_works_later(t *testing.T) {
	r := newReleaseRepo(t)
	r.change("lib/lib.go", "package lib\n\n// changed\n")
	env := r.env
	r.env = append(append([]string{}, env...), "FAKE_GO_FAILS=1")

	failed, err := r.release("y\n", "0.2.0")

	if err == nil || strings.TrimSpace(r.git("rev-parse", "--abbrev-ref", "HEAD")) != "master" || r.git("branch", "--list", "release/*") != "" {
		t.Fatalf("err %v\n%s\nbranches: %s", err, failed, r.git("branch"))
	}
	r.env = env
	// The lib tag is there already, so nothing is asked and it is not tagged twice.
	again, err := r.release("", "0.2.0")
	if err != nil || !strings.Contains(r.git("show", "origin/release/cli-v0.2.0:cli/go.mod"), "flowi/lib v0.2.0") {
		t.Fatalf("second try: %v\n%s", err, again)
	}
}

func TestRelease_Given_the_remote_refuses_a_tag_Then_no_tag_is_left_behind(t *testing.T) {
	r := newReleaseRepo(t)
	writeFile(t, filepath.Join(r.origin, "hooks", "pre-receive"), "#!/usr/bin/env bash\nexit 1\n")
	if err := os.Chmod(filepath.Join(r.origin, "hooks", "pre-receive"), 0o755); err != nil { //nolint:gosec // a hook has to run
		t.Fatal(err)
	}

	out, err := r.release("y\n", "0.2.0")

	if err == nil || strings.Contains(r.git("tag", "-l"), "cli/v0.2.0") {
		t.Fatalf("err %v\n%s\ntags: %s", err, out, r.git("tag", "-l"))
	}
}

func TestRelease_Given_a_branch_other_than_master_or_work_not_committed_Then_it_is_refused(t *testing.T) {
	r := newReleaseRepo(t)
	writeFile(t, filepath.Join(r.dir, "stray.txt"), "x")

	dirty, errDirty := r.release("y\n", "0.2.0")
	r.commit("stray")
	r.git("switch", "-q", "-c", "feature")
	branch, errBranch := r.release("y\n", "0.2.0")

	if errDirty == nil || !strings.Contains(dirty, "not committed") {
		t.Errorf("dirty: %v\n%s", errDirty, dirty)
	}
	if errBranch == nil || !strings.Contains(branch, "from master") {
		t.Errorf("branch: %v\n%s", errBranch, branch)
	}
	if strings.Contains(r.pushedTags(), "v0.2.0") {
		t.Error("a refused release pushed a tag")
	}
}
